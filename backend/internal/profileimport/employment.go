package profileimport

import (
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// --- work experience ------------------------------------------------------
//
// "В каких компаниях Вы работали до…" is free text, and people answered it in
// every shape there is: one employer per line, numbered lists, "Компания: /
// Должность:" pairs, "position (company)", year ranges in front, dates on a
// line of their own, a company followed by the positions held there, entries
// separated by semicolons, and plain narrative.
//
// The rule that matters most is one row per place of work (ДЧР, 01.12.2026:
// «каждая запись должна показываться отдельно»). Until this parser, line
// breaks were collapsed before parsing, so an answer written one employer per
// line arrived as a single run-on string and became one row.
//
// The parser stays conservative: whatever it cannot place is kept whole (the
// company field gets the text, Raw keeps the source line) for HR to correct,
// and nothing but a genuine "no experience" answer is dropped.

// Employment is one parsed row of previous employment.
type Employment struct {
	Company  string
	Position string
	// StartedOn / EndedOn are set only when the answer gave full dates
	// ("17 января 2011 г. – 17 апреля 2012 г."). A bare year span goes into
	// Description instead: storing 2012 as 01.01.2012 would invent precision.
	StartedOn *time.Time
	EndedOn   *time.Time
	// Description carries what belongs to the row but is neither company nor
	// position — a year span, a note in parentheses — or the full answer when
	// it could not be parsed at all, so nothing is lost to truncation.
	Description string
	// Raw is the text this row was parsed from, kept so a wrong split is
	// visible in the UI and correctable rather than silently becoming truth.
	Raw string
}

// noExperienceRe recognises the ways people said "this is my first job".
// Matched against the whole trimmed answer, and only for short answers, so a
// long narrative that happens to contain "не работал" is not thrown away.
var noExperienceRe = regexp.MustCompile(
	`(?i)^(нигде|нет|нету|не\s*работал[аи]?|нигде\s*не\s*работал[аи]?|` +
		`это\s*)?(мо[её]|первое)?\s*(первое\s*)?(место\s*работы)?[\s.\-—]*$|` +
		`(?i)^(до,?\s*)?нигде\s*не\s*работал[аи]?[\s.]*$|` +
		`(?i)^я\s*вообще\s*не\s*работал[аи]?[\s.]*$|` +
		`(?i)^не\s*работал[аи]?\s*в\s*других\s*компаниях[\s.]*$|` +
		`(?i)^отсутству?е?т[\s.]*$|^0$|^-+$|^—+$|` +
		// «Никаких», «в никаких», «некого»: no employer at all.
		`(?i)^(в\s*)?(никаки[хм]|некого|никого)[\s.]*$|` +
		`(?i)^был[аи]?\s+студент(ом|кой)[\s.]*$|` +
		// A placeholder («ХХ», «xxx») or a bare title («специалист»): it names
		// no employer, and a row of work history needs one.
		`(?i)^[xх]+[\s.]*$|^(специалист|стаж[её]р)[\s.]*$|` +
		// Only the company itself: «Работал в ЗАО "КОИНОТИ НАВ"».
		`(?i)^(работал[аи]?\s+в\s+)?(зао\s*)?["«“”'\s]*(коиноти\s*нав|koinoti\s*nav)["»“”'\s.]*$`)

// firstJobProseRe: a longer answer whose whole point is "this company is my
// first job" («…является моим первым местом работы»).
var firstJobProseRe = regexp.MustCompile(`(?i)(` +
	`перв(ым|ое)\s+(официальным\s+)?(мест(ом|о)\s+работы|рабоч(им|ее)\s+мест(ом|о))|` +
	`опыта\s+работы\s+(в\s+других\s+компаниях\s+)?не\s+имел|` +
	`началась\s+моя\s+карьера|` +
	// "Started my career at / my first company was …" is a first job only
	// when the company named is this one; otherwise it is real experience.
	`начал[аи]?\s+(свою\s+)?карьеру\s+в\s+[^.]{0,12}(коиноти|koinoti)|` +
	`перв(ой|ая)\s+компани(ей|я),?\s+в\s+которой[^.]*(коиноти|koinoti)|` +
	`(трудовая\s+)?деятельность\s+ранее\s+не\s+осуществлял)`)

// dashSplitRe finds the separator between a company and a position: a dash
// with space on both sides (any run of dashes — people typed "----"), or a
// dash right after a closing quote («ОО”Равзана”-Финансовый ассистент»), or
// an en/em dash with a space on one side («страховая организация— директор»),
// a hyphen followed by a space («Вёрвагфарма- РОП»), or " > ".
// A hyphen inside a name ("Тревел-Групп") must survive.
var dashSplitRe = regexp.MustCompile(`\s+[-–—>]+\s+|[»"”]\s*[-–—]+\s*|\s*[–—]+\s+|\s+[–—]+\s*|-\s+`)

// labelRe: "Компания: …", "Должность: …", "Позиция: …" (also the Tajik
// "Позицияи:"), anywhere in a line.
var labelRe = regexp.MustCompile(`(?i)(компания|организация|должность|позиция|позицияи)\s*:\s*`)

// listMarkerRe finds list numbering and bullets: "1.", "2)", "•", "- ".
var listMarkerRe = regexp.MustCompile(`^\s*(\d{1,2}\s*[.)]|[•*·▪-]\s)\s*`)

// stripListMarker removes the list marker, unless the "number" is really the
// month of a date ("10.2018-10.2019 …").
func stripListMarker(line string) (string, bool) {
	loc := listMarkerRe.FindStringIndex(line)
	if loc == nil {
		return line, false
	}
	if rest := line[loc[1]:]; rest != "" && rest[0] >= '0' && rest[0] <= '9' {
		return line, false
	}
	return line[loc[1]:], true
}

// subItemRe splits "а)…; b)…; c)…" sub-items (Cyrillic or Latin letters).
var subItemRe = regexp.MustCompile(`(?:^|[\s;,])[a-zа-я]\)\s*`)

// inlineNumberRe finds the numbers of an inline list "1. A 2. B, 3. C".
var inlineNumberRe = regexp.MustCompile(`(?:^|[\s,;])(\d{1,2})\.\s*`)

// yearLeadRe: a year or a year span in front of a line —
// "2012 - 2016 …", "от 2004 по 2011 -…", "2025 …", "2020-н.в. …",
// "10.2018-10.2019-…".
var yearLeadRe = regexp.MustCompile(`(?i)^(?:с|от)?\s*((?:\d{1,2}\.)?(?:19|20)\d\d)(?:\s*(?:-|–|—|по|до)\s*((?:\d{1,2}\.)?(?:19|20)\d\d|н\.?\s*в\.?|наст\S*(?:\s+вр\S*)?))?\s*(?:гг?\.|гг?(?:\s|$))?\s*[-–—:,]?\s*`)

// yearsOnlyRe / fullDateRe recognise a line that is nothing but a period.
var fullDateRe = regexp.MustCompile(`(?i)(\d{1,2})\s+(январ\S*|феврал\S*|март\S*|апрел\S*|ма[йя]\S*|июн\S*|июл\S*|август\S*|сентябр\S*|октябр\S*|ноябр\S*|декабр\S*)\s+((?:19|20)\d\d)`)
var periodWordsRe = regexp.MustCompile(`(?i)(январ\S*|феврал\S*|март\S*|апрел\S*|ма[йя]\S*|июн\S*|июл\S*|август\S*|сентябр\S*|октябр\S*|ноябр\S*|декабр\S*|по\s+настоящее\s+время|настоящее\s+время|н\.\s*в\.|гг?\.?|года?|по|от|с|до)`)

var months = map[string]time.Month{
	"январ": time.January, "феврал": time.February, "март": time.March, "апрел": time.April,
	"май": time.May, "мая": time.May, "июн": time.June, "июл": time.July, "август": time.August,
	"сентябр": time.September, "октябр": time.October, "ноябр": time.November, "декабр": time.December,
}

// positionWords are the words a job title is made of. They tell a title from
// an organisation when the answer itself does not ("Финансист (ООО «Омил»)"
// vs "Барки Точик (Электромонтер)").
var positionWords = []string{
	"специалист", "менеджер", "мэнеджер", "бухгалтер", "директор", "инженер", "аналитик",
	"преподавател", "учител", "руководител", "начальник", "заместител", "консультант",
	"ментор", "фаундер", "основател", "глава", "ассистент", "помощник", "программист",
	"разработчик", "оператор", "кассир", "администратор", "продав", "бариста", "юрист",
	"экономист", "финансист", "координатор", "журналист", "дизайнер", "аудитор", "эксперт",
	"брокер", "кладовщик", "зав.", "заведующ", "секретар", "стажер", "стажёр", "водител",
	"механик", "электромонтер", "электромонтёр", "техник", "врач", "провизор", "фармацевт",
	"маркетолог", "супервайзер", "волонтер", "волонтёр", "делопроизвод", "редактор",
	"переводчик", "тренер", "лаборант", "мастер", "агент", "представител", "соучредител",
	"кредитн", "риск-менеджер", "hr", "teacher", "developer", "manager", "engineer",
	"analyst", "designer", "accountant", "intern", "assistant", "specialist", "lead",
	"мудир", "котиб", "муаллим", "сармутахассис", "мутахассис",
}

// placeWords: a parenthesis holding a place says where, not what or whom
// («Эфсол (Москва)», «Mazzalli (Таджикистан)»).
var placeWords = []string{
	"москва", "смоленск", "душанбе", "худжанд", "бишкек", "алматы", "ташкент", "пекин",
	"россия", "таджикистан", "узбекистан", "казахстан", "кыргызстан", "турция", "молдова",
	"китай", "гбао", "хорог", "бохтар", "куляб", "истаравшан", "турсунзаде",
}

// onlyPlaces: the text names nothing but places («Турция, Молдова»).
func onlyPlaces(s string) bool {
	words := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return r == ',' || r == ' ' || r == '/' || r == '.'
	})
	if len(words) == 0 {
		return false
	}
	for _, w := range words {
		if !containsAny(w, placeWords) && w != "г" {
			return false
		}
	}
	return true
}

