package display

import "time"

func TimeStr(t *time.Time, loc *time.Location) string {
	lt := t.In(loc)
	if lt.YearDay() == time.Now().In(loc).YearDay() {
		return t.In(loc).Format("03:04:05 PM")
	}
	return t.In(loc).Format("Mon, Jan 2, 2006, at 03:04:05 PM")
}
