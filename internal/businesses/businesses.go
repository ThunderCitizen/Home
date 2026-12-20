package businesses

import (
	"encoding/json"
	"os"
	"sort"
	"sync"
	"time"
)

// LMIASummary aggregates ESDC Positive LMIA approvals for a single employer.
type LMIASummary struct {
	ApprovedLMIAs     int      `json:"approved_lmias"`
	ApprovedPositions int      `json:"approved_positions"`
	Quarters          []string `json:"quarters"`
	Streams           []string `json:"streams"`
	Occupations       []string `json:"occupations"`
}

// Business represents one deduplicated Thunder Bay business record.
type Business struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Category       string            `json:"category"`
	Subcategory    string            `json:"subcategory,omitempty"`
	Address        string            `json:"address,omitempty"`
	Postcode       string            `json:"postcode,omitempty"`
	Phone          string            `json:"phone,omitempty"`
	Website        string            `json:"website,omitempty"`
	Hours          string            `json:"hours,omitempty"`
	JustTheMenuURL string            `json:"justthemenu_url,omitempty"`
	Lat            *float64          `json:"lat,omitempty"`
	Lon            *float64          `json:"lon,omitempty"`
	Ward           string            `json:"ward,omitempty"`
	Neighbourhood  string            `json:"neighbourhood,omitempty"`
	RCIPStatus     string            `json:"rcip_status,omitempty"`
	LMIA           *LMIASummary      `json:"lmia,omitempty"`
	Sources        []string          `json:"sources"`
	SourceURLs     map[string]string `json:"source_urls,omitempty"`
	SourceCount    int               `json:"source_count"`
}

// FacetCount is a sorted option for SSR filter dropdowns.
type FacetCount struct {
	Key   string
	Label string
	Count int
}

// Summary holds aggregate counts and dropdown facets for the /businesses page.
type Summary struct {
	Total            int
	Mapped           int
	SourceCount      int
	RCIPCount        int
	LMIACount        int
	JustTheMenuCount int
	Categories       []FacetCount
	Wards            []FacetCount
	Sources          []FacetCount
}

var SourceLabels = map[string]string{
	"overture":            "Overture Maps",
	"osm":                 "OpenStreetMap",
	"visitthunderbay":     "Visit Thunder Bay",
	"cedc_mining":         "CEDC Mining",
	"bbb":                 "Better Business Bureau",
	"agco_cannabis":       "AGCO Cannabis",
	"ontario_alcohol":     "Ontario Alcohol",
	"ontario_health":      "Ontario Health",
	"ontario_childcare":   "Ontario Childcare",
	"corporations_canada": "Corporations Canada",
	"justthemenu":         "Just the Menu",
	"fwbia":               "Fort William BIA",
	"tbchamber":           "Chamber of Commerce",
	"rcip":                "RCIP Designated",
	"lmia":                "ESDC Positive LMIA",
	"thunderbaylocal":     "Thunder Bay Local",
	"waterfront_bia":      "Waterfront BIA",
	"westfort_bia":        "Westfort Village",
	"bayalgoma_bia":       "Bay & Algoma",
	"intercity":           "Intercity Shopping Centre",
	"nadf":                "NADF Indigenous Directory",
	"curated":             "Community Curated",
}

var (
	cacheMu      sync.RWMutex
	cachedPath   string
	cachedMtime  int64
	cachedResult *Summary
)

// LastUpdatedAt returns the modification time of the static businesses JSON,
// or the zero time if the file cannot be stat'd.
func LastUpdatedAt(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return info.ModTime().UTC()
}

// LoadSummary reads the static businesses JSON and returns cached aggregate counts.
// Re-reads automatically if the file's modification time changes (helpful in dev).
func LoadSummary(path string) (*Summary, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	mtime := info.ModTime().UnixNano()

	cacheMu.RLock()
	if cachedResult != nil && cachedPath == path && cachedMtime == mtime {
		res := cachedResult
		cacheMu.RUnlock()
		return res, nil
	}
	cacheMu.RUnlock()

	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var list []Business
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, err
	}

	s := buildSummary(list)

	cacheMu.Lock()
	cachedPath = path
	cachedMtime = mtime
	cachedResult = s
	cacheMu.Unlock()
	return s, nil
}

var biaSources = map[string]bool{
	"waterfront_bia": true,
	"fwbia":          true,
	"westfort_bia":   true,
	"bayalgoma_bia":  true,
}

var ontarioSources = map[string]bool{
	"ontario_health":    true,
	"ontario_childcare": true,
	"ontario_alcohol":   true,
	"agco_cannabis":     true,
}

func buildSummary(list []Business) *Summary {
	s := &Summary{Total: len(list)}
	cats := map[string]int{}
	wards := map[string]int{}
	allSrcs := map[string]int{}
	dropdownSrcs := map[string]int{}

	for _, b := range list {
		if b.Lat != nil && b.Lon != nil {
			s.Mapped++
		}
		if b.RCIPStatus != "" {
			s.RCIPCount++
		}
		if b.LMIA != nil {
			s.LMIACount++
		}
		if b.Category != "" {
			cats[b.Category]++
		}
		w := b.Ward
		if w == "" {
			w = "__none__"
		}
		wards[w]++
		hasBIA := false
		hasOntario := false
		for _, src := range b.Sources {
			allSrcs[src]++
			if src == "justthemenu" {
				s.JustTheMenuCount++
			}
			switch {
			case biaSources[src]:
				hasBIA = true
			case ontarioSources[src]:
				hasOntario = true
			case src == "rcip" || src == "lmia":
				// Dedicated footer toggles cover RCIP & LMIA
			default:
				dropdownSrcs[src]++
			}
		}
		if hasBIA {
			dropdownSrcs["__bia__"]++
		}
		if hasOntario {
			dropdownSrcs["__ontario__"]++
		}
	}

	labels := map[string]string{
		"__bia__":     "Local BIAs",
		"__ontario__": "Ontario Open Data",
	}
	for k, v := range SourceLabels {
		labels[k] = v
	}

	s.SourceCount = len(allSrcs)
	s.Categories = sortFacets(cats, nil)
	s.Wards = sortFacets(wards, map[string]string{"__none__": "No Ward Listed"})
	// Always keep "No Ward Listed" at the very bottom of the Ward dropdown.
	sort.SliceStable(s.Wards, func(i, j int) bool {
		if s.Wards[i].Key == "__none__" {
			return false
		}
		if s.Wards[j].Key == "__none__" {
			return true
		}
		return false
	})
	s.Sources = sortFacets(dropdownSrcs, labels)
	return s
}

func sortFacets(m map[string]int, labels map[string]string) []FacetCount {
	out := make([]FacetCount, 0, len(m))
	for k, v := range m {
		lbl := k
		if labels != nil {
			if mapped, ok := labels[k]; ok {
				lbl = mapped
			}
		}
		out = append(out, FacetCount{Key: k, Label: lbl, Count: v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return out[i].Label < out[j].Label
	})
	return out
}
