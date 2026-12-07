package profileimport

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

// Every shape below occurs in the approved ЦПС files of 2026.
func TestParseCPSDate(t *testing.T) {
	cases := []struct {
		in, want, precision string
		period              bool
	}{
		{"2025-07-07", "2025-07-07", "day", false}, // a real date cell
		{"10.05.2017.", "2017-05-10", "day", false},
		{" 06.06.2012", "2012-06-06", "day", false},
		{"01.02.2024 г", "2024-02-01", "day", false},
		{"07.04.2025г", "2025-04-07", "day", false},
		{"16,11,2024", "2024-11-16", "day", false},
		{"01.01.02026", "2026-01-01", "day", false}, // a stray zero in the year
		{"10 апреля 2024 ", "2024-04-10", "day", false},
		{"01 августа 2026", "2026-08-01", "day", false},
		{"2018", "2018-01-01", "year", false},
		{"2014 год ", "2014-01-01", "year", false},
		{"44075", "2020-09-01", "day", false}, // Excel day number
		{"05.2019", "2019-05-01", "month", false},
		{"от 01.05.2015 до 01.06.2016", "2015-05-01", "day", true},
		{"от 02.04.2023 до настоящего времени", "2023-04-02", "day", true},
		{"от 01.06.2024 до 01.07.2026 (дополнительно)", "2024-06-01", "day", true},
		{"01.10.2010 то 01.12.2015 Хукукшинос", "2010-10-01", "day", true},
	}
	for _, c := range cases {
		d, ok := ParseCPSDate(c.in)
		if !ok {
			t.Errorf("ParseCPSDate(%q) failed", c.in)
			continue
		}
		if got := d.Date.Format("2006-01-02"); got != c.want || d.Precision != c.precision {
			t.Errorf("ParseCPSDate(%q) = %s/%s, want %s/%s", c.in, got, d.Precision, c.want, c.precision)
		}
		if (d.Period != "") != c.period {
			t.Errorf("ParseCPSDate(%q) period = %q", c.in, d.Period)
		}
	}
	for _, bad := range []string{"", "None", "31.02.2020", "наст. время", "1234", "99999"} {
		if d, ok := ParseCPSDate(bad); ok {
			t.Errorf("ParseCPSDate(%q) = %v, want failure", bad, d.Date)
		}
	}
}

