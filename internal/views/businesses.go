package views

import (
	"fmt"
	"strconv"
	"strings"

	"thundercitizen/internal/assets"
	"thundercitizen/internal/businesses"
)

// BusinessesViewModel powers the /businesses directory page.
type BusinessesViewModel struct {
	Title               string
	TotalFormatted      string
	MappedFormatted     string
	CategoriesFormatted string
	SourcesFormatted    string
	JustTheMenuCount    int
	Categories          []businesses.FacetCount
	Wards               []businesses.FacetCount
	Sources             []businesses.FacetCount
	DataURL             string
	WardsGeoJSONURL     string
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
		Categories:          sum.Categories,
		Wards:               sum.Wards,
		Sources:             sum.Sources,
		DataURL:             assets.URL("/static/businesses/businesses.json"),
		WardsGeoJSONURL:     assets.URL("/static/councillors/thunder-bay-wards.geojson"),
	}
}
