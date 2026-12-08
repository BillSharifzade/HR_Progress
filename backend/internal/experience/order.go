// Package experience puts a person's work history in the order the profile
// card shows it: the current or most recent place first.
//
// Most of the history comes from a free-text questionnaire answer, and most
// of its rows carry no dates at all. People wrote their employers both ways
// round — some oldest first, some newest first — so the answer's own order
// cannot be shown as it is, and rows without dates cannot simply be sorted.
// Order therefore works in two steps:
//
//  1. Orientation. When the rows are still in the order the person wrote
//     them, work out which way round they wrote them: from the rows that
//     carry dates, else from a consistent rise or fall in job titles
//     (стажёр → специалист → ведущий). With no evidence either way the
//     person's own order is kept: nothing is reversed on a guess.
//  2. Dated rows. A job the person still holds goes on top. Other rows with
//     dates (date fields, or dates in the text — "10.2018-10.2019",
//     "от 2004 по 2011") are sorted among themselves, newest first, in the
//     slots dated rows already hold; undated rows stay where the orientation
//     put them.
//
// Running Order again on its own output changes nothing.
package experience

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Entry is what ordering needs to know about one row of work history.
type Entry struct {
	Company     string
	Position    string
	Description string
	StartedOn   *time.Time
	EndedOn     *time.Time
	// YearPrecision: the dates stand for whole years (StartedOn/EndedOn hold
	// 1 January), so a row "2012–2016" ends in December 2016, not January.
	YearPrecision bool
}

// Basis says what decided a person's order.
type Basis string

const (
	BasisSingle    Basis = "single"     // nothing to order
	BasisDates     Basis = "dates"      // the dated rows showed which way round the person wrote
	BasisTitles    Basis = "titles"     // no usable dates; the job titles rise or fall consistently
	BasisAsWritten Basis = "as_written" // no evidence: the person's own order is kept
	BasisSorted    Basis = "sorted"     // the rows were already in card order (an HR edit)
)

// Result is a new order: Order[i] is the input index of the row to show i-th.
type Result struct {
	Order    []int
	Basis    Basis
	Reversed bool // the undated rows were turned round (the person wrote oldest first)
}

// Order orders entries newest first. fromAnswer says the entries are still in
// the order the person wrote them (an import, or rows never ordered before);
// false means they are already in card order and only a row HR added or
// edited needs to find its place, so the orientation is not second-guessed.
func Order(entries []Entry, fromAnswer bool, now time.Time) Result {
	n := len(entries)
	seq := make([]int, n)
	for i := range seq {
		seq[i] = i
	}
	if n < 2 {
		return Result{Order: seq, Basis: BasisSingle}
	}

	spans := make([]span, n)
	for i, e := range entries {
		spans[i] = spanOf(e, now)
	}

	res := Result{Basis: BasisSorted}
	if fromAnswer {
		res.Basis, res.Reversed = orientation(entries, spans)
	}
	if res.Reversed {
		for i, j := 0, n-1; i < j; i, j = i+1, j-1 {
			seq[i], seq[j] = seq[j], seq[i]
		}
	}

	// A job the person still holds is the most recent one, dated or not
	// the rest: those rows go on top.
	var current, rest []int
	for _, idx := range seq {
		if spans[idx].ongoing {
			current = append(current, idx)
		} else {
			rest = append(rest, idx)
		}
	}
	byRecency := func(rows []int) {
		sort.SliceStable(rows, func(a, b int) bool { return newer(spans[rows[a]], spans[rows[b]]) })
	}
	byRecency(current)

	// Sort the other dated rows into the slots dated rows occupy.
	var slots, dated []int
	for pos, idx := range rest {
		if spans[idx].known {
			slots = append(slots, pos)
			dated = append(dated, idx)
		}
	}
	byRecency(dated)
	for k, pos := range slots {
		rest[pos] = dated[k]
	}
	res.Order = append(current, rest...)
	return res
}

// orientation decides whether the rows, as written, run oldest first.
func orientation(entries []Entry, spans []span) (Basis, bool) {
	var anchors []int64
	for _, s := range spans {
		if s.known {
			anchors = append(anchors, s.anchor())
		}
	}
	if up, down := trend(anchors); up != down {
		return BasisDates, up > down
	}

	var ranks []int64
	for _, e := range entries {
		if r, ok := titleRank(e); ok {
			ranks = append(ranks, int64(r))
		}
	}
	switch up, down := trend(ranks); {
	case up > 0 && down == 0:
		return BasisTitles, true
	case down > 0 && up == 0:
		return BasisTitles, false
	}
	return BasisAsWritten, false
}

