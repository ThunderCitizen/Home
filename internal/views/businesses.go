package views

import (
	"fmt"
	"strconv"
	"strings"

	"thundercitizen/internal/assets"
	"thundercitizen/internal/businesses"
)

// CategoryButton is a quick-click category filter chip rendered in the directory bar.
type CategoryButton struct {
	Key       string
	Slug      string
	Icon      string
	Label     string
	FullLabel string
	Count     int
}

// BusinessesViewModel powers the /business directory page.
type BusinessesViewModel struct {
	Title               string
	TotalFormatted      string
	MappedFormatted     string
	CategoriesFormatted string
	SourcesFormatted    string
	JustTheMenuCount    int
	RCIPCount           int
	LMIACount           int
	Categories          []businesses.FacetCount
	CategoryButtons     []CategoryButton
	Wards               []businesses.FacetCount
	Sources             []businesses.FacetCount
	DataURL             string
	WardsGeoJSONURL     string
}

var shortCategoryLabels = map[string]string{
	"Professional Services":      "Professional",
	"Food & Drink":               "Food & Drink",
	"Retail & Shopping":          "Retail",
	"Trades & Construction":      "Trades",
	"Other Services":             "Other",
	"Health & Wellness":          "Health",
	"Arts, Fitness & Recreation": "Arts & Rec",
	"Automotive & Fuel":          "Auto & Fuel",
	"Finance & Real Estate":      "Finance",
	"Personal Care & Beauty":     "Personal Care",
	"Accommodations":             "Lodging",
	"Cannabis":                   "Cannabis",
}

var categorySlugs = map[string]string{
	"Professional Services":      "professional",
	"Food & Drink":               "food",
	"Retail & Shopping":          "retail",
	"Trades & Construction":      "trades",
	"Other Services":             "other",
	"Health & Wellness":          "health",
	"Arts, Fitness & Recreation": "arts",
	"Automotive & Fuel":          "auto",
	"Finance & Real Estate":      "finance",
	"Personal Care & Beauty":     "personal",
	"Accommodations":             "accommodations",
	"Cannabis":                   "cannabis",
}

var categoryIcons = map[string]string{
	"Professional Services":      "💼",
	"Food & Drink":               "🍽️",
	"Retail & Shopping":          "🛍️",
	"Trades & Construction":      "🔧",
	"Other Services":             "⚙️",
	"Health & Wellness":          "🩺",
	"Arts, Fitness & Recreation": "🎨",
	"Automotive & Fuel":          "🚗",
	"Finance & Real Estate":      "🏦",
	"Personal Care & Beauty":     "✂️",
	"Accommodations":             "🏨",
	"Cannabis":                   "🌿",
}

func buildCategoryButtons(cats []businesses.FacetCount) []CategoryButton {
	out := make([]CategoryButton, 0, len(cats))
	for _, c := range cats {
		lbl := c.Label
		if short, ok := shortCategoryLabels[c.Key]; ok {
			lbl = short
		}
		slug := categorySlugs[c.Key]
		if slug == "" {
			slug = "other"
		}
		out = append(out, CategoryButton{
			Key:       c.Key,
			Slug:      slug,
			Icon:      categoryIcons[c.Key],
			Label:     lbl,
			FullLabel: c.Label,
			Count:     c.Count,
		})
	}
	return out
}

func formatCommas(n int) string {
	s := strconv.Itoa(n)
	if len(s) <= 3 {
		return s
	}
	var out []string
	for len(s) > 3 {
		out = append([]string{s[len(s)-3:]}, out...)
		s = s[:len(s)-3]
	}
	out = append([]string{s}, out...)
	return strings.Join(out, ",")
}

// BuildBusinessesViewModel maps the directory summary into a template-ready view model.
func BuildBusinessesViewModel(sum *businesses.Summary) BusinessesViewModel {
	if sum == nil {
		sum = &businesses.Summary{}
	}
	return BusinessesViewModel{
		Title:               "Business Directory",
		TotalFormatted:      formatCommas(sum.Total),
		MappedFormatted:     formatCommas(sum.Mapped),
		CategoriesFormatted: fmt.Sprintf("%d", len(sum.Categories)),
		SourcesFormatted:    fmt.Sprintf("%d", sum.SourceCount),
		JustTheMenuCount:    sum.JustTheMenuCount,
		RCIPCount:           sum.RCIPCount,
		LMIACount:           sum.LMIACount,
		Categories:          sum.Categories,
		CategoryButtons:     buildCategoryButtons(sum.Categories),
		Wards:               sum.Wards,
		Sources:             sum.Sources,
		DataURL:             assets.URL("/static/businesses/businesses.json"),
		WardsGeoJSONURL:     assets.URL("/static/councillors/thunder-bay-wards.geojson"),
	}
}
