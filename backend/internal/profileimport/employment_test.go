package profileimport

import (
	"testing"
	"time"
)

type row struct{ company, position string }

func rowsOf(es []Employment) []row {
	out := make([]row, len(es))
	for i, e := range es {
		out[i] = row{e.Company, e.Position}
	}
	return out
}

func assertRows(t *testing.T, in string, want ...row) []Employment {
	t.Helper()
	got := ParseEmployment(in)
	if len(got) != len(want) {
		t.Fatalf("ParseEmployment(%q):\n got %d rows %v\nwant %d rows %v", in, len(got), rowsOf(got), len(want), want)
	}
	for i := range want {
		if got[i].Company != want[i].company || got[i].Position != want[i].position {
			t.Errorf("row %d = {%q, %q}, want {%q, %q}", i, got[i].Company, got[i].Position, want[i].company, want[i].position)
		}
	}
	return got
}

// The shapes below are the ones found in the questionnaire export; the names
// are invented. Each place of work must come out as its own row (ДЧР,
// 01.12.2026) — before, an answer written one employer per line arrived with
// its line breaks collapsed and became one row.

func TestEmploymentOnePerLineWithIntro(t *testing.T) {
	assertRows(t, "До перехода в ЗАО «КОИНОТИ НАВ» я работал в следующих организациях:\n\n"+
		"ООО «Альфа Аутсорсинг» - ведущий бухгалтер.\n"+
		"Филиал «Бета Гидро» - главный бухгалтер.\n"+
		"ООО «Гамма» (Accounting Services) - менеджер по проектам.",
		row{"ООО «Альфа Аутсорсинг»", "ведущий бухгалтер"},
		row{"Филиал «Бета Гидро»", "главный бухгалтер"},
		row{"ООО «Гамма» (Accounting Services)", "менеджер по проектам"},
	)
}

func TestEmploymentNumberedList(t *testing.T) {
	assertRows(t, "1. Хаб Совершенства - Проектный Менеджер\n2. Зентист - Дата аналитик\n3. Илмхона - Преподаватель",
		row{"Хаб Совершенства", "Проектный Менеджер"},
		row{"Зентист", "Дата аналитик"},
		row{"Илмхона", "Преподаватель"},
	)
	// One line, numbered inline; "дар" is Tajik for "at".
	assertRows(t, "1. Мудири шуъба дар ДДОТ 2. Мудири шуъба дар АМИТ, 3. Котиби масъул дар БТ",
		row{"ДДОТ", "Мудири шуъба"},
		row{"АМИТ", "Мудири шуъба"},
		row{"БТ", "Котиби масъул"},
	)
}

func TestEmploymentYearsInFront(t *testing.T) {
	got := assertRows(t, "от 2004 по 2011 -ООО Мебель (салон Уют), Ведущий Мэнеджер по продажам\n"+
		"2012 - 2016 ООО Стилла - Финансовый менеджер\n"+
		"2026 Глава разработки ПО (Азал Телеком)\n"+
		"10.2018-10.2019-Младший специалист по ИТ ЗАО “Банк Доступ”",
		row{"ООО Мебель (салон Уют)", "Ведущий Мэнеджер по продажам"},
		row{"ООО Стилла", "Финансовый менеджер"},
		row{"Азал Телеком", "Глава разработки ПО"},
		row{"ЗАО “Банк Доступ”", "Младший специалист по ИТ"},
	)
	// A bare year span is kept as text, not turned into a fake 1 January.
	if got[1].Description != "2012–2016" || got[1].StartedOn != nil {
		t.Errorf("years: description %q, started %v", got[1].Description, got[1].StartedOn)
	}
	if got[3].Description != "10.2018–10.2019" {
		t.Errorf("month.year span: %q", got[3].Description)
	}
}