// trend counts the steps up and down between consecutive values.
func trend(vs []int64) (up, down int) {
	for i := 1; i < len(vs); i++ {
		switch {
		case vs[i] > vs[i-1]:
			up++
		case vs[i] < vs[i-1]:
			down++
		}
	}
	return up, down
}

// ---- dates ----------------------------------------------------------------

// span is a row's period in months (year*12 + month-1); 0 means unknown.
type span struct {
	from, to int64
	ongoing  bool
	known    bool
}

const ongoingBase = int64(1) << 40

// anchor is the moment a row is ranked by: still working there beats any end
// date, and among current jobs the later start is the more recent one.
func (s span) anchor() int64 {
	if s.ongoing {
		return ongoingBase + s.from
	}
	if s.to != 0 {
		return s.to
	}
	return s.from
}

// newer reports whether a belongs above b.
func newer(a, b span) bool {
	if a.anchor() != b.anchor() {
		return a.anchor() > b.anchor()
	}
	return a.from > b.from
}

func monthIndex(t time.Time) int64 { return int64(t.Year())*12 + int64(t.Month()) - 1 }

// spanOf reads the period from the date fields, else from the text. An open
// end on a row with a start date means "по настоящее время", as the card shows it.
func spanOf(e Entry, now time.Time) span {
	if e.StartedOn != nil || e.EndedOn != nil {
		s := span{known: true}
		if e.StartedOn != nil {
			s.from = monthIndex(*e.StartedOn)
		}
		if e.EndedOn != nil {
			s.to = monthIndex(*e.EndedOn)
			if e.YearPrecision {
				s.to = int64(e.EndedOn.Year())*12 + 11
			}
		} else {
			s.ongoing = true
		}
		return s
	}
	return textSpan(e.Company+" \n "+e.Position+" \n "+e.Description, now)
}

const monthStems = `январ|феврал|март|апрел|ма[йя]|июн|июл|август|сентябр|октябр|ноябр|декабр|` +
	`jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec`

// dateTokenRe finds, in reading order, the dates of a period and the words
// that say it has not ended. The alternatives are tried left to right, so a
// full date is read whole before its year could be taken on its own.
var dateTokenRe = regexp.MustCompile(`(?i)` +
	`\b\d{1,2}[./](\d{1,2})[./]((?:19|20)\d\d)` + // 1,2  ДД.ММ.ГГГГ
	`|\b(\d{1,2})[./]((?:19|20)\d\d)` + // 3,4  ММ.ГГГГ
	`|(` + monthStems + `)[a-zа-яё]*\.?\s+((?:19|20)\d\d)` + // 5,6  «января 2011», «Jan 2020»
	`|((?:19|20)\d\d)` + // 7    a bare year
	`|(н\.\s*в\.?|наст\.\s*вр|настоящ[а-яё]*|по\s+сей\s+день|по\s+сегодняшн[а-яё]*|до\s+сих\s+пор|` +
	`present|till\s+now|to\s+date|ongoing|currently|сейчас)`) // 8 ongoing

var monthByStem = map[string]int{
	"январ": 1, "феврал": 2, "март": 3, "апрел": 4, "май": 5, "мая": 5, "июн": 6, "июл": 7,
	"август": 8, "сентябр": 9, "октябр": 10, "ноябр": 11, "декабр": 12,
	"jan": 1, "feb": 2, "mar": 3, "apr": 4, "may": 5, "jun": 6, "jul": 7, "aug": 8,
	"sep": 9, "oct": 10, "nov": 11, "dec": 12,
}

