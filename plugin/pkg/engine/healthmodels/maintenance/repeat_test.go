package maintenance

import (
	"strings"
	"testing"
	"time"
)

func utc(y int, m time.Month, d, h, min int) time.Time {
	return time.Date(y, m, d, h, min, 0, 0, time.UTC)
}

// starts are the first n occurrences' starts at now.
func starts(t *testing.T, r Repeat, now time.Time, n int) []time.Time {
	t.Helper()
	var out []time.Time
	var prev time.Time
	for i := 0; i < n; i++ {
		s, _, ok := r.Next(prev, now)
		if !ok {
			break
		}
		out = append(out, s)
		prev = s
	}
	return out
}

func expect(t *testing.T, got []time.Time, want ...time.Time) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if !got[i].Equal(want[i]) {
			t.Fatalf("occurrence %d: got %v, want %v (all: %v)", i, got[i], want[i], got)
		}
	}
}

// madrid is a rule in Europe/Madrid (UTC+1 in winter, UTC+2 in summer), starting on the 19th of November 2026.
func madrid(r Repeat) Repeat {
	if r.Interval == 0 {
		r.Interval = 1
	}
	if r.At == "" {
		r.At = "02:00"
	}
	if r.Minutes == 0 {
		r.Minutes = 120
	}
	r.Location = "Europe/Madrid"
	if r.StartsOn == "" {
		r.StartsOn = "2026-11-19"
	}
	return r
}

var thu = utc(2026, 11, 19, 21, 0) // Thursday evening, 22:00 in Madrid

func TestEveryNDays(t *testing.T) {
	r := madrid(Repeat{Unit: UnitDay, Interval: 3})
	expect(t, starts(t, r, thu, 3), utc(2026, 11, 22, 1, 0), utc(2026, 11, 25, 1, 0), utc(2026, 11, 28, 1, 0))
	// the running occurrence counts: Thursday 02:00-04:00 started at 01:00Z
	expect(t, starts(t, r, utc(2026, 11, 19, 1, 30), 2), utc(2026, 11, 19, 1, 0), utc(2026, 11, 22, 1, 0))
}

func TestEveryNWeeks(t *testing.T) {
	r := madrid(Repeat{Unit: UnitWeek, Interval: 2, Weekdays: []int{0}})
	expect(t, starts(t, r, thu, 3), utc(2026, 11, 22, 1, 0), utc(2026, 12, 6, 1, 0), utc(2026, 12, 20, 1, 0))
	// weeks are counted from StartsOn's: the other fortnight
	r.StartsOn = "2026-11-23"
	expect(t, starts(t, r, thu, 2), utc(2026, 11, 29, 1, 0), utc(2026, 12, 13, 1, 0))
	// several weekdays, every week
	r = madrid(Repeat{Unit: UnitWeek, Weekdays: []int{1, 4}, StartsOn: "2026-11-01"})
	expect(t, starts(t, r, thu, 3), utc(2026, 11, 23, 1, 0), utc(2026, 11, 26, 1, 0), utc(2026, 11, 30, 1, 0))
	expect(t, starts(t, r, utc(2026, 11, 19, 1, 30), 1), utc(2026, 11, 19, 1, 0))
}

func TestMonthlyDays(t *testing.T) {
	r := madrid(Repeat{Unit: UnitMonth, DaysOfMonth: []int{1, 15, 31}, At: "23:00", Minutes: 60})
	expect(t, starts(t, r, thu, 5),
		utc(2026, 12, 1, 22, 0), utc(2026, 12, 15, 22, 0), utc(2026, 12, 31, 22, 0), utc(2027, 1, 1, 22, 0), utc(2027, 1, 15, 22, 0))
	// a month without the 31st has no occurrence on it; and 23:00 stays 23:00 when summer time begins (28 March 2027)
	got := starts(t, r, utc(2027, 1, 31, 21, 30), 6)
	expect(t, got, utc(2027, 1, 31, 22, 0), utc(2027, 2, 1, 22, 0), utc(2027, 2, 15, 22, 0), utc(2027, 3, 1, 22, 0),
		utc(2027, 3, 15, 22, 0), utc(2027, 3, 31, 21, 0))
}

