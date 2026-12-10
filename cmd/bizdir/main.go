package main

import (
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
)

// --- Geometry ---

type Point struct {
	Lon float64
	Lat float64
}

type Ring []Point

type Polygon struct {
	Rings []Ring
}

type NamedArea struct {
	Name     string
	Polygons []Polygon
}

func pointInRing(p Point, r Ring) bool {
	inside := false
	n := len(r)
	if n < 3 {
		return false
	}
	j := n - 1
	for i := 0; i < n; i++ {
		xi, yi := r[i].Lon, r[i].Lat
		xj, yj := r[j].Lon, r[j].Lat
		if ((yi > p.Lat) != (yj > p.Lat)) &&
			(p.Lon < (xj-xi)*(p.Lat-yi)/(yj-yi+1e-15)+xi) {
			inside = !inside
		}
		j = i
	}
	return inside
}

func pointInPolygon(p Point, poly Polygon) bool {
	if len(poly.Rings) == 0 || !pointInRing(p, poly.Rings[0]) {
		return false
	}
	for _, hole := range poly.Rings[1:] {
		if pointInRing(p, hole) {
			return false
		}
	}
	return true
}

func (a NamedArea) Contains(lon, lat float64) bool {
	p := Point{Lon: lon, Lat: lat}
	for _, poly := range a.Polygons {
		if pointInPolygon(p, poly) {
			return true
		}
	}
	return false
}

type geoJSONFC struct {
	Features []struct {
		Properties map[string]any `json:"properties"`
		Geometry   struct {
			Type        string          `json:"type"`
			Coordinates json.RawMessage `json:"coordinates"`
		} `json:"geometry"`
	} `json:"features"`
}

func parseRings(raw [][][]float64) Polygon {
	var poly Polygon
	for _, r := range raw {
		var ring Ring
		for _, pt := range r {
			if len(pt) >= 2 {
				ring = append(ring, Point{Lon: pt[0], Lat: pt[1]})
			}
		}
		poly.Rings = append(poly.Rings, ring)
	}
	return poly
}

func loadAreas(wardsPath, fwfnPath string) ([]NamedArea, error) {
	var areas []NamedArea
	loadFile := func(path, overrideName string) error {
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var fc geoJSONFC
		if err := json.Unmarshal(b, &fc); err != nil {
			return err
		}
		for _, f := range fc.Features {
			name := overrideName
			if name == "" {
				if n, ok := f.Properties["name"].(string); ok {
					name = n
				}
			}
			var polys []Polygon
			switch f.Geometry.Type {
			case "Polygon":
				var coords [][][]float64
				if err := json.Unmarshal(f.Geometry.Coordinates, &coords); err == nil {
					polys = append(polys, parseRings(coords))
				}
			case "MultiPolygon":
				var coords [][][][]float64
				if err := json.Unmarshal(f.Geometry.Coordinates, &coords); err == nil {
					for _, p := range coords {
						polys = append(polys, parseRings(p))
					}
				}
			}
			if len(polys) > 0 {
				areas = append(areas, NamedArea{Name: name, Polygons: polys})
			}
		}
		return nil
	}
	if err := loadFile(wardsPath, ""); err != nil {
		return nil, fmt.Errorf("load wards: %w", err)
	}
	if err := loadFile(fwfnPath, "Fort William First Nation"); err != nil {
		return nil, fmt.Errorf("load fwfn: %w", err)
	}
	return areas, nil
}

func findWard(areas []NamedArea, lon, lat float64) string {
	for _, a := range areas {
		if a.Contains(lon, lat) {
			return a.Name
		}
	}
	return ""
}

func haversineMeters(lat1, lon1, lat2, lon2 float64) float64 {
	const R = 6371000.0
	dLat := (lat2 - lat1) * math.Pi / 180
	dLon := (lon2 - lon1) * math.Pi / 180
	a := math.Sin(dLat/2)*math.Sin(dLat/2) +
		math.Cos(lat1*math.Pi/180)*math.Cos(lat2*math.Pi/180)*
			math.Sin(dLon/2)*math.Sin(dLon/2)
	return 2 * R * math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}

// --- Offline Rooftop Geocoder (Overture Addresses) ---

type AddrPoint struct {
	Lat      float64
	Lon      float64
	Postcode string
}

type Geocoder struct {
	exact map[string]AddrPoint // "num|street|dir" -> point
	nodir map[string]AddrPoint // "num|street" -> point (only if unambiguous)
	ambig map[string]bool
}

