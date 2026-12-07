package profileimport

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ЦПС — «цифровой профиль сотрудника». ДЧР approves one workbook per
// department, one sheet per employee; scripts/cps_to_json.py turns them into
// the JSON read here. A sheet is mostly a copy of what the platform already
// holds (it was built from a platform export), plus what ДЧР and the
// departments added: the movement history inside the holding and four
// approved free-text blocks.

// CPSFile is the converter's output.
type CPSFile struct {
	Files []CPSWorkbook `json:"files"`
}

// CPSWorkbook is one department's approved file.
type CPSWorkbook struct {
	File       string     `json:"file"`
	Department string     `json:"department"`  // from the file name: ФЭД, ДИТ, …
	ApprovedOn string     `json:"approved_on"` // from the file name, YYYY-MM-DD
	Sheets     []CPSSheet `json:"sheets"`
}

// CPSSheet is one employee's card.
type CPSSheet struct {
	Sheet       string            `json:"sheet"`
	Fields      map[string]string `json:"fields"`
	Moves       [][]string        `json:"moves"` // date, type, company, dept, section, grade, position
	Strengths   []string          `json:"strengths"`
	Weaknesses  []string          `json:"weaknesses"`
	Artifacts   []string          `json:"artifacts"`
	Development []string          `json:"development"`
}

func LoadCPSFile(path string) (*CPSFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f CPSFile
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return &f, nil
}

// ── Dates ────────────────────────────────────────────────────────────────────

// CPSDate is a movement date as the departments typed it.
type CPSDate struct {
	Date      time.Time
	Precision string // "day", "month" or "year"
	// Period is the whole cell when it says more than a start date
	// ("от 01.05.2015 до 01.06.2016"); it goes into the entry's text.
	Period string
}

