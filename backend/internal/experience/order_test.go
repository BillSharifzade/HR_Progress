package experience

import (
	"reflect"
	"testing"
	"time"
)

var now = time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)

func ym(y, m int) *time.Time {
	t := time.Date(y, time.Month(m), 1, 0, 0, 0, 0, time.UTC)
	return &t
}

func companies(entries []Entry, order []int) []string {
	out := make([]string, len(order))
	for i, idx := range order {
		out[i] = entries[idx].Company
	}
	return out
}

func TestTextSpan(t *testing.T) {
	m := func(y, mon int) int64 { return int64(y)*12 + int64(mon) - 1 }
	tests := []struct {
		text string
		want span
	}{
		{"10.2018-10.2019-Младший специалист", span{from: m(2018, 10), to: m(2019, 10), known: true}},
		{"от 2004 по 2011 -ООО Альфа", span{from: m(2004, 1), to: m(2011, 12), known: true}},
		{"2012–2016", span{from: m(2012, 1), to: m(2016, 12), known: true}},
		{"2020-н.в. ООО Бета", span{from: m(2020, 1), ongoing: true, known: true}},
		{"17 января 2011 г. – 17 апреля 2012 г.", span{from: m(2011, 1), to: m(2012, 4), known: true}},
		{"январь 2019 — по настоящее время", span{from: m(2019, 1), ongoing: true, known: true}},
		{"Sep 2021 - present", span{from: m(2021, 9), ongoing: true, known: true}},
		{"Курсы права — ongoing", span{ongoing: true, known: true}},
		{"01.03.2015 - 31.08.2017", span{from: m(2015, 3), to: m(2017, 8), known: true}},
		{"2016 - 2012", span{from: m(2012, 1), to: m(2016, 12), known: true}},
		// Not dates.
		{"2ГИС", span{}},
		{"тел. 992201812345", span{}},
		{"English teacher (3 years)", span{}},
		{"Проект АСКУЭ 2", span{}},
		{"основана в 1890", span{}},
	}
	for _, tt := range tests {
		if got := textSpan(tt.text, now); got != tt.want {
			t.Errorf("textSpan(%q) = %+v, want %+v", tt.text, got, tt.want)
		}
	}
}

func TestTitleRank(t *testing.T) {
	tests := []struct {
		company, position string
		want              int
		ok                bool
	}{
		{"Альфа", "Стажёр отдела продаж", 0, true},
		{"Альфа", "Помощник гл. бухгалтера", 1, true},
		{"Альфа", "Ведущий специалист", 3, true},
		{"Альфа", "Зам. директора", 4, true},
		{"Альфа", "Финансовый директор", 5, true},
		{"Альфа", "Senior Audit Assistant", 3, true},
		{"Leader School", "English teacher", 2, true},
		{"Leader School", "", 0, false},
		{"Ассоциация Гамма Нач. управления", "", 4, true},
		{"Бета", "Testing Lead", 3, true},
	}
	for _, tt := range tests {
		got, ok := titleRank(Entry{Company: tt.company, Position: tt.position})
		if got != tt.want || ok != tt.ok {
			t.Errorf("titleRank(%q, %q) = %d,%v want %d,%v", tt.company, tt.position, got, ok, tt.want, tt.ok)
		}
	}
}