func loadGeocoder(path string, areas []NamedArea) (*Geocoder, int, error) {
	g := &Geocoder{
		exact: map[string]AddrPoint{},
		nodir: map[string]AddrPoint{},
		ambig: map[string]bool{},
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return g, 0, err
	}
	var rows []struct {
		Number   string  `json:"number"`
		Street   string  `json:"street"`
		Postcode string  `json:"postcode"`
		Lat      float64 `json:"lat"`
		Lon      float64 `json:"lon"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		return g, 0, err
	}
	count := 0
	for _, r := range rows {
		if findWard(areas, r.Lon, r.Lat) == "" {
			continue
		}
		num, street, dir := parseStreetParts(r.Number + " " + r.Street)
		if num == "" || street == "" {
			continue
		}
		pt := AddrPoint{Lat: r.Lat, Lon: r.Lon, Postcode: r.Postcode}
		kExact := num + "|" + street + "|" + dir
		if _, exists := g.exact[kExact]; !exists {
			g.exact[kExact] = pt
		}
		kNoDir := num + "|" + street
		if existing, exists := g.nodir[kNoDir]; exists {
			if haversineMeters(existing.Lat, existing.Lon, pt.Lat, pt.Lon) > 150 {
				g.ambig[kNoDir] = true
			}
		} else {
			g.nodir[kNoDir] = pt
		}
		count++
	}
	return g, count, nil
}

func (g *Geocoder) Lookup(addr string) (AddrPoint, bool) {
	num, street, dir := parseStreetParts(addr)
	if num == "" || street == "" {
		return AddrPoint{}, false
	}
	if pt, ok := g.exact[num+"|"+street+"|"+dir]; ok {
		return pt, true
	}
	if dir != "" {
		if pt, ok := g.exact[num+"|"+street+"|"]; ok {
			return pt, true
		}
	}
	kNoDir := num + "|" + street
	if !g.ambig[kNoDir] {
		if pt, ok := g.nodir[kNoDir]; ok {
			return pt, true
		}
	}
	return AddrPoint{}, false
}

// --- Normalization & Matching ---

var (
	reParens      = regexp.MustCompile(`\([^)]*\)`)
	reNonAlnum    = regexp.MustCompile(`[^a-z0-9\s]`)
	reSpaces      = regexp.MustCompile(`\s+`)
	reUnitPrefix  = regexp.MustCompile(`(?i)^(?:unit|suite|ste|apt|#)\s*[a-z0-9-]+\s*[-,]\s*`)
	reDashUnit    = regexp.MustCompile(`^\s*[a-z]?\d+[a-z]?\s*-\s*(\d+[a-z]?)\b`)
	reStreetNum   = regexp.MustCompile(`^\s*(\d+)[a-z]?\b`)
	reTrailUnit   = regexp.MustCompile(`(?i)\b(?:unit|suite|ste|apt|#)\s*[a-z0-9-]+.*$`)
	legalSuffixes = map[string]bool{
		"inc": true, "ltd": true, "llc": true, "corp": true, "co": true,
		"limited": true, "incorporated": true, "company": true, "llp": true,
		"pc": true, "pllc": true, "tbay": true,
	}
	validCityFSAs = map[string]bool{
		"P7A": true, "P7B": true, "P7C": true, "P7E": true, "P7G": true, "P7J": true, "P7K": true,
	}
	defunctNames = map[string]bool{
		"zellers": true, "sears": true, "sears canada": true, "sears optical": true,
		"home outfitters": true, "payless shoesource": true, "future shop": true,
		"bed bath and beyond": true, "target": true, "blockbuster": true,
		"tims meat deli and grocery": true,
	}
)

func cleanDisplayName(s string) string {
	s = strings.TrimSpace(s)
	s = regexp.MustCompile(`(?i)\s*\((new!?|coming soon|closed|temporarily closed)\)\s*$`).ReplaceAllString(s, "")
	s = reSpaces.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

func normalizeName(s string) string {
	s = strings.ToLower(cleanDisplayName(s))
	s = strings.ReplaceAll(s, "&", " and ")
	s = strings.ReplaceAll(s, "'", "")
	s = strings.ReplaceAll(s, "’", "")
	s = reParens.ReplaceAllString(s, " ")
	s = reNonAlnum.ReplaceAllString(s, " ")
	parts := strings.Fields(s)
	var kept []string
	for i, p := range parts {
		if i == 0 && p == "the" && len(parts) > 1 {
			continue
		}
		if i == len(parts)-1 && legalSuffixes[p] && len(parts) > 1 {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) >= 3 && kept[len(kept)-2] == "thunder" && kept[len(kept)-1] == "bay" {
		kept = kept[:len(kept)-2]
	}
	return strings.Join(kept, " ")
}

func isValidCityLocality(loc string) bool {
	l := strings.ToLower(strings.TrimSpace(loc))
	if l == "" {
		return true
	}
	return strings.Contains(l, "thunder bay") ||
		strings.Contains(l, "fort william") ||
		l == "port arthur" ||
		l == "westfort" ||
		l == "current river"
}

func isValidCityPostcode(pc string) bool {
	p := strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(pc), " ", ""))
	if len(p) < 3 {
		return true
	}
	return validCityFSAs[p[:3]]
}

func isCentroidPin(lat, lon float64) bool {
	return haversineMeters(lat, lon, 48.4000, -89.2333) < 60
}

func parseStreetParts(addr string) (num, street, dir string) {
	a := strings.ToLower(strings.TrimSpace(addr))
	if a == "" {
		return "", "", ""
	}
	if idx := strings.Index(a, ","); idx != -1 {
		a = a[:idx]
	}
	a = reUnitPrefix.ReplaceAllString(a, "")
	a = reTrailUnit.ReplaceAllString(a, "")
	// Handle "217-105 May St N" -> street num is 105
	if m := reDashUnit.FindStringSubmatch(a); len(m) >= 2 {
		num = regexp.MustCompile(`\D`).ReplaceAllString(m[1], "")
		a = strings.TrimSpace(a[len(m[0]):])
	} else if m := reStreetNum.FindStringSubmatch(a); len(m) >= 2 {
		num = m[1]
		a = strings.TrimSpace(a[len(m[0]):])
	} else {
		return "", "", ""
	}
	a = reNonAlnum.ReplaceAllString(a, " ")
	toks := strings.Fields(a)
	var out []string
	skip := map[string]bool{
		"st": true, "street": true, "ave": true, "avenue": true, "rd": true, "road": true,
		"dr": true, "drive": true, "blvd": true, "boulevard": true, "hwy": true, "highway": true,
		"cres": true, "crescent": true, "crt": true, "court": true, "ct": true,
		"pl": true, "place": true, "ln": true, "lane": true, "way": true, "trl": true, "trail": true,
		"pkwy": true, "parkway": true, "cir": true, "circle": true,
		"unit": true, "suite": true, "ste": true, "apt": true,
	}
	dirs := map[string]string{
		"n": "n", "north": "n", "s": "s", "south": "s",
		"e": "e", "east": "e", "w": "w", "west": "w",
	}
	for _, t := range toks {
		if d, ok := dirs[t]; ok {
			dir = d
			continue
		}
		if skip[t] {
			continue
		}
		if len(t) > 0 && unicode.IsDigit(rune(t[0])) && !strings.HasSuffix(t, "st") && !strings.HasSuffix(t, "nd") && !strings.HasSuffix(t, "rd") && !strings.HasSuffix(t, "th") {
			continue
		}
		out = append(out, t)
	}
	return num, strings.Join(out, " "), dir
}

func diceBigram(a, b string) float64 {
	if a == b {
		return 1.0
	}
	if len(a) < 2 || len(b) < 2 {
		return 0
	}
	ba := make(map[string]int, len(a))
	for i := 0; i < len(a)-1; i++ {
		ba[a[i:i+2]]++
	}
	inter := 0
	for i := 0; i < len(b)-1; i++ {
		bg := b[i : i+2]
		if ba[bg] > 0 {
			inter++
			ba[bg]--
		}
	}
	return float64(2*inter) / float64((len(a)-1)+(len(b)-1))
}

func tokenJaccard(a, b string) float64 {
	ta := strings.Fields(a)
	tb := strings.Fields(b)
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	sa := make(map[string]bool, len(ta))
	for _, t := range ta {
		sa[t] = true
	}
	sb := make(map[string]bool, len(tb))
	for _, t := range tb {
		sb[t] = true
	}
	inter := 0
	for t := range sa {
		if sb[t] {
			inter++
		}
	}
	union := len(sa) + len(sb) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func cleanURL(u string) string {
	u = strings.TrimSpace(u)
	if u == "" {
		return ""
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		u = "https://" + u
	}
	return u
}

func cleanPhone(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	digits := regexp.MustCompile(`\D`).ReplaceAllString(p, "")
	if len(digits) == 11 && strings.HasPrefix(digits, "1") {
		digits = digits[1:]
	}
	if len(digits) == 10 {
		return fmt.Sprintf("(%s) %s-%s", digits[0:3], digits[3:6], digits[6:10])
	}
	return p
}

// --- Data Model ---

type LMIASummary struct {
	ApprovedLMIAs     int      `json:"approved_lmias"`
	ApprovedPositions int      `json:"approved_positions"`
	Quarters          []string `json:"quarters"`
	Streams           []string `json:"streams"`
	Occupations       []string `json:"occupations"`
}

type RawRecord struct {
	Source             string
	SourceID           string
	SourceURL          string
	Name               string
	RawCategory        string
	TopCategory        string
	Address            string
	Locality           string
	Postcode           string
	Phone              string
	Website            string
	Hours              string
	JustTheMenuURL     string
	Neighbourhood      string
	RCIPStatus         string
	LMIA               *LMIASummary
	Lat                float64
	Lon                float64
	HasCoords          bool
	OvertureConfidence float64
}

type Business struct {
	ID                 string            `json:"id"`
	Name               string            `json:"name"`
	NormName           string            `json:"-"`
	Category           string            `json:"category"`
	Subcategory        string            `json:"subcategory,omitempty"`
	Address            string            `json:"address,omitempty"`
	Postcode           string            `json:"postcode,omitempty"`
	Phone              string            `json:"phone,omitempty"`
	Website            string            `json:"website,omitempty"`
	Hours              string            `json:"hours,omitempty"`
	JustTheMenuURL     string            `json:"justthemenu_url,omitempty"`
	Lat                *float64          `json:"lat,omitempty"`
	Lon                *float64          `json:"lon,omitempty"`
	Ward               string            `json:"ward,omitempty"`
	Neighbourhood      string            `json:"neighbourhood,omitempty"`
	RCIPStatus         string            `json:"rcip_status,omitempty"`
	LMIA               *LMIASummary      `json:"lmia,omitempty"`
	Sources            []string          `json:"sources"`
	SourceURLs         map[string]string `json:"source_urls,omitempty"`
	SourceCount        int               `json:"source_count"`
	OvertureConfidence float64           `json:"overture_confidence,omitempty"`
	streetNum          string
	streetName         string
	streetDir          string
}

// --- Category Mapping ---

var overtureExcludeH0 = map[string]bool{
	"geographic_entities":      true,
	"cultural_and_historic":    true,
	"community_and_government": true,
}

var overtureExcludeCats = map[string]bool{
	"park": true, "hiking_trail": true, "playground": true, "dog_park": true,
	"beach": true, "picnic_ground": true, "nature_reserve": true, "national_park": true,
	"state_park": true, "city_park": true, "forest": true, "lake": true, "river": true,
	"parking": true, "bus_stop": true, "bus_station": true, "train_station": true,
	"airport": true, "bridge": true, "rest_area": true, "weigh_station": true,
	"public_transportation": true, "public_plaza": true, "trailhead": true,
	"elementary_school": true, "high_school": true, "public_school": true, "school": true,
	"college_university": true, "library": true, "middle_school": true, "university": true,
	"atm": true, "automated_teller_machine": true, "post_box": true, "recycling_center": true,
	"cemetery": true, "monument": true, "landmark_and_historical_building": true,
	"government_office": true, "police_station": true, "fire_station": true,
	"courthouse": true, "city_hall": true, "public_restroom": true,
	"boat_ramp": true, "lookout": true, "scenic_overlook": true,
	"sports_field": true, "baseball_field": true, "soccer_field": true, "tennis_court": true,
	"basketball_court": true, "skateboard_park": true, "splash_pad": true,
}

func mapGenericCategory(raw string, fallback string) string {
	c := strings.ToLower(raw)
	switch {
	case strings.Contains(c, "cannabis") || strings.Contains(c, "dispensary"):
		return "Cannabis"
	case strings.Contains(c, "restaurant") || strings.Contains(c, "food") || strings.Contains(c, "dining") ||
		strings.Contains(c, "cafe") || strings.Contains(c, "coffee") || strings.Contains(c, "bakery") ||
		strings.Contains(c, "bar") || strings.Contains(c, "pub") || strings.Contains(c, "brewery") ||
		strings.Contains(c, "pizza") || strings.Contains(c, "deli") || strings.Contains(c, "grocer") ||
		strings.Contains(c, "alcohol") || strings.Contains(c, "liquor") || strings.Contains(c, "cater"):
		return "Food & Drink"
	case strings.Contains(c, "hotel") || strings.Contains(c, "motel") || strings.Contains(c, "lodg") ||
		strings.Contains(c, "accommodat") || strings.Contains(c, "bed and breakfast") || strings.Contains(c, "inn") ||
		strings.Contains(c, "campground"):
		return "Accommodations"
	case strings.Contains(c, "health") || strings.Contains(c, "medical") || strings.Contains(c, "dental") ||
		strings.Contains(c, "dentist") || strings.Contains(c, "pharmacy") || strings.Contains(c, "clinic") ||
		strings.Contains(c, "chiro") || strings.Contains(c, "physio") || strings.Contains(c, "optom") ||
		strings.Contains(c, "vet") || strings.Contains(c, "therapy") || strings.Contains(c, "hospital") ||
		strings.Contains(c, "long-term care") || strings.Contains(c, "retirement home") || strings.Contains(c, "mental health"):
		return "Health & Wellness"
	case strings.Contains(c, "salon") || strings.Contains(c, "barber") || strings.Contains(c, "spa") ||
		strings.Contains(c, "beauty") || strings.Contains(c, "nail") || strings.Contains(c, "hair") ||
		strings.Contains(c, "tattoo") || strings.Contains(c, "massage") || strings.Contains(c, "esthetics"):
		return "Personal Care & Beauty"
	case strings.Contains(c, "auto") || strings.Contains(c, "car ") || strings.Contains(c, "gas") ||
		strings.Contains(c, "fuel") || strings.Contains(c, "tire") || strings.Contains(c, "truck") ||
		strings.Contains(c, "mechanic") || strings.Contains(c, "towing") || strings.Contains(c, "collision"):
		return "Automotive & Fuel"
	case strings.Contains(c, "construct") || strings.Contains(c, "contract") || strings.Contains(c, "plumb") ||
		strings.Contains(c, "electri") || strings.Contains(c, "hvac") || strings.Contains(c, "roof") ||
		strings.Contains(c, "landscap") || strings.Contains(c, "mining") || strings.Contains(c, "industrial") ||
		strings.Contains(c, "weld") || strings.Contains(c, "manufactur") || strings.Contains(c, "forestry") ||
		strings.Contains(c, "drill") || strings.Contains(c, "excavat") || strings.Contains(c, "machine") ||
		strings.Contains(c, "engineer") || strings.Contains(c, "trade"):
		return "Trades & Construction"
	case strings.Contains(c, "bank") || strings.Contains(c, "financ") || strings.Contains(c, "insur") ||
		strings.Contains(c, "real estate") || strings.Contains(c, "mortgage") || strings.Contains(c, "account") ||
		strings.Contains(c, "tax") || strings.Contains(c, "invest"):
		return "Finance & Real Estate"
	case strings.Contains(c, "art") || strings.Contains(c, "fitness") || strings.Contains(c, "gym") ||
		strings.Contains(c, "entertain") || strings.Contains(c, "recreat") || strings.Contains(c, "sport") ||
		strings.Contains(c, "gallery") || strings.Contains(c, "theatre") || strings.Contains(c, "golf") ||
		strings.Contains(c, "yoga") || strings.Contains(c, "dance") || strings.Contains(c, "craft") ||
		strings.Contains(c, "music") || strings.Contains(c, "bowling") || strings.Contains(c, "cinema"):
		return "Arts, Fitness & Recreation"
	case strings.Contains(c, "shop") || strings.Contains(c, "retail") || strings.Contains(c, "cloth") ||
		strings.Contains(c, "store") || strings.Contains(c, "boutique") || strings.Contains(c, "decor") ||
		strings.Contains(c, "furniture") || strings.Contains(c, "jewel") || strings.Contains(c, "florist") ||
		strings.Contains(c, "book") || strings.Contains(c, "gift") || strings.Contains(c, "hardware"):
		return "Retail & Shopping"
	case strings.Contains(c, "law") || strings.Contains(c, "legal") || strings.Contains(c, "consult") ||
		strings.Contains(c, "market") || strings.Contains(c, "media") || strings.Contains(c, "software") ||
		strings.Contains(c, "tech") || strings.Contains(c, "architect") || strings.Contains(c, "design") ||
		strings.Contains(c, "print") || strings.Contains(c, "security") || strings.Contains(c, "professional"):
		return "Professional Services"
	default:
		return fallback
	}
}

func mapOvertureCategory(h0, cat string) (string, bool) {
	c := strings.ToLower(cat)
	if overtureExcludeH0[h0] || overtureExcludeCats[c] {
		return "", false
	}
	if strings.Contains(c, "place_of_worship") || strings.Contains(c, "church") ||
		strings.Contains(c, "parking") || strings.Contains(c, "bus_stop") {
		return "", false
	}
	if h0 == "education" {
		keepEdu := []string{"driving", "music", "tutoring", "flight", "dance", "cooking", "art", "first_aid", "specialty", "language", "martial", "swim", "preschool", "childcare", "day_care"}
		ok := false
		for _, kw := range keepEdu {
			if strings.Contains(c, kw) {
				ok = true
				break
			}
		}
		if !ok {
			return "", false
		}
		return "Other Services", true
	}
	if strings.Contains(c, "cannabis") || strings.Contains(c, "dispensary") {
		return "Cannabis", true
	}
	switch h0 {
	case "food_and_drink":
		return "Food & Drink", true
	case "shopping":
		return "Retail & Shopping", true
	case "health_care":
		return "Health & Wellness", true
	case "lodging":
		return "Accommodations", true
	case "arts_and_entertainment", "sports_and_recreation":
		return "Arts, Fitness & Recreation", true
	case "travel_and_transportation":
		return mapGenericCategory(c, "Other Services"), true
	case "lifestyle_services":
		return mapGenericCategory(c, "Other Services"), true
	case "services_and_business":
		return mapGenericCategory(c, "Professional Services"), true
	}
	return "Other Services", true
}

func mapOSMCategory(tags map[string]string) (top string, sub string, ok bool) {
	if v := tags["shop"]; v != "" {
		return mapGenericCategory(v, "Retail & Shopping"), v, true
	}
	if v := tags["amenity"]; v != "" {
		switch v {
		case "restaurant", "cafe", "fast_food", "bar", "pub", "ice_cream", "bakery", "biergarten", "food_court", "nightclub":
			return "Food & Drink", v, true
		case "bank":
			return "Finance & Real Estate", v, true
		case "clinic", "dentist", "doctors", "pharmacy", "veterinary", "hospital":
			return "Health & Wellness", v, true
		case "car_wash", "car_rental", "fuel":
			return "Automotive & Fuel", v, true
		case "cinema", "theatre", "casino", "studio", "events_venue":
			return "Arts, Fitness & Recreation", v, true
		case "marketplace":
			return "Retail & Shopping", v, true
		case "childcare", "driving_school", "music_school", "funeral_hall", "coworking_space":
			return "Other Services", v, true
		default:
			return "", "", false
		}
	}
	if v := tags["healthcare"]; v != "" {
		return "Health & Wellness", v, true
	}
	if v := tags["tourism"]; v != "" {
		switch v {
		case "hotel", "motel", "guest_house", "hostel", "chalet", "camp_site":
			return "Accommodations", v, true
		case "gallery", "attraction":
			return "Arts, Fitness & Recreation", v, true
		default:
			return "", "", false
		}
	}
	if v := tags["leisure"]; v != "" {
		switch v {
		case "fitness_centre", "bowling_alley", "golf_course", "marina", "miniature_golf", "escape_game", "amusement_arcade", "dance", "sauna", "sports_centre":
			return "Arts, Fitness & Recreation", v, true
		default:
			return "", "", false
		}
	}
	if v := tags["craft"]; v != "" {
		return "Trades & Construction", v, true
	}
	if v := tags["office"]; v != "" {
		if v == "government" || v == "ngo" || v == "association" || v == "political_party" || v == "religion" || v == "educational_institution" {
			return "", "", false
		}
		return mapGenericCategory(v, "Professional Services"), v, true
	}
	return "", "", false
}

// --- Source Loaders ---

func loadOverture(path string, areas []NamedArea, geo *Geocoder) ([]RawRecord, map[string]int, error) {
	stats := map[string]int{}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, stats, err
	}
	var rows []struct {
		ID              string   `json:"id"`
		Name            string   `json:"name"`
		Category        string   `json:"category"`
		Hierarchy       []string `json:"hierarchy"`
		Confidence      float64  `json:"confidence"`
		OperatingStatus string   `json:"operating_status"`
		Website         string   `json:"website"`
		Phone           string   `json:"phone"`
		Address         string   `json:"address"`
		Locality        string   `json:"locality"`
		Postcode        string   `json:"postcode"`
		Lat             float64  `json:"lat"`
		Lon             float64  `json:"lon"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, stats, err
	}
	stats["raw"] = len(rows)
	var out []RawRecord
	for _, r := range rows {
		name := cleanDisplayName(r.Name)
		if name == "" {
			stats["no_name"]++
			continue
		}
		nn := normalizeName(name)
		if defunctNames[nn] || strings.HasPrefix(strings.ToLower(name), "former ") {
			stats["defunct"]++
			continue
		}
		if r.OperatingStatus != "" && r.OperatingStatus != "open" {
			stats["not_open"]++
			continue
		}
		// H1 & H2: Reject non-Thunder-Bay localities & non-city postal FSAs (e.g. Round Lake Bible Camp in Gillies / P0T)
		if !isValidCityLocality(r.Locality) {
			stats["bad_locality"]++
			continue
		}
		if !isValidCityPostcode(r.Postcode) {
			stats["bad_postcode"]++
			continue
		}
		// H3: Reject exact city-centroid pins
		if isCentroidPin(r.Lat, r.Lon) {
			stats["centroid_pin"]++
			continue
		}
		lat, lon := r.Lat, r.Lon
		// Snap drifted Overture pins to true civic rooftop if address matches
		if r.Address != "" {
			if pt, ok := geo.Lookup(r.Address); ok {
				if haversineMeters(lat, lon, pt.Lat, pt.Lon) > 400 {
					lat, lon = pt.Lat, pt.Lon
					stats["snapped_to_rooftop"]++
				}
			}
		}
		if findWard(areas, lon, lat) == "" {
			stats["outside_boundary"]++
			continue
		}
		h0 := ""
		if len(r.Hierarchy) > 0 {
			h0 = r.Hierarchy[0]
		}
		top, ok := mapOvertureCategory(h0, r.Category)
		if !ok {
			stats["excluded_non_business"]++
			continue
		}
		out = append(out, RawRecord{
			Source:             "overture",
			SourceID:           r.ID,
			SourceURL:          fmt.Sprintf("https://explore.overturemaps.org/#17/%.6f/%.6f", lat, lon),
			Name:               name,
			RawCategory:        r.Category,
			TopCategory:        top,
			Address:            strings.TrimSpace(r.Address),
			Locality:           strings.TrimSpace(r.Locality),
			Postcode:           strings.TrimSpace(r.Postcode),
			Phone:              cleanPhone(r.Phone),
			Website:            cleanURL(r.Website),
			Lat:                lat,
			Lon:                lon,
			HasCoords:          true,
			OvertureConfidence: r.Confidence,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].OvertureConfidence > out[j].OvertureConfidence
	})
	stats["kept"] = len(out)
	return out, stats, nil
}

func loadOSM(path string, areas []NamedArea) ([]RawRecord, map[string]int, error) {
	stats := map[string]int{}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, stats, err
	}
	var doc struct {
		Elements []struct {
			Type   string  `json:"type"`
			ID     int64   `json:"id"`
			Lat    float64 `json:"lat"`
			Lon    float64 `json:"lon"`
			Center *struct {
				Lat float64 `json:"lat"`
				Lon float64 `json:"lon"`
			} `json:"center"`
			Tags map[string]string `json:"tags"`
		} `json:"elements"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, stats, err
	}
	stats["raw"] = len(doc.Elements)
	var out []RawRecord
	for _, el := range doc.Elements {
		name := cleanDisplayName(el.Tags["name"])
		if name == "" || defunctNames[normalizeName(name)] {
			continue
		}
		lat, lon := el.Lat, el.Lon
		if el.Center != nil {
			lat, lon = el.Center.Lat, el.Center.Lon
		}
		if findWard(areas, lon, lat) == "" {
			stats["outside_boundary"]++
			continue
		}
		top, sub, ok := mapOSMCategory(el.Tags)
		if !ok {
			stats["excluded_non_business"]++
			continue
		}
		addr := strings.TrimSpace(strings.TrimSpace(el.Tags["addr:housenumber"]) + " " + strings.TrimSpace(el.Tags["addr:street"]))
		web := el.Tags["website"]
		if web == "" {
			web = el.Tags["contact:website"]
		}
		phone := el.Tags["phone"]
		if phone == "" {
			phone = el.Tags["contact:phone"]
		}
		out = append(out, RawRecord{
			Source:      "osm",
			SourceID:    fmt.Sprintf("%s/%d", el.Type, el.ID),
			SourceURL:   fmt.Sprintf("https://www.openstreetmap.org/%s/%d", el.Type, el.ID),
			Name:        name,
			RawCategory: sub,
			TopCategory: top,
			Address:     addr,
			Postcode:    strings.TrimSpace(el.Tags["addr:postcode"]),
			Phone:       cleanPhone(phone),
			Website:     cleanURL(web),
			Hours:       strings.TrimSpace(el.Tags["opening_hours"]),
			Lat:         lat,
			Lon:         lon,
			HasCoords:   true,
		})
	}
	stats["kept"] = len(out)
	return out, stats, nil
}

func loadAGCOCannabis(path string, areas []NamedArea) ([]RawRecord, map[string]int, error) {
	stats := map[string]int{}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, stats, err
	}
	var doc struct {
		Features []struct {
			Attributes struct {
				OBJECTID      int     `json:"OBJECTID"`
				PremisesName  string  `json:"PremisesName"`
				StreetAddress string  `json:"StreetAddress"`
				City          string  `json:"City"`
				PostalCode    string  `json:"PostalCode"`
				Website       string  `json:"Website"`
				Latitude      float64 `json:"Latitude"`
				Longitude     float64 `json:"Longitude"`
			} `json:"attributes"`
		} `json:"features"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, stats, err
	}
	stats["raw"] = len(doc.Features)
	var out []RawRecord
	for _, f := range doc.Features {
		a := f.Attributes
		if findWard(areas, a.Longitude, a.Latitude) == "" {
			continue
		}
		out = append(out, RawRecord{
			Source:      "agco_cannabis",
			SourceID:    strconv.Itoa(a.OBJECTID),
			SourceURL:   "https://experience.arcgis.com/experience/86b8b6c8725a4a6484ce60fbd0447ca6",
			Name:        cleanDisplayName(a.PremisesName),
			RawCategory: "cannabis_retail",
			TopCategory: "Cannabis",
			Address:     strings.TrimSpace(a.StreetAddress),
			Locality:    strings.TrimSpace(a.City),
			Postcode:    strings.TrimSpace(a.PostalCode),
			Website:     cleanURL(a.Website),
			Lat:         a.Latitude,
			Lon:         a.Longitude,
			HasCoords:   true,
		})
	}
	stats["kept"] = len(out)
	return out, stats, nil
}

func loadOntarioAlcohol(path string, areas []NamedArea) ([]RawRecord, map[string]int, error) {
	stats := map[string]int{}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, stats, err
	}
	var doc struct {
		Records []struct {
			Location   string `json:"Location"`
			Address    string `json:"Address"`
			City       string `json:"City/Town"`
			PostalCode string `json:"Postal_code"`
			Latitude   any    `json:"Latitude"`
			Longitude  any    `json:"Longitude"`
		} `json:"records"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, stats, err
	}
	stats["raw"] = len(doc.Records)
	toFloat := func(v any) float64 {
		switch t := v.(type) {
		case float64:
			return t
		case string:
			f, _ := strconv.ParseFloat(strings.TrimSpace(t), 64)
			return f
		}
		return 0
	}
	var out []RawRecord
	for _, r := range doc.Records {
		lat, lon := toFloat(r.Latitude), toFloat(r.Longitude)
		hasC := lat != 0 && lon != 0 && findWard(areas, lon, lat) != ""
		if lat != 0 && lon != 0 && !hasC {
			continue
		}
		out = append(out, RawRecord{
			Source:      "ontario_alcohol",
			SourceURL:   "https://www.ontario.ca/page/alcohol-sales-in-retail-stores",
			Name:        cleanDisplayName(r.Location),
			RawCategory: "alcohol_retailer",
			TopCategory: "Food & Drink",
			Address:     strings.TrimSpace(r.Address),
			Locality:    strings.TrimSpace(r.City),
			Postcode:    strings.TrimSpace(r.PostalCode),
			Lat:         lat,
			Lon:         lon,
			HasCoords:   hasC,
		})
	}
	stats["kept"] = len(out)
	return out, stats, nil
}

