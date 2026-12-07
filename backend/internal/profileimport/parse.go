// Package profileimport turns the digital-profile questionnaire export into
// profile rows. The parsing rules here are all responses to real defects in
// the source data, not hypotheticals — see the comment on each.
package profileimport

import (
	"regexp"
	"strings"
)

// --- CEFR levels ----------------------------------------------------------

// cefrOrder ranks the levels so a multi-tick can be collapsed to the best one.
var cefrOrder = map[string]int{"A1": 1, "A2": 2, "B1": 3, "B2": 4, "C1": 5, "C2": 6}

// normalizeCEFR fixes the alphabet mix in the source: the form's A-levels were
// typed with a CYRILLIC А ("А1", "А2") while B and C are Latin. Without this
// the database CHECK rejects exactly the beginner rows.
func normalizeCEFR(s string) string {
	s = strings.ToUpper(strings.TrimSpace(s))
	r := strings.NewReplacer(
		"А", "A", // Cyrillic А (U+0410) → Latin A
		"В", "B", // Cyrillic В (U+0412) → Latin B
		"С", "C", // Cyrillic С (U+0421) → Latin C
	)
	return r.Replace(s)
}

// HighestCEFR picks the strongest level out of an answer.
//
// The language grid rendered as checkboxes rather than radio buttons, so 27
// people ticked several levels for one language and 5 ticked all six. Taking
// the highest is the agreed rule.
//
// Returns "" when the answer holds no recognisable level.
func HighestCEFR(answer string) string {
	best, bestRank := "", 0
	for _, part := range splitList(answer) {
		lvl := normalizeCEFR(part)
		if rank, ok := cefrOrder[lvl]; ok && rank > bestRank {
			best, bestRank = lvl, rank
		}
	}
	return best
}

// --- multi-select answers -------------------------------------------------

// splitList splits a Google Forms multi-select, which joins the chosen options
// with ", ". Splitting is depth-aware: several answers contain commas inside
// parentheses (e.g. "ЦУПЭС (Центр управления проектами в секторе)"), and a
// naive split would shred them.
func splitList(s string) []string {
	var out []string
	var buf strings.Builder
	depth := 0
	inQuote := false // a straight quote both opens and closes
	for _, r := range s {
		switch r {
		case '(', '[', '«':
			depth++
			buf.WriteRune(r)
		case ')', ']', '»':
			if depth > 0 {
				depth--
			}
			buf.WriteRune(r)
		case '"':
			inQuote = !inQuote
			buf.WriteRune(r)
		case ',', ';':
			if depth == 0 && !inQuote {
				out = append(out, buf.String())
				buf.Reset()
				continue
			}
			buf.WriteRune(r)
		default:
			buf.WriteRune(r)
		}
	}
	out = append(out, buf.String())

	cleaned := make([]string, 0, len(out))
	for _, v := range out {
		if v = strings.TrimSpace(v); v != "" {
			cleaned = append(cleaned, v)
		}
	}
	return cleaned
}

// SplitOptions parses a multi-select answer into its chosen options.
func SplitOptions(s string) []string { return splitList(s) }

// --- certificates ---------------------------------------------------------

var urlRe = regexp.MustCompile(`https?://\S+`)

// CertificateURLs pulls the links out of the certificate answer. Every
// response in this round is one or more Google Drive URLs joined by ", ".
func CertificateURLs(s string) []string {
	found := urlRe.FindAllString(s, -1)
	out := make([]string, 0, len(found))
	for _, u := range found {
		out = append(out, strings.TrimRight(u, ".,;"))
	}
	return out
}

// --- misc -----------------------------------------------------------------

// blankAnswerRe catches the placeholders people typed instead of leaving a
// free-text field empty. These become no row at all rather than a stored "нет".
var blankAnswerRe = regexp.MustCompile(`(?i)^(нет|нету|н/?д|no|none|-+|—+|0|нет информации|` +
	`не\s*знаю|пока\s*нет|отсутствует|нет\s*дополнительной\s*информации)[\s.]*$`)

// IsBlankAnswer reports whether a free-text answer carries no information.
func IsBlankAnswer(s string) bool {
	s = strings.TrimSpace(s)
	return s == "" || blankAnswerRe.MatchString(s)
}
