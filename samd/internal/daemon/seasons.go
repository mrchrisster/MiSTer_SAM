package daemon

import "time"

// now is the clock Holidays mode reads; tests set it.
var now = time.Now

// lunarNewYear is the first day of the Lunar New Year (Chinese calendar),
// by Gregorian year. Past 2040 the season is left out.
var lunarNewYear = map[int]string{
	2025: "01-29", 2026: "02-17", 2027: "02-06", 2028: "01-26", 2029: "02-13",
	2030: "02-03", 2031: "01-23", 2032: "02-11", 2033: "01-31", 2034: "02-19",
	2035: "02-08", 2036: "01-28", 2037: "02-15", 2038: "02-04", 2039: "01-24",
	2040: "02-12",
}

// SeasonOn is the seasonal mode Holidays mode plays on a day, or "" between
// the seasons (Holidays plays Best of then):
//
//	Lunar New Year  3 days before the new year to its Lantern Festival (day 15)
//	Valentine's     Feb 8-14 (wins over the Lunar New Year that week)
//	Summer          Jun 21 - Aug 31
//	Halloween       October
//	Christmas       Dec 1 - Jan 6
func SeasonOn(t time.Time) string {
	m, d := t.Month(), t.Day()
	switch {
	case m == time.February && d >= 8 && d <= 14:
		return "valentine"
	case inLunarNewYear(t):
		return "lunarnewyear"
	case (m == time.June && d >= 21) || m == time.July || m == time.August:
		return "summer"
	case m == time.October:
		return "halloween"
	case m == time.December || (m == time.January && d <= 6):
		return "christmas"
	}
	return ""
}

func inLunarNewYear(t time.Time) bool {
	md, ok := lunarNewYear[t.Year()]
	if !ok {
		return false
	}
	first, err := time.ParseInLocation("2006-01-02", itoa4(t.Year())+"-"+md, t.Location())
	if err != nil {
		return false
	}
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
	return !day.Before(first.AddDate(0, 0, -3)) && !day.After(first.AddDate(0, 0, 14))
}

func itoa4(y int) string {
	b := []byte{'0', '0', '0', '0'}
	for i := 3; i >= 0; i-- {
		b[i] = byte('0' + y%10)
		y /= 10
	}
	return string(b)
}