func loadOntarioMOHSERLO(path string, areas []NamedArea) ([]RawRecord, map[string]int, error) {
	stats := map[string]int{}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, stats, err
	}
	var doc struct {
		Records []struct {
			Name        string  `json:"ENGLISH_NAME"`
			ServiceType string  `json:"SERVICE_TYPE"`
			Addr1       string  `json:"ADDRESS_LINE_1"`
			Community   string  `json:"COMMUNITY"`
			PostalCode  string  `json:"POSTAL_CODE"`
			Lat         float64 `json:"lat"`
			Lon         float64 `json:"lon"`
		} `json:"records"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, stats, err
	}
	stats["raw"] = len(doc.Records)
	var out []RawRecord
	for _, r := range doc.Records {
		if findWard(areas, r.Lon, r.Lat) == "" {
			continue
		}
		out = append(out, RawRecord{
			Source:      "ontario_health",
			SourceURL:   "https://geohub.lio.gov.on.ca/datasets/ontario::ministry-of-health-service-provider-locations",
			Name:        cleanDisplayName(r.Name),
			RawCategory: r.ServiceType,
			TopCategory: "Health & Wellness",
			Address:     strings.TrimSpace(r.Addr1),
			Locality:    strings.TrimSpace(r.Community),
			Postcode:    strings.TrimSpace(r.PostalCode),
			Lat:         r.Lat,
			Lon:         r.Lon,
			HasCoords:   true,
		})
	}
	stats["kept"] = len(out)
	return out, stats, nil
}

func loadOntarioChildcare(path string) ([]RawRecord, map[string]int, error) {
	stats := map[string]int{}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, stats, err
	}
	var doc struct {
		Records []struct {
			SiteName   string `json:"Child Care Site Name"`
			Status     string `json:"Licence Status"`
			StreetNum  any    `json:"Street Number"`
			StreetName string `json:"Street Name"`
			StreetType string `json:"Street Type"`
			City       string `json:"City"`
			PostalCode string `json:"Postal Code"`
		} `json:"records"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, stats, err
	}
	stats["raw"] = len(doc.Records)
	var out []RawRecord
	for _, r := range doc.Records {
		if !isValidCityLocality(r.City) || strings.TrimSpace(r.SiteName) == "" {
			continue
		}
		numStr := ""
		switch v := r.StreetNum.(type) {
		case float64:
			numStr = strconv.Itoa(int(v))
		case string:
			numStr = strings.TrimSpace(v)
		}
		addr := strings.TrimSpace(strings.Join([]string{numStr, strings.TrimSpace(r.StreetName), strings.TrimSpace(r.StreetType)}, " "))
		addr = reSpaces.ReplaceAllString(addr, " ")
		out = append(out, RawRecord{
			Source:      "ontario_childcare",
			SourceURL:   "https://data.ontario.ca/dataset/licensed-child-care-facilities-in-ontario",
			Name:        cleanDisplayName(r.SiteName),
			RawCategory: "childcare",
			TopCategory: "Other Services",
			Address:     addr,
			Locality:    r.City,
			Postcode:    strings.TrimSpace(r.PostalCode),
		})
	}
	stats["kept"] = len(out)
	return out, stats, nil
}

