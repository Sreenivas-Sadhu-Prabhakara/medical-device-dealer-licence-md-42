package mdr

import (
	"fmt"
	"strings"
	"time"
)

// Every date in this tool is a calendar day held as "YYYY-MM-DD": the day on an
// invoice, a certificate or a recall letter. ISO strings sort and compare
// correctly as plain strings, and a day carries no clock or zone to be a day
// out with.
const iso = "2006-01-02"

// ParseDay checks a typed day. An empty string is returned as "" with no error;
// callers that need a day refuse "" themselves, with a message that names the
// field.
func ParseDay(raw string) (string, error) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return "", nil
	}
	t, err := time.Parse(iso, text)
	if err != nil {
		return "", fmt.Errorf("%q is not a date in YYYY-MM-DD form", raw)
	}
	return t.Format(iso), nil
}

func mustDay(d string) time.Time {
	t, err := time.Parse(iso, d)
	if err != nil {
		panic("mdr: bad internal date " + d)
	}
	return t
}

// TodayIn is the calendar day now in India, which is the day the law counts in
// whatever zone the machine happens to be set to.
func TodayIn(now time.Time) string {
	return now.In(india).Format(iso)
}

var india = time.FixedZone("IST", 5*3600+1800)

// AddDays moves a day forward or back.
func AddDays(d string, n int) string { return mustDay(d).AddDate(0, 0, n).Format(iso) }

// AddMonths moves a day by whole calendar months and clamps to the end of a
// shorter month: 31 January plus one month is 28 or 29 February, never 3 March,
// which is what Go's own AddDate would give.
func AddMonths(d string, n int) string {
	t := mustDay(d)
	y, m := t.Year(), int(t.Month())-1+n
	y += m / 12
	m %= 12
	if m < 0 {
		m += 12
		y--
	}
	day := t.Day()
	if last := daysIn(y, time.Month(m+1)); day > last {
		day = last
	}
	return time.Date(y, time.Month(m+1), day, 0, 0, 0, 0, time.UTC).Format(iso)
}

// AddYears is AddMonths by twelves, so 29 February plus five years is 28 February.
func AddYears(d string, n int) string { return AddMonths(d, 12*n) }

func daysIn(y int, m time.Month) int {
	return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// DaysBetween is b minus a in whole days.
func DaysBetween(a, b string) int {
	return int(mustDay(b).Sub(mustDay(a)).Hours() / 24)
}

// MonthsOrPartLate counts "every month or part thereof" after a due date, as
// rule 87C(1) first proviso counts the late fee. Paid on or before the due date
// is nought. The day after the due date up to the same date one month on is
// one; the day after that is two; and so on.
func MonthsOrPartLate(due, paid string) int {
	if paid <= due {
		return 0
	}
	n := 1
	for AddMonths(due, n) < paid {
		n++
	}
	return n
}
