package profileimport

import (
	"testing"
	"time"
)

func TestReviewedDates(t *testing.T) {
	ym := func(y int, m time.Month) time.Time { return time.Date(y, m, 1, 0, 0, 0, 0, time.UTC) }
	cases := []struct {
		from, to       string
		wantFrom       *time.Time
		wantTo         *time.Time
		wantYear, fail bool
	}{
		{from: "2018-10", to: "2019-10", wantFrom: ptr(ym(2018, 10)), wantTo: ptr(ym(2019, 10))},
		{from: "2012", to: "2016", wantFrom: ptr(ym(2012, 1)), wantTo: ptr(ym(2016, 1)), wantYear: true},
		{from: "2018-01", to: "now", wantFrom: ptr(ym(2018, 1))},
		// A single year is a point, not an open period.
		{from: "2025", wantFrom: ptr(ym(2025, 1)), wantTo: ptr(ym(2025, 1)), wantYear: true},
		{},
		{from: "2012", to: "2016-05", fail: true},    // mixed precision
		{from: "2019-10", to: "2018-10", fail: true}, // backwards
		{to: "now", fail: true},                      // open period without a start
		{from: "10.2018", fail: true},                // wrong layout
	}
	for _, c := range cases {
		d, err := ReviewedEntry{Company: "X", From: c.from, To: c.to}.dates()
		if c.fail {
			if err == nil {
				t.Errorf("%q–%q: want an error", c.from, c.to)
			}
			continue
		}
		if err != nil {
			t.Errorf("%q–%q: %v", c.from, c.to, err)
			continue
		}
		if !sameDay(d.from, c.wantFrom) || !sameDay(d.to, c.wantTo) || d.year != c.wantYear {
			t.Errorf("%q–%q: got %v–%v year=%v", c.from, c.to, d.from, d.to, d.year)
		}
	}
}

func ptr(t time.Time) *time.Time { return &t }

func sameDay(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}
