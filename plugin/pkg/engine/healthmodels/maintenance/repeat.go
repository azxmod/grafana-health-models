package maintenance

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // the rule's zones, also where the system has none
)

// The units of a rule's interval.
const (
	UnitDay   = "day"
	UnitWeek  = "week"
	UnitMonth = "month"
)

// Repeat is the rule of a repeating maintenance window, shaped like Azure Update Manager's maintenance configuration
// (and Grafana alerting's time intervals): every Interval days, weeks or months counted from StartsOn, at At for
// Minutes, in the location's wall-clock time (so 02:00 stays 02:00 across a daylight saving change).
//   - day: every Interval days.
//   - week: on Weekdays of every Interval-th week (weeks start on Monday).
//   - month: of every Interval-th month, on DaysOfMonth (a month without that day has no occurrence), or on the
//     Ordinals (first to fourth, last) Weekdays[0], OffsetDays later (0 to 6: the second Tuesday +4 is the Saturday
//     after Patch Tuesday; the day may fall in the next month).
//
// The occurrences are worked out from the rule when they are due, never stored as a list.
type Repeat struct {
	// Interval is every how many Units, 1 or more
	Interval int `json:"interval"`
	// Unit is "day", "week" or "month"
	Unit string `json:"unit"`
	// Weekdays are 0 (Sunday) to 6 (Saturday): the days of a weekly rule, the one weekday of a monthly ordinal rule
	Weekdays []int `json:"weekdays,omitempty"`
	// DaysOfMonth (monthly, instead of Ordinals): 1 to 31
	DaysOfMonth []int `json:"daysOfMonth,omitempty"`
	// Ordinals (monthly): 1 to 4 for the first to fourth Weekday of the month, -1 for the last
	Ordinals []int `json:"ordinals,omitempty"`
	// OffsetDays (monthly ordinal): days after the ordinal weekday, 0 to 6
	OffsetDays int `json:"offsetDays,omitempty"`
	// At is the start time of day, "HH:MM", in Location
	At string `json:"at"`
	// Minutes is how long each occurrence lasts
	Minutes int `json:"minutes"`
	// Location is an IANA time zone name ("Europe/Prague")
	Location string `json:"location"`
	// StartsOn is the first date ("YYYY-MM-DD", in Location) an occurrence may be on; the intervals count from it
	StartsOn string `json:"startsOn"`
	// Until is the last date (in Location) an occurrence may start on; empty: no end
	Until string `json:"until,omitempty"`
}

// maxInterval is the largest Interval.
const maxInterval = 99

// clock is the rule's start time of day.
func (r Repeat) clock() (h, m int, err error) {
	bad := errors.New("The start time is not a time of day (HH:MM).")
	hs, ms, ok := strings.Cut(r.At, ":")
	if !ok || len(ms) != 2 {
		return 0, 0, bad
	}
	if h, err = strconv.Atoi(hs); err != nil || h < 0 || h > 23 {
		return 0, 0, bad
	}
	if m, err = strconv.Atoi(ms); err != nil || m < 0 || m > 59 {
		return 0, 0, bad
	}
	return h, m, nil
}

