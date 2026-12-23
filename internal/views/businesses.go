package views

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"thundercitizen/internal/assets"
	"thundercitizen/internal/businesses"
)

// CategoryButton is a quick-click category filter chip rendered in the directory bar.
type CategoryButton struct {
	Key       string
	Slug      string
	GroupSlug string
	Icon      string
	Label     string
	FullLabel string
	Count     int
}

// CategoryGroup is an outer intent-based group containing related CategoryButtons.
type CategoryGroup struct {
	Slug      string
	Icon      string
	Label     string
	FullLabel string
	Count     int
	Children  []CategoryButton
}

type categoryGroupDef struct {
	Slug       string
	Icon       string
	Label      string
	FullLabel  string
	Categories []string
}

var categoryGroupDefs = []categoryGroupDef{
	{
		Slug:       "dining",
		Icon:       "🍽️",
		Label:      "Dining",
		FullLabel:  "Restaurants, Cafés, Fast Food, Bars & Pubs",
		Categories: []string{"Restaurants", "Cafés & Bakeries", "Fast Food & Takeout", "Bars & Pubs"},
	},
	{
		Slug:       "shopping",
		Icon:       "🛍️",
		Label:      "Shopping",
		FullLabel:  "Retail, Clothing, Gifts, Home, Grocery, Liquor, Cannabis & Convenience",
		Categories: []string{"General Retail", "Clothing & Accessories", "Gifts, Crafts & Florists", "Home & Garden", "Grocery & Markets", "Liquor & Cannabis", "Convenience Stores"},
	},
	{
		Slug:       "lifestyle",
		Icon:       "🎭",
		Label:      "Lifestyle",
		FullLabel:  "Entertainment, Sports, Gyms, Spas, Hair & Tattoos",
		Categories: []string{"Entertainment & Arts", "Sports & Recreation", "Gyms & Fitness", "Spas, Nails & Beauty", "Hair & Barbers", "Tattoos & Piercing"},
	},
	{
		Slug:       "health",
		Icon:       "🩺",
		Label:      "Health",
		FullLabel:  "Clinics, Dentists, Pharmacies, Chiro, Counselling & Wellness",
		Categories: []string{"Clinics & Medical", "Dental", "Counselling & Mental Health", "Chiro & Physio", "Pharmacy", "Senior & Home Care", "Optometrists & Hearing", "Health & Wellness"},
	},
	{
		Slug:       "trades",
		Icon:       "🔧",
		Label:      "Trades",
		FullLabel:  "Plumbers, Electricians, HVAC, Roofing, Construction & Industry",
		Categories: []string{"Mining, Forestry & Industrial", "Construction & Contracting", "Plumbers & HVAC", "Electricians", "Painting & Carpentry", "Roofing & Windows", "Landscaping & Yard"},
	},
	{
		Slug:       "business",
		Icon:       "💼",
		Label:      "Business",
		FullLabel:  "Consulting, Tech, Finance, Banks, Engineering, Real Estate & Legal",
		Categories: []string{"Professional Services", "Tech & Media", "Insurance & Financial", "Banks & Credit Unions", "Real Estate & Rentals", "Engineering & Architecture", "Legal", "Accounting & Tax"},
	},
	{
		Slug:       "auto",
		Icon:       "🚗",
		Label:      "Auto",
		FullLabel:  "Mechanics, Gas Stations, Parts, Wash, Towing & Dealerships",
		Categories: []string{"Mechanics & Auto Repair", "Gas Stations", "Auto Parts, Wash & Towing", "Car Dealerships"},
	},
	{
		Slug:       "travel",
		Icon:       "✈️",
		Label:      "Travel",
		FullLabel:  "Hotels, Airlines, Taxis, Bus, Rentals & Shipping",
		Categories: []string{"Hotels & Lodging", "Shipping & Logistics", "Airlines & Travel", "Taxis, Buses & Car Rentals"},
	},
	{
		Slug:       "community",
		Icon:       "🤝",
		Label:      "Community",
		FullLabel:  "Childcare, Education, Cleaning, Storage, Pets, Community & Other",
		Categories: []string{"Other Services", "Childcare & Education", "Home, Cleaning & Storage", "Community & Non-Profits", "Pets & Animals"},
	},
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
	CategoryGroups      []CategoryGroup
	Sources             []businesses.FacetCount
	DataURL             string
}