func TestMonthlyOrdinalWeekdays(t *testing.T) {
	last := madrid(Repeat{Unit: UnitMonth, Ordinals: []int{-1}, Weekdays: []int{5}})
	expect(t, starts(t, last, thu, 3), utc(2026, 11, 27, 1, 0), utc(2026, 12, 25, 1, 0), utc(2027, 1, 29, 1, 0))
	// the first and third Sunday
	two := madrid(Repeat{Unit: UnitMonth, Ordinals: []int{1, 3}, Weekdays: []int{0}})
	expect(t, starts(t, two, thu, 4), utc(2026, 12, 6, 1, 0), utc(2026, 12, 20, 1, 0), utc(2027, 1, 3, 1, 0), utc(2027, 1, 17, 1, 0))
	// every second month, from StartsOn's
	sec := madrid(Repeat{Unit: UnitMonth, Interval: 2, DaysOfMonth: []int{15}})
	expect(t, starts(t, sec, thu, 3), utc(2027, 1, 15, 1, 0), utc(2027, 3, 15, 1, 0), utc(2027, 5, 15, 0, 0))
}

func TestMonthlyOffset(t *testing.T) {
	// the second Tuesday plus 4 days: the Saturday after Patch Tuesday
	r := madrid(Repeat{Unit: UnitMonth, Ordinals: []int{2}, Weekdays: []int{2}, OffsetDays: 4})
	expect(t, starts(t, r, thu, 3), utc(2026, 12, 12, 1, 0), utc(2027, 1, 16, 1, 0), utc(2027, 2, 13, 1, 0))
	// an offset may move into the next month
	r = madrid(Repeat{Unit: UnitMonth, Ordinals: []int{-1}, Weekdays: []int{5}, OffsetDays: 4})
	expect(t, starts(t, r, thu, 2), utc(2026, 12, 1, 1, 0), utc(2026, 12, 29, 1, 0))
}

func TestStartsOnAndUntil(t *testing.T) {
	r := madrid(Repeat{Unit: UnitWeek, Weekdays: []int{0}, StartsOn: "2026-12-06"})
	expect(t, starts(t, r, thu, 2), utc(2026, 12, 6, 1, 0), utc(2026, 12, 13, 1, 0))
	r.Until = "2026-12-13"
	expect(t, starts(t, r, thu, 5), utc(2026, 12, 6, 1, 0), utc(2026, 12, 13, 1, 0))
	r.Until = "2026-11-01"
	if _, _, ok := r.Next(time.Time{}, thu); ok {
		t.Fatal("an occurrence after Until")
	}
}

func TestWallClockAcrossDaylightSaving(t *testing.T) {
	// Madrid: 03:30 on Sundays is 02:30Z in winter and 01:30Z after 28 March 2027
	r := madrid(Repeat{Unit: UnitWeek, Weekdays: []int{0}, At: "03:30", Minutes: 60, StartsOn: "2027-03-01"})
	expect(t, starts(t, r, utc(2027, 3, 20, 0, 0), 3), utc(2027, 3, 21, 2, 30), utc(2027, 3, 28, 1, 30), utc(2027, 4, 4, 1, 30))
	// Sydney (summer time begins on 4 October 2026): 04:00 daily is 18:00Z, then 17:00Z
	s := Repeat{Interval: 1, Unit: UnitDay, At: "04:00", Minutes: 60, Location: "Australia/Sydney", StartsOn: "2026-10-01"}
	expect(t, starts(t, s, utc(2026, 10, 1, 12, 0), 3), utc(2026, 10, 1, 18, 0), utc(2026, 10, 2, 18, 0), utc(2026, 10, 3, 17, 0))
	// and back (summer time ends on 4 April 2027): 17:00Z, then 18:00Z
	expect(t, starts(t, s, utc(2027, 4, 2, 12, 0), 3), utc(2027, 4, 2, 17, 0), utc(2027, 4, 3, 18, 0), utc(2027, 4, 4, 18, 0))
}