// check is why the rule's fields can't be used (Next relies on it); the overlap of occurrences is Validate's.
func (r Repeat) check() error {
	if r.Interval < 1 || r.Interval > maxInterval {
		return fmt.Errorf("Every how many %ss: from 1 to %d.", r.Unit, maxInterval)
	}
	for _, d := range r.Weekdays {
		if d < 0 || d > 6 {
			return fmt.Errorf("%d is not a weekday (0 is Sunday, 6 is Saturday).", d)
		}
	}
	switch r.Unit {
	case UnitDay:
	case UnitWeek:
		if len(r.Weekdays) == 0 {
			return errors.New("Choose at least one weekday.")
		}
	case UnitMonth:
		switch {
		case len(r.DaysOfMonth) > 0 && len(r.Ordinals) > 0:
			return errors.New("A monthly window is on day numbers or on weekdays of the month, not both.")
		case len(r.DaysOfMonth) > 0:
			for _, d := range r.DaysOfMonth {
				if d < 1 || d > 31 {
					return errors.New("The day of the month is from 1 to 31.")
				}
			}
		case len(r.Ordinals) == 0:
			return errors.New("Choose the days of the month, or the first to fourth or last weekday.")
		case len(r.Weekdays) != 1:
			return errors.New("Choose the weekday.")
		default:
			for _, o := range r.Ordinals {
				if o == 0 || o < -1 || o > 4 {
					return errors.New("The ordinal is first to fourth, or last.")
				}
			}
			if r.OffsetDays < 0 || r.OffsetDays > 6 {
				return errors.New("The offset is from 0 to 6 days.")
			}
		}
	default:
		return fmt.Errorf("%q is not a unit of repeat (day, week or month).", r.Unit)
	}
	if _, _, err := r.clock(); err != nil {
		return err
	}
	if r.Minutes < 1 || r.Minutes > 90*24*60 {
		return errors.New("The duration must be from 1 minute to 90 days.")
	}
	if _, err := time.LoadLocation(r.Location); err != nil || r.Location == "" || r.Location == "Local" {
		return fmt.Errorf("%q is not a time zone (such as Europe/Prague).", r.Location)
	}
	for _, d := range []string{r.StartsOn, r.Until} {
		if _, err := time.Parse(time.DateOnly, d); err != nil && (d != "" || d == r.StartsOn) {
			return errors.New("Starts on and Until are dates (YYYY-MM-DD).")
		}
	}
	return nil
}

// Validate is why the rule can't be used, in words for the person who wrote it; nil when it can. An occurrence must
// last less than the gap before the next one, on every day of the next year (a day shortened by summer time counts).
func (r Repeat) Validate() error { return r.validateAt(time.Now()) }

// validateAt is Validate with the occurrences checked for the year from the later of now and StartsOn.
func (r Repeat) validateAt(now time.Time) error {
	if err := r.check(); err != nil {
		return err
	}
	dur := time.Duration(r.Minutes) * time.Minute
	loc, _ := time.LoadLocation(r.Location)
	from, _ := time.ParseInLocation(time.DateOnly, r.StartsOn, loc)
	if now.After(from) {
		from = now
	}
	until := from.AddDate(1, 0, 0)
	gap := time.Duration(-1)
	var prev time.Time
	// a year holds at most a few hundred occurrences (the finest rule is every day, or seven weekdays a week)
	for i, at := 0, from.Add(-time.Second); i < 1000; i++ {
		s, _, ok := r.Next(at, time.Time{})
		if !ok || s.After(until) {
			break
		}
		if i > 0 && (gap < 0 || s.Sub(prev) < gap) {
			gap = s.Sub(prev)
		}
		prev, at = s, s
	}
	if gap >= 0 && dur >= gap {
		return fmt.Errorf("The window lasts longer than the gap between occurrences (%s): shorten it or repeat less often.", lengthWords(gap))
	}
	return nil
}

// lengthWords is a duration as "1 day 2 h" for an error message, rounded down to the minute.
func lengthWords(d time.Duration) string {
	m := int(d / time.Minute)
	var parts []string
	if m >= 1440 {
		parts = append(parts, fmt.Sprintf("%d d", m/1440))
	}
	if h := m % 1440 / 60; h > 0 {
		parts = append(parts, fmt.Sprintf("%d h", h))
	}
	if mm := m % 60; mm > 0 || len(parts) == 0 {
		parts = append(parts, fmt.Sprintf("%d min", mm))
	}
	return strings.Join(parts, " ")
}