var shortCategoryLabels = map[string]string{
	"Professional Services":         "Consulting & Business",
	"Engineering & Architecture":    "Engineering & Arch.",
	"Restaurants":                   "Restaurants",
	"Cafés & Bakeries":              "Cafés & Bakeries",
	"Fast Food & Takeout":           "Fast Food",
	"Bars & Pubs":                   "Bars & Pubs",
	"General Retail":                "General Retail",
	"Clothing & Accessories":        "Clothing",
	"Home & Garden":                 "Home & Garden",
	"Gifts, Crafts & Florists":      "Gifts & Crafts",
	"Mining, Forestry & Industrial": "Mining & Industrial",
	"Construction & Contracting":    "Construction",
	"Plumbers & HVAC":               "Plumbers & HVAC",
	"Electricians":                  "Electricians",
	"Roofing & Windows":             "Roofing & Windows",
	"Landscaping & Yard":            "Landscaping & Yard",
	"Painting & Carpentry":          "Painting & Carpentry",
	"Childcare & Education":         "Childcare & Edu",
	"Community & Non-Profits":       "Community",
	"Pets & Animals":                "Pets & Vets",
	"Home, Cleaning & Storage":      "Cleaning & Storage",
	"Other Services":                "Other",
	"Health & Wellness":             "Health & Wellness",
	"Clinics & Medical":             "Clinics & Doctors",
	"Dental":                        "Dentists",
	"Counselling & Mental Health":   "Counselling",
	"Chiro & Physio":                "Chiro & Physio",
	"Optometrists & Hearing":        "Optometry & Hearing",
	"Senior & Home Care":            "Senior & Home Care",
	"Pharmacy":                      "Pharmacies",
	"Entertainment & Arts":          "Entertainment",
	"Gyms & Fitness":                "Gyms & Fitness",
	"Sports & Recreation":           "Sports & Rec",
	"Mechanics & Auto Repair":       "Mechanics & Tires",
	"Car Dealerships":               "Car Dealerships",
	"Auto Parts, Wash & Towing":     "Parts, Wash & Towing",
	"Gas Stations":                  "Gas Stations",
	"Convenience Stores":            "Convenience",
	"Real Estate & Rentals":         "Real Estate",
	"Banks & Credit Unions":         "Banks & Credit",
	"Accounting & Tax":              "Accounting & Tax",
	"Insurance & Financial":         "Insurance & Financial",
	"Hair & Barbers":                "Hair & Barbers",
	"Spas, Nails & Beauty":          "Spas & Nails",
	"Tattoos & Piercing":            "Tattoos & Piercing",
	"Hotels & Lodging":              "Hotels & Lodging",
	"Taxis, Buses & Car Rentals":    "Taxis, Bus & Rentals",
	"Airlines & Travel":             "Airlines & Travel",
	"Liquor & Cannabis":             "Liquor & Cannabis",
	"Grocery & Markets":             "Grocery",
	"Legal":                         "Lawyers & Legal",
	"Tech & Media":                  "Tech & Media",
	"Shipping & Logistics":          "Shipping",
}

var categorySlugs = map[string]string{
	"Professional Services":         "professional",
	"Engineering & Architecture":    "engineering",
	"Restaurants":                   "restaurants",
	"Cafés & Bakeries":              "cafes",
	"Fast Food & Takeout":           "fastfood",
	"Bars & Pubs":                   "bars",
	"General Retail":                "retail",
	"Clothing & Accessories":        "clothing",
	"Home & Garden":                 "home",
	"Gifts, Crafts & Florists":      "gifts",
	"Mining, Forestry & Industrial": "industrial",
	"Construction & Contracting":    "construction",
	"Plumbers & HVAC":               "plumbers",
	"Electricians":                  "electricians",
	"Roofing & Windows":             "roofing",
	"Landscaping & Yard":            "landscaping",
	"Painting & Carpentry":          "carpentry",
	"Childcare & Education":         "childcare",
	"Community & Non-Profits":       "community",
	"Pets & Animals":                "pets",
	"Home, Cleaning & Storage":      "homestorage",
	"Other Services":                "other",
	"Health & Wellness":             "health",
	"Clinics & Medical":             "clinics",
	"Dental":                        "dental",
	"Counselling & Mental Health":   "counselling",
	"Chiro & Physio":                "chiro",
	"Optometrists & Hearing":        "optometry",
	"Senior & Home Care":            "seniorcare",
	"Pharmacy":                      "pharmacy",
	"Entertainment & Arts":          "entertainment",
	"Gyms & Fitness":                "gyms",
	"Sports & Recreation":           "sports",
	"Mechanics & Auto Repair":       "mechanics",
	"Car Dealerships":               "dealers",
	"Auto Parts, Wash & Towing":     "autoparts",
	"Gas Stations":                  "gas",
	"Convenience Stores":            "convenience",
	"Real Estate & Rentals":         "realestate",
	"Banks & Credit Unions":         "banks",
	"Accounting & Tax":              "accounting",
	"Insurance & Financial":         "insurance",
	"Hair & Barbers":                "hair",
	"Spas, Nails & Beauty":          "spas",
	"Tattoos & Piercing":            "tattoos",
	"Hotels & Lodging":              "hotels",
	"Taxis, Buses & Car Rentals":    "transit",
	"Airlines & Travel":             "travel",
	"Liquor & Cannabis":             "liquor",
	"Grocery & Markets":             "grocery",
	"Legal":                         "legal",
	"Tech & Media":                  "tech",
	"Shipping & Logistics":          "shipping",
}