func TestEmploymentDatesAndNotesOnTheirOwnLines(t *testing.T) {
	got := assertRows(t, "ООО «Мобиком» — Специалист по контролю качества\n"+
		"(Работал на проекте для мобильного оператора)\n"+
		"17 января 2011 г. – 17 апреля 2012 г.\n\n"+
		"ООО «Трейд Сервис» — Менеджер по контролю проектов\n"+
		"17 мая 2012 г. – 20 июня 2016 г.",
		row{"ООО «Мобиком»", "Специалист по контролю качества"},
		row{"ООО «Трейд Сервис»", "Менеджер по контролю проектов"},
	)
	want := time.Date(2011, time.January, 17, 0, 0, 0, 0, time.UTC)
	if got[0].StartedOn == nil || !got[0].StartedOn.Equal(want) {
		t.Errorf("started = %v, want %v", got[0].StartedOn, want)
	}
	if got[1].EndedOn == nil || got[1].EndedOn.Format("2006-01-02") != "2016-06-20" {
		t.Errorf("ended = %v", got[1].EndedOn)
	}
	if got[0].Description != "Работал на проекте для мобильного оператора" {
		t.Errorf("note = %q", got[0].Description)
	}
}

func TestEmploymentLabels(t *testing.T) {
	assertRows(t, "Компания: Электронный билет\nДолжность: Менеджер по продаже авиабилетов",
		row{"Электронный билет", "Менеджер по продаже авиабилетов"})
	assertRows(t, "Двери Профиль (Россия) Позиция: Продавец консультант\nМаззали (Таджикистан)\nПозицияи: Бариста",
		row{"Двери Профиль (Россия)", "Продавец консультант"},
		row{"Маззали (Таджикистан)", "Бариста"},
	)
}

func TestEmploymentCompanyThenItsPositions(t *testing.T) {
	assertRows(t, "ООО \"Маркази Ахборот\"\n1.Специалист по обработке заявок\n2. Главный специалист",
		row{`ООО "Маркази Ахборот"`, "Специалист по обработке заявок"},
		row{`ООО "Маркази Ахборот"`, "Главный специалист"},
	)
	assertRows(t, "1.Национальный центр законодательства:\n"+
		"а)ответственный за подготовку кадров; b)ведущий специалист отдела; c)начальник сектора.\n"+
		"2.Центр исследований:\nЗаместитель начальника управления",
		row{"Национальный центр законодательства", "ответственный за подготовку кадров"},
		row{"Национальный центр законодательства", "ведущий специалист отдела"},
		row{"Национальный центр законодательства", "начальник сектора"},
		row{"Центр исследований", "Заместитель начальника управления"},
	)
	assertRows(t, "ООО \"Документ\" Координатор,\nДетская больница №4,\nЗав.складом/кладовщик",
		row{`ООО "Документ"`, "Координатор"},
		row{"Детская больница №4", "Зав.складом/кладовщик"},
	)
}

func TestEmploymentPositionThenCompanies(t *testing.T) {
	assertRows(t, "Финансист (ООО «Омил»);\n"+
		"Главный бухгалтер (ООО «Аудит» (так же ассистент аудитора), ООО «Чарх-1»);\n"+
		"Преподаватель (ТГУК); Координатор / кассир (ОИПБА)",
		row{"ООО «Омил»", "Финансист"},
		row{"ООО «Аудит» (так же ассистент аудитора)", "Главный бухгалтер"},
		row{"ООО «Чарх-1»", "Главный бухгалтер"},
		row{"ТГУК", "Преподаватель"},
		row{"ОИПБА", "Координатор / кассир"},
	)
}

