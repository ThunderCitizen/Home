package views

import (
	"fmt"
	"thundercitizen/internal/businesses"
)

// LMIAViewModel powers the /business/lmia audit page.
type LMIAViewModel struct {
	Title              string
	DatasetURL         string
	EmployersFormatted string
	LMIAsFormatted     string
	PositionsFormatted string
	QuarterRange       string
	Quarters           []businesses.LMIAQuarterSource
	Employers          []businesses.LMIAEmployer
}

// BuildLMIAViewModel maps the static LMIA dataset into a template-ready view model.
func BuildLMIAViewModel(doc *businesses.LMIADataset) LMIAViewModel {
	if doc == nil {
		doc = &businesses.LMIADataset{}
	}
	totalLMIAs := 0
	totalPositions := 0
	for _, e := range doc.Employers {
		totalLMIAs += e.ApprovedLMIAs
		totalPositions += e.ApprovedPositions
	}
	qRange := "2024–2026"
	if len(doc.Quarters) > 0 {
		// Quarters are sorted newest-first (e.g. "2026Q2" .. "2024Q1").
		oldest := doc.Quarters[len(doc.Quarters)-1].Quarter
		newest := doc.Quarters[0].Quarter
		if len(oldest) >= 4 && len(newest) >= 4 {
			if oldest[:4] == newest[:4] {
				qRange = oldest[:4]
			} else {
				qRange = fmt.Sprintf("%s–%s", oldest[:4], newest[:4])
			}
		} else {
			qRange = fmt.Sprintf("%s–%s", oldest, newest)
		}
	}
	return LMIAViewModel{
		Title:              "Positive LMIA Employers",
		DatasetURL:         doc.DatasetURL,
		EmployersFormatted: formatCommas(len(doc.Employers)),
		LMIAsFormatted:     formatCommas(totalLMIAs),
		PositionsFormatted: formatCommas(totalPositions),
		QuarterRange:       qRange,
		Quarters:           doc.Quarters,
		Employers:          doc.Employers,
	}
}
