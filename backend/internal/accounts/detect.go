// Package accounts finds and merges duplicate employee cards.
//
// A duplicate is one person with two cards: the one the 1F sync keeps (it
// carries a 1F UserID), and one made outside 1F — by the questionnaire
// import, or by hand — before 1F knew the person, or under a misspelt name
// («Далерзода Аврангзеб» from the questionnaire, «Далерзода Авранзеб» in 1F).
// The 1F card survives: 1F is the master for who works here and under what
// name. Everything the other card holds moves onto it, the merge is written
// into the surviving card's history, and the duplicate is archived.
package accounts

import (
	"fmt"
	"strings"

	"github.com/google/uuid"

	"hrprogress/internal/profileimport"
)

// Account is a card as detection sees it.
type Account struct {
	ID           uuid.UUID
	FullName     string
	Username     string
	DepartmentID *uuid.UUID
	Department   string // code, for messages
	Phone        string // normalised, see NormalizePhone; "" when unknown
	OneFUserID   *int64
	IsAdmin      bool // holds HR_ADMIN
}

// Basis says why two cards were judged to be one person.
type Basis string

const (
	BasisPhone Basis = "phone" // the same phone number
	BasisName  Basis = "name"  // near-identical name in the same department
)

// Pair is a duplicate and the 1F card it merges into.
type Pair struct {
	Dup, Keep Account
	Basis     Basis
	Score     float64 // name similarity, for BasisName
}

// Suspect is a card that looks duplicated but was not merged, because the
// evidence was not enough to act on alone. It needs a human.
type Suspect struct {
	Dup    Account
	Reason string
}

// NormalizePhone reduces a phone number to its last nine digits — the
// national number in Tajikistan — so "+992 93 123-45-67", "992931234567" and
// "931234567" agree. Too short a number, or a placeholder of one repeated
// digit, is no evidence of anything and comes back "".
func NormalizePhone(raw string) string {
	var b strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	d := b.String()
	if len(d) < 9 {
		return ""
	}
	d = d[len(d)-9:]
	if strings.Count(d, d[:1]) == len(d) {
		return ""
	}
	return d
}

// FindDuplicates pairs cards without a 1F ID (orphans) with 1F cards (keepers):
//
//  1. Same phone number → one person, whatever the spelling of the name. The
//     number must belong to exactly one 1F card and one orphan: a shared
//     office line proves nothing.
//  2. With no phone to compare: the name matches under the questionnaire
//     matcher's rules (≥0.90, surname and given name both agree, no close
//     runner-up) among the 1F cards of the orphan's own department.
//
// A 1F card that two orphans point at, an orphan holding HR_ADMIN, and a name
// match in a different department are reported as suspects, never merged.
func FindDuplicates(orphans, keepers []Account) (pairs []Pair, suspects []Suspect) {
	keepersByPhone := map[string][]Account{}
	for _, k := range keepers {
		if k.Phone != "" {
			keepersByPhone[k.Phone] = append(keepersByPhone[k.Phone], k)
		}
	}
	orphansByPhone := map[string]int{}
	for _, o := range orphans {
		if o.Phone != "" {
			orphansByPhone[o.Phone]++
		}
	}
	all := make([]profileimport.Employee, 0, len(keepers))
	byDept := map[uuid.UUID][]profileimport.Employee{}
	keeperByID := map[uuid.UUID]Account{}
	for _, k := range keepers {
		e := profileimport.Employee{ID: k.ID, FullName: k.FullName}
		all = append(all, e)
		if k.DepartmentID != nil {
			byDept[*k.DepartmentID] = append(byDept[*k.DepartmentID], e)
		}
		keeperByID[k.ID] = k
	}

	var found []Pair
	for _, o := range orphans {
		p, why := matchOne(o, keepersByPhone, orphansByPhone, all, byDept, keeperByID)
		switch {
		case why != "":
			suspects = append(suspects, Suspect{Dup: o, Reason: why})
		case p != nil && o.IsAdmin:
			suspects = append(suspects, Suspect{Dup: o, Reason: fmt.Sprintf(
				"похоже на «%s» (1Ф), но у этой учётной записи роль HR_ADMIN — объединять вручную", p.Keep.FullName)})
		case p != nil:
			found = append(found, *p)
		}
	}

	// Two orphans claiming one 1F card: at most one of them is right.
	claims := map[uuid.UUID]int{}
	for _, p := range found {
		claims[p.Keep.ID]++
	}
	for _, p := range found {
		if claims[p.Keep.ID] > 1 {
			suspects = append(suspects, Suspect{Dup: p.Dup, Reason: fmt.Sprintf(
				"на карточку «%s» (1Ф) указывают несколько учётных записей — объединять вручную", p.Keep.FullName)})
			continue
		}
		pairs = append(pairs, p)
	}
	return pairs, suspects
}

func matchOne(o Account, keepersByPhone map[string][]Account, orphansByPhone map[string]int,
	all []profileimport.Employee, byDept map[uuid.UUID][]profileimport.Employee,
	keeperByID map[uuid.UUID]Account) (*Pair, string) {

	if o.Phone != "" {
		switch ks := keepersByPhone[o.Phone]; {
		case len(ks) == 1 && orphansByPhone[o.Phone] == 1:
			return &Pair{Dup: o, Keep: ks[0], Basis: BasisPhone}, ""
		case len(ks) > 1 || (len(ks) == 1 && orphansByPhone[o.Phone] > 1):
			return nil, "этот номер телефона указан у нескольких сотрудников — по нему не объединить"
		}
	}

	if o.DepartmentID != nil {
		if m := profileimport.MatchName(o.FullName, byDept[*o.DepartmentID]); matched(m) {
			return &Pair{Dup: o, Keep: keeperByID[m.UserID], Basis: BasisName, Score: m.Score}, ""
		}
	}
	// The same name elsewhere in the holding: maybe a transfer the card never
	// caught up with, maybe a namesake. Not enough to merge on.
	if m := profileimport.MatchName(o.FullName, all); matched(m) {
		k := keeperByID[m.UserID]
		return nil, fmt.Sprintf("похоже на «%s» (1Ф, %s), но департамент другой — проверьте вручную",
			k.FullName, orDash(k.Department))
	}
	return nil, ""
}

func matched(m profileimport.Match) bool {
	switch m.Status {
	case profileimport.MatchExact, profileimport.MatchPartial, profileimport.MatchFuzzy:
		return true
	}
	return false
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}