// textSpan reads a period out of free text. A year alone stands for the whole
// year; the first date found is the start, the last the end.
func textSpan(text string, now time.Time) span {
	type point struct{ from, to int64 }
	var points []point
	ongoing := false
	maxYear := now.Year() + 1

	for _, m := range dateTokenRe.FindAllStringSubmatchIndex(text, -1) {
		group := func(g int) string {
			if m[2*g] < 0 {
				return ""
			}
			return text[m[2*g]:m[2*g+1]]
		}
		if group(8) != "" {
			ongoing = true
			continue
		}
		// A year is only a year when it is not part of a longer number.
		if digitBefore(text, m[0]) || digitAfter(text, m[1]) {
			continue
		}
		var year, month int
		switch {
		case group(2) != "":
			year, month = atoi(group(2)), atoi(group(1))
		case group(4) != "":
			year, month = atoi(group(4)), atoi(group(3))
		case group(6) != "":
			year, month = atoi(group(6)), monthByStem[strings.ToLower(group(5))]
		case group(7) != "":
			year = atoi(group(7))
		}
		if year < 1960 || year > maxYear || month < 0 || month > 12 {
			continue
		}
		if month == 0 {
			points = append(points, point{int64(year) * 12, int64(year)*12 + 11})
		} else {
			mi := int64(year)*12 + int64(month) - 1
			points = append(points, point{mi, mi})
		}
	}

	if len(points) == 0 {
		return span{ongoing: ongoing, known: ongoing}
	}
	s := span{known: true, from: points[0].from, ongoing: ongoing}
	if !ongoing {
		s.to = points[len(points)-1].to
		if s.to < s.from {
			s.from, s.to = points[len(points)-1].from, points[0].to
		}
	}
	return s
}

func atoi(s string) int { n, _ := strconv.Atoi(s); return n }

func digitBefore(s string, i int) bool {
	r, _ := utf8.DecodeLastRuneInString(s[:i])
	return unicode.IsDigit(r)
}

func digitAfter(s string, i int) bool {
	r, _ := utf8.DecodeRuneInString(s[i:])
	return unicode.IsDigit(r)
}

// ---- titles ---------------------------------------------------------------

// rankWords places a job title on a rough ladder. Cyrillic entries are stems
// (matched as prefixes); Latin entries are whole words, so "Leader School"
// is not read as a lead position. The first ladder word of a title decides:
// «помощник гл. бухгалтера» is an assistant, «зам. директора» a deputy.
var rankWords = []struct {
	rank  int
	words []string
}{
	{0, []string{"стажер", "стажёр", "практикант", "студент", "ученик", "волонтер", "волонтёр",
		"intern", "internship", "trainee", "student", "volunteer"}},
	{1, []string{"младш", "помощник", "ассистент", "junior", "assistant"}},
	{2, []string{"специалист", "бухгалтер", "экономист", "инженер", "программист", "разработчик",
		"аналитик", "оператор", "кассир", "преподавател", "учител", "консультант", "юрист",
		"менеджер", "мэнеджер", "дизайнер", "ментор", "администратор", "координатор", "финансист",
		"аудитор", "врач", "мастер", "агент", "рекрутер", "маркетолог", "техник", "электромонт",
		"specialist", "accountant", "economist", "engineer", "programmer", "developer", "analyst",
		"operator", "teacher", "consultant", "lawyer", "manager", "designer", "mentor",
		"administrator", "coordinator", "auditor", "recruiter"}},
	{3, []string{"ведущ", "старш", "главн", "глав", "гл.", "эксперт",
		"senior", "lead", "leading", "principal", "expert"}},
	{4, []string{"руководител", "начальник", "нач.", "заведующ", "зав.", "заместител", "зам.",
		"тимлид", "супервайзер", "head", "teamlead", "supervisor", "deputy"}},
	{5, []string{"директор", "председател", "основател", "сооснователь", "соучредител",
		"учредител", "управляющ", "фаундер", "director", "ceo", "cto", "cfo", "coo",
		"founder", "co-founder", "cofounder", "chairman", "owner"}},
}

var wordRe = regexp.MustCompile(`[\p{L}\p{N}][\p{L}\p{N}.\-]*`)

// titleRank ranks the row's job title — the position, or the company field
// when the title was never split out of it.
func titleRank(e Entry) (int, bool) {
	text := e.Position
	if strings.TrimSpace(text) == "" {
		text = e.Company
	}
	for _, w := range wordRe.FindAllString(strings.ToLower(text), -1) {
		latin := isLatin(w)
		bare := strings.TrimRight(w, ".-")
		for _, level := range rankWords {
			for _, rw := range level.words {
				if latin {
					if isLatin(rw) && (bare == rw || bare == rw+"s") {
						return level.rank, true
					}
				} else if !isLatin(rw) && (strings.HasPrefix(w, rw) || strings.HasPrefix(bare, rw)) {
					return level.rank, true
				}
			}
		}
	}
	return 0, false
}

func isLatin(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) && r > unicode.MaxASCII {
			return false
		}
	}
	return true
}