// Next is the first occurrence that starts after startAfter and ends after endAfter (the running occurrence is the one
// whose end is after now: pass the zero time and now), and false when the rule has no more (Until passed, or an invalid
// rule). The start is the wall-clock time in Location, so a daylight saving change moves it in UTC, not on the clock; a
// time that doesn't exist that day (the hour skipped in spring) is the hour after.
func (r Repeat) Next(startAfter, endAfter time.Time) (start, end time.Time, ok bool) {
	if r.check() != nil {
		return time.Time{}, time.Time{}, false
	}
	loc, _ := time.LoadLocation(r.Location)
	h, m, _ := r.clock()
	dur := time.Duration(r.Minutes) * time.Minute
	from := endAfter.Add(-dur)
	if startAfter.After(from) {
		from = startAfter
	}
	startsOn, _ := time.ParseInLocation(time.DateOnly, r.StartsOn, loc)
	for _, d := range r.dates(from.In(loc).AddDate(0, 0, -8), startsOn, loc) {
		y, mo, day := d.Date()
		s := time.Date(y, mo, day, h, m, 0, 0, loc)
		if !s.After(from) {
			continue
		}
		if r.Until != "" && s.Format(time.DateOnly) > r.Until {
			return time.Time{}, time.Time{}, false
		}
		if e := s.Add(dur); e.After(endAfter) {
			return s.UTC(), e.UTC(), true
		}
	}
	return time.Time{}, time.Time{}, false
}

// dates are the rule's dates (noon in loc, in date order) from the day of `from` on, and not before startsOn: enough
// of them to find the next occurrence.
func (r Repeat) dates(from, startsOn time.Time, loc *time.Location) []time.Time {
	noon := func(t time.Time) time.Time { y, m, d := t.Date(); return time.Date(y, m, d, 12, 0, 0, 0, loc) }
	from, startsOn = noon(from), noon(startsOn)
	if startsOn.After(from) {
		from = startsOn // nothing before it counts: look from there
	}
	var out []time.Time
	add := func(d time.Time) {
		if !d.Before(startsOn) && !d.Before(from) {
			out = append(out, d)
		}
	}
	// days between two dates (noon to noon: whole days across a daylight saving change)
	between := func(a, b time.Time) int { return int((b.Sub(a) + 12*time.Hour) / (24 * time.Hour)) }
	switch r.Unit {
	case UnitDay:
		k := max(between(startsOn, from), 0) / r.Interval
		for i := 0; i < 20; i++ {
			add(startsOn.AddDate(0, 0, (k+i)*r.Interval))
		}
	case UnitWeek:
		monday := func(t time.Time) time.Time { return t.AddDate(0, 0, -(int(t.Weekday())+6)%7) }
		w0 := monday(startsOn)
		for i := 0; i < 7*r.Interval+16; i++ {
			d := from.AddDate(0, 0, i)
			if week := between(w0, monday(d)) / 7; week >= 0 && week%r.Interval == 0 && slices.Contains(r.Weekdays, int(d.Weekday())) {
				add(d)
			}
		}
	default:
		// months, counted from StartsOn's; one before from's, as an offset can carry a day into the next month
		for i := -1; i < 30+2*r.Interval; i++ {
			first := time.Date(from.Year(), from.Month()+time.Month(i), 1, 12, 0, 0, 0, loc)
			idx := (first.Year()-startsOn.Year())*12 + int(first.Month()) - int(startsOn.Month())
			if idx < 0 || idx%r.Interval != 0 {
				continue
			}
			for _, d := range r.daysIn(first, loc) {
				add(d)
			}
		}
	}
	slices.SortFunc(out, func(a, b time.Time) int { return a.Compare(b) })
	return out
}

// daysIn are the rule's days of the month that starts at first (any day of the rule's ordinal weekdays plus the
// offset, or the day numbers the month has), unsorted.
func (r Repeat) daysIn(first time.Time, loc *time.Location) []time.Time {
	var out []time.Time
	for _, n := range r.DaysOfMonth {
		if d := time.Date(first.Year(), first.Month(), n, 12, 0, 0, 0, loc); d.Month() == first.Month() {
			out = append(out, d)
		}
	}
	for _, o := range r.Ordinals {
		wd := time.Weekday(r.Weekdays[0])
		var d time.Time
		if o > 0 {
			d = first.AddDate(0, 0, (int(wd)-int(first.Weekday())+7)%7+7*(o-1))
		} else {
			last := first.AddDate(0, 1, -1)
			d = last.AddDate(0, 0, -((int(last.Weekday()) - int(wd) + 7) % 7))
		}
		out = append(out, d.AddDate(0, 0, r.OffsetDays))
	}
	return out
}