// orgWords mark an organisation.
var orgWords = []string{
	"ооо", "оао", "зао", "оао", "ао ", "ип ", "llc", "ltd", "inc", "банк", "bank", "компани",
	"групп", "group", "центр", "center", "фонд", "университет", "институт", "школ", "school",
	"академи", "министерств", "агентств", "филиал", "холдинг", "«", "\"", "”",
}

func containsAny(s string, words []string) bool {
	l := strings.ToLower(s)
	for _, w := range words {
		if strings.Contains(l, w) {
			return true
		}
	}
	return false
}

func positionLike(s string) bool { return containsAny(s, positionWords) }
func orgLike(s string) bool      { return containsAny(s, orgWords) }

// cleanPart trims spaces and the punctuation people leave at the edges.
func cleanPart(s string) string {
	return strings.Trim(strings.TrimSpace(s), " \t,.;:-–—")
}

// maxListFragments caps how many companies one answer may split into. Beyond
// this the answer is almost certainly prose, not a list.
const maxListFragments = 8

// Prose matters a great deal: one response reads "До работы в ЗАО «КОИНОТИ
// НАВ» я работала проектным менеджером в компании YALLA.TJ, где занималась
// операционным управлением, аналитикой и оптимизацией процессов, …" —
// splitting that on commas produced seven rows of sentence fragments like
// "где занималась операционным управлением", which are not employers and are
// worse than no data at all. The tell is reliable in Russian: list items are
// proper nouns and start with a capital, while a continuing clause starts
// lowercase.