func loadJustTheMenuRich(path string) ([]RawRecord, map[string]int, error) {
	stats := map[string]int{}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, stats, err
	}
	var rows []struct {
		Name      string   `json:"name"`
		NameClean string   `json:"name_clean"`
		URL       string   `json:"url"`
		Address   string   `json:"address"`
		Phone     string   `json:"phone"`
		Website   string   `json:"website"`
		Hours     string   `json:"hours"`
		Lat       *float64 `json:"lat"`
		Lon       *float64 `json:"lon"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, stats, err
	}
	stats["raw"] = len(rows)
	var out []RawRecord
	for _, r := range rows {
		name := cleanDisplayName(r.NameClean)
		if name == "" {
			name = cleanDisplayName(r.Name)
		}
		if name == "" {
			continue
		}
		rec := RawRecord{
			Source:         "justthemenu",
			SourceURL:      r.URL,
			Name:           name,
			RawCategory:    "restaurant",
			TopCategory:    "Food & Drink",
			Address:        strings.TrimSpace(r.Address),
			Phone:          cleanPhone(r.Phone),
			Website:        cleanURL(r.Website),
			Hours:          strings.TrimSpace(r.Hours),
			JustTheMenuURL: r.URL,
		}
		if r.Lat != nil && r.Lon != nil {
			rec.Lat, rec.Lon, rec.HasCoords = *r.Lat, *r.Lon, true
		}
		out = append(out, rec)
	}
	stats["kept"] = len(out)
	return out, stats, nil
}

func parseFloatAny(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		if t != 0 {
			return t, true
		}
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		if err == nil && f != 0 {
			return f, true
		}
	}
	return 0, false
}

func loadGeoDir(path, source, fallbackCat string, areas []NamedArea) ([]RawRecord, map[string]int, error) {
	stats := map[string]int{}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, stats, err
	}
	var rows []struct {
		Name       string   `json:"name"`
		URL        string   `json:"url"`
		Categories []string `json:"categories"`
		Street     string   `json:"street"`
		City       string   `json:"city"`
		PostalCode string   `json:"postal_code"`
		Lat        any      `json:"lat"`
		Lon        any      `json:"lon"`
		Phone      string   `json:"phone"`
		Website    string   `json:"website"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, stats, err
	}
	stats["raw"] = len(rows)
	var out []RawRecord
	for _, r := range rows {
		name := cleanDisplayName(r.Name)
		if name == "" || defunctNames[normalizeName(name)] {
			continue
		}
		if !isValidCityLocality(r.City) {
			stats["outside_city"]++
			continue
		}
		hasC := false
		lat, okLat := parseFloatAny(r.Lat)
		lon, okLon := parseFloatAny(r.Lon)
		if okLat && okLon {
			if findWard(areas, lon, lat) == "" {
				stats["outside_boundary"]++
				continue
			}
			hasC = true
		}
		rawCat := strings.Join(r.Categories, ", ")
		// Exclude parks/trails/airports/monuments from Visit Thunder Bay
		rcL := strings.ToLower(rawCat)
		if source == "visitthunderbay" && (strings.Contains(rcL, "park") || strings.Contains(rcL, "trail") || strings.Contains(rcL, "lookout") || strings.Contains(rcL, "waterfall") || strings.Contains(rcL, "airport")) {
			stats["excluded_non_business"]++
			continue
		}
		out = append(out, RawRecord{
			Source:      source,
			SourceURL:   r.URL,
			Name:        name,
			RawCategory: rawCat,
			TopCategory: mapGenericCategory(rawCat, fallbackCat),
			Address:     strings.TrimSpace(r.Street),
			Locality:    strings.TrimSpace(r.City),
			Postcode:    strings.TrimSpace(r.PostalCode),
			Phone:       cleanPhone(r.Phone),
			Website:     cleanURL(r.Website),
			Lat:         lat,
			Lon:         lon,
			HasCoords:   hasC,
		})
	}
	stats["kept"] = len(out)
	return out, stats, nil
}