func TestEmploymentSeparatorsPeopleTyped(t *testing.T) {
	// a run of dashes, a dash glued to a closing quote, an em dash with a
	// space on one side, a hyphen followed by a space, and " > ".
	assertRows(t, "Банк \"Хумо\" ---- ГО, \"Отдел рисков\", риск-менеджер\nФинка ----- ГО, волонтер",
		row{`Банк "Хумо"`, `ГО, "Отдел рисков", риск-менеджер`},
		row{"Финка", "ГО, волонтер"},
	)
	assertRows(t, "ОО”Равзана”-Финансовый ассистент; ОАО «Банк Эсхата»-Кредитный эксперт",
		row{"ОО”Равзана”", "Финансовый ассистент"},
		row{"ОАО «Банк Эсхата»", "Кредитный эксперт"},
	)
	assertRows(t, "ООО СО «Мехнат» страховая организация— финансовый директор",
		row{"ООО СО «Мехнат» страховая организация", "финансовый директор"})
	assertRows(t, "Вёрвагфарма- РОП, Ротафарм- РОП/ПМ/РМ",
		row{"Вёрвагфарма", "РОП"}, row{"Ротафарм", "РОП/ПМ/РМ"})
	assertRows(t, "Бабилон > Data Analytics, Тестлио > Testing Lead",
		row{"Бабилон", "Data Analytics"}, row{"Тестлио", "Testing Lead"})
}

func TestEmploymentCommasInsideOneEntry(t *testing.T) {
	// "Company, title" and "Company, city (title)" are one entry each.
	assertRows(t, "Азия Фарм, Таможенный брокер; ООО Эликсир, Таможенный брокер",
		row{"Азия Фарм", "Таможенный брокер"}, row{"ООО Эликсир", "Таможенный брокер"})
	assertRows(t, "ПАО Ростелеком, мастер по обслуживанию абонентов",
		row{"ПАО Ростелеком", "мастер по обслуживанию абонентов"})
	assertRows(t, "Саратан, г.Бишкек, (помощник гл. бухгалтера)\nАнка-Трейдинг, г. Душанбе. (главный ИТ специалист)",
		row{"Саратан, г.Бишкек", "помощник гл. бухгалтера"},
		row{"Анка-Трейдинг, г. Душанбе", "главный ИТ специалист"},
	)
	// In a one-per-line answer a city list stays with its company.
	assertRows(t, "1. Молодежный театр \"Эхо\", ГБАО, Хорог - светооператор\n2. Школа \"Джанет\", Пекин, Китай - видеограф",
		row{`Молодежный театр "Эхо", ГБАО, Хорог`, "светооператор"},
		row{`Школа "Джанет", Пекин, Китай`, "видеограф"},
	)
	// A place in parentheses is not a position.
	assertRows(t, "ООО \"Ватан Авиа\" должность (авиа кассир), Компания \"Супер Фуд\" должность (Оператор Логист)",
		row{`ООО "Ватан Авиа"`, "авиа кассир"},
		row{`Компания "Супер Фуд"`, "Оператор Логист"},
	)
}

func TestEmploymentStraightQuotesDoNotSwallowCommas(t *testing.T) {
	// A straight quote opens and closes; counting it as an opening bracket
	// only kept every later comma "inside" and glued the list together.
	assertRows(t, "Министерство Мелиорации, GIZ, Банк\"ИМОН\", ГТЦ\"ВИТА\"",
		row{"Министерство Мелиорации", ""}, row{"GIZ", ""}, row{`Банк"ИМОН"`, ""}, row{`ГТЦ"ВИТА"`, ""})
}

func TestEmploymentFirstJobNarrativeIsNotAnEmployer(t *testing.T) {
	in := "До трудоустройства в ЗАО «КОИНОТИ НАВ» официального опыта работы в других компаниях не имел. " +
		"ЗАО «КОИНОТИ НАВ» является моим первым местом работы, где я получил профессиональный опыт."
	if got := ParseEmployment(in); len(got) != 0 {
		t.Errorf("first-job narrative produced rows: %v", rowsOf(got))
	}
}

func TestEmploymentMultiLineProseStaysWhole(t *testing.T) {
	in := "До работы в ЗАО «КОИНОТИ НАВ» я работала проектным менеджером в компании YALLA, где занималась " +
		"операционным управлением, аналитикой и оптимизацией процессов.\n\n" +
		"Ранее я работала кассиром-администратором в Play Smart, администратором в American Preschool."
	got := ParseEmployment(in)
	if len(got) != 1 || got[0].Description != in {
		t.Fatalf("prose must stay one row with the full text, got %v", rowsOf(got))
	}
}