func startsLower(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return unicode.IsLower(r)
		}
		if unicode.IsDigit(r) {
			return false
		}
	}
	return false
}

// proseLine: a sentence of narrative («Ранее я работала кассиром… в Play
// Smart, администратором в …»), not an entry.
func proseLine(line string) bool {
	if dashSplitRe.MatchString(line) {
		return false
	}
	l := strings.ToLower(line)
	if strings.Contains(l, " я ") || strings.HasPrefix(l, "я ") || strings.HasPrefix(l, "ранее ") {
		return true
	}
	// A continuing clause is several words long («где занималась операционным
	// управлением»); a lowercase city or title is not («г.Бишкек», «проект
	// менеджер»).
	frags := splitList(line)
	if len(frags) > maxListFragments {
		return true
	}
	for _, f := range frags[min(1, len(frags)):] {
		if startsLower(f) && len(strings.Fields(f)) >= 3 && !positionLike(f) {
			return true
		}
	}
	return false
}

// maxCompanyLen matches the API validation ceiling on the company field.
const maxCompanyLen = 300

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return strings.TrimSpace(string(r[:max-1])) + "…"
}

// ParseEmployment splits the "which companies did you work for" answer into
// one row per place of work.
func ParseEmployment(answer string) []Employment {
	answer = strings.TrimSpace(strings.ReplaceAll(answer, "\r", ""))
	if answer == "" {
		return nil
	}
	// Only treat short answers as "no experience"; a long text that merely
	// contains such a phrase is real content.
	if len([]rune(answer)) <= 40 && noExperienceRe.MatchString(answer) {
		return nil
	}

	lines := nonEmptyLines(answer)
	if len(lines) == 1 {
		if firstJobProseRe.MatchString(answer) && !dashSplitRe.MatchString(answer) {
			return nil
		}
		// "1. A 2. B, 3. C" written on one line is still a numbered list.
		if items := splitInlineNumbered(answer); len(items) >= 2 {
			lines = items
		}
	}

	p := employmentParser{multiline: len(lines) > 1}
	for _, line := range lines {
		if isIntro(line) {
			continue
		}
		if proseLine(line) && !p.hasHeader() {
			// Narrative: keep the whole answer as one row for HR to split by
			// hand, rather than inventing employers from sentence fragments.
			return []Employment{{
				Company:     truncate(squash(answer), 120),
				Description: answer,
				Raw:         answer,
			}}
		}
		p.line(line)
	}
	return p.finish()
}