var (
	isoDateRe  = regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})$`)
	dmyRe      = regexp.MustCompile(`^(\d{1,2})[.,/](\d{1,2})[.,/]0*(\d{4})$`)
	myRe       = regexp.MustCompile(`^(\d{1,2})[.,/]0*(\d{4})$`)
	yearOnlyRe = regexp.MustCompile(`^(\d{4})$`)
	serialRe   = regexp.MustCompile(`^\d{5}$`)
	wordDateRe = regexp.MustCompile(`^(\d{1,2})\s+(\p{L}+)\s+(\d{4})$`)
	// "от 01.05.2015 до 01.06.2016", "01.10.2010 то 01.12.2015 …" (Tajik «то»
	// is "until"), "01.06.2024 - наст. время".
	cpsRangeRe = regexp.MustCompile(`^(?:с|от)?\s*(.+?)\s+(?:до|по|то|-|–|—)\s+(.+)$`)
	// "10.05.2017.", "01.02.2024 г", "2014 год"
	dateTailRe = regexp.MustCompile(`[\s.]*(?:г\.?|года?)?[\s.]*$`)
)

// ParseCPSDate reads one cell of the «Дата прихода на должность» column.
func ParseCPSDate(raw string) (CPSDate, bool) {
	s := strings.ToLower(strings.Join(strings.Fields(raw), " "))
	if s == "" {
		return CPSDate{}, false
	}
	if d, ok := parseOneCPSDate(s); ok {
		return d, true
	}
	if m := cpsRangeRe.FindStringSubmatch(s); m != nil {
		if d, ok := parseOneCPSDate(m[1]); ok {
			d.Period = strings.Join(strings.Fields(raw), " ")
			return d, true
		}
	}
	return CPSDate{}, false
}

func parseOneCPSDate(s string) (CPSDate, bool) {
	s = strings.TrimSpace(dateTailRe.ReplaceAllString(strings.TrimSpace(s), ""))
	day := func(y, m, d int) (CPSDate, bool) {
		t := time.Date(y, time.Month(m), d, 0, 0, 0, 0, time.UTC)
		// time.Date rolls 31.02 over into March; a typo must not become a
		// different real date.
		if t.Year() != y || int(t.Month()) != m || t.Day() != d || !plausibleYear(y) {
			return CPSDate{}, false
		}
		return CPSDate{Date: t, Precision: "day"}, true
	}
	switch {
	case isoDateRe.MatchString(s):
		m := isoDateRe.FindStringSubmatch(s)
		return day(atoi(m[1]), atoi(m[2]), atoi(m[3]))
	case dmyRe.MatchString(s):
		m := dmyRe.FindStringSubmatch(s)
		return day(atoi(m[3]), atoi(m[2]), atoi(m[1]))
	case wordDateRe.MatchString(s):
		m := wordDateRe.FindStringSubmatch(s)
		if mon, ok := monthByWord(m[2]); ok {
			return day(atoi(m[3]), int(mon), atoi(m[1]))
		}
	case myRe.MatchString(s):
		m := myRe.FindStringSubmatch(s)
		if d, ok := day(atoi(m[2]), atoi(m[1]), 1); ok {
			d.Precision = "month"
			return d, true
		}
	case yearOnlyRe.MatchString(s):
		if y := atoi(s); plausibleYear(y) {
			return CPSDate{Date: time.Date(y, time.January, 1, 0, 0, 0, 0, time.UTC), Precision: "year"}, true
		}
	case serialRe.MatchString(s):
		// An Excel day number that lost its date format (44075 = 01.09.2020).
		if n := atoi(s); n > 20000 && n < 80000 {
			t := time.Date(1899, time.December, 30, 0, 0, 0, 0, time.UTC).AddDate(0, 0, n)
			return CPSDate{Date: t, Precision: "day"}, true
		}
	}
	return CPSDate{}, false
}

func plausibleYear(y int) bool { return y >= 1970 && y <= 2100 }

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

func monthByWord(w string) (time.Month, bool) {
	w = strings.ToLower(w)
	for stem, m := range months {
		if strings.HasPrefix(w, stem) {
			return m, true
		}
	}
	return 0, false
}

// ── Event types ──────────────────────────────────────────────────────────────

// cpsKind maps the free-typed «Тип» column ("Повышение", "Первод",
// "Приоход", "Прием на работу как стажер 3 месяц", …) onto the history event
// kinds. What it cannot place is OTHER; the original wording is kept in the
// entry's text either way.
func cpsKind(raw string) string {
	t := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case t == "":
		return "OTHER"
	case strings.Contains(t, "повыш"), strings.Contains(t, "грейдинг"), strings.HasPrefix(t, "из "):
		return "PROMOTED"
	case strings.Contains(t, "перевод"), strings.Contains(t, "первод"), strings.Contains(t, "переход"):
		return "TRANSFERRED"
	case containsAny(t, []string{"приход", "приоход", "приём", "прием", "принят", "начало работы",
		"первичное назначение", "пришел", "пришёл"}):
		return "HIRED"
	case strings.HasPrefix(t, "стаж"):
		// "Стажёр" in the type column: joined as an intern.
		return "HIRED"
	}
	return "OTHER"
}

// plainKindWords are the spellings that say nothing beyond the kind itself.
var plainKindWords = map[string]bool{
	"повышение": true, "перевод": true, "приход": true, "приём": true, "прием": true,
	"приём на работу": true, "прием на работу": true,
}

var cpsKindLabel = map[string]string{
	"HIRED":       "Приём на работу",
	"PROMOTED":    "Повышение",
	"TRANSFERRED": "Перевод",
	"OTHER":       "Назначение",
}

// ── Movement history ────────────────────────────────────────────────────────

// CPSEvent is one row of the movement table, ready for user_history.
type CPSEvent struct {
	Kind        string
	Date        time.Time
	Title       string
	Description string
	Meta        map[string]string
}

// cpsCell drops the placeholders people typed into empty cells.
func cpsCell(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	switch strings.ToLower(s) {
	case "none", "-", "—", "–", "_":
		return ""
	}
	return s
}

// CPSEvents turns a sheet's movement table into history entries. A row whose
// date cannot be read is reported, not guessed.
func CPSEvents(moves [][]string, department, approvedOn string) (events []CPSEvent, problems []string) {
	source := "Источник: ЦПС " + department
	if t, err := time.Parse("2006-01-02", approvedOn); err == nil {
		source += " от " + t.Format("02.01.2006")
	}
	seen := map[string]bool{}
	for i, mv := range moves {
		col := func(n int) string {
			if n < len(mv) {
				return cpsCell(mv[n])
			}
			return ""
		}
		rawDate, rawType := col(0), col(1)
		company, dept, section, grade, position := col(2), col(3), col(4), col(5), col(6)
		if rawDate == "" && rawType == "" && company == "" && dept == "" && grade == "" && position == "" {
			continue
		}
		d, ok := ParseCPSDate(rawDate)
		if !ok {
			problems = append(problems, fmt.Sprintf("строка %d: дата «%s» не распознана — пропущена", i+1, rawDate))
			continue
		}
		kind := cpsKind(rawType)
		target := firstNonEmpty(position, grade, section, dept, company)
		title := cpsKindLabel[kind]
		if target != "" {
			title += ": " + target
		}

		var lines []string
		add := func(label, v string) {
			if v != "" {
				lines = append(lines, label+": "+v)
			}
		}
		if d.Period != "" {
			add("Период", d.Period)
		}
		add("Компания", company)
		add("Департамент", dept)
		add("Отдел", section)
		add("Грейд", grade)
		add("Должность", position)
		// Keep the typed wording when it says more than the kind does: a
		// typo, a note, or a type that could not be placed.
		if rawType != "" && !plainKindWords[strings.ToLower(rawType)] {
			add("Тип в ЦПС", rawType)
		}
		lines = append(lines, source)

		key := kind + "|" + d.Date.Format("2006-01-02") + "|" + strings.ToLower(title)
		if seen[key] {
			continue
		}
		seen[key] = true

		meta := map[string]string{"date_precision": d.Precision}
		for k, v := range map[string]string{
			"company_name": company, "department_name": dept, "section_name": section,
			"grade_name": grade, "position_name": position,
		} {
			if v != "" {
				meta[k] = v
			}
		}
		events = append(events, CPSEvent{
			Kind: kind, Date: d.Date, Title: truncate(title, 500),
			Description: strings.Join(lines, "\n"), Meta: meta,
		})
	}
	sort.SliceStable(events, func(a, b int) bool { return events[a].Date.Before(events[b].Date) })
	return events, problems
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// ── Free-text blocks ────────────────────────────────────────────────────────

// The ЦПС template was filled from a platform export, and in places the
// export is still there. Those items are the platform's own data — the
// «Сертификаты» tab, the assessment results — not ДЧР's text, and the
// assessment dump includes draft marks.
func platformExport(item string) bool {
	switch {
	case strings.EqualFold(item, "Сертификаты"),
		strings.EqualFold(item, "Результаты ассессмента / оценки компетенций"):
		return true
	case strings.HasPrefix(item, "Название:") && strings.Contains(item, "Ссылка:"):
		return true
	case strings.HasPrefix(item, "Кампания:") && strings.Contains(item, "Компетенция:"):
		return true
	}
	return false
}

// listNumberRe is a list number typed into a cell of its own ("1", "2.").
var listNumberRe = regexp.MustCompile(`^\d{1,2}[.)]?$`)

// CPSBlock joins a block's cells into one text, one item per line.
func CPSBlock(items []string) string {
	var out []string
	for _, it := range items {
		t := strings.TrimSpace(it)
		if t == "" || cpsCell(t) == "" || listNumberRe.MatchString(t) || platformExport(t) {
			continue
		}
		out = append(out, t)
	}
	return strings.Join(out, "\n")
}
