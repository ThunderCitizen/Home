package views

import (
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Initials returns the first letter of each word in name (max 2 letters)
func Initials(name string) string {
	if len(name) < 2 {
		return name
	}
	initials := ""
	inWord := false
	count := 0
	for _, r := range name {
		if r == ' ' {
			inWord = false
		} else if !inWord {
			inWord = true
			initials += string(r)
			count++
			if count >= 2 {
				break
			}
		}
	}
	return initials
}

// CouncillorID generates a unique identifier for a councillor based on type prefix and index
func CouncillorID(typePrefix string, index int) string {
	return typePrefix + "-" + strconv.Itoa(index)
}

// formatCommas formats an integer with thousands separators, preserving sign.
func formatCommas(n int) string {
	s := strconv.Itoa(n)
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign = "-"
		s = s[1:]
	}
	if len(s) <= 3 {
		return sign + s
	}
	var out []string
	for len(s) > 3 {
		out = append([]string{s[len(s)-3:]}, out...)
		s = s[:len(s)-3]
	}
	out = append([]string{s}, out...)
	return sign + strings.Join(out, ",")
}

// humanDate formats "2025-04-28" as "April 28, 2025".
func humanDate(iso string) string {
	t, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return iso
	}
	return t.Format("January 2, 2006")
}

// barWidthPct returns a clamped 4..100 integer percentage string for CSS bar widths.
func barWidthPct(val, maxVal float64) string {
	width := 4
	if maxVal > 0 {
		width = int(val / maxVal * 100)
		if width < 4 {
			width = 4
		} else if width > 100 {
			width = 100
		}
	}
	return strconv.Itoa(width)
}

// buildPagination computes a PaginationView with a safe default limit.
func buildPagination(offset, limit, total int) PaginationView {
	if limit <= 0 {
		limit = 50
	}
	page := offset/limit + 1
	totalPages := int(math.Ceil(float64(total) / float64(limit)))
	if totalPages < 1 {
		totalPages = 1
	}
	return PaginationView{
		Page:       page,
		TotalPages: totalPages,
		Total:      total,
		HasPrev:    page > 1,
		HasNext:    page < totalPages,
		PrevPage:   page - 1,
		NextPage:   page + 1,
	}
}

// truncateWords trims s to roughly maxBytes at a word boundary without splitting UTF-8 runes.
func truncateWords(s string, maxBytes, minBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > minBytes && s[cut] != ' ' {
		cut--
	}
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "..."
}