func nonEmptyLines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l = squash(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// squash collapses runs of whitespace.
func squash(s string) string { return strings.Join(strings.Fields(s), " ") }

func splitInlineNumbered(s string) []string {
	locs := inlineNumberRe.FindAllStringSubmatchIndex(s, -1)
	if len(locs) < 2 {
		return nil
	}
	// The numbers must count up from 1, or "ООО Аптека 36.6" would split.
	for i, loc := range locs {
		if n, _ := strconv.Atoi(s[loc[2]:loc[3]]); n != i+1 {
			return nil
		}
	}
	var out []string
	for i, loc := range locs {
		end := len(s)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		if item := cleanPart(s[loc[1]:end]); item != "" {
			out = append(out, item)
		}
	}
	return out
}

// employmentParser turns lines into rows, carrying the context a line can
// depend on: the previous row (for a dates line, a note in parentheses, a
// "Должность:" line) and an open company header whose positions follow.
type employmentParser struct {
	rows []Employment
	// header is a company named on a line of its own, waiting for the
	// positions held there on the lines below ("ООО «X»" / "1. Специалист" /
	// "2. Главный специалист"). headerUsed: a position line consumed it.
	header     *Employment
	headerUsed bool
	// multiline: the answer lists one employer per line, so a comma inside a
	// line rarely separates employers.
	multiline bool
}

func (p *employmentParser) hasHeader() bool { return p.header != nil }

func (p *employmentParser) last() *Employment {
	if len(p.rows) == 0 {
		return nil
	}
	return &p.rows[len(p.rows)-1]
}

func (p *employmentParser) closeHeader() {
	if p.header != nil && !p.headerUsed {
		p.rows = append(p.rows, *p.header)
	}
	p.header, p.headerUsed = nil, false
}

func (p *employmentParser) finish() []Employment {
	p.closeHeader()
	out := make([]Employment, 0, len(p.rows))
	for _, r := range p.rows {
		r.Company = truncate(trimStrayQuote(cleanPart(r.Company)), maxCompanyLen)
		r.Position = truncate(cleanPart(r.Position), maxCompanyLen)
		r.Description = strings.TrimSpace(r.Description)
		if r.Company == "" && r.Position == "" {
			continue
		}
		if r.Company == "" {
			// Only a title survived ("Опыт частного предпринимательства"):
			// the column that must not be blank is company.
			r.Company, r.Position = r.Position, ""
		}
		out = append(out, r)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// legalFormRe finds a legal form opening a company name inside a phrase.
var legalFormRe = regexp.MustCompile(`\s(ООО|ОАО|ЗАО|ПАО|ДООО|ФЗАО|ГУП|ГУ|ИП|МДО|LLC|JSC)\s`)

// trimFiller drops a label word left at the end of a company name
// («ООО "Ватан Авиа" должность - авиа кассир»).
func trimFiller(s string) string {
	for _, w := range []string{" должность", " позиция", " в должности"} {
		if strings.HasSuffix(strings.ToLower(s), w) {
			return strings.TrimSpace(s[:len(s)-len(w)])
		}
	}
	return s
}

// trimStrayQuote drops an unmatched quote left at the start of a name by a
// split (`" ООО "Сардор-2008"` → `ООО "Сардор-2008"`).
func trimStrayQuote(s string) string {
	if strings.Count(s, `"`)%2 == 1 && strings.HasPrefix(s, `"`) {
		return strings.TrimSpace(s[1:])
	}
	return s
}

func appendNote(e *Employment, note string) {
	if note = strings.TrimSpace(note); note == "" {
		return
	}
	if e.Description != "" {
		e.Description += "\n"
	}
	e.Description += note
}

// introRe: a line introducing the list («До перехода в ЗАО «КОИНОТИ НАВ» я
// работал в следующих организациях:»).
var introRe = regexp.MustCompile(`(?i)(работал|организаци|компани[ия]х|мест[ае]х?\s+работы|опыт)`)

// isIntro: the introduction to the list carries nothing.
func isIntro(line string) bool {
	_, numbered := stripListMarker(line)
	return strings.HasSuffix(line, ":") && !numbered && introRe.MatchString(line) && !labelRe.MatchString(line)
}

func (p *employmentParser) line(raw string) {
	line, _ := stripListMarker(raw)

	// A line that is only a period belongs to the row above.
	if start, end, ok := periodOnly(line); ok {
		if e := p.lastOrHeader(); e != nil {
			if start != nil {
				e.StartedOn, e.EndedOn = start, end
			} else {
				appendNote(e, line) // a bare year span stays readable text
			}
			e.Raw += "\n" + raw
		}
		return
	}
	// So does a note in parentheses on its own line.
	if strings.HasPrefix(line, "(") {
		if e := p.lastOrHeader(); e != nil {
			appendNote(e, strings.Trim(line, "()"))
			e.Raw += "\n" + raw
			return
		}
	}
	// "Должность: …" completes the row above.
	if m := labelRe.FindStringSubmatchIndex(line); m != nil && m[0] == 0 {
		label := strings.ToLower(line[m[2]:m[3]])
		value := cleanPart(line[m[1]:])
		if label != "компания" && label != "организация" {
			if e := p.lastOrHeader(); e != nil && e.Position == "" {
				e.Position = value
				e.Raw += "\n" + raw
				return
			}
		}
	}
	// A header "Компания:" line, or a company named alone with positions
	// below: "1.Национальный центр …:" / "а)… b)… c)…".
	if p.header != nil {
		// A line opening with a year starts a new entry of its own.
		isPosition := !yearLeadRe.MatchString(line) && (subItemRe.MatchString(line) || startsLower(line) ||
			(positionLike(line) && !orgLike(line) && !dashSplitRe.MatchString(line)))
		if items := splitSubItems(line); len(items) > 0 && isPosition {
			for _, it := range items {
				p.rows = append(p.rows, Employment{Company: p.header.Company, Position: it, Raw: raw})
			}
			p.headerUsed = true
			return
		}
		p.closeHeader()
	}
	if strings.HasSuffix(line, ":") && !labelRe.MatchString(line) {
		p.header = &Employment{Company: strings.TrimSuffix(line, ":"), Raw: raw}
		return
	}

	// Entries on one line separated by semicolons, or by commas when the
	// commas clearly separate entries.
	parts := splitTop(line, ';')
	for _, part := range parts {
		var items []string
		if p.multiline {
			items = dashedEntries(cleanPart(part))
		} else {
			items = commaEntries(cleanPart(part))
		}
		for _, it := range items {
			p.entry(it, raw, len(parts) == 1 && len(items) == 1)
		}
	}
}

// commaEntries splits an item on its top-level commas and glues back the
// pieces that continue the one before: a clause starting lowercase
// («…, аналитик, проект менеджер»), a note in parentheses, or a job title
// following a company that has none yet («Азия Фарм, Таможенный брокер»).
// Everything else is an entry of its own, as in "A - x, B - y" or "A, B, C".
func commaEntries(s string) []string {
	frags := splitTop(s, ',')
	if len(frags) < 2 {
		return []string{s}
	}
	var out []string
	prevTitled := false // the entry so far already has a title
	for i, f := range frags {
		glue := false
		if i > 0 {
			switch {
			case startsLower(f), strings.HasPrefix(f, "("):
				glue = true
			case titleish(f) && !prevTitled && !titleLike(out[len(out)-1]) && !dashSplitRe.MatchString(f):
				glue = true
			}
		}
		if glue {
			out[len(out)-1] += ", " + f
			prevTitled = true
			continue
		}
		out = append(out, f)
		prevTitled = hasTitle(f)
	}
	return out
}

// dashedEntries splits on commas only when every piece is "company - title"
// of its own («A - x, B - y»).
func dashedEntries(s string) []string {
	frags := splitTop(s, ',')
	if len(frags) < 2 {
		return []string{s}
	}
	for _, f := range frags {
		if !dashSplitRe.MatchString(f) {
			return []string{s}
		}
	}
	return frags
}

// titleLike: the text opens with a job title — "Финансист …", or a title
// with its rank in front, "Главный бухгалтер …".
func titleLike(s string) bool {
	words := strings.Fields(strings.ToLower(s))
	if len(words) == 0 {
		return false
	}
	w0 := strings.Trim(words[0], `.,;:()«»"”`)
	if isPositionWord(w0) {
		return true
	}
	if len(words) < 2 {
		return false
	}
	for _, adj := range titleRanks {
		if strings.HasPrefix(w0, adj) {
			return isPositionWord(strings.Trim(words[1], `.,;:()«»"”`))
		}
	}
	return false
}

// titleish: a short phrase that is a job title even without a known rank in
// front («Таможенный брокер») — up to four words, a title word among them,
// and no capital after the first word (which would mark a name: «КФ Ширин»).
func titleish(s string) bool {
	if titleLike(s) {
		return true
	}
	words := strings.Fields(s)
	if len(words) == 0 || len(words) > 4 || !positionLike(s) || orgLike(s) {
		return false
	}
	for _, w := range words[1:] {
		if r, _ := utf8.DecodeRuneInString(w); unicode.IsUpper(r) {
			return false
		}
	}
	return true
}

// titleRanks are the words that stand before a title: «главный бухгалтер»,
// «программный инженер».
var titleRanks = []string{
	"главн", "ведущ", "старш", "младш", "генеральн", "финансов", "коммерческ", "исполнительн",
	"техническ", "программн", "проектн", "региональн", "офис", "дата", "1с", "senior", "junior",
	"lead", "chief", "head", "project", "data", "sales", "office", "it",
}

func isPositionWord(w string) bool {
	for _, pw := range positionWords {
		if strings.HasPrefix(w, pw) {
			return true
		}
	}
	return false
}

// opensWithTitle: the very first word is a job title («Программист в …»).
func opensWithTitle(s string) bool {
	words := strings.Fields(strings.ToLower(s))
	return len(words) > 0 && isPositionWord(strings.Trim(words[0], `.,;:()«»"”`))
}

// hasTitle: the entry already says what the person did there.
func hasTitle(s string) bool {
	if dashSplitRe.MatchString(s) || labelRe.MatchString(s) || titleLike(s) {
		return true
	}
	_, inside, ok := trailingParen(s)
	return ok && positionLike(inside)
}

// leadingYears strips a year or year span from the front of an item.
func leadingYears(text string) (years, rest string) {
	m := yearLeadRe.FindStringSubmatchIndex(text)
	if m == nil || m[1] >= len(text) {
		return "", text
	}
	years = cleanPart(text[m[2]:m[3]])
	if m[4] >= 0 {
		years += "–" + cleanPart(text[m[4]:m[5]])
	}
	return years, cleanPart(text[m[1]:])
}

func (p *employmentParser) lastOrHeader() *Employment {
	if p.header != nil {
		return p.header
	}
	return p.last()
}

// entry parses one "company / position" item. A company named alone on its
// line may head the positions held there, listed on the lines below, so it
// waits as the header instead of becoming a row at once.
func (p *employmentParser) entry(text, raw string, mayHead bool) {
	years, text := leadingYears(cleanPart(text))
	if text == "" {
		return
	}
	p.closeHeader()
	rows := splitCompanyPosition(text)
	if mayHead && len(rows) == 1 && rows[0].Position == "" {
		e := rows[0]
		e.Raw = raw
		appendNote(&e, years)
		p.header = &e
		return
	}
	for _, e := range rows {
		e.Raw = raw
		appendNote(&e, years)
		p.rows = append(p.rows, e)
	}
}

// splitCompanyPosition separates the company from the position in one item.
// It may return several rows for "Бухгалтер (ООО «А», ООО «Б»)".
func splitCompanyPosition(text string) []Employment {
	// "Profile doors (Россия) Позиция: Продавец консультант"
	if m := labelRe.FindStringSubmatchIndex(text); m != nil {
		label := strings.ToLower(text[m[2]:m[3]])
		before, after := cleanPart(text[:m[0]]), cleanPart(text[m[1]:])
		if label == "компания" || label == "организация" {
			return []Employment{{Company: after}}
		}
		if before != "" {
			return []Employment{{Company: before, Position: after}}
		}
		return []Employment{{Position: after}}
	}
	// "Company - Position", possibly with further dashes in the position
	// ("… - айти специалист - специалист по разработке").
	if loc := dashSplitRe.FindStringIndex(text); loc != nil {
		company := text[:loc[0]]
		// A dash right after a closing quote keeps the quote with the name.
		if r, size := utf8.DecodeRuneInString(text[loc[0]:]); r == '»' || r == '"' || r == '”' {
			company = text[:loc[0]+size]
		}
		company, position := trimFiller(cleanPart(company)), cleanPart(text[loc[1]:])
		if company != "" && position != "" {
			return []Employment{{Company: company, Position: position}}
		}
	}
	// "Position (Company)" or "Company (Position)", parentheses balanced.
	if outside, inside, ok := trailingParen(text); ok && !onlyPlaces(inside) {
		switch {
		case positionLike(inside) && !orgLike(inside):
			return []Employment{{Company: trimFiller(cleanPart(outside)), Position: inside}}
		case titleLike(outside) && (orgLike(inside) || !orgLike(outside)):
			// One title at several organisations.
			var out []Employment
			for _, org := range splitTop(inside, ',') {
				if org = cleanPart(org); org != "" {
					out = append(out, Employment{Company: org, Position: cleanPart(outside)})
				}
			}
			if len(out) > 0 {
				return out
			}
		}
	}
	// "Программист в ТГЭМ", Tajik "мудири шуъба дар АМИТ" — "title at
	// company".
	for _, at := range []string{" дар ", " в "} {
		if i := strings.Index(strings.ToLower(text), at); i > 0 && opensWithTitle(text[:i]) && !strings.Contains(text[:i], ". ") {
			return []Employment{{Company: cleanPart(text[i+len(at):]), Position: cleanPart(text[:i])}}
		}
	}
	// "Company, position" — the first top-level comma.
	if parts := splitTop(text, ','); len(parts) >= 2 {
		company, rest := cleanPart(parts[0]), cleanPart(strings.Join(parts[1:], ","))
		if positionLike(rest) {
			return []Employment{{Company: company, Position: rest}}
		}
	}
	// "Младший специалист по ИТ ЗАО «Банк»" — the title, then the company
	// from its legal form on.
	if titleLike(text) {
		if loc := legalFormRe.FindStringIndex(text); loc != nil && loc[0] > 0 {
			return []Employment{{Company: cleanPart(text[loc[0]:]), Position: cleanPart(text[:loc[0]])}}
		}
	}
	// "ООО "Документ24" Координатор" — a title right after the quoted name.
	if i := strings.LastIndexAny(text, `»"”`); i > 0 {
		_, size := utf8.DecodeRuneInString(text[i:])
		if rest := cleanPart(text[i+size:]); rest != "" && positionLike(rest) && !orgLike(rest) {
			return []Employment{{Company: cleanPart(text[:i+size]), Position: rest}}
		}
	}
	// A title alone, with no organisation.
	if positionLike(text) && !orgLike(text) {
		return []Employment{{Position: text}}
	}
	return []Employment{{Company: text}}
}

// trailingParen splits "X (Y)" where the final ")" closes the paren that Y
// starts in, allowing nested parentheses inside Y.
func trailingParen(s string) (outside, inside string, ok bool) {
	s = strings.TrimSpace(s)
	if !strings.HasSuffix(s, ")") {
		return "", "", false
	}
	depth := 0
	for i := len(s) - 1; i >= 0; i-- {
		switch s[i] {
		case ')':
			depth++
		case '(':
			depth--
			if depth == 0 {
				outside, inside = strings.TrimSpace(s[:i]), strings.TrimSpace(s[i+1:len(s)-1])
				return outside, inside, outside != "" && inside != ""
			}
		}
	}
	return "", "", false
}

// splitTop splits on sep outside parentheses and quotes.
func splitTop(s string, sep rune) []string {
	var out []string
	var buf strings.Builder
	depth, inQuote := 0, false
	for _, r := range s {
		switch {
		case r == '(' || r == '[' || r == '«':
			depth++
		case (r == ')' || r == ']' || r == '»') && depth > 0:
			depth--
		case r == '"':
			inQuote = !inQuote
		case r == sep && depth == 0 && !inQuote:
			out = append(out, buf.String())
			buf.Reset()
			continue
		}
		buf.WriteRune(r)
	}
	out = append(out, buf.String())
	var cleaned []string
	for _, v := range out {
		if v = strings.TrimSpace(v); v != "" {
			cleaned = append(cleaned, v)
		}
	}
	return cleaned
}

// splitSubItems splits "а)…; b)…; c)…" into its items; a line without
// markers is one item.
func splitSubItems(line string) []string {
	if !subItemRe.MatchString(line) {
		if v := cleanPart(line); v != "" {
			return []string{v}
		}
		return nil
	}
	var out []string
	for _, it := range subItemRe.Split(line, -1) {
		if it = cleanPart(it); it != "" {
			out = append(out, it)
		}
	}
	return out
}

// periodOnly reports whether a line is nothing but a period, and parses full
// dates when it has them.
func periodOnly(line string) (start, end *time.Time, ok bool) {
	if !regexp.MustCompile(`(19|20)\d\d`).MatchString(line) {
		return nil, nil, false
	}
	rest := periodWordsRe.ReplaceAllString(strings.ToLower(line), " ")
	for _, r := range rest {
		if unicode.IsLetter(r) {
			return nil, nil, false
		}
	}
	dates := fullDateRe.FindAllStringSubmatch(line, 2)
	parse := func(m []string) *time.Time {
		day, _ := strconv.Atoi(m[1])
		year, _ := strconv.Atoi(m[3])
		mon := strings.ToLower(m[2])
		for prefix, month := range months {
			if strings.HasPrefix(mon, prefix) {
				t := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
				return &t
			}
		}
		return nil
	}
	if len(dates) >= 1 {
		start = parse(dates[0])
	}
	if len(dates) >= 2 {
		end = parse(dates[1])
	}
	if start != nil && end != nil && end.Before(*start) {
		end = nil
	}
	return start, end, true
}
