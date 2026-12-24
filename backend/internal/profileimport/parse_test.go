package profileimport

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestHighestCEFR(t *testing.T) {
	tests := []struct{ in, want string }{
		{"B1", "B1"},
		// Cyrillic А in the source — the whole reason this normalisation exists.
		{"А1", "A1"},
		{"А2", "A2"},
		// Checkbox grid: several levels ticked for one language, highest wins.
		{"А1, А2, B1", "B1"},
		{"А1, А2, B1, B2, C1, C2", "C2"},
		{"C1, B2", "C1"},
		{"", ""},
		{"не владею", ""},
	}
	for _, tt := range tests {
		if got := HighestCEFR(tt.in); got != tt.want {
			t.Errorf("HighestCEFR(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestSplitOptionsRespectsParentheses(t *testing.T) {
	// Real answer: the commas inside the parenthetical must not split it.
	in := "Барки Точик (Электромонтер), ЦУПЭС (Центр управления проектами, в секторе) ( вед.специалист)"
	got := SplitOptions(in)
	if len(got) != 2 {
		t.Fatalf("expected 2 fragments, got %d: %#v", len(got), got)
	}
	if got[0] != "Барки Точик (Электромонтер)" {
		t.Errorf("first fragment = %q", got[0])
	}
}

func TestSplitOptionsMultiSelect(t *testing.T) {
	got := SplitOptions("Высшее, Магистратура")
	if len(got) != 2 || got[0] != "Высшее" || got[1] != "Магистратура" {
		t.Errorf("got %#v", got)
	}
}

func TestParseEmployment(t *testing.T) {
	t.Run("no prior experience yields no rows", func(t *testing.T) {
		for _, s := range []string{
			"Нигде", "Не работал", "не работала", "нигде не работал",
			"Первое место работы", "Это мое первое место работы",
			"Я вообще не работал", "Не работал в других компаниях", "-", "0",
			"Никаких", "в никаких", "некого", "был студентом", "ХХ", "специалист",
			`Работал в ЗАО "КОИНОТИ НАВ"`, `ЗАО " КОИНОТИ НАВ" мое первое рабочее место`,
			"С этого места началась моя карьера.",
			"Первой компанией, в которой я начал работать, стало ЗАО «Koinoti Nav».",
			"После окончания университета начал свою карьеру в ЗАО «КОИНОТИ НАВ». До этого нигде не работал.",
			"рудовая деятельность ранее не осуществлялась",
		} {
			if got := ParseEmployment(s); len(got) != 0 {
				t.Errorf("ParseEmployment(%q) = %#v, want none", s, got)
			}
		}
	})

	t.Run("a career that started elsewhere is experience", func(t *testing.T) {
		for _, s := range []string{
			"Начал свою карьеру в ООО «Таком» специалистом поддержки",
			"Первой компанией, в которой я начал работать, стал Алиф Банк",
		} {
			if got := ParseEmployment(s); len(got) == 0 {
				t.Errorf("ParseEmployment(%q) gave no rows", s)
			}
		}
	})

	t.Run("company - position list", func(t *testing.T) {
		got := ParseEmployment(
			"Thefiftyfive Group - Ведущий специалист разработки, Technohub Dushanbe - главный ментор")
		if len(got) != 2 {
			t.Fatalf("want 2 rows, got %d: %#v", len(got), got)
		}
		if got[0].Company != "Thefiftyfive Group" || got[0].Position != "Ведущий специалист разработки" {
			t.Errorf("row 0 = %+v", got[0])
		}
		if got[1].Company != "Technohub Dushanbe" {
			t.Errorf("row 1 = %+v", got[1])
		}
	})

	t.Run("extra dashes stay in the position", func(t *testing.T) {
		got := ParseEmployment("Opulence Group - айти специалист - специалист по разработке")
		if len(got) != 1 {
			t.Fatalf("want 1 row, got %#v", got)
		}
		if got[0].Company != "Opulence Group" {
			t.Errorf("company = %q", got[0].Company)
		}
		if got[0].Position != "айти специалист - специалист по разработке" {
			t.Errorf("position = %q", got[0].Position)
		}
	})

	t.Run("hyphenated company name is not split", func(t *testing.T) {
		got := ParseEmployment("Тревел-Групп")
		if len(got) != 1 || got[0].Company != "Тревел-Групп" {
			t.Errorf("got %#v", got)
		}
	})

	t.Run("parenthesised position", func(t *testing.T) {
		got := ParseEmployment("Барки Точик (Электромонтер)")
		if len(got) != 1 || got[0].Company != "Барки Точик" || got[0].Position != "Электромонтер" {
			t.Errorf("got %#v", got)
		}
	})

	t.Run("unparseable narrative becomes one row and keeps its text", func(t *testing.T) {
		in := "во всех указанных компаниях (Озон курс, Яндекс, Скриникс стартап и Коиноти Нав ДИТ) в качестве Go разработчик"
		got := ParseEmployment(in)
		if len(got) != 1 {
			t.Fatalf("want 1 row (commas are inside parens), got %d: %#v", len(got), got)
		}
		if got[0].Raw != in {
			t.Errorf("raw not preserved: %q", got[0].Raw)
		}
	})

	t.Run("long text mentioning не работал is kept", func(t *testing.T) {
		in := "ООО «HLB Таджикистан Аутсорсинг» - ведущий бухгалтер, ранее не работал по специальности"
		if got := ParseEmployment(in); len(got) == 0 {
			t.Error("a long answer must not be discarded as 'no experience'")
		}
	})
}

func TestCertificateURLs(t *testing.T) {
	got := CertificateURLs(
		"https://drive.google.com/open?id=1dbmBOM, https://drive.google.com/open?id=14maMzY")
	if len(got) != 2 {
		t.Fatalf("want 2 urls, got %#v", got)
	}
	if got[0] != "https://drive.google.com/open?id=1dbmBOM" {
		t.Errorf("trailing comma not trimmed: %q", got[0])
	}
}

func TestIsBlankAnswer(t *testing.T) {
	for _, s := range []string{"", "нет", "Нет", "-", "—", "Нет информации", "0"} {
		if !IsBlankAnswer(s) {
			t.Errorf("IsBlankAnswer(%q) = false, want true", s)
		}
	}
	for _, s := range []string{"Разработка ПО", "нет времени на обучение"} {
		if IsBlankAnswer(s) {
			t.Errorf("IsBlankAnswer(%q) = true, want false", s)
		}
	}
}

// --- matching -------------------------------------------------------------

func emp(name string) Employee { return Employee{ID: uuid.New(), FullName: name} }

func TestMatchName(t *testing.T) {
	staff := []Employee{
		emp("Махкамов Акрамджон Шамсиддинович"),
		emp("Адамян Тигран Суренович"),
		emp("Турсунова Шахноза Нурбахтовна"),
		emp("Ёдгоров Фирдавс Имомович"),
	}

	t.Run("exact", func(t *testing.T) {
		m := MatchName("Махкамов Акрамджон Шамсиддинович", staff)
		if m.Status != MatchExact {
			t.Fatalf("status = %s (score %.3f)", m.Status, m.Score)
		}
		if m.UserID != staff[0].ID {
			t.Error("matched the wrong person")
		}
	})

	t.Run("missing patronymic is PARTIAL, not lost", func(t *testing.T) {
		m := MatchName("Адамян Тигран", staff)
		if m.Status != MatchPartial {
			t.Fatalf("status = %s (score %.3f)", m.Status, m.Score)
		}
		if m.UserID != staff[1].ID {
			t.Error("matched the wrong person")
		}
	})

	t.Run("ё is folded to е", func(t *testing.T) {
		if m := MatchName("Едгоров Фирдавс Имомович", staff); m.Status == MatchUnresolved {
			t.Errorf("ё/е drift should still match, got %s (%.3f)", m.Status, m.Score)
		}
	})

	t.Run("transliteration drift still matches", func(t *testing.T) {
		m := MatchName("Турсунова Шахноза Нурбактовна", staff) // note: вак vs вах
		if m.Status == MatchUnresolved {
			t.Errorf("expected a match, got %s (%.3f)", m.Status, m.Score)
		}
	})

	t.Run("unknown person is unresolved", func(t *testing.T) {
		if m := MatchName("Петров Пётр Петрович", staff); m.Status != MatchUnresolved {
			t.Errorf("status = %s (%.3f) — must not guess", m.Status, m.Score)
		}
	})

	t.Run("same-name trap refuses rather than guessing", func(t *testing.T) {
		twins := []Employee{
			emp("Холиков Далер Сафаралиевич"),
			emp("Холиков Далер Юнусович"),
		}
		m := MatchName("Холиков Далер", twins)
		if m.Status != MatchUnresolved {
			t.Fatalf("two equally-good candidates must be UNRESOLVED, got %s -> %s",
				m.Status, m.UserID)
		}
		if len(m.Candidates) < 2 {
			t.Error("unresolved rows should report their candidates for review")
		}
	})

	t.Run("word order does not matter", func(t *testing.T) {
		if m := MatchName("Акрамджон Махкамов Шамсиддинович", staff); m.Status == MatchUnresolved {
			t.Errorf("token alignment should be order-independent, got %s", m.Status)
		}
	})
}

func TestMatchNameHomoglyphsAndTajik(t *testing.T) {
	staff := []Employee{
		emp("Остонаев Садриддин Мирзобекович"),
		emp("Комилжонов Толиб Нуралиевич"),
		emp("Кодыева Парвина Имомкуловна"),
		emp("Абдусамадов Джахонгир Назирхучаевич"),
		emp("Шарипова Камилла Анваровна"),
	}
	tests := []struct {
		name, in, wantMatch string
	}{
		// Latin O typed instead of Cyrillic О — real row 14 of the export.
		{"latin O homoglyph", "Oстонаев Садриддин Мирзобекович", "Остонаев Садриддин Мирзобекович"},
		// Tajik Қ plus a vowel difference in the given name.
		{"tajik Қ", "Қомилжонов Талиб Нуралиевич", "Комилжонов Толиб Нуралиевич"},
		// Tajik Ҷ against a Russian-spelled surname.
		{"tajik Ҷ", "Кодҷева Парвина Имомкуловна", "Кодыева Парвина Имомкуловна"},
		// Patronymic transliteration drift with an otherwise obvious match.
		{"patronymic drift", "Абдусамадов Джахонгир Назихуджаевич", "Абдусамадов Джахонгир Назирхучаевич"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := MatchName(tt.in, staff)
			if m.Status == MatchUnresolved {
				t.Fatalf("unresolved (top %.3f); expected %q", m.Score, tt.wantMatch)
			}
			var got string
			for _, e := range staff {
				if e.ID == m.UserID {
					got = e.FullName
				}
			}
			if got != tt.wantMatch {
				t.Errorf("matched %q, want %q", got, tt.wantMatch)
			}
		})
	}

	t.Run("folding must not merge genuinely different people", func(t *testing.T) {
		if m := MatchName("Шарипова Дилором Анваровна", staff); m.Status != MatchUnresolved {
			var got string
			for _, e := range staff {
				if e.ID == m.UserID {
					got = e.FullName
				}
			}
			// Дилором vs Камилла is a different given name — must not match.
			if got == "Шарипова Камилла Анваровна" {
				t.Errorf("matched a different person: %q (%.3f)", got, m.Score)
			}
		}
	})
}

func TestParseEmploymentProse(t *testing.T) {
	// Real answer from the export. Splitting this on commas produced seven rows
	// of sentence fragments ("где занималась операционным управлением"), which
	// are not employers.
	in := "До работы в ЗАО «КОИНОТИ НАВ» я работала проектным менеджером в компании YALLA.TJ, " +
		"где занималась операционным управлением, аналитикой и оптимизацией процессов, " +
		"представляла проект в акселерационных программах, а также участвовала в найме и обучении сотрудников."
	got := ParseEmployment(in)
	if len(got) != 1 {
		t.Fatalf("prose must stay one row, got %d:\n%#v", len(got), got)
	}
	if got[0].Description != in {
		t.Error("full text must be preserved in Description")
	}
	if got[0].Raw != in {
		t.Error("full text must be preserved in Raw")
	}

	// A genuine list must still split.
	list := "Группа компаний Вавилон, Глобальный ИТ Дистрибьютер МУК Таджикистан, ИТ Интегратор Сомон ИТ"
	if got := ParseEmployment(list); len(got) != 3 {
		t.Errorf("a capitalised list must split into 3, got %d: %#v", len(got), got)
	}
}

// Overrides are keyed on NormalizedKey(form name), so every entry must be
// reachable from the exact string the questionnaire contains.
func TestNameOverridesAreReachable(t *testing.T) {
	formNames := map[string]string{
		"Сафозода Сурайё Рустамчон":      "Сафозода Сурайёи Рустамджон",
		"Начимов Нематулло":              "Наджимов Нематулло Сайфуллоевич",
		"Собиров Акмал Шокирович":        "Собиров Акмалчон Шокирович",
		"Убайдулзода Хайрулло Абдурахим": "Убайдулзода Хайрулоджон Абдурахим",
		"Зарипова Ульвия Хуршедовна":     "Зарипова Бибиулвия Хуршедовна",
		"Рустамзод Парвиз Садруло":       "Рустамов Парвиз Садрулоевич",
	}
	raw, err := json.Marshal(formNames)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "names.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	overrides, err := LoadNameOverrides(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(overrides) != len(formNames) {
		t.Fatalf("loaded %d overrides, want %d", len(overrides), len(formNames))
	}
	for formName, wantEmployee := range formNames {
		got, ok := overrides[NormalizedKey(formName)]
		if !ok {
			t.Errorf("no override reachable for %q (key %q)", formName, NormalizedKey(formName))
			continue
		}
		if got != wantEmployee {
			t.Errorf("%q -> %q, want %q", formName, got, wantEmployee)
		}
	}

	// The override must resolve against an employee record.
	staff := []Employee{emp("Сафозода Сурайёи Рустамджон"), emp("Давлатзода Хайрулло Лутфулло")}
	if _, ok := FindByFullName(staff, "Сафозода Сурайёи Рустамджон"); !ok {
		t.Error("FindByFullName failed on an exact employee name")
	}

	// 1F respelled two reviewed people after the override was written; the
	// override must still find them.
	respelt := []Employee{emp("Собиров Акмалджон Шокирович"), emp("Убайдулзода Хайруллоджон Абдурахим"),
		emp("Давлатзода Хайрулло Лутфулло")}
	for _, form := range []string{"Собиров Акмал Шокирович", "Убайдулзода Хайрулло Абдурахим"} {
		id, ok := resolveOverride(respelt, overrides[NormalizedKey(form)])
		if !ok {
			t.Errorf("override for %q lost after 1F respelled the name", form)
			continue
		}
		var got string
		for _, e := range respelt {
			if e.ID == id {
				got = e.FullName
			}
		}
		if !strings.HasPrefix(got, strings.Fields(form)[0]) {
			t.Errorf("override for %q resolved to %q", form, got)
		}
	}

	// The collision the threshold exists to catch must stay unmatched.
	if _, ok := overrides[NormalizedKey("Давлатов Лутфулло")]; ok {
		t.Error("Давлатов Лутфулло must NOT be overridden — different person from Давлатзода")
	}
}

// The department alias keys are normalizeDept() output; a typo would silently
// fall through to the name lookup and leave a created employee unplaced.
func TestFormDeptAliasKeys(t *testing.T) {
	forForm := map[string]string{
		"Департамент Закупа и Логистики":       "ДЗЛ",
		"Бухгалтерско-Юридический Департамент": "БЮД",
	}
	if len(formDeptAliases) != len(forForm) {
		t.Fatalf("alias map has %d entries, test covers %d", len(formDeptAliases), len(forForm))
	}
	for answer, wantCode := range forForm {
		got, ok := formDeptAliases[normalizeDept(answer)]
		if !ok {
			t.Errorf("no alias reachable for %q (key %q)", answer, normalizeDept(answer))
			continue
		}
		if got != wantCode {
			t.Errorf("%q -> %q, want %q", answer, got, wantCode)
		}
	}
	// The options that match a department name directly must NOT be aliased —
	// an alias there would mask a rename.
	for _, direct := range []string{
		"Департамент Информационных Технологий", "Финансово-Экономический Департамент",
		"Департамент Человеческих Ресурсов", "Департамент Фармацевтической Промоции",
		"Административно-Хозяйственный Департамент",
	} {
		if _, ok := formDeptAliases[normalizeDept(direct)]; ok {
			t.Errorf("%q should resolve by name, not by alias", direct)
		}
	}
	// Hyphen/space folding must agree with the 1F integration's normaliser.
	if normalizeDept("Финансово-Экономический  Департамент") != "финансово экономический департамент" {
		t.Errorf("normalizeDept folding is wrong: %q", normalizeDept("Финансово-Экономический  Департамент"))
	}
}

// The roster gate must be more suspicious than the matcher: a false "1F has
// them" costs one review, a false "1F lacks them" costs a permanent duplicate.
func TestOneFRosterIsDeliberatelySuspicious(t *testing.T) {
	roster := &OneFRoster{names: []string{
		"Рустамов Парвиз Садрулоевич",
		"Давлатзода Хайрулло Лутфулло",
		"Шарипов Али Каримджонович",
		"Сухроб Шарифи",
	}}

	// Near-misses the matcher refuses must still count as "present in 1F",
	// so they are held for review rather than created as duplicates.
	for _, name := range []string{"Рустамзод Парвиз Садруло", "Давлатов Лутфулло"} {
		if got, ok := roster.Contains(name); !ok {
			t.Errorf("%q must be treated as possibly present in 1F, got absent", name)
		} else if got == "" {
			t.Errorf("%q matched but reported no 1F spelling", name)
		}
	}

	// Genuinely absent people must remain creatable.
	for _, name := range []string{
		"Гафуров Сухроб Шодмуродович", "Рустам Шарипов Далерович",
		"Джурабекова Манижа Тохиржоновна", "Рашиди Идрис",
	} {
		if got, ok := roster.Contains(name); ok {
			t.Errorf("%q should be absent from this roster, but matched %q", name, got)
		}
	}

	if rosterSuspicionThreshold >= FuzzyThreshold {
		t.Errorf("roster gate (%.2f) must be looser than the matcher (%.2f)",
			rosterSuspicionThreshold, FuzzyThreshold)
	}
}