func loadFWBIA(path string, areas []NamedArea) ([]RawRecord, map[string]int, error) {
	stats := map[string]int{}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, stats, err
	}
	var rows []struct {
		Name       string   `json:"name"`
		URL        string   `json:"url"`
		Categories []string `json:"categories"`
		Address    string   `json:"address"`
		Phone      string   `json:"phone"`
		Website    string   `json:"website"`
		Lat        any      `json:"lat"`
		Lon        any      `json:"lon"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, stats, err
	}
	stats["raw"] = len(rows)
	var out []RawRecord
	for _, r := range rows {
		name := cleanDisplayName(r.Name)
		if name == "" {
			continue
		}
		rec := RawRecord{
			Source:        "fwbia",
			SourceURL:     r.URL,
			Name:          name,
			RawCategory:   strings.Join(r.Categories, ", "),
			TopCategory:   mapGenericCategory(strings.Join(r.Categories, ", "), "Other Services"),
			Address:       strings.TrimSpace(r.Address),
			Phone:         cleanPhone(r.Phone),
			Website:       cleanURL(r.Website),
			Neighbourhood: "Fort William Business District",
		}
		if lat, ok1 := parseFloatAny(r.Lat); ok1 {
			if lon, ok2 := parseFloatAny(r.Lon); ok2 && findWard(areas, lon, lat) != "" {
				rec.Lat, rec.Lon, rec.HasCoords = lat, lon, true
			}
		}
		out = append(out, rec)
	}
	stats["kept"] = len(out)
	return out, stats, nil
}

func loadBBB(path string, areas []NamedArea) ([]RawRecord, map[string]bool, map[string]int, error) {
	stats := map[string]int{}
	closedSet := map[string]bool{}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, closedSet, stats, err
	}
	var rows []struct {
		Name            string `json:"name"`
		URL             string `json:"url"`
		Address         string `json:"address"`
		City            string `json:"city"`
		PostalCode      string `json:"postal_code"`
		Phone           string `json:"phone"`
		PrimaryCategory string `json:"primary_category"`
		Lat             any    `json:"lat"`
		Lon             any    `json:"lon"`
		OutOfBusiness   bool   `json:"out_of_business"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, closedSet, stats, err
	}
	stats["raw"] = len(rows)
	var out []RawRecord
	for _, r := range rows {
		name := cleanDisplayName(r.Name)
		if name == "" {
			continue
		}
		if r.OutOfBusiness {
			closedSet[normalizeName(name)] = true
			stats["out_of_business"]++
			continue
		}
		if !isValidCityLocality(r.City) {
			continue
		}
		hasC := false
		lat, ok1 := parseFloatAny(r.Lat)
		lon, ok2 := parseFloatAny(r.Lon)
		if ok1 && ok2 && findWard(areas, lon, lat) != "" && !isCentroidPin(lat, lon) {
			hasC = true
		}
		out = append(out, RawRecord{
			Source:      "bbb",
			SourceURL:   r.URL,
			Name:        name,
			RawCategory: r.PrimaryCategory,
			TopCategory: mapGenericCategory(r.PrimaryCategory, "Professional Services"),
			Address:     strings.TrimSpace(r.Address),
			Locality:    r.City,
			Postcode:    strings.TrimSpace(r.PostalCode),
			Phone:       cleanPhone(r.Phone),
			Lat:         lat,
			Lon:         lon,
			HasCoords:   hasC,
		})
	}
	stats["kept"] = len(out)
	return out, closedSet, stats, nil
}

func loadThunderBayLocal(path string) ([]RawRecord, map[string]int, error) {
	stats := map[string]int{}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, stats, err
	}
	var rows []struct {
		Name        string `json:"name"`
		Category    string `json:"category"`
		Subcategory string `json:"subcategory"`
		Website     string `json:"website"`
		PageURL     string `json:"page_url"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, stats, err
	}
	stats["raw"] = len(rows)
	var out []RawRecord
	for _, r := range rows {
		if strings.Contains(strings.ToLower(r.Category), "nonprofit") || strings.Contains(strings.ToLower(r.Category), "volunteer") {
			stats["excluded_non_business"]++
			continue
		}
		name := cleanDisplayName(r.Name)
		if name == "" {
			continue
		}
		out = append(out, RawRecord{
			Source:      "thunderbaylocal",
			SourceURL:   r.PageURL,
			Name:        name,
			RawCategory: r.Subcategory,
			TopCategory: mapGenericCategory(r.Category+" "+r.Subcategory, "Retail & Shopping"),
			Website:     cleanURL(r.Website),
		})
	}
	stats["kept"] = len(out)
	return out, stats, nil
}

func loadRCIP(path string) ([]RawRecord, map[string]int, error) {
	stats := map[string]int{}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, stats, err
	}
	var doc struct {
		URL       string `json:"url"`
		Employers []struct {
			Name    string `json:"name"`
			Address string `json:"address"`
			Status  string `json:"status"`
		} `json:"employers"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, stats, err
	}
	stats["raw"] = len(doc.Employers)
	rcipURL := doc.URL
	if rcipURL == "" {
		rcipURL = "https://gotothunderbay.ca/immigration/"
	}
	var out []RawRecord
	for _, e := range doc.Employers {
		name := cleanDisplayName(e.Name)
		if name == "" {
			continue
		}
		out = append(out, RawRecord{
			Source:      "rcip",
			SourceURL:   rcipURL,
			Name:        name,
			TopCategory: mapGenericCategory(name, "Other Services"),
			Address:     strings.TrimSpace(e.Address),
			RCIPStatus:  e.Status,
		})
	}
	stats["kept"] = len(out)
	return out, stats, nil
}