func TestCPSKind(t *testing.T) {
	cases := map[string]string{
		"Повышение": "PROMOTED", "повышение": "PROMOTED", "Повышения": "PROMOTED", "Грейдинг": "PROMOTED",
		"Из стажера в ведущего специалиста": "PROMOTED",
		"Перевод": "TRANSFERRED", "Первод": "TRANSFERRED", "Переход на другую должность": "TRANSFERRED",
		"перевод материальный бухгалтер": "TRANSFERRED",
		"Приход": "HIRED", "Приоход": "HIRED", "Приём на работу": "HIRED", "Прием на работу как стажер 3 месяц": "HIRED",
		"принято на должность": "HIRED", "Начало работы в холдинге": "HIRED", "Первичное назначение": "HIRED",
		"Пришел в компанию в качестве стажера": "HIRED", "Стажёр": "HIRED",
		// A grade or a note typed into the type column is not a kind.
		"Ведущий специалист": "OTHER", "Дополнительно": "OTHER", "3 месяца": "OTHER", "": "OTHER",
	}
	for in, want := range cases {
		if got := cpsKind(in); got != want {
			t.Errorf("cpsKind(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestCPSEvents(t *testing.T) {
	moves := [][]string{
		{"2026-05-01", "Повышение", "ГО", "ДЧР", "ОРООКА", "Ведущий специалист", "Ведущий специалист ОРООКА"},
		{"2025-07-07", "Приход", "ГО", "ДЧР", "ОРООКА", "Специалист", "Специалист ОРООКА"},
		{"от 01.06.2016 до 01.06.2017", "Первод", "ООО \"Аптека\"", "None", "Бухгалтерия", "Специалист", "Расчётный бухгалтер"},
		{"наст. время", "Повышение", "", "", "", "", ""},
		{"2018", "Ведущий специалист", "Капель", "БЮД", "Бухгалтерия", "Ведущий специалист", "-"},
		{"", "", "", "", "", "", ""},
		{"2025-07-07", "Приход", "ГО", "ДЧР", "ОРООКА", "Специалист", "Специалист ОРООКА"}, // repeated row
	}
	events, problems := CPSEvents(moves, "ДЧР", "2026-08-31")
	if len(problems) != 1 || !strings.Contains(problems[0], "наст. время") {
		t.Fatalf("problems = %v", problems)
	}
	if len(events) != 4 {
		t.Fatalf("got %d events, want 4 (unreadable date skipped, repeat dropped): %+v", len(events), events)
	}
	// Oldest first.
	first := events[0]
	if first.Kind != "TRANSFERRED" || first.Date.Format("2006-01-02") != "2016-06-01" {
		t.Errorf("first = %s %s", first.Kind, first.Date)
	}
	for _, want := range []string{"Период: от 01.06.2016 до 01.06.2017", "Компания: ООО \"Аптека\"",
		"Тип в ЦПС: Первод", "Источник: ЦПС ДЧР от 31.08.2026"} {
		if !strings.Contains(first.Description, want) {
			t.Errorf("description lacks %q:\n%s", want, first.Description)
		}
	}
	if strings.Contains(first.Description, "Департамент:") {
		t.Errorf("a None department must be left out:\n%s", first.Description)
	}
	if first.Title != "Перевод: Расчётный бухгалтер" {
		t.Errorf("title = %q", first.Title)
	}
	year := events[1]
	if year.Kind != "OTHER" || year.Meta["date_precision"] != "year" || year.Title != "Назначение: Ведущий специалист" {
		t.Errorf("year row = %s %q %v", year.Kind, year.Title, year.Meta)
	}
	hired := events[2]
	if hired.Kind != "HIRED" || hired.Title != "Приём на работу: Специалист ОРООКА" ||
		strings.Contains(hired.Description, "Тип в ЦПС") {
		t.Errorf("hired = %s %q\n%s", hired.Kind, hired.Title, hired.Description)
	}
	if events[3].Kind != "PROMOTED" || events[3].Meta["grade_name"] != "Ведущий специалист" {
		t.Errorf("last = %+v", events[3])
	}
}

func TestCPSBlockDropsPlatformExport(t *testing.T) {
	got := CPSBlock([]string{
		"Сертификаты",
		"Название: Сертификат из анкеты\nСсылка: https://drive.example/open?id=1",
		"Финансовые отчёты и аналитические таблицы",
		"-",
		"Результаты ассессмента / оценки компетенций",
		"Кампания: Пробная\nПериод: 10.03.2026 – 10.03.2026\nКомпетенция: Коммуникация\nБалл: 3",
		"Сертификаты: курс по аналитике данных",
	})
	want := "Финансовые отчёты и аналитические таблицы\nСертификаты: курс по аналитике данных"
	if got != want {
		t.Errorf("CPSBlock = %q, want %q", got, want)
	}
	// Numbering typed in a column of its own.
	if got := CPSBlock([]string{"1", "Гибкость", "2.", " ", "Инициативность"}); got != "Гибкость\nИнициативность" {
		t.Errorf("CPSBlock = %q", got)
	}
}

func TestCPSResolve(t *testing.T) {
	mk := func(name string, oneF bool) cpsPerson {
		return cpsPerson{ID: uuid.New(), FullName: name, HasOneF: oneF}
	}
	alpha := mk("Каримов Фарход Олимович", true)
	beta := mk("Саидова Мадина Рустамовна", true)
	twin := mk("Каримов Фарходжон Олимович", false) // a second account, no 1F ID
	solo := mk("Назарова Гулнора Акбаровна", false)
	idx := &cpsIndex{
		byOneF:  map[int64]cpsPerson{101: alpha, 102: beta},
		byLogin: map[string]cpsPerson{"f.olimovich": alpha, "m.rustamovna": beta, "f.karimov": twin, "g.akbarovna": solo},
		byID:    map[uuid.UUID]cpsPerson{},
	}
	for _, p := range []cpsPerson{alpha, beta, twin, solo} {
		idx.byID[p.ID] = p
		idx.all = append(idx.all, Employee{ID: p.ID, FullName: p.FullName})
		if p.HasOneF {
			idx.withOneF = append(idx.withOneF, Employee{ID: p.ID, FullName: p.FullName})
		}
	}
	sheet := func(name, oneF, login string) CPSSheet {
		return CPSSheet{Fields: map[string]string{"ФИО": name, "1F ID": oneF, "Логин": login}}
	}
	cases := []struct {
		name      string
		s         CPSSheet
		want      uuid.UUID
		by, looks string
	}{
		{"1F ID wins", sheet("кто угодно", "101", ""), alpha.ID, "1F ID", ""},
		{"1F ID and login agree", sheet("", "102", "M.Rustamovna"), beta.ID, "1F ID", ""},
		{"login when no 1F ID", sheet("", "", "g.akbarovna"), solo.ID, "логин", ""},
		{"login to a likely twin", sheet("", "", "f.karimov"), twin.ID, "логин", alpha.FullName},
		{"name as the last resort", sheet("Саидова Мадина Рустамовна", "999", "nobody"), beta.ID, "ФИО", ""},
		{"1F ID and login disagree", sheet("", "101", "m.rustamovna"), uuid.Nil, "", ""},
		{"nothing matches", sheet("Нематов Шухрат", "", ""), uuid.Nil, "", ""},
	}
	for _, c := range cases {
		out := CPSOutcome{FullName: c.s.Fields["ФИО"]}
		ok := idx.resolve(c.s, &out)
		if ok != (c.want != uuid.Nil) || out.UserID != c.want || out.MatchedBy != c.by || out.LooksLike != c.looks {
			t.Errorf("%s: ok=%v user=%v by=%q looks=%q problem=%q", c.name, ok, out.UserID == c.want, out.MatchedBy, out.LooksLike, out.Problem)
		}
	}
}
