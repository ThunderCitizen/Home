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
		g.addPoint(num, street, dir, pt)
		count++
	}
	return g, count, nil
}

func (g *Geocoder) addPoint(num, street, dir string, pt AddrPoint) {
	if num == "" || street == "" {
		return
	}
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
}

// AddFromRecords indexes already-geolocated business records as fallback rooftop points
// for commercial plazas, malls, and storefronts absent from residential address datasets.
func (g *Geocoder) AddFromRecords(records []RawRecord, areas []NamedArea) int {
	added := 0
	for _, r := range records {
		if !r.HasCoords || r.Address == "" || isCentroidPin(r.Lat, r.Lon) {
			continue
		}
		if findWard(areas, r.Lon, r.Lat) == "" {
			continue
		}
		num, street, dir := parseStreetParts(r.Address)
		if num == "" || street == "" {
			continue
		}
		kExact := num + "|" + street + "|" + dir
		if _, exists := g.exact[kExact]; !exists {
			added++
		}
		g.addPoint(num, street, dir, AddrPoint{Lat: r.Lat, Lon: r.Lon, Postcode: r.Postcode})
	}
	return added
}

func (g *Geocoder) lookupParts(num, street, dir string) (AddrPoint, bool) {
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

func (g *Geocoder) Lookup(addr string) (AddrPoint, bool) {
	num, street, dir := parseStreetParts(addr)
	if pt, ok := g.lookupParts(num, street, dir); ok {
		return pt, true
	}
	// If address begins with a street-number range like "10 - 12 Court St S",
	// parseStreetParts extracts the second number (unit-street convention); also try the first.
	cleaned := strings.ToLower(strings.TrimSpace(reParens.ReplaceAllString(addr, " ")))
	if m := reDashRange.FindStringSubmatch(cleaned); len(m) >= 3 && m[1] != num && street != "" {
		if pt, ok := g.lookupParts(m[1], street, dir); ok {
			return pt, true
		}
	}
	return AddrPoint{}, false
}

// --- Normalization & Matching ---

var (
	reParens          = regexp.MustCompile(`\([^)]*\)`)
	reNonAlnum        = regexp.MustCompile(`[^a-z0-9\s]`)
	reSpaces          = regexp.MustCompile(`\s+`)
	reITPhrase        = regexp.MustCompile(`(?i)\b(?:i&it|it\s+(?:solutions|services|support|consulting|inc|corp|ltd|systems|management|technologies))\b`)
	reUnitPrefix      = regexp.MustCompile(`(?i)^(?:unit|suite|ste|apt|#)\s*[a-z0-9-]+\s*[-,]\s*`)
	reDashUnit        = regexp.MustCompile(`^\s*[a-z]?\d+[a-z]?\s*-\s*(\d+[a-z]?)\b`)
	reDashRange       = regexp.MustCompile(`^\s*(\d+)[a-z]?\s*-\s*(\d+)[a-z]?\b`)
	reStreetNum       = regexp.MustCompile(`^\s*(\d+)[a-z]?\b`)
	reTrailThe        = regexp.MustCompile(`(?i),\s*the\s*$`)
	reNumberedCorpDBA = regexp.MustCompile(`(?i)^\d{5,}\s+(?:ontarion?|canada)\s+(?:inc|ltd|limited|corp)\.?\s*(?:[-–—/,]|o/a|operating\s+as|dba)\s*`)
	reTrailUnit       = regexp.MustCompile(`(?i)(?:\b(?:unit|suite|ste|apt)\s*#?\s*[a-z0-9/-]+|#\s*[a-z0-9/-]+).*$`)
	reTrailCity       = regexp.MustCompile(`(?i)\b(?:thunder\s+bay|tbay|fort\s+william\s+first\s+nation|fwfn|ontario|on\b|canada)(?:\s+[a-z]\d[a-z]\s*\d[a-z]\d)?.*$`)
	legalSuffixes     = map[string]bool{
		"inc": true, "ltd": true, "llc": true, "corp": true, "co": true,
		"limited": true, "incorporated": true, "company": true, "llp": true,
		"pc": true, "pllc": true, "tbay": true,
	}
	validCityFSAs = map[string]bool{
		"P7A": true, "P7B": true, "P7C": true, "P7E": true, "P7G": true, "P7J": true, "P7K": true,
	}
	defunctNames = map[string]bool{
		// Liquidated / exited Canadian & local chains
		"zellers": true, "sears": true, "sears canada": true, "sears optical": true,
		"home outfitters": true, "payless shoesource": true, "payless shoe source": true,
		"future shop": true, "bed bath and beyond": true, "target": true, "blockbuster": true,
		"tims meat deli and grocery": true,
		"davidstea":                  true, "le chateau": true, "le château": true, "le ch teau": true,
		"addition elle": true, "thyme maternity": true,
		"carlton cards": true, "papyrus": true, "hmv": true,
		"greyhound": true, "greyhound courier express": true,
		"hsbc": true, "hsbc bank": true, "shaw communications": true,
		"rickis": true, "cleo": true, "body shop": true,
		"things engraved": true, "la senza": true,
		"victoriaville centre mall": true, "victoriaville centre": true, "victoriaville": true,
		"macs": true, "macs convenience stores": true, "husky": true,
		"quiznos": true, "extreme pita": true,
		"peavey mart": true, "source": true, "radio shack": true, "radioshack": true,
		"pier 1": true, "pier 1 imports": true, "nordstrom": true, "bad boy": true,
		"forever 21": true,
	}
	defunctPrefixes = []string{
		"7 eleven", "7 11", "sears ", "zellers ", "payless shoe",
		"greyhound ", "hsbc ", "shaw communications",
	}
	osmPlaceholderNames = map[string]bool{
		"dentist": true, "skate park": true, "first railroad spike": true,
		"bartley residence": true, "private housing apartment 2": true,
	}
	reClosedName      = regexp.MustCompile(`(?i)(\(\s*(permanently\s+closed|temporarily\s+closed|closed|coming\s+soon!?)\s*\)|coming\s+soon!\)|-\s*s\s*&\s*s\s*closed|\bout\s+of\s+business\b|\bpermanently\s+closed\b|\btemporarily\s+closed\b)`)
	reMailingOrRural  = regexp.MustCompile(`(?i)\b(p\.?o\.?\s*box|r\.?r\.?\s*\d|site\s*\d|gen\.?\s*deliv|nolalu|silver\s+islet|lac\s+des|kakabeka|dorion|terrace\s+bay)\b`)
	reCleanNameSuffix = regexp.MustCompile(`(?i)\s*\((new!?|coming soon!?|closed|temporarily closed)\)\s*$`)
	reNonDigit        = regexp.MustCompile(`\D`)
	reSlug            = regexp.MustCompile(`[^a-z0-9]+`)
	reNumberedCorp    = regexp.MustCompile(`(?i)^\d{5,}\s+(ontario|canada|alberta|manitoba|saskatchewan|quebec|british columbia|nova scotia|new brunswick)\b`)
)

func isDefunctBrand(nn string) bool {
	if defunctNames[nn] {
		return true
	}
	for _, p := range defunctPrefixes {
		if nn == strings.TrimSpace(p) || strings.HasPrefix(nn, p) {
			return true
		}
	}
	return false
}

func isClosedOrComingSoonName(raw string) bool {
	s := strings.TrimSpace(raw)
	if s == "" {
		return false
	}
	sl := strings.ToLower(s)
	if strings.HasPrefix(sl, "former ") || strings.HasPrefix(sl, "abandoned ") || strings.HasPrefix(sl, "unofficial:") {
		return true
	}
	return reClosedName.MatchString(s)
}

func isMailingOrOutOfTownAddress(addr string) bool {
	return reMailingOrRural.MatchString(addr)
}

func isOSMClosed(tags map[string]string) bool {
	if strings.EqualFold(strings.TrimSpace(tags["opening_hours"]), "off") {
		return true
	}
	for k, v := range tags {
		kl := strings.ToLower(k)
		if kl == "end_date" && strings.TrimSpace(v) != "" {
			return true
		}
		if (kl == "disused" || kl == "abandoned") && strings.EqualFold(strings.TrimSpace(v), "yes") {
			return true
		}
		if strings.HasPrefix(kl, "disused:") || strings.HasPrefix(kl, "abandoned:") ||
			strings.HasPrefix(kl, "was:") || strings.HasPrefix(kl, "closed:") {
			return true
		}
	}
	return false
}

func cleanDisplayName(s string) string {
	s = strings.NewReplacer("\u200b", "", "\u200c", "", "\u200d", "", "\ufeff", "").Replace(s)
	s = strings.TrimSpace(s)
	if stripped := strings.TrimSpace(reNumberedCorpDBA.ReplaceAllString(s, "")); stripped != "" && stripped != s {
		s = stripped
	}
	s = reCleanNameSuffix.ReplaceAllString(s, "")
	if reTrailThe.MatchString(s) {
		s = "The " + strings.TrimSpace(reTrailThe.ReplaceAllString(s, ""))
	}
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
		kept = append(kept, p)
	}
	for len(kept) > 1 && legalSuffixes[kept[len(kept)-1]] {
		kept = kept[:len(kept)-1]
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
	a := strings.ToLower(strings.TrimSpace(reParens.ReplaceAllString(addr, " ")))
	if a == "" {
		return "", "", ""
	}
	// Pick the first comma-separated segment that starts with a street/unit number,
	// so venue-prefixed addresses like "Goods & Co. Market, 251 Red River Road, Unit #4" parse cleanly.
	if strings.Contains(a, ",") {
		segs := strings.Split(a, ",")
		chosen := segs[0]
		for _, seg := range segs {
			t := strings.TrimSpace(reUnitPrefix.ReplaceAllString(strings.TrimSpace(seg), ""))
			if reDashUnit.MatchString(t) || reStreetNum.MatchString(t) {
				chosen = seg
				break
			}
		}
		a = strings.TrimSpace(chosen)
	}
	a = reUnitPrefix.ReplaceAllString(a, "")
	a = reTrailUnit.ReplaceAllString(a, "")
	a = reTrailCity.ReplaceAllString(a, "")
	// Handle "217-105 May St N" -> street num is 105
	if m := reDashUnit.FindStringSubmatch(a); len(m) >= 2 {
		num = reNonDigit.ReplaceAllString(m[1], "")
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
	streetTypes := map[string]bool{
		"st": true, "street": true, "ave": true, "avenue": true, "rd": true, "road": true,
		"dr": true, "drive": true, "blvd": true, "boulevard": true, "hwy": true, "highway": true,
		"cres": true, "crescent": true, "crt": true, "court": true, "ct": true,
		"pl": true, "place": true, "ln": true, "lane": true, "way": true, "trl": true, "trail": true,
		"pkwy": true, "parkway": true, "cir": true, "circle": true,
	}
	unitSkip := map[string]bool{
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
		if unitSkip[t] {
			continue
		}
		if len(t) > 0 && unicode.IsDigit(rune(t[0])) && !strings.HasSuffix(t, "st") && !strings.HasSuffix(t, "nd") && !strings.HasSuffix(t, "rd") && !strings.HasSuffix(t, "th") {
			continue
		}
		out = append(out, t)
	}
	// Strip trailing street-type suffix only when another street-name token remains,
	// so streets literally named "Court St" or "Parkway Dr" keep "court" / "parkway".
	for len(out) > 1 && streetTypes[out[len(out)-1]] {
		out = out[:len(out)-1]
	}
	// Strip leading single-letter unit token like "408 A Donald St W" -> "donald".
	if len(out) > 1 && len(out[0]) == 1 {
		out = out[1:]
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

// tokenSubsetMatch reports whether all tokens of the shorter normalized name appear as
// whole tokens in the longer name, with at least one distinctive token (len >= 4).
func tokenSubsetMatch(a, b string) bool {
	ta := strings.Fields(a)
	tb := strings.Fields(b)
	if len(ta) == 0 || len(tb) == 0 {
		return false
	}
	short, long := ta, tb
	if len(short) > len(long) {
		short, long = long, short
	}
	longSet := make(map[string]bool, len(long))
	for _, t := range long {
		longSet[t] = true
	}
	hasDistinctive := false
	for _, t := range short {
		if !longSet[t] {
			return false
		}
		if len(t) >= 4 {
			hasDistinctive = true
		}
	}
	return hasDistinctive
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
	digits := reNonDigit.ReplaceAllString(p, "")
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
	BBBAccredited      bool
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
	Closed             bool              `json:"closed,omitempty"`
	ClosedNote         string            `json:"closed_note,omitempty"`
	ClosedURL          string            `json:"closed_url,omitempty"`
	Sources            []string          `json:"sources"`
	SourceURLs         map[string]string `json:"source_urls,omitempty"`
	SourceCount        int               `json:"source_count"`
	OvertureConfidence float64           `json:"overture_confidence,omitempty"`
	bbbAccredited      bool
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
	words := strings.FieldsFunc(c, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	hasWord := func(targets ...string) bool {
		for _, w := range words {
			for _, t := range targets {
				if w == t {
					return true
				}
			}
		}
		return false
	}
	hasWordPrefix := func(prefixes ...string) bool {
		for _, w := range words {
			for _, p := range prefixes {
				if strings.HasPrefix(w, p) {
					return true
				}
			}
		}
		return false
	}

	switch {
	case hasWordPrefix("cannabis", "dispensar") ||
		hasWord("liquor", "alcohol", "lcbo") ||
		strings.Contains(c, "liquor_store") || strings.Contains(c, "liquor store") ||
		strings.Contains(c, "beer_store") || strings.Contains(c, "beer store") ||
		strings.Contains(c, "alcohol_retailer") ||
		strings.Contains(c, "wine rack") || strings.Contains(c, "wine kitz") ||
		strings.Contains(c, "brewmaster") || strings.Contains(c, "brew shoppe") ||
		strings.Contains(c, "colio estate"):
		return "Liquor & Cannabis"
	case !strings.Contains(c, "laser_hair") && !strings.Contains(c, "laser hair") && !strings.Contains(c, "hair_supply") &&
		(hasWord("barber", "barbers", "barbershop", "barbershops", "hair", "hairstyling", "hairdresser", "hairdressers") ||
			strings.Contains(c, "hair_salon") || strings.Contains(c, "hair salon") ||
			strings.Contains(c, "hair studio") || strings.Contains(c, "hair design") || strings.Contains(c, "barber shop")):
		return "Hair & Barbers"
	case hasWord("tattoo", "tattoos", "piercing", "piercings") || strings.Contains(c, "tattoo"):
		return "Tattoos & Piercing"
	case hasWord("salon", "salons", "spa", "spas", "nails", "nail", "massage", "esthetics", "aesthetics", "makeup", "brow", "brows", "lash", "lashes", "waxing", "tanning", "eyebrow", "medispa", "medi-spa") ||
		hasWordPrefix("beaut", "cosmet", "skincare", "esthetic") ||
		strings.Contains(c, "skin_care") || strings.Contains(c, "skin care") || strings.Contains(c, "eyebrow_service") ||
		strings.Contains(c, "laser_hair") || strings.Contains(c, "laser hair"):
		return "Spas, Nails & Beauty"
	case !strings.Contains(c, "grocery & dining") && !strings.Contains(c, "grocery and dining") &&
		!strings.Contains(c, "restaurant") && !strings.Contains(c, "eateries") && !strings.Contains(c, "pub") &&
		!strings.Contains(c, "locally made") &&
		(hasWord("supermarket", "supermarkets", "butcher", "butchers", "greengrocer", "fishmonger", "delicatessen", "nofrills") ||
			hasWordPrefix("grocer") ||
			(!strings.Contains(c, "sod") && (hasWord("farm", "farms", "dairy", "honeyberries", "beehives") || strings.Contains(c, "livestock labourers") || strings.Contains(c, "wild rice") || strings.Contains(c, "sysco"))) ||
			strings.Contains(c, "butcher_shop") || strings.Contains(c, "farmers_market") || strings.Contains(c, "farmers' market") ||
			strings.Contains(c, "specialty_foods_store") || strings.Contains(c, "cheese_shop") || strings.Contains(c, "produce_store") ||
			strings.Contains(c, "health_food_store") || strings.Contains(c, "food market") || strings.Contains(c, "no frills")):
		return "Grocery & Markets"
	case hasWord("cafe", "cafes", "café", "bakery", "bakeries", "bakeshop", "donut", "donuts", "doughnut", "doughnuts", "gelato", "espresso", "roaster", "roasters", "pastry", "pastries", "cupcake", "cupcakes", "chocolatier", "chocolate", "chocolates", "starbucks") ||
		hasWordPrefix("coffee", "baker") ||
		strings.Contains(c, "ice cream") || strings.Contains(c, "ice_cream") || strings.Contains(c, "frozen treats") ||
		strings.Contains(c, "smoothie") || strings.Contains(c, "juice_bar") || strings.Contains(c, "juice bar") ||
		strings.Contains(c, "bubble_tea") || strings.Contains(c, "bubble tea") ||
		strings.Contains(c, "tea_room") || strings.Contains(c, "tea room") ||
		strings.Contains(c, "tim horton") || strings.Contains(c, "robin's") || strings.Contains(c, "robins donut"):
		return "Cafés & Bakeries"
	case !strings.Contains(c, "gas bar") &&
		(hasWord("bar", "bars", "pub", "pubs", "tavern", "taverns", "gastropub", "gastropubs", "brewery", "breweries", "brewhouse", "taproom", "distillery", "winery", "lounge", "lounges", "nightclub") ||
			(hasWordPrefix("brew") && !strings.Contains(c, "sleeping giant brewing")) ||
			strings.Contains(c, "wine_bar") || strings.Contains(c, "cocktail_bar") || strings.Contains(c, "sports_bar") ||
			strings.Contains(c, "bar_and_grill")):
		return "Bars & Pubs"
	case hasWord("pizza", "pizzeria", "pizzerias", "burger", "burgers", "sandwich", "sandwiches", "shawarma", "wing", "wings", "kfc", "popeyes", "domino", "osmow", "osmows", "arby") ||
		(hasWord("subway") && !strings.Contains(c, "subway operator")) ||
		hasWordPrefix("taco", "mcdonald", "wendy") ||
		strings.Contains(c, "fast_food") || strings.Contains(c, "fast food") || strings.Contains(c, "food_court") ||
		strings.Contains(c, "little caesars") || strings.Contains(c, "burger king") || strings.Contains(c, "taco bell") ||
		strings.Contains(c, "dairy queen") || strings.Contains(c, "pita pit") || strings.Contains(c, "mucho burrito") ||
		strings.Contains(c, "quesada") || strings.Contains(c, "jimmy john") || strings.Contains(c, "a&w") ||
		strings.Contains(c, "mary brown") || strings.Contains(c, "harvey's"):
		return "Fast Food & Takeout"
	case hasWord("deli", "delis", "bistro", "diner", "eatery", "seafood", "grill", "kitchen", "steakhouse", "momo", "noodle", "noodles", "cook", "cooks", "chef", "chefs", "sushi", "ramen", "pho", "curry", "tandoor", "cantina", "trattoria", "brunch", "thai", "waffles", "soup") ||
		hasWordPrefix("restaurant", "food", "dining", "cater", "sushi", "barbecue", "bbq") ||
		strings.Contains(c, "eat and drink") || strings.Contains(c, "grazing"):
		return "Restaurants"
	case !strings.Contains(c, "carpet") &&
		(hasWord("vet", "vets", "veterinary", "veterinarian", "veterinarians", "kennel", "kennels", "petsmart", "barkery", "pooch", "canine") ||
			hasWordPrefix("veterinar") ||
			strings.Contains(c, "pet_store") || strings.Contains(c, "pet store") ||
			strings.Contains(c, "pet_groom") || strings.Contains(c, "pet groom") ||
			strings.Contains(c, "pet_board") || strings.Contains(c, "pet care") ||
			strings.Contains(c, "pet food") || strings.Contains(c, "pet valu") || strings.Contains(c, "pet apparel") ||
			strings.Contains(c, "animal_or_pet") || strings.Contains(c, "animal_shelter") ||
			strings.Contains(c, "animal hospital") || strings.Contains(c, "dog_trainer") ||
			strings.Contains(c, "dog grooming") || strings.Contains(c, "humane society")):
		return "Pets & Animals"
	case hasWord("hotel", "hotels", "motel", "motels", "inn", "inns", "resort", "resorts", "campground", "campgrounds", "hostel", "hostels", "cabin", "cabins", "cottage", "cottages", "suites") ||
		hasWordPrefix("lodg", "accommodat") || strings.Contains(c, "bed and breakfast") || strings.Contains(c, "outpost camps"):
		return "Hotels & Lodging"
	case hasWord("taxi", "taxis", "cab", "cabs", "limo", "limousine", "shuttle", "shuttles", "avis", "hertz", "alamo", "mucrentals", "uride") ||
		strings.Contains(c, "car_rental") || strings.Contains(c, "car rental") ||
		strings.Contains(c, "rent-a-car") || strings.Contains(c, "rent a car") ||
		strings.Contains(c, "taxi_service") || strings.Contains(c, "taxis and ride sharing") ||
		strings.Contains(c, "limo_service") || strings.Contains(c, "group transportation") ||
		strings.Contains(c, "bus drivers") || strings.Contains(c, "transit operators") ||
		strings.Contains(c, "bus line") || strings.Contains(c, "bus charter") ||
		strings.Contains(c, "kelly coach") || strings.Contains(c, "cabs"):
		return "Taxis, Buses & Car Rentals"
	case !strings.Contains(c, "museum") && !strings.Contains(c, "cargo") &&
		(hasWord("airline", "airlines", "airport", "airports", "airways", "aviation", "helicopter", "helicopters", "heliport", "cruise", "cruises", "travel", "charter", "charters", "ferry") ||
			strings.Contains(c, "air transportation") ||
			strings.Contains(c, "tour_operator") || strings.Contains(c, "boat_tour") ||
			strings.Contains(c, "travel_agent") || strings.Contains(c, "travel_service") || strings.Contains(c, "travel_company") ||
			strings.Contains(c, "flight_school") ||
			(strings.Contains(c, "guided tours") && !strings.Contains(c, "farm") && !strings.Contains(c, "fishing"))):
		return "Airlines & Travel"
	case hasWord("pharmacy", "pharmacies", "drugstore", "drugstores", "apothecary", "pharmasave", "rexall", "pharmaprix") ||
		strings.Contains(c, "shoppers drug") || strings.Contains(c, "simply pharmacy"):
		return "Pharmacy"
	case hasWord("dentist", "dentists", "dentistry", "dental", "denture", "dentures", "orthodontist", "orthodontics", "endodontics", "periodontics") ||
		hasWordPrefix("dental", "dentist", "orthodont"):
		return "Dental"
	case hasWord("clinic", "clinics", "hospital", "hospitals", "doctor", "doctors", "physician", "physicians", "radiology", "diagnostics", "ultrasound", "paediatrics", "pediatrics", "ophthalmologist", "obstetricians", "gynaecologists", "lifelabs") ||
		strings.Contains(c, "walk-in") || strings.Contains(c, "walk in") || strings.Contains(c, "walk_in") ||
		strings.Contains(c, "urgent_care") || strings.Contains(c, "urgent care") ||
		strings.Contains(c, "family_practice") || strings.Contains(c, "family health") ||
		strings.Contains(c, "doctors_office") || strings.Contains(c, "outpatient_care") ||
		strings.Contains(c, "medical_clinic") || strings.Contains(c, "health centre") || strings.Contains(c, "health center") ||
		strings.Contains(c, "nurse practitioner") || strings.Contains(c, "integrated community health") ||
		strings.Contains(c, "licensed lab") || strings.Contains(c, "medical sonographer"):
		return "Clinics & Medical"
	case hasWord("osteopathy", "osteopath", "rmt", "podiatry", "podiatrist", "rehab", "rehabilitation") ||
		hasWordPrefix("chiro", "physio") ||
		strings.Contains(c, "physical_therapy") || strings.Contains(c, "physical therapy") || strings.Contains(c, "foot care"):
		return "Chiro & Physio"
	case hasWord("counselling", "counseling", "counsellor", "counselor", "psychotherapy", "psychotherapist", "psychology", "psychologist", "addiction", "addictions") ||
		hasWordPrefix("therap", "psych") ||
		strings.Contains(c, "mental health") || strings.Contains(c, "mental_health") || strings.Contains(c, "behavioral"):
		return "Counselling & Mental Health"
	case hasWord("optometry", "optometrist", "optometrists", "optical", "optician", "audiology", "audiologist", "eyewear") ||
		hasWordPrefix("optom", "hearing"):
		return "Optometrists & Hearing"
	case hasWord("homecare", "nursing", "nurse", "seniors") ||
		strings.Contains(c, "long-term care") || strings.Contains(c, "retirement home") || strings.Contains(c, "retirement_home") ||
		strings.Contains(c, "home care") || strings.Contains(c, "home_health") || strings.Contains(c, "active living"):
		return "Senior & Home Care"
	case hasWord("wellness", "fertility", "nutrition", "naturopath", "naturopathic", "acupuncture") ||
		hasWordPrefix("health", "medical", "naturopath") ||
		strings.Contains(c, "air ambulance") || strings.Contains(c, "wellness_service") || strings.Contains(c, "nutrition_service"):
		return "Health & Wellness"
	case hasWord("timber", "lumber", "steel", "logging", "automation", "aggregates", "aggregate", "minerals", "mineral", "mines", "mine", "mfg", "propane", "compressors", "compressor", "sawmill", "quarry", "foundry", "recycling", "hydraulic", "hydraulics") ||
		hasWordPrefix("mining", "industrial", "weld", "manufactur", "forestry", "drill", "machin", "millwright", "fabricat", "metallurg") ||
		strings.Contains(c, "oil and gas") || strings.Contains(c, "metal_fabricator") || strings.Contains(c, "machine_shop") ||
		strings.Contains(c, "forest products") || strings.Contains(c, "operations forestieres") ||
		strings.Contains(c, "gold corp") || strings.Contains(c, "gold mine"):
		return "Mining, Forestry & Industrial"
	case hasWord("hvac", "heating", "cooling", "furnace", "septic", "burner", "fireplace", "fireplaces") ||
		(hasWord("mechanical") && !strings.Contains(c, "automotive") && !strings.Contains(c, "truck and bus") && !strings.Contains(c, "mechanical engineer")) ||
		hasWordPrefix("plumb") ||
		strings.Contains(c, "fireplace_service"):
		return "Plumbers & HVAC"
	case hasWordPrefix("electri"):
		return "Electricians"
	case hasWord("roofing", "roofer", "roofers", "siding", "insulation", "glazing", "sprayfoam") ||
		hasWordPrefix("roof") ||
		strings.Contains(c, "window_supplier") || strings.Contains(c, "windows & doors") ||
		strings.Contains(c, "garage door") || strings.Contains(c, "garage_door"):
		return "Roofing & Windows"
	case hasWord("fencing", "fence") ||
		hasWordPrefix("landscap") ||
		strings.Contains(c, "tree_service") || strings.Contains(c, "lawn care") || strings.Contains(c, "lawn_care"):
		return "Landscaping & Yard"
	case hasWord("painting", "painter", "painters", "drywall", "flooring", "carpenter", "carpenters", "countertop", "countertops", "locksmith", "locksmiths", "handyman") ||
		hasWordPrefix("carpentr", "renovat", "remodel") ||
		strings.Contains(c, "countertop_installation") || strings.Contains(c, "key_and_locksmith") ||
		strings.Contains(c, "wood works") || strings.Contains(c, "wood design"):
		return "Painting & Carpentry"
	case hasWord("trade", "trades", "concrete", "asphalt", "demolition", "crane", "cranes", "builder", "builders", "modular", "scaffolding") ||
		hasWordPrefix("construct", "contract", "excavat", "masonry", "paving") ||
		strings.Contains(c, "building_supply") || strings.Contains(c, "building supply") ||
		strings.Contains(c, "building_or_construction") || strings.Contains(c, "general_contractor") ||
		strings.Contains(c, "general contractor") || strings.Contains(c, "foundation repair"):
		return "Construction & Contracting"
	case !strings.Contains(c, "b2b_oil_and_gas") && !strings.Contains(c, "coconut shell") && !strings.Contains(c, "petroleum equipment") &&
		(hasWord("fuel", "gas", "petro", "esso", "ultramar", "husky", "canco", "cardlock", "shell", "centex") ||
			hasWordPrefix("fueling") ||
			strings.Contains(c, "gas_station") || strings.Contains(c, "gas station") || strings.Contains(c, "gas bar") ||
			strings.Contains(c, "truck_stop") || strings.Contains(c, "ev_charging") ||
			strings.Contains(c, "petro-canada") || strings.Contains(c, "petro canada") ||
			strings.Contains(c, "flying j") || strings.Contains(c, "canadian tire gas") || strings.Contains(c, "pioneer energy")):
		return "Gas Stations"
	case !strings.Contains(c, "dollar tree") && !strings.Contains(c, "general, variety") &&
		(hasWord("convenience", "variety") ||
			strings.Contains(c, "convenience_store") || strings.Contains(c, "convenience store") ||
			strings.Contains(c, "circle k") || strings.Contains(c, "circlek") ||
			strings.Contains(c, "on the run")):
		return "Convenience Stores"
	case hasWord("dealership", "dealerships", "motors", "toyota", "honda", "ford", "chevrolet", "hyundai", "kia", "mazda", "nissan", "subaru", "dodge", "chrysler", "jeep", "gmc", "buick", "mitsubishi", "volkswagen", "powersports") ||
		strings.Contains(c, "auto_dealer") || strings.Contains(c, "car_dealer") ||
		strings.Contains(c, "motorcycle_dealer") || strings.Contains(c, "recreation_vehicle_dealer"):
		return "Car Dealerships"
	case hasWord("towing", "tow", "detailing", "autolifts") ||
		strings.Contains(c, "auto_parts") || strings.Contains(c, "auto parts") ||
		strings.Contains(c, "car wash") || strings.Contains(c, "car_wash") ||
		strings.Contains(c, "truck_rental") || strings.Contains(c, "u-haul") || strings.Contains(c, "u haul"):
		return "Auto Parts, Wash & Towing"
	case hasWord("car", "cars", "vehicle", "vehicles", "rv", "tire", "tires", "mechanic", "mechanics", "collision", "automotive", "auto", "motorcycle") ||
		hasWordPrefix("automot", "autobody", "autoglass", "motor", "diesel", "muffler", "brake", "transmission", "radiator", "lube") ||
		strings.Contains(c, "truck_repair") || strings.Contains(c, "truck repair") || strings.Contains(c, "trailer_repair") || strings.Contains(c, "trailer repair") ||
		strings.Contains(c, "oil_change") || strings.Contains(c, "oil change") || strings.Contains(c, "recreation_vehicle"):
		return "Mechanics & Auto Repair"
	case hasWord("realty", "realtor", "realtors", "apartment", "apartments") ||
		hasWordPrefix("mortgage") ||
		strings.Contains(c, "real estate") || strings.Contains(c, "real_estate") ||
		strings.Contains(c, "property_management") || strings.Contains(c, "property management") ||
		strings.Contains(c, "property development"):
		return "Real Estate & Rentals"
	case hasWord("tax", "taxes", "cpa") ||
		hasWordPrefix("account", "bookkeep"):
		return "Accounting & Tax"
	case hasWord("bank", "banks", "banking", "credit", "atm") ||
		hasWordPrefix("payday") ||
		strings.Contains(c, "credit union") || strings.Contains(c, "credit_union") ||
		strings.Contains(c, "money_transfer") || strings.Contains(c, "check_cashing") || strings.Contains(c, "bitcoin"):
		return "Banks & Credit Unions"
	case hasWord("wealth", "trust", "trusts", "holdings", "claimspro") ||
		hasWordPrefix("financ", "insur", "investment", "investor", "investing") ||
		strings.Contains(c, "retirement planning"):
		return "Insurance & Financial"
	case hasWord("gym", "gyms", "yoga", "dance", "pilates", "fitness", "gymnastics", "crossfit", "globogym") ||
		hasWordPrefix("fitness", "martial", "pilates", "gymnast") ||
		strings.Contains(c, "dance_studio") || strings.Contains(c, "yoga_studio") || strings.Contains(c, "pilates_studio") ||
		strings.Contains(c, "personal_train") || strings.Contains(c, "personal train"):
		return "Gyms & Fitness"
	case !strings.Contains(c, "sporting_goods") && !strings.Contains(c, "sportswear") &&
		(hasWord("golf", "sports", "sport", "hockey", "soccer", "curling", "tennis", "pickleball", "swimming", "pool", "pools", "arena", "arenas", "rink", "rinks", "stadium", "climbing", "skiing", "equestrian", "scuba", "kayak", "kayaks", "canoe", "canoes", "coach", "coaches", "volleyball", "baseball", "cricket", "kiteboarding", "snowmobile") ||
			hasWordPrefix("sport", "athlet", "skating", "paddlesport") ||
			strings.Contains(c, "outdoor adventures") || strings.Contains(c, "home teams") || strings.Contains(c, "yacht club") ||
			strings.Contains(c, "driving_range") || strings.Contains(c, "driving range") || strings.Contains(c, "race_track")):
		return "Sports & Recreation"
	case hasWord("bowling", "cinema", "cinemas", "theatre", "theatres", "theater", "theaters", "gallery", "galleries", "museum", "museums", "arcade", "casino", "choir", "auditorium", "concert", "concerts", "dj", "comedy", "billiards", "paintball", "trampoline", "orchestra", "symphony", "guitar") ||
		hasWordPrefix("entertain", "theatric", "perform", "amusement") ||
		strings.Contains(c, "events ltd") ||
		strings.Contains(c, "art_gallery") || strings.Contains(c, "art gallery") || strings.Contains(c, "art_tour") || strings.Contains(c, "art_school") ||
		strings.Contains(c, "music_venue") || strings.Contains(c, "music venue") || strings.Contains(c, "live music") || strings.Contains(c, "music_school") || strings.Contains(c, "music_production") ||
		strings.Contains(c, "bingo_hall") || strings.Contains(c, "bingo hall") ||
		strings.Contains(c, "event_venue") || strings.Contains(c, "event venue") ||
		strings.Contains(c, "sculpture_park") || strings.Contains(c, "play place") || strings.Contains(c, "water_park") || strings.Contains(c, "escape"):
		return "Entertainment & Arts"
	case hasWord("apparel", "footwear", "fashion", "fashions", "boutique", "boutiques", "shoes", "shoe", "bridal", "lingerie", "thrift", "consignment", "menswear", "womenswear", "tailor", "seamstress", "closet", "thriftys") ||
		hasWordPrefix("cloth", "jewel") ||
		strings.Contains(c, "urban kids") ||
		strings.Contains(c, "second_hand") || strings.Contains(c, "second hand") ||
		strings.Contains(c, "baby & kids") || strings.Contains(c, "jewelry & accessories"):
		return "Clothing & Accessories"
	case !strings.Contains(c, "carpet_cleaning") &&
		(hasWord("hardware", "furniture", "decor", "décor", "carpet", "appliances", "appliance", "mattress", "mattresses", "blinds", "draperies", "curtains", "upholstery", "nursery", "greenhouse", "greenhouses", "garden", "gardening", "lighting", "sod", "millwoks", "millworks") ||
			strings.Contains(c, "sleep country") ||
			strings.Contains(c, "home_improvement") || strings.Contains(c, "home improvement") ||
			strings.Contains(c, "home_goods") || strings.Contains(c, "home goods") ||
			strings.Contains(c, "home_decor") || strings.Contains(c, "home decor") ||
			strings.Contains(c, "garden_centre") || strings.Contains(c, "garden center") ||
			strings.Contains(c, "linen_store") || strings.Contains(c, "kitchen_and_bath") ||
			strings.Contains(c, "home depot") || strings.Contains(c, "canadian tire") || strings.Contains(c, "rona")):
		return "Home & Garden"
	case hasWord("florist", "florists", "flowers", "flower", "gift", "gifts", "craft", "crafts", "hobby", "hobbies", "pottery", "ceramics", "knitting", "knit", "crochet", "sewing", "quilting", "yarn", "bookstore", "bookstores", "books", "book", "collectibles", "antiques", "antique", "candles", "candle", "soap", "soaps", "bead", "beads", "quilt", "handmade", "embroidery", "clay", "greetings", "mercantile", "balloon", "balloons") ||
		strings.Contains(c, "flowers_and_gifts") || strings.Contains(c, "arts_crafts") ||
		strings.Contains(c, "card_and_stationery") || strings.Contains(c, "gift_shop") ||
		strings.Contains(c, "craft_store") || strings.Contains(c, "hobby_shop") || strings.Contains(c, "simply knot"):
		return "Gifts, Crafts & Florists"
	case hasWord("shop", "shops", "store", "stores", "retail", "retailing", "dollarama", "walmart", "costco", "winners", "marshalls", "electronics", "mall", "pawn", "bicycles", "bicycle", "bike", "bikes", "games", "cards", "plaza", "plazas", "shopping", "wholesale") ||
		hasWordPrefix("sporting", "supply", "supplies", "outlet", "mart") ||
		strings.Contains(c, "malls and plazas") ||
		strings.Contains(c, "dollar tree") || strings.Contains(c, "giant tiger") ||
		strings.Contains(c, "department_store") || strings.Contains(c, "warehouse_club") || strings.Contains(c, "outdoor_store") || strings.Contains(c, "shopping_mall"):
		return "General Retail"
	case hasWord("law", "legal", "lawyer", "lawyers", "attorney", "attorneys", "barrister", "barristers", "solicitor", "solicitors", "notary", "notaries", "paralegal", "paralegals", "litigation") ||
		strings.Contains(c, "law_firm") || strings.Contains(c, "law firm") || strings.Contains(c, "law office") || strings.Contains(c, "legal aid"):
		return "Legal"
	case hasWord("trucking", "freight", "hauling", "logistics", "courier", "couriers", "cargo", "shipping", "postage", "moving", "movers", "fedex", "purolator", "intelcom", "dhl", "transport", "transports", "freightlines", "freightways", "haulage", "parcel", "deliveries", "delivery", "logistic") ||
		strings.Contains(c, "van lines") || strings.Contains(c, "amj campbell") || strings.Contains(c, "port of thunder bay") || strings.Contains(c, "transport truck") ||
		strings.Contains(c, "post_office") || strings.Contains(c, "post office") || strings.Contains(c, "canada post") ||
		strings.Contains(c, "freight_and_cargo") || strings.Contains(c, "delivery_service"):
		return "Shipping & Logistics"
	case hasWord("software", "tech", "technology", "technologies", "computer", "computers", "digital", "cyber", "cybersecurity", "telecom", "telecommunications", "broadcasting", "radio", "television", "newspaper", "magazine", "publishing", "publisher", "print", "printing", "printer", "printers", "sign", "signs", "signage", "graphics", "photography", "photographer", "photographers", "photo", "videography", "videographer", "media", "marketing", "advertising", "seo", "branding", "film", "films", "video", "cloud", "productions", "av", "sound", "pictures", "records") ||
		hasWordPrefix("advertis", "broadcast", "telecomm", "photog", "videog") ||
		strings.Contains(c, "data intelligence") ||
		reITPhrase.MatchString(c) ||
		strings.Contains(c, "information_technology") || strings.Contains(c, "it_service") || strings.Contains(c, "computer_repair") ||
		strings.Contains(c, "software_development") || strings.Contains(c, "web_design") || strings.Contains(c, "web design") ||
		strings.Contains(c, "sign_making") || strings.Contains(c, "printing_service") || strings.Contains(c, "radio_station") ||
		strings.Contains(c, "marketing_agency") || strings.Contains(c, "marketing_advertising") || strings.Contains(c, "communication_technology") ||
		strings.Contains(c, "graphic_design"):
		return "Tech & Media"
	case hasWord("architecture", "architect", "architects", "surveyor", "surveyors", "surveying", "geophysics", "geology", "geological", "environmental", "drafting", "geosolutions", "exploration") ||
		hasWordPrefix("architect", "engineer"):
		return "Engineering & Architecture"
	case hasWord("security", "investigation", "investigations", "consulting", "consultant", "consultants", "laboratory", "laboratories", "staffing", "recruiting", "recruitment", "employment", "immigration", "ndt", "appraisal", "hr") ||
		hasWordPrefix("consult", "professional", "advis", "recruit", "staffing", "communicat") ||
		strings.Contains(c, "project services") || strings.Contains(c, "management group") || strings.Contains(c, "commercial services") || strings.Contains(c, "administrative assistants") ||
		strings.Contains(c, "interior_design") || strings.Contains(c, "interior design") || strings.Contains(c, "employment_agency") ||
		strings.Contains(c, "corporate_or_business_office") || strings.Contains(c, "b2b_service"):
		return "Professional Services"
	case hasWord("daycare", "childcare", "preschool", "montessori", "tutoring", "tutor", "college", "university", "academy", "school", "schools", "earlyon", "academics", "classroom", "literacy") ||
		strings.Contains(c, "driving") || strings.Contains(c, "education and training") ||
		strings.Contains(c, "child_care") || strings.Contains(c, "child care") ||
		strings.Contains(c, "day_care") || strings.Contains(c, "day care") ||
		strings.Contains(c, "driving school") || strings.Contains(c, "driving_school") || strings.Contains(c, "driver training") ||
		strings.Contains(c, "government_education") || strings.Contains(c, "first_aid") || strings.Contains(c, "first aid") ||
		strings.Contains(c, "language_school") || strings.Contains(c, "specialty_school") ||
		strings.Contains(c, "learning center") || strings.Contains(c, "learning centre"):
		return "Childcare & Education"
	case hasWord("nonprofit", "charity", "charities", "association", "society", "societies", "coalition", "federation", "legion", "rotary", "ymca", "ywca", "library", "libraries", "church", "churches", "abbey") ||
		(hasWord("foundation") && !strings.Contains(c, "foundation repair")) ||
		strings.Contains(c, "boys & girls") || strings.Contains(c, "community engagement") || strings.Contains(c, "cultural centre") ||
		strings.Contains(c, "non_profit") || strings.Contains(c, "non-profit") ||
		strings.Contains(c, "family services") || strings.Contains(c, "community services") ||
		strings.Contains(c, "community living") || strings.Contains(c, "united way") || strings.Contains(c, "salvation army"):
		return "Community & Non-Profits"
	case hasWord("laundromat", "laundromats", "laundry", "storage", "warehousing", "funeral", "cremation", "janitorial", "cleaners", "cleaning", "maid", "clean", "maids", "tidy", "maintenance") ||
		strings.Contains(c, "dry clean") || strings.Contains(c, "dry_clean") ||
		strings.Contains(c, "carpet_cleaning") || strings.Contains(c, "self_storage") || strings.Contains(c, "storage_facility") ||
		strings.Contains(c, "home_service") || strings.Contains(c, "pest_control") || strings.Contains(c, "pest control"):
		return "Home, Cleaning & Storage"
	case strings.Contains(c, "personal_services"):
		return "Other Services"
	default:
		return fallback
	}
}

// mapCategoryWithName maps rawCat first; if rawCat is generic/empty or doesn't match
// a specific category, it classifies from the business name before using fallback.
func mapCategoryWithName(rawCat, name, fallback string) string {
	rc := strings.ToLower(strings.TrimSpace(rawCat))
	if rc == "" || rc == "professional_services" || rc == "business_services" || rc == "personal_services" || rc == "other" {
		if cat := mapGenericCategory(name, ""); cat != "" {
			return cat
		}
	}
	if cat := mapGenericCategory(rawCat, ""); cat != "" {
		return cat
	}
	return mapGenericCategory(name, fallback)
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
		if strings.Contains(c, "dance") || strings.Contains(c, "martial") || strings.Contains(c, "yoga") || strings.Contains(c, "pilates") || strings.Contains(c, "fitness") {
			return "Gyms & Fitness", true
		}
		if strings.Contains(c, "swim") || strings.Contains(c, "sport") || strings.Contains(c, "golf") {
			return "Sports & Recreation", true
		}
		if strings.Contains(c, "music") || strings.Contains(c, "art") || strings.Contains(c, "theat") {
			return "Entertainment & Arts", true
		}
		if strings.Contains(c, "flight") {
			return "Airlines & Travel", true
		}
		keepEdu := []string{"driving", "tutoring", "flight", "cooking", "first_aid", "specialty", "language", "preschool", "childcare", "day_care"}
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
		return "Childcare & Education", true
	}
	if strings.Contains(c, "cannabis") || strings.Contains(c, "dispensary") {
		return "Liquor & Cannabis", true
	}
	// Specific Overture subcategory overrides before broad h0 buckets
	switch {
	case strings.Contains(c, "pharmacy") || strings.Contains(c, "drugstore"):
		return "Pharmacy", true
	case !strings.Contains(c, "carpet") &&
		(strings.Contains(c, "veterinar") || strings.Contains(c, "pet_store") || strings.Contains(c, "pet_groom") || strings.Contains(c, "pet_board") || strings.Contains(c, "animal_or_pet") || strings.Contains(c, "animal_shelter") || strings.Contains(c, "dog_trainer") || strings.Contains(c, "kennel")):
		return "Pets & Animals", true
	case strings.Contains(c, "dental") || strings.Contains(c, "dentist") || strings.Contains(c, "orthodont"):
		return "Dental", true
	case strings.Contains(c, "walk_in") || strings.Contains(c, "urgent_care") || strings.Contains(c, "family_practice") || strings.Contains(c, "doctors_office") || strings.Contains(c, "outpatient_care") || strings.Contains(c, "medical_clinic") || c == "hospital" || c == "clinic":
		return "Clinics & Medical", true
	case strings.Contains(c, "hearing_aid") || strings.Contains(c, "optometry") || strings.Contains(c, "audiology"):
		return "Optometrists & Hearing", true
	case strings.Contains(c, "retirement_home") || strings.Contains(c, "home_health"):
		return "Senior & Home Care", true
	case strings.Contains(c, "chiropractic") || strings.Contains(c, "physical_therapy") || strings.Contains(c, "podiatry") || strings.Contains(c, "rehabilitation"):
		return "Chiro & Physio", true
	case strings.Contains(c, "counseling") || strings.Contains(c, "psychotherapy") || strings.Contains(c, "psychology") || strings.Contains(c, "mental_health"):
		return "Counselling & Mental Health", true
	case strings.Contains(c, "wellness_service") || strings.Contains(c, "nutrition_service"):
		return "Health & Wellness", true
	case strings.Contains(c, "fueling_station") || strings.Contains(c, "gas_station") || strings.Contains(c, "truck_stop") || strings.Contains(c, "ev_charging"):
		return "Gas Stations", true
	case strings.Contains(c, "convenience_store"):
		return "Convenience Stores", true
	case strings.Contains(c, "auto_dealer") || strings.Contains(c, "car_dealer") || strings.Contains(c, "motorcycle_dealer") || strings.Contains(c, "recreation_vehicle_dealer"):
		return "Car Dealerships", true
	case strings.Contains(c, "auto_parts") || strings.Contains(c, "towing") || strings.Contains(c, "car_wash") || strings.Contains(c, "auto_detailing") || strings.Contains(c, "truck_rental"):
		return "Auto Parts, Wash & Towing", true
	case strings.Contains(c, "oil_change") || strings.Contains(c, "recreation_vehicle") || strings.Contains(c, "truck_repair") || strings.Contains(c, "trailer_repair") || strings.Contains(c, "automotive_repair") || strings.Contains(c, "car_repair") || strings.Contains(c, "tire_dealer") || strings.Contains(c, "brake_service") || strings.Contains(c, "transmission_repair"):
		return "Mechanics & Auto Repair", true
	case strings.Contains(c, "grocery_store") || strings.Contains(c, "supermarket") || strings.Contains(c, "butcher_shop") ||
		strings.Contains(c, "specialty_foods_store") || strings.Contains(c, "farmers_market") || strings.Contains(c, "cheese_shop") ||
		strings.Contains(c, "produce_store") || strings.Contains(c, "fishmonger") || strings.Contains(c, "delicatessen") ||
		strings.Contains(c, "health_food_store") || strings.Contains(c, "bulk_food"):
		return "Grocery & Markets", true
	case strings.Contains(c, "liquor_store") || strings.Contains(c, "beer_store"):
		return "Liquor & Cannabis", true
	case strings.Contains(c, "engineering") || strings.Contains(c, "architect") || strings.Contains(c, "surveyor"):
		return "Engineering & Architecture", true
	case strings.Contains(c, "metal_fabricator") || strings.Contains(c, "machine_shop") || strings.Contains(c, "industrial_equipment") || strings.Contains(c, "manufacturer") || strings.Contains(c, "welding") || strings.Contains(c, "mining") || strings.Contains(c, "forestry") || strings.Contains(c, "lumber") || strings.Contains(c, "b2b_oil_and_gas"):
		return "Mining, Forestry & Industrial", true
	case strings.Contains(c, "hvac") || strings.Contains(c, "plumbing") || strings.Contains(c, "fireplace"):
		return "Plumbers & HVAC", true
	case strings.Contains(c, "electrician"):
		return "Electricians", true
	case strings.Contains(c, "roofing") || strings.Contains(c, "window_supplier") || strings.Contains(c, "siding") || strings.Contains(c, "insulation") || strings.Contains(c, "garage_door"):
		return "Roofing & Windows", true
	case strings.Contains(c, "landscaping") || strings.Contains(c, "tree_service") || strings.Contains(c, "fencing"):
		return "Landscaping & Yard", true
	case strings.Contains(c, "carpenter") || strings.Contains(c, "countertop") || c == "painting" || strings.Contains(c, "drywall") || strings.Contains(c, "key_and_locksmith") || strings.Contains(c, "locksmith"):
		return "Painting & Carpentry", true
	case strings.Contains(c, "building_supply") || strings.Contains(c, "contractor") || strings.Contains(c, "construction") || strings.Contains(c, "concrete") || strings.Contains(c, "paving") || strings.Contains(c, "excavat") || strings.Contains(c, "demolition") || strings.Contains(c, "crane") || strings.Contains(c, "masonry"):
		return "Construction & Contracting", true
	case strings.Contains(c, "real_estate") || strings.Contains(c, "property_management") || c == "apartment" || strings.Contains(c, "mortgage"):
		return "Real Estate & Rentals", true
	case strings.Contains(c, "accountant") || strings.Contains(c, "tax_service") || strings.Contains(c, "bookkeeping"):
		return "Accounting & Tax", true
	case strings.Contains(c, "bank") || strings.Contains(c, "credit_union") || strings.Contains(c, "check_cashing") || strings.Contains(c, "payday") || strings.Contains(c, "money_transfer"):
		return "Banks & Credit Unions", true
	case strings.Contains(c, "insurance") || strings.Contains(c, "financial") || strings.Contains(c, "investment") || c == "trusts":
		return "Insurance & Financial", true
	case strings.Contains(c, "hair_salon") || c == "barber" || strings.Contains(c, "barber_shop"):
		return "Hair & Barbers", true
	case strings.Contains(c, "tattoo") || strings.Contains(c, "piercing"):
		return "Tattoos & Piercing", true
	case strings.Contains(c, "skin_care") || strings.Contains(c, "makeup") || strings.Contains(c, "eyebrow") || strings.Contains(c, "nail_salon") || strings.Contains(c, "beauty_salon") || strings.Contains(c, "medical_spa") || strings.Contains(c, "day_spa") || c == "spa" || strings.Contains(c, "massage") || strings.Contains(c, "tanning") || strings.Contains(c, "laser_hair"):
		return "Spas, Nails & Beauty", true
	case strings.Contains(c, "attorney") || strings.Contains(c, "law_firm") || strings.Contains(c, "lawyer") || strings.Contains(c, "notary") || strings.Contains(c, "legal"):
		return "Legal", true
	case strings.Contains(c, "post_office") || strings.Contains(c, "freight") || strings.Contains(c, "cargo") || strings.Contains(c, "courier") || strings.Contains(c, "shipping"):
		return "Shipping & Logistics", true
	case strings.Contains(c, "car_rental") || strings.Contains(c, "taxi") || strings.Contains(c, "limo") || strings.Contains(c, "bus_line") || strings.Contains(c, "bus_charter") || strings.Contains(c, "shuttle"):
		return "Taxis, Buses & Car Rentals", true
	case strings.Contains(c, "travel_agent") || strings.Contains(c, "travel_service") || strings.Contains(c, "travel_company") || strings.Contains(c, "tour_operator") || strings.Contains(c, "boat_tour") || c == "airline" || strings.Contains(c, "airport") || strings.Contains(c, "heliport"):
		return "Airlines & Travel", true
	case strings.Contains(c, "information_technology") || strings.Contains(c, "software") || strings.Contains(c, "computer_repair") || strings.Contains(c, "printing") || strings.Contains(c, "sign_making") || strings.Contains(c, "radio_station") || strings.Contains(c, "television") || strings.Contains(c, "photography") || strings.Contains(c, "advertising") || strings.Contains(c, "marketing") || strings.Contains(c, "telecommunications") || strings.Contains(c, "graphic_design") || strings.Contains(c, "web_design") || strings.Contains(c, "publisher"):
		return "Tech & Media", true
	case strings.Contains(c, "child_care") || strings.Contains(c, "day_care") || strings.Contains(c, "government_education"):
		return "Childcare & Education", true
	case strings.Contains(c, "non_profit"):
		return "Community & Non-Profits", true
	case strings.Contains(c, "storage_facility") || strings.Contains(c, "warehousing") || strings.Contains(c, "funeral") || strings.Contains(c, "laundromat") || strings.Contains(c, "dry_clean") || strings.Contains(c, "carpet_cleaning") || c == "home_service":
		return "Home, Cleaning & Storage", true
	case c == "personal_services":
		return "Other Services", true
	}
	switch h0 {
	case "food_and_drink":
		return mapGenericCategory(c, "Restaurants"), true
	case "shopping":
		if strings.Contains(c, "sporting_goods") {
			return "General Retail", true
		}
		if strings.Contains(c, "sportswear") {
			return "Clothing & Accessories", true
		}
		return mapGenericCategory(c, "General Retail"), true
	case "health_care":
		if strings.Contains(c, "laboratory") {
			return "Clinics & Medical", true
		}
		return mapGenericCategory(c, "Health & Wellness"), true
	case "lodging":
		return "Hotels & Lodging", true
	case "arts_and_entertainment":
		return mapGenericCategory(c, "Entertainment & Arts"), true
	case "sports_and_recreation":
		return mapGenericCategory(c, "Sports & Recreation"), true
	case "travel_and_transportation":
		if c == "travel_and_transportation" {
			return "Other Services", true
		}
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
		return mapGenericCategory(v, "General Retail"), v, true
	}
	if v := tags["amenity"]; v != "" {
		switch v {
		case "cafe", "ice_cream", "bakery":
			return "Cafés & Bakeries", v, true
		case "bar", "pub", "biergarten", "nightclub":
			return "Bars & Pubs", v, true
		case "fast_food", "food_court":
			return "Fast Food & Takeout", v, true
		case "restaurant":
			return "Restaurants", v, true
		case "bank":
			return "Banks & Credit Unions", v, true
		case "pharmacy":
			return "Pharmacy", v, true
		case "veterinary":
			return "Pets & Animals", v, true
		case "dentist":
			return "Dental", v, true
		case "clinic", "doctors", "hospital":
			return "Clinics & Medical", v, true
		case "fuel":
			return "Gas Stations", v, true
		case "car_wash":
			return "Auto Parts, Wash & Towing", v, true
		case "car_rental", "bus_station", "taxi":
			return "Taxis, Buses & Car Rentals", v, true
		case "ferry_terminal":
			return "Airlines & Travel", v, true
		case "cinema", "theatre", "casino", "studio", "events_venue":
			return "Entertainment & Arts", v, true
		case "marketplace":
			return "Grocery & Markets", v, true
		case "childcare", "driving_school":
			return "Childcare & Education", v, true
		case "music_school":
			return "Entertainment & Arts", v, true
		case "funeral_hall":
			return "Home, Cleaning & Storage", v, true
		case "coworking_space":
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
			return "Hotels & Lodging", v, true
		case "gallery", "attraction":
			return "Entertainment & Arts", v, true
		default:
			return "", "", false
		}
	}
	if v := tags["leisure"]; v != "" {
		switch v {
		case "fitness_centre", "dance":
			return "Gyms & Fitness", v, true
		case "golf_course", "marina", "sports_centre":
			return "Sports & Recreation", v, true
		case "sauna":
			return "Spas, Nails & Beauty", v, true
		case "bowling_alley", "miniature_golf", "escape_game", "amusement_arcade":
			return "Entertainment & Arts", v, true
		default:
			return "", "", false
		}
	}
	if v := tags["craft"]; v != "" {
		return mapGenericCategory(v, "Painting & Carpentry"), v, true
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
		if isClosedOrComingSoonName(r.Name) {
			stats["not_open"]++
			continue
		}
		name := cleanDisplayName(r.Name)
		if name == "" {
			stats["no_name"]++
			continue
		}
		nn := normalizeName(name)
		if defunctNames[nn] {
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
		if (r.Category == "" || r.Category == "professional_services" || r.Category == "professional_service" || (h0 == "services_and_business" && !strings.Contains(strings.ToLower(r.Category), "engineering"))) && (top == "Professional Services" || top == "Other Services") {
			if fromName := mapGenericCategory(name, ""); fromName != "" {
				top = fromName
			}
		}
		if r.Category == "restaurant" && top == "Restaurants" {
			if fn := mapGenericCategory(name, ""); fn == "Cafés & Bakeries" || fn == "Bars & Pubs" || fn == "Fast Food & Takeout" {
				top = fn
			}
		}
		if top == "Bars & Pubs" {
			if fn := mapGenericCategory(name, ""); fn == "Liquor & Cannabis" {
				top = fn
			}
		}
		if top == "Convenience Stores" {
			if fn := mapGenericCategory(name, ""); fn == "Gas Stations" {
				top = fn
			}
		}
		if r.Category == "shopping" && top == "General Retail" {
			if fn := mapGenericCategory(name, ""); fn == "Clothing & Accessories" || fn == "Home & Garden" || fn == "Gifts, Crafts & Florists" || fn == "Pets & Animals" {
				top = fn
			}
		}
		if r.Category == "travel_service" && top == "Airlines & Travel" {
			if fn := mapGenericCategory(name, ""); fn == "Taxis, Buses & Car Rentals" {
				top = fn
			}
		}
		if h0 == "health_care" && (top == "Health & Wellness" || top == "Clinics & Medical") {
			if fn := mapGenericCategory(name, ""); fn == "Dental" || (top == "Health & Wellness" && fn == "Clinics & Medical") {
				top = fn
			}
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
		if isOSMClosed(el.Tags) || isClosedOrComingSoonName(el.Tags["name"]) {
			stats["not_open"]++
			continue
		}
		name := cleanDisplayName(el.Tags["name"])
		nn := normalizeName(name)
		if name == "" || defunctNames[nn] || osmPlaceholderNames[nn] {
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
			TopCategory: "Liquor & Cannabis",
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
			TopCategory: mapGenericCategory(cleanDisplayName(r.Location), "Liquor & Cannabis"),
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
		topCat := "Health & Wellness"
		if strings.Contains(strings.ToLower(r.ServiceType), "pharmacy") {
			topCat = "Pharmacy"
		}
		out = append(out, RawRecord{
			Source:      "ontario_health",
			SourceURL:   "https://geohub.lio.gov.on.ca/datasets/ontario::ministry-of-health-service-provider-locations",
			Name:        cleanDisplayName(r.Name),
			RawCategory: r.ServiceType,
			TopCategory: topCat,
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
			SiteName    string `json:"Child Care Site Name"`
			Status      string `json:"Licence Status"`
			ClosureDate string `json:"Closure or Termination Date"`
			StreetNum   any    `json:"Street Number"`
			StreetName  string `json:"Street Name"`
			StreetType  string `json:"Street Type"`
			City        string `json:"City"`
			PostalCode  string `json:"Postal Code"`
		} `json:"records"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, stats, err
	}
	stats["raw"] = len(doc.Records)
	var out []RawRecord
	for _, r := range doc.Records {
		if !strings.EqualFold(strings.TrimSpace(r.Status), "Active") || strings.TrimSpace(r.ClosureDate) != "" {
			stats["not_open"]++
			continue
		}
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
			TopCategory: "Childcare & Education",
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
		if isClosedOrComingSoonName(r.Name) || isClosedOrComingSoonName(r.NameClean) {
			stats["not_open"]++
			continue
		}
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
			TopCategory:    mapGenericCategory(name, "Restaurants"),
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
			TopCategory: mapGenericCategory(rawCat+" "+name, fallbackCat),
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
			TopCategory:   mapCategoryWithName(strings.Join(r.Categories, ", "), name, "Other Services"),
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
		BBBAccredited   bool   `json:"bbb_accredited"`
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
			Source:        "bbb",
			SourceURL:     r.URL,
			Name:          name,
			RawCategory:   r.PrimaryCategory,
			TopCategory:   mapCategoryWithName(r.PrimaryCategory, name, "Professional Services"),
			Address:       strings.TrimSpace(r.Address),
			Locality:      r.City,
			Postcode:      strings.TrimSpace(r.PostalCode),
			Phone:         cleanPhone(r.Phone),
			Lat:           lat,
			Lon:           lon,
			HasCoords:     hasC,
			BBBAccredited: r.BBBAccredited,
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
		web := cleanURL(r.Website)
		if name == strings.ToUpper(name) && (web == "" || name == "SPORTING GOODS") {
			stats["excluded_section_header"]++
			continue
		}
		out = append(out, RawRecord{
			Source:      "thunderbaylocal",
			SourceURL:   r.PageURL,
			Name:        name,
			RawCategory: r.Subcategory,
			TopCategory: mapCategoryWithName(name, r.Category+" "+r.Subcategory, "General Retail"),
			Website:     web,
		})
	}
	stats["kept"] = len(out)
	return out, stats, nil
}

var (
	reCorpNumPrefix = regexp.MustCompile(`(?i)^(\d{5,})\s+(?:ontarion?|canada)\b`)
	reNOCCodePrefix = regexp.MustCompile(`^\d{4,5}\s*-\s*`)
)

func loadRCIP(path string) ([]RawRecord, map[string]string, map[string]int, error) {
	stats := map[string]int{}
	corpToDBA := map[string]string{}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, corpToDBA, stats, err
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
		return nil, corpToDBA, stats, err
	}
	stats["raw"] = len(doc.Employers)
	rcipURL := doc.URL
	if rcipURL == "" {
		rcipURL = "https://gotothunderbay.ca/immigration/"
	}
	var out []RawRecord
	for _, e := range doc.Employers {
		// Record numbered-corp -> DBA mappings even for excluded_2026 rows (names are accurate)
		// so LMIA numbered-company records can resolve to their real operating name.
		if m := reCorpNumPrefix.FindStringSubmatch(strings.TrimSpace(e.Name)); len(m) >= 2 {
			if dba := strings.TrimSpace(reNumberedCorpDBA.ReplaceAllString(strings.TrimSpace(e.Name), "")); dba != "" && dba != strings.TrimSpace(e.Name) {
				corpToDBA[m[1]] = cleanDisplayName(dba)
			}
		}
		if e.Status == "excluded_2026" {
			// Employers excluded from 2026 RCIP — also CEDC's PDF shifted the address column
			// up by 1 row across this entire section, causing wrong pins and unmerged duplicates.
			stats["excluded_2026"]++
			continue
		}
		if isClosedOrComingSoonName(e.Name) {
			stats["not_open"]++
			continue
		}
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
	return out, corpToDBA, stats, nil
}

func loadLMIA(path string, corpToDBA map[string]string) ([]RawRecord, map[string]int, error) {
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
	type lmiaRowOut struct {
		Quarter     string `json:"quarter"`
		Stream      string `json:"stream"`
		Occupation  string `json:"occupation"`
		LMIAs       int    `json:"approved_lmias"`
		Positions   int    `json:"approved_positions"`
		RawEmployer string `json:"raw_employer,omitempty"`
		Address     string `json:"address,omitempty"`
	}
	type agg struct {
		name      string
		addr      string
		lmias     int
		positions int
		quarters  map[string]bool
		streams   map[string]bool
		occs      map[string]bool
		rows      []lmiaRowOut
	}
	byEmp := map[string]*agg{}
	for _, r := range doc.Records {
		rawName := cleanDisplayName(r.Employer)
		name := rawName
		if name == "" {
			continue
		}
		// Resolve pure numbered companies to their known operating DBA name when available
		if m := reCorpNumPrefix.FindStringSubmatch(name); len(m) >= 2 {
			if dba, ok := corpToDBA[m[1]]; ok && dba != "" {
				name = dba
			}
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
		rl := toInt(r.LMIAs)
		rp := toInt(r.Positions)
		a.lmias += rl
		a.positions += rp
		if r.Quarter != "" {
			a.quarters[r.Quarter] = true
		}
		if r.Stream != "" {
			a.streams[r.Stream] = true
		}
		if r.Occ != "" {
			a.occs[r.Occ] = true
		}
		rawEmp := ""
		if rawName != name {
			rawEmp = rawName
		}
		a.rows = append(a.rows, lmiaRowOut{
			Quarter:     strings.TrimSpace(r.Quarter),
			Stream:      strings.TrimSpace(r.Stream),
			Occupation:  strings.TrimSpace(r.Occ),
			LMIAs:       rl,
			Positions:   rp,
			RawEmployer: rawEmp,
			Address:     strings.TrimSpace(r.Address),
		})
	}
	mapKeys := func(m map[string]bool) []string {
		var ks []string
		for k := range m {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		return ks
	}
	reSlug := regexp.MustCompile(`[^a-z0-9]+`)
	slugCounts := map[string]int{}
	makeSlug := func(name string) string {
		s := strings.Trim(reSlug.ReplaceAllString(strings.ToLower(name), "-"), "-")
		if s == "" {
			s = "employer"
		}
		slugCounts[s]++
		if slugCounts[s] > 1 {
			return fmt.Sprintf("%s-%d", s, slugCounts[s])
		}
		return s
	}

	// Deterministic sort before assigning slugs so anchors stay stable across rebuilds
	var aggs []*agg
	for _, a := range byEmp {
		aggs = append(aggs, a)
	}
	sort.Slice(aggs, func(i, j int) bool {
		return strings.ToLower(aggs[i].name) < strings.ToLower(aggs[j].name)
	})

	type lmiaEmployerOut struct {
		Slug              string       `json:"slug"`
		Name              string       `json:"name"`
		Address           string       `json:"address,omitempty"`
		ApprovedLMIAs     int          `json:"approved_lmias"`
		ApprovedPositions int          `json:"approved_positions"`
		Quarters          []string     `json:"quarters"`
		Rows              []lmiaRowOut `json:"rows"`
	}
	type lmiaQuarterOut struct {
		Quarter     string `json:"quarter"`
		ResourceURL string `json:"resource_url"`
		DownloadURL string `json:"download_url"`
	}
	type lmiaPublicDoc struct {
		DatasetURL string            `json:"dataset_url"`
		Quarters   []lmiaQuarterOut  `json:"quarters"`
		Employers  []lmiaEmployerOut `json:"employers"`
	}

	var pubEmployers []lmiaEmployerOut
	var out []RawRecord
	for _, a := range aggs {
		// Extract street address if present before ", Thunder Bay"
		street := a.addr
		if strings.HasPrefix(strings.ToLower(street), "thunder bay") {
			street = ""
		}
		occs := mapKeys(a.occs)
		var cleanOccs []string
		for _, o := range occs {
			c := strings.TrimSpace(reNOCCodePrefix.ReplaceAllString(o, ""))
			if c != "" {
				cleanOccs = append(cleanOccs, c)
			}
		}
		occSummary := strings.Join(cleanOccs, ", ")
		quarters := mapKeys(a.quarters)
		slug := makeSlug(a.name)
		sort.Slice(a.rows, func(i, j int) bool {
			if a.rows[i].Quarter != a.rows[j].Quarter {
				return a.rows[i].Quarter > a.rows[j].Quarter
			}
			return a.rows[i].Occupation < a.rows[j].Occupation
		})
		pubEmployers = append(pubEmployers, lmiaEmployerOut{
			Slug:              slug,
			Name:              a.name,
			Address:           a.addr,
			ApprovedLMIAs:     a.lmias,
			ApprovedPositions: a.positions,
			Quarters:          quarters,
			Rows:              a.rows,
		})
		out = append(out, RawRecord{
			Source:      "lmia",
			SourceURL:   "/business/lmia#" + slug,
			Name:        a.name,
			RawCategory: occSummary,
			TopCategory: mapCategoryWithName(a.name, occSummary, "Other Services"),
			Address:     street,
			LMIA: &LMIASummary{
				ApprovedLMIAs:     a.lmias,
				ApprovedPositions: a.positions,
				Quarters:          quarters,
				Streams:           mapKeys(a.streams),
				Occupations:       occs,
			},
		})
	}

	var pubQuarters []lmiaQuarterOut
	for q, id := range lmiaQuarterResourceIDs {
		pubQuarters = append(pubQuarters, lmiaQuarterOut{
			Quarter:     q,
			ResourceURL: lmiaDatasetURL + "/resource/" + id,
			DownloadURL: fmt.Sprintf("https://open.canada.ca/data/dataset/90fed587-1364-4f33-a9ee-208181dc0b97/resource/%s/download/tfwp_%s_pos_en.xlsx", id, strings.ToLower(q)),
		})
	}
	sort.Slice(pubQuarters, func(i, j int) bool {
		return pubQuarters[i].Quarter > pubQuarters[j].Quarter
	})
	jb, err := json.Marshal(lmiaPublicDoc{
		DatasetURL: lmiaDatasetURL,
		Quarters:   pubQuarters,
		Employers:  pubEmployers,
	})
	if err != nil {
		return nil, stats, fmt.Errorf("marshal lmia.json: %w", err)
	}
	if err := os.MkdirAll("static/businesses", 0755); err != nil {
		return nil, stats, fmt.Errorf("mkdir static/businesses: %w", err)
	}
	if err := os.WriteFile("static/businesses/lmia.json", jb, 0644); err != nil {
		return nil, stats, fmt.Errorf("write static/businesses/lmia.json: %w", err)
	}

	stats["kept"] = len(out)
	return out, stats, nil
}

const lmiaDatasetURL = "https://open.canada.ca/data/en/dataset/90fed587-1364-4f33-a9ee-208181dc0b97"

// lmiaQuarterResourceIDs maps each ESDC Positive LMIA quarter (English XLSX) to
// its specific Open Canada resource page so cards deep-link to the exact document.
var lmiaQuarterResourceIDs = map[string]string{
	"2024Q1": "049928ce-0e7f-480b-9983-f5fa46f612ae",
	"2024Q2": "56aba012-5b4a-4628-8398-b0d433a6d08f",
	"2024Q3": "78fc6fae-db4f-46c5-b3de-0a9cd7795c6b",
	"2024Q4": "36d1f9d3-9906-4079-8741-c55bf539de3b",
	"2025Q1": "f995383c-800e-46dd-92fa-a06ec7a9a706",
	"2025Q2": "fbfda891-5327-4e01-927e-0e0dd580d304",
	"2025Q3": "3b7a821b-becc-4d96-9e39-0c2849f90c50",
	"2025Q4": "06512c1b-d4a7-413f-bc1e-fc38de9f9aca",
	"2026Q1": "4ee7a4e0-ffc3-47af-94e7-30929d1eeb67",
	"2026Q2": "2b94f80d-fa27-4d2e-9b90-6f67fe69bf50",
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
		slug := strings.Trim(reSlug.ReplaceAllString(strings.ToLower(r.Name), "-"), "-")
		out = append(out, RawRecord{
			Source:      "tbchamber",
			SourceID:    r.ID,
			SourceURL:   fmt.Sprintf("https://www.tbchamber.ca/member-directory/%s/%s", r.ID, slug),
			Name:        cleanDisplayName(r.Name),
			RawCategory: strings.ToLower(rawCat),
			TopCategory: mapCategoryWithName(rawCat, r.Name, "Professional Services"),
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
			TopCategory:   mapCategoryWithName(r.Category, name, defaultCat),
			Address:       strings.TrimSpace(r.Address),
			Phone:         cleanPhone(r.Phone),
			Website:       cleanURL(r.Website),
			Neighbourhood: nb,
		})
	}
	stats["kept"] = len(out)
	return out, stats, nil
}

func loadFedCorps(path string) ([]RawRecord, map[string]int, error) {
	stats := map[string]int{}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, stats, err
	}
	var doc struct {
		URL     string `json:"url"`
		Records []struct {
			CorpNum      string `json:"Corporation number"`
			Name         string `json:"Corporate name - form 1"`
			Status       string `json:"Status"`
			StatusDetail string `json:"Status Detail"`
			AnnivDate    string `json:"Anniversary date"`
			LastFiling   string `json:"Year of last annual filing"`
			Street       string `json:"Street"`
			City         string `json:"City/town"`
			Postcode     string `json:"Postal code"`
		} `json:"records"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, stats, err
	}
	stats["raw"] = len(doc.Records)

	reNumbered := regexp.MustCompile(`(?i)^\d{4,}\s*\(?(canada|ontario)\)?\b`)
	reShell := regexp.MustCompile(`(?i)\b(holdings?|investments?|ventures?|enterprises?|capital|properties|property|estates?|trust|professional\s+corp|prof\.?\s*corp|equities|assets|developments?)\b`)
	reShortShell := regexp.MustCompile(`(?i)^[a-z0-9]{1,4}\s+(inc|ltd|corp|limited|corporation)\.?$`)

	cleanCorpName := func(s string) string {
		s = cleanDisplayName(s)
		// Convert ALL-CAPS legal names to readable Title Case while keeping short acronyms/suffixes tidy
		if s == strings.ToUpper(s) && len(s) > 4 {
			words := strings.Fields(s)
			for i, w := range words {
				wl := strings.ToLower(w)
				switch wl {
				case "inc.", "inc", "ltd.", "ltd", "corp.", "corp", "co.", "co", "mfg.", "mfg", "g.p.", "llp", "lp":
					if wl == "llp" || wl == "lp" || wl == "g.p." {
						words[i] = strings.ToUpper(w)
					} else {
						words[i] = strings.ToUpper(wl[:1]) + wl[1:]
					}
				case "and", "of", "the", "in", "on", "at", "for", "to", "&":
					if i > 0 {
						words[i] = wl
					} else {
						words[i] = strings.ToUpper(wl[:1]) + wl[1:]
					}
				default:
					if len(w) <= 3 && !strings.ContainsAny(wl, "aeiouy") {
						words[i] = strings.ToUpper(w)
					} else {
						words[i] = strings.ToUpper(wl[:1]) + wl[1:]
					}
				}
			}
			s = strings.Join(words, " ")
		}
		return s
	}

	var out []RawRecord
	for _, r := range doc.Records {
		if !strings.EqualFold(strings.TrimSpace(r.Status), "Active") || strings.TrimSpace(r.StatusDetail) != "" {
			stats["not_open"]++
			continue
		}
		filing := strings.TrimSpace(r.LastFiling)
		anniv := strings.TrimSpace(r.AnnivDate)
		if filing < "2024" && anniv < "2025-01-01" {
			stats["stale"]++
			continue
		}
		if !isValidCityLocality(r.City) || !isValidCityPostcode(r.Postcode) {
			stats["outside_city"]++
			continue
		}
		rawName := strings.TrimSpace(r.Name)
		if rawName == "" || isClosedOrComingSoonName(rawName) {
			stats["not_open"]++
			continue
		}
		if reNumbered.MatchString(rawName) || reShell.MatchString(rawName) || reShortShell.MatchString(rawName) {
			stats["excluded_shell"]++
			continue
		}
		name := cleanCorpName(rawName)
		if isDefunctBrand(normalizeName(name)) {
			stats["defunct"]++
			continue
		}
		srcURL := doc.URL
		if cn := strings.TrimSpace(r.CorpNum); cn != "" {
			srcURL = fmt.Sprintf("https://ised-isde.canada.ca/cc/lgcy/fdrlCrpDtls.html?corpId=%s", cn)
		}
		out = append(out, RawRecord{
			Source:      "corporations_canada",
			SourceID:    strings.TrimSpace(r.CorpNum),
			SourceURL:   srcURL,
			Name:        name,
			TopCategory: mapGenericCategory(name, "Other Services"),
			Address:     strings.TrimSpace(r.Street),
			Locality:    strings.TrimSpace(r.City),
			Postcode:    strings.TrimSpace(r.Postcode),
		})
	}
	stats["kept"] = len(out)
	return out, stats, nil
}

func loadIntercity(path string) ([]RawRecord, map[string]int, error) {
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
		Postcode   string   `json:"postcode"`
		Lat        float64  `json:"lat"`
		Lon        float64  `json:"lon"`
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
		rawCat := strings.Join(r.Categories, ", ")
		topCat := mapGenericCategory(rawCat+" "+name, "General Retail")
		out = append(out, RawRecord{
			Source:        "intercity",
			SourceURL:     r.URL,
			Name:          name,
			TopCategory:   topCat,
			RawCategory:   rawCat,
			Address:       strings.TrimSpace(r.Address),
			Postcode:      strings.TrimSpace(r.Postcode),
			Neighbourhood: "Intercity",
			Lat:           r.Lat,
			Lon:           r.Lon,
			HasCoords:     r.Lat != 0 && r.Lon != 0,
		})
	}
	stats["kept"] = len(out)
	return out, stats, nil
}

var reCanadianPostcode = regexp.MustCompile(`\b([A-Za-z]\d[A-Za-z]\s*\d[A-Za-z]\d)\b`)

func loadNADF(path string) ([]RawRecord, map[string]int, error) {
	stats := map[string]int{}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, stats, err
	}
	var rows []struct {
		Name        string `json:"name"`
		Community   string `json:"community"`
		Address     string `json:"address"`
		Phone       string `json:"phone"`
		Website     string `json:"website"`
		Description string `json:"description"`
		URL         string `json:"url"`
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
		rawAddr := strings.TrimSpace(r.Address)
		if isMailingOrOutOfTownAddress(rawAddr) || strings.Contains(strings.ToLower(rawAddr), "longlac") {
			stats["out_of_town"]++
			continue
		}
		pc := ""
		if m := reCanadianPostcode.FindStringSubmatch(rawAddr); len(m) >= 2 {
			pc = strings.ToUpper(strings.ReplaceAll(m[1], " ", ""))
			if len(pc) == 6 {
				pc = pc[:3] + " " + pc[3:]
			}
			// Drop non-Thunder-Bay postal codes (except obvious typos like P2A on a Thunder Bay address)
			if !isValidCityPostcode(pc) && !strings.Contains(strings.ToLower(rawAddr), "thunder bay") && !strings.Contains(strings.ToLower(rawAddr), "fort william") {
				stats["out_of_town"]++
				continue
			}
		}
		// Keep just the street portion before the city/province
		streetAddr := rawAddr
		if idx := strings.Index(streetAddr, ","); idx != -1 {
			streetAddr = strings.TrimSpace(streetAddr[:idx])
		}
		streetAddr = strings.TrimSpace(strings.TrimSuffix(streetAddr, "Fort William First Nation"))
		web := cleanURL(r.Website)
		if strings.EqualFold(web, "http://n/a") || strings.EqualFold(web, "https://n/a") {
			web = ""
		}
		nbhd := ""
		if strings.Contains(strings.ToLower(r.Community), "fort william") || strings.Contains(strings.ToLower(rawAddr), "fort william first nation") {
			nbhd = "Fort William First Nation"
		}
		topCat := mapGenericCategory(r.Description+" "+name, "Other Services")
		out = append(out, RawRecord{
			Source:        "nadf",
			SourceURL:     r.URL,
			Name:          name,
			TopCategory:   topCat,
			RawCategory:   "Indigenous Business (NADF)",
			Address:       streetAddr,
			Postcode:      pc,
			Phone:         cleanPhone(r.Phone),
			Website:       web,
			Neighbourhood: nbhd,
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

type OverrideExclude struct {
	Name    string `json:"name"`
	Address string `json:"address,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

type OverrideInclude struct {
	Name          string  `json:"name"`
	Category      string  `json:"category,omitempty"`
	Subcategory   string  `json:"subcategory,omitempty"`
	Address       string  `json:"address,omitempty"`
	Postcode      string  `json:"postcode,omitempty"`
	Phone         string  `json:"phone,omitempty"`
	Website       string  `json:"website,omitempty"`
	Neighbourhood string  `json:"neighbourhood,omitempty"`
	Lat           float64 `json:"lat,omitempty"`
	Lon           float64 `json:"lon,omitempty"`
}

type OverrideReclassify struct {
	Name       string `json:"name"`
	Address    string `json:"address,omitempty"`
	NewName    string `json:"new_name,omitempty"`
	Category   string `json:"category,omitempty"`
	Website    string `json:"website,omitempty"`
	Closed     bool   `json:"closed,omitempty"`
	ClosedNote string `json:"closed_note,omitempty"`
	ClosedURL  string `json:"closed_url,omitempty"`
	Reason     string `json:"reason,omitempty"`
}

type OverrideMerge struct {
	FromName    string `json:"from_name"`
	FromAddress string `json:"from_address,omitempty"`
	IntoName    string `json:"into_name"`
	IntoAddress string `json:"into_address,omitempty"`
	Reason      string `json:"reason,omitempty"`
}

type Overrides struct {
	Include    []OverrideInclude    `json:"include,omitempty"`
	Reclassify []OverrideReclassify `json:"reclassify,omitempty"`
	Merge      []OverrideMerge      `json:"merge,omitempty"`
	Exclude    []OverrideExclude    `json:"exclude"`
}

func loadOverrides(path string) Overrides {
	b, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			panic(fmt.Errorf("read overrides %s: %w", path, err))
		}
		return Overrides{}
	}
	var ov Overrides
	if err := json.Unmarshal(b, &ov); err != nil {
		panic(fmt.Errorf("parse overrides %s: %w", path, err))
	}
	return ov
}

func findReclassifyOverride(ov Overrides, name, addr string) (OverrideReclassify, bool) {
	nn := normalizeName(name)
	al := strings.ToLower(strings.TrimSpace(addr))
	for _, rc := range ov.Reclassify {
		if normalizeName(rc.Name) != nn {
			continue
		}
		if rc.Address == "" || strings.Contains(al, strings.ToLower(strings.TrimSpace(rc.Address))) {
			return rc, true
		}
	}
	return OverrideReclassify{}, false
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

func matchesOverride(b *Business, name, addr string) bool {
	if normalizeName(b.Name) != normalizeName(name) {
		return false
	}
	if addr == "" {
		return true
	}
	return strings.Contains(strings.ToLower(strings.TrimSpace(b.Address)), strings.ToLower(strings.TrimSpace(addr)))
}

func mergeBusiness(dst, src *Business) {
	for _, s := range src.Sources {
		if !hasSource(dst.Sources, s) {
			dst.Sources = append(dst.Sources, s)
		}
	}
	dst.SourceCount = len(dst.Sources)
	if len(src.SourceURLs) > 0 {
		if dst.SourceURLs == nil {
			dst.SourceURLs = map[string]string{}
		}
		for k, v := range src.SourceURLs {
			if _, exists := dst.SourceURLs[k]; !exists {
				dst.SourceURLs[k] = v
			}
		}
	}
	if dst.Address == "" && src.Address != "" {
		dst.Address = src.Address
		dst.streetNum, dst.streetName, dst.streetDir = src.streetNum, src.streetName, src.streetDir
	}
	if dst.Postcode == "" && src.Postcode != "" {
		dst.Postcode = src.Postcode
	}
	if dst.Phone == "" && src.Phone != "" {
		dst.Phone = src.Phone
	}
	if dst.Website == "" && src.Website != "" {
		dst.Website = src.Website
	}
	if dst.Hours == "" && src.Hours != "" {
		dst.Hours = src.Hours
	}
	if dst.JustTheMenuURL == "" && src.JustTheMenuURL != "" {
		dst.JustTheMenuURL = src.JustTheMenuURL
	}
	if dst.Neighbourhood == "" && src.Neighbourhood != "" {
		dst.Neighbourhood = src.Neighbourhood
	}
	if dst.RCIPStatus == "" && src.RCIPStatus != "" {
		dst.RCIPStatus = src.RCIPStatus
	}
	if dst.LMIA == nil && src.LMIA != nil {
		dst.LMIA = src.LMIA
	}
	if dst.Lat == nil && src.Lat != nil {
		dst.Lat, dst.Lon, dst.Ward = src.Lat, src.Lon, src.Ward
	}
	if src.OvertureConfidence > dst.OvertureConfidence {
		dst.OvertureConfidence = src.OvertureConfidence
	}
	dst.bbbAccredited = dst.bbbAccredited || src.bbbAccredited
	if hasSource(src.Sources, "agco_cannabis") {
		dst.Category = "Liquor & Cannabis"
	} else if hasSource(src.Sources, "justthemenu") && dst.Category == "Other Services" {
		dst.Category = mapGenericCategory(dst.Name, "Restaurants")
	}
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

	cedc, st, err := loadGeoDir("data/businesses/raw/local_cedc_mining.json", "cedc_mining", "Mining, Forestry & Industrial", areas)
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

	rcip, corpToDBA, st, err := loadRCIP("data/businesses/raw/gov_rcip.json")
	if err != nil {
		panic(err)
	}
	sourceStats["rcip"] = st
	all = append(all, rcip...)

	lmia, st, err := loadLMIA("data/businesses/raw/gov_lmia.json", corpToDBA)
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
		"home": true, "our businesses": true, "street fair": true,
		"winter wonderland": true, "history": true, "merch": true,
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

	fc, st, err := loadFedCorps("data/businesses/raw/gov_fed_corps.json")
	if err != nil {
		panic(err)
	}
	sourceStats["corporations_canada"] = st
	all = append(all, fc...)

	ic, st, err := loadIntercity("data/businesses/raw/local_intercity.json")
	if err != nil {
		panic(err)
	}
	sourceStats["intercity"] = st
	all = append(all, ic...)

	nadf, st, err := loadNADF("data/businesses/raw/local_nadf.json")
	if err != nil {
		panic(err)
	}
	sourceStats["nadf"] = st
	all = append(all, nadf...)

	if len(overrides.Include) > 0 {
		incStats := map[string]int{"raw": len(overrides.Include)}
		var incRecs []RawRecord
		for _, inc := range overrides.Include {
			name := cleanDisplayName(inc.Name)
			if name == "" {
				continue
			}
			cat := inc.Category
			if cat == "" {
				cat = mapGenericCategory(inc.Subcategory+" "+name, "Other Services")
			}
			incRecs = append(incRecs, RawRecord{
				Source:        "curated",
				Name:          name,
				TopCategory:   cat,
				RawCategory:   inc.Subcategory,
				Address:       strings.TrimSpace(inc.Address),
				Postcode:      strings.TrimSpace(inc.Postcode),
				Phone:         cleanPhone(inc.Phone),
				Website:       cleanURL(inc.Website),
				Neighbourhood: strings.TrimSpace(inc.Neighbourhood),
				Lat:           inc.Lat,
				Lon:           inc.Lon,
				HasCoords:     inc.Lat != 0 && inc.Lon != 0,
			})
		}
		incStats["kept"] = len(incRecs)
		sourceStats["curated"] = incStats
		all = append(all, incRecs...)
	}

	// Seed geocoder with already-geolocated business records (covers commercial plazas,
	// malls, and storefronts missing from residential address files)
	geoFromBiz := geo.AddFromRecords(all, areas)
	fmt.Printf("Geocoder enriched with %d commercial addresses from geolocated records\n", geoFromBiz)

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
	byPhone := map[string][]*Business{}
	byWeb := map[string][]*Business{}
	matchedBySrc := map[string]int{}
	uniqueBySrc := map[string]int{}

	normPhoneDigits := func(p string) string {
		d := reNonDigit.ReplaceAllString(p, "")
		if len(d) == 11 && strings.HasPrefix(d, "1") {
			d = d[1:]
		}
		// Only index local 10-digit numbers (skip toll-free 800/888/etc.)
		if len(d) == 10 && !strings.HasPrefix(d, "800") && !strings.HasPrefix(d, "888") &&
			!strings.HasPrefix(d, "877") && !strings.HasPrefix(d, "866") &&
			!strings.HasPrefix(d, "855") && !strings.HasPrefix(d, "844") && !strings.HasPrefix(d, "833") {
			return d
		}
		return ""
	}
	normWebKey := func(w string) string {
		w = strings.ToLower(strings.TrimSpace(strings.TrimRight(w, "/")))
		w = strings.TrimPrefix(w, "https://")
		w = strings.TrimPrefix(w, "http://")
		w = strings.TrimPrefix(w, "www.")
		if w == "" {
			return ""
		}
		for _, skip := range []string{"facebook.com", "instagram.com", "linkedin.com", "twitter.com", "x.com", "youtube.com", "thunderbay.ca", "lakeheadu.ca", "confederationcollege.ca", "tbrhsc.net"} {
			if strings.Contains(w, skip) {
				return ""
			}
		}
		return w
	}

	for _, r := range all {
		if isClosedOrComingSoonName(r.Name) {
			continue
		}
		nn := normalizeName(r.Name)
		if nn == "" || isDefunctBrand(nn) {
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
		pKey := normPhoneDigits(r.Phone)
		wKey := normWebKey(r.Website)

		var match *Business

		// 1. Exact normalized name
		for _, cand := range byNormName[nn] {
			if r.Source == "corporations_canada" {
				// Corporations Canada records store the registered corporate/home office
				// rather than a second storefront; merge into any existing exact-name match.
				match = cand
				break
			}
			if r.HasCoords && cand.Lat != nil {
				d := haversineMeters(r.Lat, r.Lon, *cand.Lat, *cand.Lon)
				if d <= 500 { // covers mall/plaza & big-box lot OSM vs Overture drift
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

		// 1b. Same local phone number + similar name (when either lacks coords or within 600m)
		if match == nil && pKey != "" {
			for _, cand := range byPhone[pKey] {
				if r.HasCoords && cand.Lat != nil {
					if haversineMeters(r.Lat, r.Lon, *cand.Lat, *cand.Lon) > 600 {
						continue
					}
				}
				if nn == cand.NormName || tokenSubsetMatch(nn, cand.NormName) || diceBigram(nn, cand.NormName) >= 0.55 || tokenJaccard(nn, cand.NormName) >= 0.45 {
					match = cand
					break
				}
			}
		}

		// 1c. Same custom website + similar name (when either lacks coords or within 600m)
		if match == nil && wKey != "" {
			for _, cand := range byWeb[wKey] {
				if r.HasCoords && cand.Lat != nil {
					if haversineMeters(r.Lat, r.Lon, *cand.Lat, *cand.Lon) > 600 {
						continue
					}
				}
				if nn == cand.NormName || tokenSubsetMatch(nn, cand.NormName) || diceBigram(nn, cand.NormName) >= 0.55 || tokenJaccard(nn, cand.NormName) >= 0.45 {
					match = cand
					break
				}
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
				contains := len(nn) >= 6 && len(cand.NormName) >= 6 &&
					(strings.Contains(nn, cand.NormName) || strings.Contains(cand.NormName, nn))
				if contains || tokenSubsetMatch(nn, cand.NormName) || diceBigram(nn, cand.NormName) >= 0.56 || tokenJaccard(nn, cand.NormName) >= 0.50 {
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
				if pKey != "" {
					byPhone[pKey] = append(byPhone[pKey], match)
				}
			}
			if match.Website == "" && r.Website != "" {
				match.Website = r.Website
				if wKey != "" {
					byWeb[wKey] = append(byWeb[wKey], match)
				}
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
			if r.BBBAccredited {
				match.bbbAccredited = true
			}
			if r.Source == "agco_cannabis" {
				match.Category = "Liquor & Cannabis"
			} else if r.Source == "justthemenu" && match.Category == "Other Services" {
				match.Category = mapGenericCategory(match.Name, "Restaurants")
			} else if r.Source == "curated" {
				if r.TopCategory != "" {
					match.Category = r.TopCategory
				}
				if r.RawCategory != "" {
					match.Subcategory = r.RawCategory
				}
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
			bbbAccredited:      r.BBBAccredited,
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
		if pKey != "" {
			byPhone[pKey] = append(byPhone[pKey], b)
		}
		if wKey != "" {
			byWeb[wKey] = append(byWeb[wKey], b)
		}
		uniqueBySrc[r.Source]++
	}

	// Post-merge open-business quality filter:
	// Overture and unaccredited BBB records were kept during merging so they can enrich
	// corroborated businesses (coords, phone, website, ward, BBB link), but uncorroborated
	// single-source listings from those two sources must pass a stricter bar:
	// - Overture-only: confidence >= 0.75 + physical in-city street address
	// - BBB-only: must be BBB-accredited (BBB retains unaccredited profiles for decades
	//   after closure, e.g. 7-Eleven, Oldsmobile dealers, BDO Dunwoody, Bay Credit Union)
	const minUncorroboratedOvertureConf = 0.75
	prunedLowConfOverture := 0
	prunedNoAddrOverture := 0
	prunedRuralOverture := 0
	prunedUnaccredBBB := 0
	prunedBBBClosed := 0
	filtered := make([]*Business, 0, len(merged))
	for _, b := range merged {
		if len(b.Sources) == 1 && bbbClosed[b.NormName] {
			prunedBBBClosed++
			continue
		}
		if len(b.Sources) == 1 && b.Sources[0] == "bbb" && !b.bbbAccredited {
			prunedUnaccredBBB++
			continue
		}
		if len(b.Sources) == 1 && b.Sources[0] == "overture" {
			if b.OvertureConfidence < minUncorroboratedOvertureConf {
				prunedLowConfOverture++
				continue
			}
			if strings.TrimSpace(b.Address) == "" {
				prunedNoAddrOverture++
				continue
			}
			if isMailingOrOutOfTownAddress(b.Address) {
				prunedRuralOverture++
				continue
			}
		}
		filtered = append(filtered, b)
	}
	merged = filtered
	fmt.Printf("Post-merge pruning: %d low/med-conf Overture-only (<%.2f), %d no-address Overture-only, %d rural/PO-box Overture-only, %d unaccredited BBB-only, %d BBB-closed\n",
		prunedLowConfOverture, minUncorroboratedOvertureConf, prunedNoAddrOverture, prunedRuralOverture, prunedUnaccredBBB, prunedBBBClosed)

	// Apply manual merge overrides before brand-category inheritance and reclassify
	// so surviving records inherit all metadata and can then be renamed/reclassified.
	if len(overrides.Merge) > 0 {
		removed := map[*Business]bool{}
		manualMerged := 0
		for _, m := range overrides.Merge {
			var dst, src *Business
			for _, b := range merged {
				if !removed[b] && matchesOverride(b, m.IntoName, m.IntoAddress) {
					dst = b
					break
				}
			}
			for _, b := range merged {
				if !removed[b] && b != dst && matchesOverride(b, m.FromName, m.FromAddress) {
					src = b
					break
				}
			}
			if dst != nil && src != nil {
				mergeBusiness(dst, src)
				removed[src] = true
				manualMerged++
			} else {
				fmt.Printf("Warning: merge override %q -> %q did not match (dst=%v src=%v)\n", m.FromName, m.IntoName, dst != nil, src != nil)
			}
		}
		if len(removed) > 0 {
			compacted := make([]*Business, 0, len(merged)-len(removed))
			for _, b := range merged {
				if !removed[b] {
					compacted = append(compacted, b)
				}
			}
			merged = compacted
		}
		if manualMerged > 0 {
			fmt.Printf("Applied %d merge overrides from overrides.json\n", manualMerged)
		}
	}

	// Propagate specific categories across exact-same-brand entries (e.g. an RCIP/LMIA
	// franchise office for "ARBY'S" inherits "Food & Drink" from the mapped "Arby's" storefront).
	brandCat := map[string]string{}
	for _, b := range merged {
		if b.Category != "Other Services" && b.Category != "Professional Services" {
			if _, exists := brandCat[b.NormName]; !exists {
				brandCat[b.NormName] = b.Category
			}
		}
	}
	inheritedCat := 0
	for _, b := range merged {
		if (b.Category == "Other Services" || b.Category == "Professional Services") && b.Subcategory == "" {
			if cat, ok := brandCat[b.NormName]; ok && cat != b.Category {
				b.Category = cat
				inheritedCat++
			}
		}
	}
	if inheritedCat > 0 {
		fmt.Printf("Inherited brand category for %d same-name entries\n", inheritedCat)
	}

	// Apply manual/audited category & website overrides so verified fixes survive rebuilds
	reclassified := 0
	for _, b := range merged {
		if ov, ok := findReclassifyOverride(overrides, b.Name, b.Address); ok {
			changed := false
			if ov.NewName != "" && ov.NewName != b.Name {
				b.Name = ov.NewName
				b.NormName = normalizeName(ov.NewName)
				changed = true
			}
			if ov.Category != "" && ov.Category != b.Category {
				b.Category = ov.Category
				changed = true
			}
			if ov.Website != "" && ov.Website != b.Website {
				b.Website = cleanURL(ov.Website)
				changed = true
			}
			if ov.Closed && !b.Closed {
				b.Closed = true
				changed = true
			}
			if ov.ClosedNote != "" && ov.ClosedNote != b.ClosedNote {
				b.ClosedNote = ov.ClosedNote
				changed = true
			}
			if ov.ClosedURL != "" {
				cu := cleanURL(ov.ClosedURL)
				if cu != b.ClosedURL {
					b.ClosedURL = cu
					changed = true
				}
			}
			if changed {
				reclassified++
			}
		}
	}
	if reclassified > 0 {
		fmt.Printf("Applied %d field overrides from overrides.json\n", reclassified)
	}

	sort.Slice(merged, func(i, j int) bool {
		ni := reNumberedCorp.MatchString(merged[i].Name)
		nj := reNumberedCorp.MatchString(merged[j].Name)
		if ni != nj {
			return !ni
		}
		li, lj := strings.ToLower(merged[i].Name), strings.ToLower(merged[j].Name)
		if li != lj {
			return li < lj
		}
		if merged[i].Name != merged[j].Name {
			return merged[i].Name < merged[j].Name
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
	if err := os.MkdirAll("static/businesses", 0755); err != nil {
		panic(err)
	}
	compact, err := json.Marshal(merged)
	if err != nil {
		panic(err)
	}
	if err := os.WriteFile("static/businesses/businesses.json", compact, 0644); err != nil {
		panic(err)
	}

	// Write CSV
	cf, err := os.Create("data/businesses/businesses.csv")
	if err != nil {
		panic(err)
	}
	cw := csv.NewWriter(cf)
	if err := cw.Write([]string{"id", "name", "category", "source_count", "sources", "ward", "neighbourhood", "address", "postcode", "phone", "website", "hours", "justthemenu_url", "rcip_status", "lmia_positions", "lat", "lon"}); err != nil {
		panic(err)
	}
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
		if err := cw.Write([]string{
			b.ID, b.Name, b.Category,
			strconv.Itoa(b.SourceCount), strings.Join(b.Sources, "|"),
			b.Ward, b.Neighbourhood, b.Address, b.Postcode, b.Phone, b.Website, b.Hours,
			b.JustTheMenuURL, b.RCIPStatus, lmiaPos, latS, lonS,
		}); err != nil {
			panic(err)
		}
	}
	cw.Flush()
	if err := cw.Error(); err != nil {
		panic(err)
	}
	if err := cf.Close(); err != nil {
		panic(err)
	}

	// Audit report
	var sb strings.Builder
	sb.WriteString("# Thunder Bay Business Directory — Coverage & Quality Audit (v2 — 21 Sources)\n\n")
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

	sb.WriteString("## 3. Source Ingestion Breakdown (21 Sources)\n\n")
	sb.WriteString("| Source | Raw | Kept | Matched Existing | Uniquely Added |\n|---|---:|---:|---:|---:|\n")
	srcOrder := []string{
		"overture", "osm", "visitthunderbay", "cedc_mining", "bbb",
		"agco_cannabis", "ontario_alcohol", "ontario_health", "ontario_childcare",
		"corporations_canada",
		"justthemenu", "fwbia", "tbchamber", "rcip", "lmia",
		"thunderbaylocal", "waterfront_bia", "westfort_bia", "bayalgoma_bia",
		"intercity", "nadf",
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