func loadLMIA(path string) ([]RawRecord, map[string]int, error) {
	stats := map[string]int{}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, stats, err
	}
	var doc struct {
		Records []struct {
			Employer  string `json:"Employer"`
			Address   string `json:"Address"`
			Stream    string `json:"Program Stream"`
			Occ       string `json:"Occupation"`
			LMIAs     any    `json:"Approved LMIAs"`
			Positions any    `json:"Approved Positions"`
			Quarter   string `json:"quarter"`
		} `json:"records"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, stats, err
	}
	stats["raw"] = len(doc.Records)
	toInt := func(v any) int {
		switch t := v.(type) {
		case float64:
			return int(t)
		case string:
			n, _ := strconv.Atoi(strings.TrimSpace(t))
			return n
		}
		return 0
	}
	type agg struct {
		name      string
		addr      string
		lmias     int
		positions int
		quarters  map[string]bool
		streams   map[string]bool
		occs      map[string]bool
	}
	byEmp := map[string]*agg{}
	for _, r := range doc.Records {
		name := cleanDisplayName(r.Employer)
		if name == "" {
			continue
		}
		k := normalizeName(name)
		a, ok := byEmp[k]
		if !ok {
			a = &agg{
				name:     name,
				addr:     strings.TrimSpace(r.Address),
				quarters: map[string]bool{},
				streams:  map[string]bool{},
				occs:     map[string]bool{},
			}
			byEmp[k] = a
		}
		a.lmias += toInt(r.LMIAs)
		a.positions += toInt(r.Positions)
		if r.Quarter != "" {
			a.quarters[r.Quarter] = true
		}
		if r.Stream != "" {
			a.streams[r.Stream] = true
		}
		if r.Occ != "" {
			a.occs[r.Occ] = true
		}
	}
	mapKeys := func(m map[string]bool) []string {
		var ks []string
		for k := range m {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		return ks
	}
	var out []RawRecord
	for _, a := range byEmp {
		// Extract street address if present before ", Thunder Bay"
		street := a.addr
		if strings.HasPrefix(strings.ToLower(street), "thunder bay") {
			street = ""
		}
		out = append(out, RawRecord{
			Source:      "lmia",
			SourceURL:   "https://open.canada.ca/data/en/dataset/90fed587-1364-4f33-a9ee-208181dc0b97",
			Name:        a.name,
			TopCategory: mapGenericCategory(a.name, "Other Services"),
			Address:     street,
			LMIA: &LMIASummary{
				ApprovedLMIAs:     a.lmias,
				ApprovedPositions: a.positions,
				Quarters:          mapKeys(a.quarters),
				Streams:           mapKeys(a.streams),
				Occupations:       mapKeys(a.occs),
			},
		})
	}
	stats["kept"] = len(out)
	return out, stats, nil
}

func loadChamber(path string, areas []NamedArea) ([]RawRecord, map[string]int, error) {
	stats := map[string]int{}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, stats, err
	}
	var rows []struct {
		ID          string   `json:"id"`
		Name        string   `json:"name"`
		CategoryID  []string `json:"categoryId"`
		Website     string   `json:"website"`
		PhoneNumber string   `json:"phoneNumber"`
		Address     *struct {
			StreetAddress string `json:"streetAddress"`
			City          string `json:"city"`
			PostalCode    string `json:"postalCode"`
		} `json:"address"`
		Coordinates *struct {
			Latitude  float64 `json:"latitude"`
			Longitude float64 `json:"longitude"`
		} `json:"coordinates"`
		IsSuspended bool `json:"isSuspended"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, stats, err
	}
	stats["raw"] = len(rows)
	var out []RawRecord
	for _, r := range rows {
		if r.IsSuspended || strings.TrimSpace(r.Name) == "" {
			continue
		}
		nl := strings.ToLower(r.Name)
		if strings.Contains(nl, "honourary member") || strings.Contains(nl, "honorary member") {
			continue
		}
		var addr, city, pc string
		if r.Address != nil {
			addr = strings.TrimSpace(r.Address.StreetAddress)
			city = strings.TrimSpace(r.Address.City)
			pc = strings.TrimSpace(r.Address.PostalCode)
		}
		if !isValidCityLocality(city) {
			stats["outside_city"]++
			continue
		}
		hasCoords := false
		var lat, lon float64
		if r.Coordinates != nil && r.Coordinates.Latitude != 0 && r.Coordinates.Longitude != 0 {
			if findWard(areas, r.Coordinates.Longitude, r.Coordinates.Latitude) != "" {
				lat, lon, hasCoords = r.Coordinates.Latitude, r.Coordinates.Longitude, true
			}
		}
		rawCat := strings.Join(r.CategoryID, ", ")
		slug := strings.Trim(regexp.MustCompile(`[^a-z0-9]+`).ReplaceAllString(strings.ToLower(r.Name), "-"), "-")
		out = append(out, RawRecord{
			Source:      "tbchamber",
			SourceID:    r.ID,
			SourceURL:   fmt.Sprintf("https://www.tbchamber.ca/member-directory/%s/%s", r.ID, slug),
			Name:        cleanDisplayName(r.Name),
			RawCategory: strings.ToLower(rawCat),
			TopCategory: mapGenericCategory(rawCat, "Professional Services"),
			Address:     addr,
			Locality:    city,
			Postcode:    pc,
			Phone:       cleanPhone(r.PhoneNumber),
			Website:     cleanURL(r.Website),
			Lat:         lat,
			Lon:         lon,
			HasCoords:   hasCoords,
		})
	}
	stats["kept"] = len(out)
	return out, stats, nil
}

func loadLocalSimple(path, source, defaultCat, neighbourhood string, skipNames map[string]bool) ([]RawRecord, map[string]int, error) {
	stats := map[string]int{}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, stats, err
	}
	var rows []struct {
		Name          string `json:"name"`
		Category      string `json:"category"`
		Address       string `json:"address"`
		Phone         string `json:"phone"`
		Website       string `json:"website"`
		URL           string `json:"url"`
		Neighbourhood string `json:"neighbourhood"`
	}
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, stats, err
	}
	stats["raw"] = len(rows)
	defaultURLs := map[string]string{
		"waterfront_bia": "https://waterfrontdistrict.ca/business-directory/",
		"westfort_bia":   "https://westfort.ca/businesses/",
		"bayalgoma_bia":  "https://bayalgoma.com/",
	}
	var out []RawRecord
	for _, r := range rows {
		name := cleanDisplayName(r.Name)
		if name == "" || skipNames[strings.ToLower(name)] {
			continue
		}
		nb := r.Neighbourhood
		if nb == "" {
			nb = neighbourhood
		}
		srcURL := r.URL
		if srcURL == "" {
			srcURL = defaultURLs[source]
		}
		out = append(out, RawRecord{
			Source:        source,
			SourceURL:     srcURL,
			Name:          name,
			RawCategory:   r.Category,
			TopCategory:   mapGenericCategory(r.Category, defaultCat),
			Address:       strings.TrimSpace(r.Address),
			Phone:         cleanPhone(r.Phone),
			Website:       cleanURL(r.Website),
			Neighbourhood: nb,
		})
	}
	stats["kept"] = len(out)
	return out, stats, nil
}

func hasSource(sources []string, s string) bool {
	for _, x := range sources {
		if x == s {
			return true
		}
	}
	return false
}

func isCuratedOrOfficial(s string) bool {
	return s != "overture" && s != "osm"
}