func TestValidate(t *testing.T) {
	good := madrid(Repeat{Unit: UnitWeek, Weekdays: []int{0}})
	if err := good.Validate(); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(r *Repeat){
		"no weekday":   func(r *Repeat) { r.Weekdays = nil },
		"zone":         func(r *Repeat) { r.Location = "Mars/Olympus" },
		"no zone":      func(r *Repeat) { r.Location = "" },
		"interval":     func(r *Repeat) { r.Interval = 0 },
		"start":        func(r *Repeat) { r.StartsOn = "" },
		"time of day":  func(r *Repeat) { r.At = "25:00" },
		"unit":         func(r *Repeat) { r.Unit = "year" },
		"day 32":       func(r *Repeat) { r.Unit, r.DaysOfMonth = UnitMonth, []int{32} },
		"offset":       func(r *Repeat) { r.Unit, r.Ordinals, r.Weekdays, r.OffsetDays = UnitMonth, []int{1}, []int{1}, 7 },
		"both kinds":   func(r *Repeat) { r.Unit, r.Ordinals, r.DaysOfMonth = UnitMonth, []int{1}, []int{1} },
		"two weekdays": func(r *Repeat) { r.Unit, r.Ordinals, r.Weekdays = UnitMonth, []int{1}, []int{1, 2} },
		"no length":    func(r *Repeat) { r.Minutes = 0 },
	}
	for name, mutate := range cases {
		r := good
		mutate(&r)
		if r.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestValidateRefusesOverlap(t *testing.T) {
	daily := madrid(Repeat{Unit: UnitDay, Minutes: 25 * 60})
	err := daily.Validate()
	if err == nil || !strings.Contains(err.Error(), "gap between occurrences") {
		t.Fatalf("a 25 h window every day: %v", err)
	}
	daily.Minutes = 22 * 60
	if err := daily.Validate(); err != nil {
		t.Fatal(err)
	}
	// Monday and Tuesday: the gap that counts is the shorter one, a day
	two := madrid(Repeat{Unit: UnitWeek, Weekdays: []int{1, 2}, Minutes: 30 * 60})
	if two.Validate() == nil {
		t.Fatal("30 h on Monday and Tuesday accepted")
	}
}

func TestValidateRefusesAnOverlapOnAShortDay(t *testing.T) {
	// daily 02:00 for 23 h 30 min is fine on a 24 h day, but summer time begins on 28 March 2027 in Madrid: that day has 23 h
	r := madrid(Repeat{Unit: UnitDay, Minutes: 23*60 + 30})
	err := r.validateAt(utc(2026, 11, 20, 12, 0))
	if err == nil || !strings.Contains(err.Error(), "23 h") {
		t.Fatalf("23 h 30 min every day through the short day: %v", err)
	}
	// any year holds a clock change: the same later in time
	if err := r.validateAt(utc(2027, 4, 1, 12, 0)); err == nil {
		t.Fatal("the short day of March 2028 is in the year")
	}
	r.Minutes = 22 * 60
	if err := r.validateAt(utc(2026, 11, 20, 12, 0)); err != nil {
		t.Fatalf("22 h: %v", err)
	}
	// and from a later start date: the check starts there
	late := madrid(Repeat{Unit: UnitDay, Minutes: 23*60 + 30, StartsOn: "2028-04-01"})
	if err := late.validateAt(utc(2026, 11, 20, 12, 0)); err == nil {
		t.Fatal("the short day of March 2029 is in the year from the start date")
	}
}
