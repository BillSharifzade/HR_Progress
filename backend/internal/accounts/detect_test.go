package accounts

import (
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestNormalizePhone(t *testing.T) {
	for in, want := range map[string]string{
		"+992 93 123-45-67": "931234567",
		"992931234567":      "931234567",
		"931234567":         "931234567",
		"(93) 123 45 67":    "931234567",
		"12345":             "",
		"999999999999":      "", // a placeholder, not a number
		"":                  "",
	} {
		if got := NormalizePhone(in); got != want {
			t.Errorf("NormalizePhone(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFindDuplicates(t *testing.T) {
	fin, it := uuid.New(), uuid.New()
	n := int64(0)
	keeper := func(name string, dept uuid.UUID, phone string) Account {
		n++
		id := n
		return Account{ID: uuid.New(), FullName: name, DepartmentID: &dept, Department: "ДПТ", Phone: NormalizePhone(phone), OneFUserID: &id}
	}
	orphan := func(name string, dept *uuid.UUID, phone string) Account {
		return Account{ID: uuid.New(), FullName: name, Username: "u" + name[:4], DepartmentID: dept, Phone: NormalizePhone(phone)}
	}

	karimov := keeper("Каримов Фарход Олимович", fin, "")
	saidova := keeper("Саидова Мадина Рустамовна", fin, "+992 93 111 22 33")
	nazarov := keeper("Назаров Бехруз Шарифович", it, "")
	// Two 1F cards sharing an office line.
	sharedA := keeper("Расулов Тимур Азизович", it, "+992 44 600 00 01")
	sharedB := keeper("Юсупова Лола Бахтиёровна", it, "+992 44 600 00 01")
	hakimov := keeper("Хакимов Джамшед Рустамович", fin, "")
	keepers := []Account{karimov, saidova, nazarov, sharedA, sharedB, hakimov}

	cases := []struct {
		name   string
		o      Account
		keep   *Account
		basis  Basis
		reason string // substring of the suspect reason; "" = not a suspect
	}{
		{"same phone, different spelling and no department", orphan("Саидова Мадина", nil, "931112233"), &saidova, BasisPhone, ""},
		{"misspelt name in the same department", orphan("Каримов Фархад Олимович", &fin, ""), &karimov, BasisName, ""},
		{"same name, other department", orphan("Назаров Бехруз Шарифович", &fin, ""), nil, "", "департамент другой"},
		{"shared office number proves nothing", orphan("Каримова Нигина", &it, "446000001"), nil, "", "нескольких сотрудников"},
		{"a stranger", orphan("Олимов Сухроб Рахимович", &fin, ""), nil, "", ""},
	}
	for _, c := range cases {
		pairs, suspects := FindDuplicates([]Account{c.o}, keepers)
		switch {
		case c.keep != nil:
			if len(pairs) != 1 || pairs[0].Keep.ID != c.keep.ID || pairs[0].Basis != c.basis {
				t.Errorf("%s: pairs = %+v, suspects = %+v", c.name, pairs, suspects)
			}
		case c.reason != "":
			if len(pairs) != 0 || len(suspects) != 1 || !strings.Contains(suspects[0].Reason, c.reason) {
				t.Errorf("%s: pairs = %+v, suspects = %+v", c.name, pairs, suspects)
			}
		default:
			if len(pairs)+len(suspects) != 0 {
				t.Errorf("%s: pairs = %+v, suspects = %+v", c.name, pairs, suspects)
			}
		}
	}

	// Two cards pointing at one 1F card: neither is merged.
	a := orphan("Хакимов Джамшед Рустамович", &fin, "")
	b := orphan("Хакимов Джамшед", &fin, "")
	pairs, suspects := FindDuplicates([]Account{a, b}, keepers)
	if len(pairs) != 0 || len(suspects) != 2 {
		t.Errorf("double claim: pairs = %d, suspects = %d", len(pairs), len(suspects))
	}

	// An HR_ADMIN account is never merged away automatically.
	admin := orphan("Каримов Фарход Олимович", &fin, "")
	admin.IsAdmin = true
	pairs, suspects = FindDuplicates([]Account{admin}, keepers)
	if len(pairs) != 0 || len(suspects) != 1 || !strings.Contains(suspects[0].Reason, "HR_ADMIN") {
		t.Errorf("admin: pairs = %+v, suspects = %+v", pairs, suspects)
	}
}