var categoryIcons = map[string]string{
	"Professional Services":         "💼",
	"Engineering & Architecture":    "📐",
	"Restaurants":                   "🍽️",
	"Cafés & Bakeries":              "☕",
	"Fast Food & Takeout":           "🍕",
	"Bars & Pubs":                   "🍺",
	"General Retail":                "🛍️",
	"Clothing & Accessories":        "👗",
	"Home & Garden":                 "🛋️",
	"Gifts, Crafts & Florists":      "🎁",
	"Mining, Forestry & Industrial": "⛏️",
	"Construction & Contracting":    "🏗️",
	"Plumbers & HVAC":               "🚰",
	"Electricians":                  "⚡",
	"Roofing & Windows":             "🪟",
	"Landscaping & Yard":            "🌳",
	"Painting & Carpentry":          "🎨",
	"Childcare & Education":         "🎓",
	"Community & Non-Profits":       "🤝",
	"Pets & Animals":                "🐾",
	"Home, Cleaning & Storage":      "🧹",
	"Other Services":                "⚙️",
	"Health & Wellness":             "🩺",
	"Clinics & Medical":             "🏥",
	"Dental":                        "🦷",
	"Counselling & Mental Health":   "🧠",
	"Chiro & Physio":                "🦴",
	"Optometrists & Hearing":        "👓",
	"Senior & Home Care":            "🫶",
	"Pharmacy":                      "💊",
	"Entertainment & Arts":          "🎬",
	"Gyms & Fitness":                "🏋️",
	"Sports & Recreation":           "⛳",
	"Mechanics & Auto Repair":       "🔧",
	"Car Dealerships":               "🚗",
	"Auto Parts, Wash & Towing":     "🛞",
	"Gas Stations":                  "⛽",
	"Convenience Stores":            "🏪",
	"Real Estate & Rentals":         "🏠",
	"Banks & Credit Unions":         "🏦",
	"Accounting & Tax":              "🧾",
	"Insurance & Financial":         "🛡️",
	"Hair & Barbers":                "✂️",
	"Spas, Nails & Beauty":          "💅",
	"Tattoos & Piercing":            "🖋️",
	"Hotels & Lodging":              "🏨",
	"Taxis, Buses & Car Rentals":    "🚕",
	"Airlines & Travel":             "✈️",
	"Liquor & Cannabis":             "🍷",
	"Grocery & Markets":             "🛒",
	"Legal":                         "⚖️",
	"Tech & Media":                  "💻",
	"Shipping & Logistics":          "🚚",
}

var categoryToGroup = func() map[string]string {
	m := make(map[string]string)
	for _, def := range categoryGroupDefs {
		for _, k := range def.Categories {
			m[k] = def.Slug
		}
	}
	return m
}()

func toCategoryButton(c businesses.FacetCount) CategoryButton {
	lbl := c.Label
	if short, ok := shortCategoryLabels[c.Key]; ok {
		lbl = short
	}
	slug := categorySlugs[c.Key]
	if slug == "" {
		slug = "other"
	}
	groupSlug := categoryToGroup[c.Key]
	if groupSlug == "" {
		groupSlug = "community"
	}
	return CategoryButton{
		Key:       c.Key,
		Slug:      slug,
		GroupSlug: groupSlug,
		Icon:      categoryIcons[c.Key],
		Label:     lbl,
		FullLabel: c.Label,
		Count:     c.Count,
	}
}

func buildCategoryButtons(cats []businesses.FacetCount) []CategoryButton {
	out := make([]CategoryButton, 0, len(cats))
	for _, c := range cats {
		out = append(out, toCategoryButton(c))
	}
	sort.SliceStable(out, func(i, j int) bool {
		return strings.ToLower(out[i].Label) < strings.ToLower(out[j].Label)
	})
	return out
}

func buildCategoryGroups(cats []businesses.FacetCount) []CategoryGroup {
	byKey := make(map[string]businesses.FacetCount, len(cats))
	assigned := make(map[string]bool, len(cats))
	for _, c := range cats {
		byKey[c.Key] = c
	}

	out := make([]CategoryGroup, 0, len(categoryGroupDefs))
	for _, def := range categoryGroupDefs {
		g := CategoryGroup{
			Slug:      def.Slug,
			Icon:      def.Icon,
			Label:     def.Label,
			FullLabel: def.FullLabel,
			Children:  make([]CategoryButton, 0, len(def.Categories)),
		}
		for _, key := range def.Categories {
			if c, ok := byKey[key]; ok {
				g.Children = append(g.Children, toCategoryButton(c))
				g.Count += c.Count
				assigned[key] = true
			}
		}
		out = append(out, g)
	}

	// Ensure any unmapped category still appears in the fallback group.
	if len(out) > 0 {
		last := &out[len(out)-1]
		for _, c := range cats {
			if !assigned[c.Key] {
				last.Children = append(last.Children, toCategoryButton(c))
				last.Count += c.Count
			}
		}
	}

	filtered := make([]CategoryGroup, 0, len(out))
	for _, g := range out {
		if g.Count == 0 {
			continue
		}
		sort.SliceStable(g.Children, func(i, j int) bool {
			return g.Children[i].Count > g.Children[j].Count
		})
		filtered = append(filtered, g)
	}
	return filtered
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
		CategoryGroups:      buildCategoryGroups(sum.Categories),
		Sources:             sum.Sources,
		DataURL:             assets.URL("/static/businesses/businesses.json"),
	}
}
