package display

import "time"

// EditFormat is the format a time should appear in the edit document
const EditFormat = "2006-01-02 15:04:05"

// TimeStr returns a time formatted for human readability in a specific location
func TimeStr(t *time.Time, loc *time.Location) string {
	lt := t.In(loc)

	now := time.Now().In(loc)
	if lt.Year() == now.Year() && lt.YearDay() == now.YearDay() {
		return lt.Format("03:04:05 PM")
	}

	return lt.Format("Mon, Jan 2, 2006, at 03:04:05 PM")
}

// DateTimeStr returns a time formatted with both date and time in a specific location,
// regardless of whether the time falls on today.
func DateTimeStr(t *time.Time, loc *time.Location) string {
	return t.In(loc).Format("Mon, Jan 2, 2006, at 03:04:05 PM")
}

// ShortDateTimeStr returns a compact date+time suitable for dense output like report ranges.
func ShortDateTimeStr(t *time.Time, loc *time.Location) string {
	return t.In(loc).Format("2006-01-02 15:04")
}

// EditTimeStr returns a time formatted for editing in a specific location
func EditTimeStr(t *time.Time, loc *time.Location) string {
	if t == nil {
		return "                   "
	}

	lt := t.In(loc)

	return lt.Format(EditFormat)
}