type OverrideExclude struct {
	Name    string `json:"name"`
	Address string `json:"address,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

type Overrides struct {
	Exclude []OverrideExclude `json:"exclude"`
}

func loadOverrides(path string) Overrides {
	b, err := os.ReadFile(path)
	if err != nil {
		return Overrides{}
	}
	var ov Overrides
	_ = json.Unmarshal(b, &ov)
	return ov
}

func isExcludedByOverride(ov Overrides, name, addr string) bool {
	nn := normalizeName(name)
	al := strings.ToLower(strings.TrimSpace(addr))
	for _, ex := range ov.Exclude {
		if normalizeName(ex.Name) != nn {
			continue
		}
		if ex.Address == "" || strings.Contains(al, strings.ToLower(strings.TrimSpace(ex.Address))) {
			return true
		}
	}
	return false
}

func main() {
	serveAddr := flag.String("serve", "", "Serve scratch explorer UI on address (e.g. 127.0.0.1:8765) with Range support for PMTiles")
	flag.Parse()
	if *serveAddr != "" {
		mux := http.NewServeMux()
		mux.Handle("/static/", http.StripPrefix("/static/", http.FileServer(http.Dir("static"))))
		mux.Handle("/", http.FileServer(http.Dir("data/businesses")))
		fmt.Printf("Serving scratch explorer at http://%s/explorer.html\n", *serveAddr)
		if err := http.ListenAndServe(*serveAddr, mux); err != nil {
			fmt.Fprintf(os.Stderr, "serve error: %v\n", err)
			os.Exit(1)
		}
		return
	}

	areas, err := loadAreas("static/councillors/thunder-bay-wards.geojson", "data/businesses/raw/fwfn.geojson")
	if err != nil {
		panic(err)
	}
	geo, geoCount, err := loadGeocoder("data/businesses/raw/overture_addresses.json", areas)
	if err != nil {
		panic(err)
	}
	overrides := loadOverrides("static/businesses/overrides.json")

	sourceStats := map[string]map[string]int{}
	var all []RawRecord

	// Load BBB first to collect out_of_business denylist
	bbbRecs, bbbClosed, st, err := loadBBB("data/businesses/raw/local_bbb.json", areas)
	if err != nil {
		panic(err)
	}
	sourceStats["bbb"] = st

	ov, st, err := loadOverture("data/businesses/raw/overture.json", areas, geo)
	if err != nil {
		panic(err)
	}
	sourceStats["overture"] = st
	all = append(all, ov...)

	osm, st, err := loadOSM("data/businesses/raw/osm_expanded.json", areas)
	if err != nil {
		panic(err)
	}
	sourceStats["osm"] = st
	all = append(all, osm...)

	vtb, st, err := loadGeoDir("data/businesses/raw/local_visitthunderbay.json", "visitthunderbay", "Other Services", areas)
	if err != nil {
		panic(err)
	}
	sourceStats["visitthunderbay"] = st
	all = append(all, vtb...)

	cedc, st, err := loadGeoDir("data/businesses/raw/local_cedc_mining.json", "cedc_mining", "Trades & Construction", areas)
	if err != nil {
		panic(err)
	}
	sourceStats["cedc_mining"] = st
	all = append(all, cedc...)

	all = append(all, bbbRecs...)

	agco, st, err := loadAGCOCannabis("data/businesses/raw/agco_cannabis.json", areas)
	if err != nil {
		panic(err)
	}
	sourceStats["agco_cannabis"] = st
	all = append(all, agco...)

	alc, st, err := loadOntarioAlcohol("data/businesses/raw/gov_ontario_alcohol.json", areas)
	if err != nil {
		panic(err)
	}
	sourceStats["ontario_alcohol"] = st
	all = append(all, alc...)

	moh, st, err := loadOntarioMOHSERLO("data/businesses/raw/gov_ontario_mohserlo.json", areas)
	if err != nil {
		panic(err)
	}
	sourceStats["ontario_health"] = st
	all = append(all, moh...)

	cc, st, err := loadOntarioChildcare("data/businesses/raw/gov_ontario_childcare.json")
	if err != nil {
		panic(err)
	}
	sourceStats["ontario_childcare"] = st
	all = append(all, cc...)

	jtm, st, err := loadJustTheMenuRich("data/businesses/raw/local_justthemenu_rich.json")
	if err != nil {
		panic(err)
	}
	sourceStats["justthemenu"] = st
	all = append(all, jtm...)

	fwbia, st, err := loadFWBIA("data/businesses/raw/local_fwbia.json", areas)
	if err != nil {
		panic(err)
	}
	sourceStats["fwbia"] = st
	all = append(all, fwbia...)

	ch, st, err := loadChamber("data/businesses/raw/local_chamber_rich.json", areas)
	if err != nil {
		panic(err)
	}
	sourceStats["tbchamber"] = st
	all = append(all, ch...)

	rcip, st, err := loadRCIP("data/businesses/raw/gov_rcip.json")
	if err != nil {
		panic(err)
	}
	sourceStats["rcip"] = st
	all = append(all, rcip...)

	lmia, st, err := loadLMIA("data/businesses/raw/gov_lmia.json")
	if err != nil {
		panic(err)
	}
	sourceStats["lmia"] = st
	all = append(all, lmia...)

	tbl, st, err := loadThunderBayLocal("data/businesses/raw/local_thunderbaylocal.json")
	if err != nil {
		panic(err)
	}
	sourceStats["thunderbaylocal"] = st
	all = append(all, tbl...)

	wf, st, err := loadLocalSimple("data/businesses/raw/local_waterfront.json", "waterfront_bia", "Other Services", "Waterfront District", nil)
	if err != nil {
		panic(err)
	}
	sourceStats["waterfront_bia"] = st
	all = append(all, wf...)

	west, st, err := loadLocalSimple("data/businesses/raw/local_westfort.json", "westfort_bia", "Other Services", "Westfort", map[string]bool{
		"westfort isn't just a neighbourhood": true, "business menu": true,
	})
	if err != nil {
		panic(err)
	}
	sourceStats["westfort_bia"] = st
	all = append(all, west...)

	ba, st, err := loadLocalSimple("data/businesses/raw/local_bayalgoma.json", "bayalgoma_bia", "Other Services", "Bay & Algoma", map[string]bool{
		"accessibility statement": true, "compliance status": true, "feedback": true,
		"assessment approach": true, "bay & algoma": true, "bay and algoma": true,
		"about us": true, "events": true, "membership": true,
		"screen-reader and keyboard navigation": true, "disability profiles supported in our website": true,
		"additional ui, design, and readability adjustments": true, "browser and assistive technology compatibility": true,
		"notes, comments, and feedback": true,
	})
	if err != nil {
		panic(err)
	}
	sourceStats["bayalgoma_bia"] = st
	all = append(all, ba...)

	// Offline rooftop geocoding for all ungeolocated records with a street address
	geocodedCount := 0
	for i := range all {
		if !all[i].HasCoords && all[i].Address != "" {
			if pt, ok := geo.Lookup(all[i].Address); ok {
				all[i].Lat, all[i].Lon, all[i].HasCoords = pt.Lat, pt.Lon, true
				if all[i].Postcode == "" && pt.Postcode != "" {
					all[i].Postcode = pt.Postcode
				}
				geocodedCount++
			}
		}
	}

	// Merge & Deduplicate
	var merged []*Business
	byNormName := map[string][]*Business{}
	byStreetNum := map[string][]*Business{}
	matchedBySrc := map[string]int{}
	uniqueBySrc := map[string]int{}

	for _, r := range all {
		nn := normalizeName(r.Name)
		if nn == "" {
			continue
		}
		if isExcludedByOverride(overrides, r.Name, r.Address) {
			continue
		}
		// Skip single-source Overture records flagged Out of Business by BBB
		if r.Source == "overture" && bbbClosed[nn] {
			continue
		}
		sNum, sName, sDir := parseStreetParts(r.Address)

		var match *Business

		// 1. Exact normalized name
		for _, cand := range byNormName[nn] {
			if r.HasCoords && cand.Lat != nil {
				d := haversineMeters(r.Lat, r.Lon, *cand.Lat, *cand.Lon)
				if d <= 350 { // covers mall/plaza OSM vs Overture drift
					match = cand
					break
				}
				if sNum != "" && cand.streetNum == sNum && sName != "" && cand.streetName == sName {
					match = cand
					break
				}
			} else {
				if sNum != "" && cand.streetNum != "" && sNum != cand.streetNum {
					continue
				}
				match = cand
				break
			}
		}

		// 2. Spatial + fuzzy name match
		if match == nil && r.HasCoords {
			bestScore := 0.0
			for _, cand := range merged {
				if cand.Lat == nil {
					continue
				}
				if math.Abs(r.Lat-*cand.Lat) > 0.0020 || math.Abs(r.Lon-*cand.Lon) > 0.0030 {
					continue
				}
				d := haversineMeters(r.Lat, r.Lon, *cand.Lat, *cand.Lon)
				if d > 150 {
					continue
				}
				dice := diceBigram(nn, cand.NormName)
				jacc := tokenJaccard(nn, cand.NormName)
				contains := len(nn) >= 5 && len(cand.NormName) >= 5 &&
					(strings.Contains(nn, cand.NormName) || strings.Contains(cand.NormName, nn))
				score := math.Max(dice, jacc)
				if contains && score < 0.78 {
					score = 0.78
				}
				if score >= 0.72 && score > bestScore {
					bestScore = score
					match = cand
				}
			}
		}

		// 3. Same street number + street name + fuzzy name
		if match == nil && sNum != "" && sName != "" {
			for _, cand := range byStreetNum[sNum] {
				if cand.streetName != sName {
					continue
				}
				if diceBigram(nn, cand.NormName) >= 0.62 || tokenJaccard(nn, cand.NormName) >= 0.50 {
					match = cand
					break
				}
			}
		}

		// 4. High-threshold fuzzy name for non-geolocated local records
		if match == nil && !r.HasCoords && len(nn) >= 6 {
			bestScore := 0.0
			for _, cand := range merged {
				if sNum != "" && cand.streetNum != "" && sNum != cand.streetNum {
					continue
				}
				dice := diceBigram(nn, cand.NormName)
				if dice >= 0.88 && dice > bestScore {
					bestScore = dice
					match = cand
				}
			}
		}

		if match != nil {
			if !hasSource(match.Sources, r.Source) {
				match.Sources = append(match.Sources, r.Source)
				match.SourceCount = len(match.Sources)
			}
			if r.SourceURL != "" {
				if match.SourceURLs == nil {
					match.SourceURLs = map[string]string{}
				}
				if _, exists := match.SourceURLs[r.Source]; !exists {
					match.SourceURLs[r.Source] = r.SourceURL
				}
			}
			matchedBySrc[r.Source]++
			if match.Address == "" && r.Address != "" {
				match.Address = r.Address
				match.streetNum, match.streetName, match.streetDir = sNum, sName, sDir
				if sNum != "" {
					byStreetNum[sNum] = append(byStreetNum[sNum], match)
				}
			}
			if match.Postcode == "" && r.Postcode != "" {
				match.Postcode = r.Postcode
			}
			if match.Phone == "" && r.Phone != "" {
				match.Phone = r.Phone
			}
			if match.Website == "" && r.Website != "" {
				match.Website = r.Website
			}
			if match.Hours == "" && r.Hours != "" {
				match.Hours = r.Hours
			}
			if match.JustTheMenuURL == "" && r.JustTheMenuURL != "" {
				match.JustTheMenuURL = r.JustTheMenuURL
			}
			if match.Neighbourhood == "" && r.Neighbourhood != "" {
				match.Neighbourhood = r.Neighbourhood
			}
			if match.RCIPStatus == "" && r.RCIPStatus != "" {
				match.RCIPStatus = r.RCIPStatus
			}
			if match.LMIA == nil && r.LMIA != nil {
				match.LMIA = r.LMIA
			}
			if match.Lat == nil && r.HasCoords {
				lat, lon := r.Lat, r.Lon
				match.Lat, match.Lon = &lat, &lon
				match.Ward = findWard(areas, lon, lat)
			}
			if r.OvertureConfidence > match.OvertureConfidence {
				match.OvertureConfidence = r.OvertureConfidence
			}
			if r.Source == "agco_cannabis" {
				match.Category = "Cannabis"
			} else if r.Source == "justthemenu" && match.Category == "Other Services" {
				match.Category = "Food & Drink"
			}
			continue
		}

		srcURLs := map[string]string{}
		if r.SourceURL != "" {
			srcURLs[r.Source] = r.SourceURL
		}
		b := &Business{
			Name:               r.Name,
			NormName:           nn,
			Category:           r.TopCategory,
			Subcategory:        r.RawCategory,
			Address:            r.Address,
			Postcode:           r.Postcode,
			Phone:              r.Phone,
			Website:            r.Website,
			Hours:              r.Hours,
			JustTheMenuURL:     r.JustTheMenuURL,
			Neighbourhood:      r.Neighbourhood,
			RCIPStatus:         r.RCIPStatus,
			LMIA:               r.LMIA,
			Sources:            []string{r.Source},
			SourceURLs:         srcURLs,
			SourceCount:        1,
			OvertureConfidence: r.OvertureConfidence,
			streetNum:          sNum,
			streetName:         sName,
			streetDir:          sDir,
		}
		if r.HasCoords {
			lat, lon := r.Lat, r.Lon
			b.Lat, b.Lon = &lat, &lon
			b.Ward = findWard(areas, lon, lat)
		}
		merged = append(merged, b)
		byNormName[nn] = append(byNormName[nn], b)
		if sNum != "" {
			byStreetNum[sNum] = append(byStreetNum[sNum], b)
		}
		uniqueBySrc[r.Source]++
	}

	sort.Slice(merged, func(i, j int) bool {
		if merged[i].Name != merged[j].Name {
			return strings.ToLower(merged[i].Name) < strings.ToLower(merged[j].Name)
		}
		return merged[i].Address < merged[j].Address
	})

	for i, b := range merged {
		b.ID = fmt.Sprintf("tbay-%05d", i+1)
	}

	// Write JSON (pretty in data/businesses/, compact in static/businesses/)
	if err := os.MkdirAll("data/businesses", 0755); err != nil {
		panic(err)
	}
	jb, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile("data/businesses/businesses.json", jb, 0644); err != nil {
		panic(err)
	}
	if err := os.MkdirAll("static/businesses", 0755); err == nil {
		if compact, err := json.Marshal(merged); err == nil {
			_ = os.WriteFile("static/businesses/businesses.json", compact, 0644)
		}
	}

	// Write CSV
	cf, err := os.Create("data/businesses/businesses.csv")
	if err != nil {
		panic(err)
	}
	cw := csv.NewWriter(cf)
	_ = cw.Write([]string{"id", "name", "category", "source_count", "sources", "ward", "neighbourhood", "address", "postcode", "phone", "website", "hours", "justthemenu_url", "rcip_status", "lmia_positions", "lat", "lon"})
	for _, b := range merged {
		latS, lonS := "", ""
		if b.Lat != nil {
			latS = fmt.Sprintf("%.6f", *b.Lat)
			lonS = fmt.Sprintf("%.6f", *b.Lon)
		}
		lmiaPos := ""
		if b.LMIA != nil {
			lmiaPos = strconv.Itoa(b.LMIA.ApprovedPositions)
		}
		_ = cw.Write([]string{
			b.ID, b.Name, b.Category,
			strconv.Itoa(b.SourceCount), strings.Join(b.Sources, "|"),
			b.Ward, b.Neighbourhood, b.Address, b.Postcode, b.Phone, b.Website, b.Hours,
			b.JustTheMenuURL, b.RCIPStatus, lmiaPos, latS, lonS,
		})
	}
	cw.Flush()
	_ = cf.Close()

	// Audit report
	var sb strings.Builder
	sb.WriteString("# Thunder Bay Business Directory — Coverage & Quality Audit (v2 — 18 Sources)\n\n")
	sb.WriteString(fmt.Sprintf("**Total deduplicated businesses:** **%d**\n", len(merged)))
	sb.WriteString(fmt.Sprintf("**Offline rooftop addresses indexed:** %d · **Local records geocoded:** %d\n\n", geoCount, geocodedCount))

	catCounts := map[string]int{}
	wardCounts := map[string]int{}
	hasWeb, hasPhone, hasAddr, hasCoords, hasHours, multiSrc, rcipCnt, lmiaCnt := 0, 0, 0, 0, 0, 0, 0, 0
	for _, b := range merged {
		catCounts[b.Category]++
		w := b.Ward
		if w == "" {
			w = "(Ungeolocated)"
		}
		wardCounts[w]++
		if b.Website != "" {
			hasWeb++
		}
		if b.Phone != "" {
			hasPhone++
		}
		if b.Address != "" {
			hasAddr++
		}
		if b.Lat != nil {
			hasCoords++
		}
		if b.Hours != "" {
			hasHours++
		}
		if b.SourceCount >= 2 {
			multiSrc++
		}
		if b.RCIPStatus != "" {
			rcipCnt++
		}
		if b.LMIA != nil {
			lmiaCnt++
		}
	}

	pct := func(n int) float64 { return 100.0 * float64(n) / float64(len(merged)) }
	sb.WriteString("## 1. Field Completeness & Civic Overlays\n\n")
	sb.WriteString(fmt.Sprintf("- **Coordinates (mappable):** %d (%.1f%%)\n", hasCoords, pct(hasCoords)))
	sb.WriteString(fmt.Sprintf("- **Street Address:** %d (%.1f%%)\n", hasAddr, pct(hasAddr)))
	sb.WriteString(fmt.Sprintf("- **Phone Number:** %d (%.1f%%)\n", hasPhone, pct(hasPhone)))
	sb.WriteString(fmt.Sprintf("- **Website:** %d (%.1f%%)\n", hasWeb, pct(hasWeb)))
	sb.WriteString(fmt.Sprintf("- **Opening Hours:** %d (%.1f%%)\n", hasHours, pct(hasHours)))
	sb.WriteString(fmt.Sprintf("- **Multi-source corroborated (2+ sources):** %d (%.1f%%)\n", multiSrc, pct(multiSrc)))
	sb.WriteString(fmt.Sprintf("- **RCIP Designated Employers tagged:** %d\n", rcipCnt))
	sb.WriteString(fmt.Sprintf("- **Positive LMIA Employers (2024–2026) tagged:** %d\n\n", lmiaCnt))

	sb.WriteString("## 3. Source Ingestion Breakdown (18 Sources)\n\n")
	sb.WriteString("| Source | Raw | Kept | Matched Existing | Uniquely Added |\n|---|---:|---:|---:|---:|\n")
	srcOrder := []string{
		"overture", "osm", "visitthunderbay", "cedc_mining", "bbb",
		"agco_cannabis", "ontario_alcohol", "ontario_health", "ontario_childcare",
		"justthemenu", "fwbia", "tbchamber", "rcip", "lmia",
		"thunderbaylocal", "waterfront_bia", "westfort_bia", "bayalgoma_bia",
	}
	for _, s := range srcOrder {
		st := sourceStats[s]
		sb.WriteString(fmt.Sprintf("| `%s` | %d | %d | %d | %d |\n", s, st["raw"], st["kept"], matchedBySrc[s], uniqueBySrc[s]))
	}
	sb.WriteString("\n")

	type kv struct {
		K string
		V int
	}
	sortMap := func(m map[string]int) []kv {
		var res []kv
		for k, v := range m {
			res = append(res, kv{k, v})
		}
		sort.Slice(res, func(i, j int) bool { return res[i].V > res[j].V })
		return res
	}
	sb.WriteString("## 4. By Category\n\n| Category | Count |\n|---|---:|\n")
	for _, item := range sortMap(catCounts) {
		sb.WriteString(fmt.Sprintf("| %s | %d |\n", item.K, item.V))
	}
	sb.WriteString("\n## 5. By Ward / Area\n\n| Ward / Area | Count |\n|---|---:|\n")
	for _, item := range sortMap(wardCounts) {
		sb.WriteString(fmt.Sprintf("| %s | %d |\n", item.K, item.V))
	}

	auditPath := filepath.Join("data", "businesses", "audit.md")
	if err := os.WriteFile(auditPath, []byte(sb.String()), 0644); err != nil {
		panic(err)
	}
	fmt.Println(sb.String())
}