func TestOrder(t *testing.T) {
	tests := []struct {
		name       string
		in         []Entry
		fromAnswer bool
		want       []string
		basis      Basis
		reversed   bool
	}{
		{
			name: "written oldest first, year spans in the note",
			in: []Entry{
				{Company: "Альфа", Description: "2004–2011"},
				{Company: "Своё дело", Description: "2006–2012"},
				{Company: "Бета", Description: "2012–2016"},
				{Company: "Гамма", Description: "2016–2018"},
			},
			fromAnswer: true,
			want:       []string{"Гамма", "Бета", "Своё дело", "Альфа"},
			basis:      BasisDates, reversed: true,
		},
		{
			name: "an undated row between dated ones turns round with them",
			in: []Entry{
				{Company: "10.2016-09.2018 Альфа"},
				{Company: "Бета"},
				{Company: "10.2019-10.2021 Гамма"},
			},
			fromAnswer: true,
			want:       []string{"10.2019-10.2021 Гамма", "Бета", "10.2016-09.2018 Альфа"},
			basis:      BasisDates, reversed: true,
		},
		{
			name: "HR-entered dates in no particular order: current jobs first",
			in: []Entry{
				{Company: "А", StartedOn: ym(2026, 1)},
				{Company: "Б", StartedOn: ym(2025, 12)},
				{Company: "В", StartedOn: ym(2025, 6), EndedOn: ym(2026, 1)},
				{Company: "Г", StartedOn: ym(2025, 1), EndedOn: ym(2025, 2)},
				{Company: "Д", StartedOn: ym(2025, 2), EndedOn: ym(2025, 3)},
				{Company: "Е", StartedOn: ym(2023, 6), EndedOn: ym(2023, 8)},
				{Company: "Ж", StartedOn: ym(2020, 6)},
			},
			fromAnswer: true,
			want:       []string{"А", "Б", "Ж", "В", "Д", "Г", "Е"},
			basis:      BasisDates,
		},
		{
			name: "no dates, titles rise along the answer: written oldest first",
			in: []Entry{
				{Company: "Альфа", Position: "стажер"},
				{Company: "Бета", Position: "специалист"},
				{Company: "Гамма"},
				{Company: "Дельта", Position: "ведущий специалист"},
			},
			fromAnswer: true,
			want:       []string{"Дельта", "Гамма", "Бета", "Альфа"},
			basis:      BasisTitles, reversed: true,
		},
		{
			name: "no dates, titles fall: already newest first",
			in: []Entry{
				{Company: "Альфа", Position: "Senior Auditor"},
				{Company: "Бета", Position: "Junior Accountant"},
				{Company: "Гамма", Position: "Program Intern"},
			},
			fromAnswer: true,
			want:       []string{"Альфа", "Бета", "Гамма"},
			basis:      BasisTitles,
		},
		{
			name: "titles up and down: no evidence, kept as written",
			in: []Entry{
				{Company: "Альфа", Position: "специалист"},
				{Company: "Альфа", Position: "главный специалист"},
				{Company: "Альфа", Position: "администратор"},
			},
			fromAnswer: true,
			want:       []string{"Альфа", "Альфа", "Альфа"},
			basis:      BasisAsWritten,
		},
		{
			name: "plain list of companies: kept as written",
			in: []Entry{
				{Company: "Альфа"}, {Company: "Бета"}, {Company: "Гамма"},
			},
			fromAnswer: true,
			want:       []string{"Альфа", "Бета", "Гамма"},
			basis:      BasisAsWritten,
		},
		{
			name: "an ongoing course goes on top",
			in: []Entry{
				{Company: "Альфа", Position: "teacher (1 year)"},
				{Company: "Бета", Position: "курс права — ongoing"},
				{Company: "Гамма", Position: "developer (3 months)"},
			},
			fromAnswer: true,
			want:       []string{"Бета", "Альфа", "Гамма"},
			basis:      BasisAsWritten,
		},
		{
			// An HR edit: the rows are in card order; a new, older, dated
			// row added on top must not turn the whole card round.
			name: "HR adds an older dated row on top",
			in: []Entry{
				{Company: "Новая старая", StartedOn: ym(2010, 1), EndedOn: ym(2012, 1)},
				{Company: "Текущая", StartedOn: ym(2020, 6)},
				{Company: "Без дат"},
				{Company: "Прошлая", StartedOn: ym(2018, 1), EndedOn: ym(2019, 1)},
			},
			fromAnswer: false,
			want:       []string{"Текущая", "Прошлая", "Без дат", "Новая старая"},
			basis:      BasisSorted,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			res := Order(tt.in, tt.fromAnswer, now)
			if got := companies(tt.in, res.Order); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("order = %v, want %v", got, tt.want)
			}
			if res.Basis != tt.basis || res.Reversed != tt.reversed {
				t.Errorf("basis = %s reversed=%v, want %s reversed=%v", res.Basis, res.Reversed, tt.basis, tt.reversed)
			}

			// Sorting the result again, as from an answer, changes nothing.
			again := make([]Entry, len(res.Order))
			for i, idx := range res.Order {
				again[i] = tt.in[idx]
			}
			res2 := Order(again, true, now)
			for i, idx := range res2.Order {
				if idx != i {
					t.Errorf("second pass moved rows: %v (basis %s)", companies(again, res2.Order), res2.Basis)
					break
				}
			}
		})
	}
}
