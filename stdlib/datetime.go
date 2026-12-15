package stdlib

import (
	"fmt"
	"strings"
	"time"

	"github.com/xraph/dtl/executor"
)

func registerDatetime(m map[string]*executor.BuiltinFunc) {
	register(m, "dt_add", 3, 3, fnDtAdd,
		"dt_add(dt, amount, unit) -> datetime -- Adds amount of unit: seconds, minutes, hours, days, weeks, months, years. Errors on an unknown unit")
	register(m, "dt_subtract", 3, 3, fnDtSubtract,
		"dt_subtract(dt, amount, unit) -> datetime -- Subtracts amount of unit: seconds, minutes, hours, days, weeks, months, years. Errors on an unknown unit")
	register(m, "diff", 3, 3, fnDiff,
		"diff(from, to, unit) -> int -- Whole seconds, minutes, hours or days from `from` to `to`; negative when `to` precedes `from`. Errors on an unknown unit")
	register(m, "dt_format", 2, 2, fnDtFormat,
		"dt_format(dt, format) -> string -- Formats using YYYY, MM, DD, HH, mm, ss tokens")
	register(m, "year", 1, 1, fnYear,
		"year(dt) -> int -- Calendar year")
	register(m, "month", 1, 1, fnMonth,
		"month(dt) -> int -- Month, 1-12")
	register(m, "day", 1, 1, fnDay,
		"day(dt) -> int -- Day of the month, 1-31")
	register(m, "hour", 1, 1, fnHour,
		"hour(dt) -> int -- Hour, 0-23")
	register(m, "minute", 1, 1, fnMinute,
		"minute(dt) -> int -- Minute, 0-59")
	register(m, "second", 1, 1, fnSecond,
		"second(dt) -> int -- Second, 0-59")
	register(m, "day_of_week", 1, 1, fnDayOfWeek,
		"day_of_week(dt) -> int -- Day of the week, 0 for Sunday through 6 for Saturday")
	register(m, "start_of", 2, 2, fnStartOf,
		"start_of(dt, unit) -> datetime -- Truncates down to the start of the minute, hour, day, week, month or year. Errors on an unknown unit")
	register(m, "end_of", 2, 2, fnEndOf,
		"end_of(dt, unit) -> datetime -- Last instant of the minute, hour, day, week, month or year. Errors on an unknown unit")
	register(m, "business_days_between", 2, 2, fnBusinessDaysBetween,
		"business_days_between(from, to) -> int -- Weekdays between two datetimes, excluding weekends")
	register(m, "is_business_day", 1, 1, fnIsBusinessDay,
		"is_business_day(dt) -> bool -- Whether the date falls Monday to Friday")
	register(m, "time_bucket", 2, 2, fnTimeBucket,
		"time_bucket(dt, unit) -> datetime -- Buckets a datetime down to the given unit. Same behaviour as start_of, including rejecting an unknown unit")

	// Pipe-friendly aliases: "add" and "subtract" are registered under the
	// namespaced form to avoid collision with arithmetic. Users pipe like:
	//   dt | dt_add(7, "days")
	alias(m, "format", "dt_format")
	alias(m, "system::datetime::add", "dt_add")
	alias(m, "system::datetime::subtract", "dt_subtract")
	alias(m, "system::datetime::diff", "diff")
	alias(m, "system::datetime::format", "dt_format")
	alias(m, "system::datetime::business_days_between", "business_days_between")
	alias(m, "system::datetime::is_business_day", "is_business_day")
	alias(m, "system::datetime::time_bucket", "time_bucket")
}

func toTime(v any) (time.Time, error) {
	switch t := v.(type) {
	case time.Time:
		return t, nil
	case string:
		for _, layout := range []string{
			time.RFC3339,
			"2006-01-02T15:04:05",
			"2006-01-02T15:04Z07:00",
			"2006-01-02T15:04",
			"2006-01-02",
			"2006-01-02 15:04:05",
			"01/02/2006",
			"02/01/2006",
			"02-Jan-2006",
			"Jan 2, 2006",
			"January 2, 2006",
		} {
			if parsed, err := time.Parse(layout, t); err == nil {
				return parsed, nil
			}
		}
		return time.Time{}, fmt.Errorf("cannot parse datetime: %q", t)
	default:
		return time.Time{}, fmt.Errorf("expected datetime, got %T", v)
	}
}

// durationUnit converts an amount and a unit name into a duration.
//
// An unrecognised unit is an error rather than a silent fallback. It used to
// default to seconds, so dt_add(dt, 1, "fortnights") advanced the datetime by
// one second and reported success — a wrong answer that looks like a right one
// and survives every test written with a unit the switch happens to cover.
func durationUnit(amount int, unit string) (time.Duration, error) {
	switch normalizeUnit(unit) {
	case "second":
		return time.Duration(amount) * time.Second, nil
	case "minute":
		return time.Duration(amount) * time.Minute, nil
	case "hour":
		return time.Duration(amount) * time.Hour, nil
	case "day":
		return time.Duration(amount) * 24 * time.Hour, nil
	case "week":
		return time.Duration(amount) * 7 * 24 * time.Hour, nil
	default:
		return 0, unknownUnit(unit, "seconds, minutes, hours, days, weeks, months, years")
	}
}

// unknownUnit builds the error every unit-taking function reports, listing what
// it would have accepted so the fix is visible without opening the source.
func unknownUnit(unit, accepted string) error {
	return fmt.Errorf("unknown unit %q (expected one of: %s)", unit, accepted)
}

func fnDtAdd(args []any) (any, error) {
	dt, err := toTime(args[0])
	if err != nil {
		return nil, err
	}
	amount := int(executor.ToInt(args[1]))
	unit := executor.ToString(args[2])

	switch normalizeUnit(unit) {
	case "month":
		return dt.AddDate(0, amount, 0), nil
	case "year":
		return dt.AddDate(amount, 0, 0), nil
	default:
		d, err := durationUnit(amount, unit)
		if err != nil {
			return nil, fmt.Errorf("dt_add: %w", err)
		}
		return dt.Add(d), nil
	}
}

func fnDtSubtract(args []any) (any, error) {
	dt, err := toTime(args[0])
	if err != nil {
		return nil, err
	}
	amount := int(executor.ToInt(args[1]))
	unit := executor.ToString(args[2])

	switch normalizeUnit(unit) {
	case "month":
		return dt.AddDate(0, -amount, 0), nil
	case "year":
		return dt.AddDate(-amount, 0, 0), nil
	default:
		d, err := durationUnit(amount, unit)
		if err != nil {
			return nil, fmt.Errorf("dt_subtract: %w", err)
		}
		return dt.Add(-d), nil
	}
}

func fnDiff(args []any) (any, error) {
	dt1, err := toTime(args[0])
	if err != nil {
		return nil, err
	}
	dt2, err := toTime(args[1])
	if err != nil {
		return nil, err
	}
	unit := executor.ToString(args[2])
	diff := dt2.Sub(dt1)

	switch normalizeUnit(unit) {
	case "second":
		return int64(diff.Seconds()), nil
	case "minute":
		return int64(diff.Minutes()), nil
	case "hour":
		return int64(diff.Hours()), nil
	case "day":
		return int64(diff.Hours() / 24), nil
	default:
		return nil, fmt.Errorf("diff: %w", unknownUnit(unit, "seconds, minutes, hours, days"))
	}
}

func fnDtFormat(args []any) (any, error) {
	dt, err := toTime(args[0])
	if err != nil {
		return nil, err
	}
	format := executor.ToString(args[1])
	// Convert common format tokens to Go layout
	goLayout := convertDateFormat(format)
	return dt.Format(goLayout), nil
}

func fnYear(args []any) (any, error) {
	dt, err := toTime(args[0])
	if err != nil {
		return nil, err
	}
	return int64(dt.Year()), nil
}

func fnMonth(args []any) (any, error) {
	dt, err := toTime(args[0])
	if err != nil {
		return nil, err
	}
	return int64(dt.Month()), nil
}

func fnDay(args []any) (any, error) {
	dt, err := toTime(args[0])
	if err != nil {
		return nil, err
	}
	return int64(dt.Day()), nil
}

func fnHour(args []any) (any, error) {
	dt, err := toTime(args[0])
	if err != nil {
		return nil, err
	}
	return int64(dt.Hour()), nil
}

func fnMinute(args []any) (any, error) {
	dt, err := toTime(args[0])
	if err != nil {
		return nil, err
	}
	return int64(dt.Minute()), nil
}

func fnSecond(args []any) (any, error) {
	dt, err := toTime(args[0])
	if err != nil {
		return nil, err
	}
	return int64(dt.Second()), nil
}

func fnDayOfWeek(args []any) (any, error) {
	dt, err := toTime(args[0])
	if err != nil {
		return nil, err
	}
	return int64(dt.Weekday()), nil // 0=Sunday
}

func fnStartOf(args []any) (any, error) {
	dt, err := toTime(args[0])
	if err != nil {
		return nil, err
	}
	unit := executor.ToString(args[1])
	switch normalizeUnit(unit) {
	case "day":
		return time.Date(dt.Year(), dt.Month(), dt.Day(), 0, 0, 0, 0, dt.Location()), nil
	case "week":
		wd := int(dt.Weekday())
		return time.Date(dt.Year(), dt.Month(), dt.Day()-wd, 0, 0, 0, 0, dt.Location()), nil
	case "month":
		return time.Date(dt.Year(), dt.Month(), 1, 0, 0, 0, 0, dt.Location()), nil
	case "year":
		return time.Date(dt.Year(), 1, 1, 0, 0, 0, 0, dt.Location()), nil
	case "hour":
		return time.Date(dt.Year(), dt.Month(), dt.Day(), dt.Hour(), 0, 0, 0, dt.Location()), nil
	case "minute":
		return time.Date(dt.Year(), dt.Month(), dt.Day(), dt.Hour(), dt.Minute(), 0, 0, dt.Location()), nil
	default:
		return nil, fmt.Errorf("start_of: %w", unknownUnit(unit, "minute, hour, day, week, month, year"))
	}
}

func fnEndOf(args []any) (any, error) {
	dt, err := toTime(args[0])
	if err != nil {
		return nil, err
	}
	unit := executor.ToString(args[1])
	switch normalizeUnit(unit) {
	case "day":
		return time.Date(dt.Year(), dt.Month(), dt.Day(), 23, 59, 59, 999999999, dt.Location()), nil
	case "week":
		wd := int(dt.Weekday())
		saturday := 6 - wd
		return time.Date(dt.Year(), dt.Month(), dt.Day()+saturday, 23, 59, 59, 999999999, dt.Location()), nil
	case "month":
		y, m, _ := dt.Date()
		first := time.Date(y, m+1, 1, 0, 0, 0, 0, dt.Location())
		return first.Add(-time.Nanosecond), nil
	case "year":
		first := time.Date(dt.Year()+1, 1, 1, 0, 0, 0, 0, dt.Location())
		return first.Add(-time.Nanosecond), nil
	// hour and minute mirror start_of, which has always accepted them. end_of
	// did not, so it silently returned the input unchanged for a unit its
	// counterpart handled. Now that an unknown unit is an error, the asymmetry
	// would turn a silent no-op into a failure on a perfectly reasonable call.
	case "hour":
		return time.Date(dt.Year(), dt.Month(), dt.Day(), dt.Hour(), 59, 59, 999999999, dt.Location()), nil
	case "minute":
		return time.Date(dt.Year(), dt.Month(), dt.Day(), dt.Hour(), dt.Minute(), 59, 999999999, dt.Location()), nil
	default:
		return nil, fmt.Errorf("end_of: %w", unknownUnit(unit, "minute, hour, day, week, month, year"))
	}
}

// daysFromCivil converts a proleptic Gregorian calendar date to days since
// 1970-01-01 using integer math without time.Duration's ~290-year overflow.
func daysFromCivil(y int64, m time.Month, d int) int64 {
	mm := int64(m)
	if mm <= 2 {
		y--
	}
	era := y / 400
	if y < 0 && y%400 != 0 {
		era--
	}
	yoe := y - era*400
	mp := mm + 9
	if mm > 2 {
		mp = mm - 3
	}
	doy := (153*mp+2)/5 + int64(d) - 1
	doe := yoe*365 + yoe/4 - yoe/100 + doy
	return era*146097 + doe - 719468
}

func fnBusinessDaysBetween(args []any) (any, error) {
	start, err := toTime(args[0])
	if err != nil {
		return nil, err
	}
	end, err := toTime(args[1])
	if err != nil {
		return nil, err
	}
	if !start.Before(end) {
		return int64(0), nil
	}

	loc := start.Location()
	ys, ms, ds := start.Date()
	ye, me, de := end.In(loc).Date()
	days := daysFromCivil(int64(ye), me, de) - daysFromCivil(int64(ys), ms, ds)
	if days < 0 {
		days = 0
	}

	// Match exact iteration count of `for cur := start; cur.Before(end); cur = cur.AddDate(0,0,1)`
	// including partial-day timestamps and DST transitions.
	totalIter := days
	sh, smin, ssec, snsec := start.Hour(), start.Minute(), start.Second(), start.Nanosecond()
	for time.Date(ye, me, de+int(totalIter-days), sh, smin, ssec, snsec, loc).Before(end) {
		totalIter++
	}
	for totalIter > 0 && !time.Date(ye, me, de+int(totalIter-1-days), sh, smin, ssec, snsec, loc).Before(end) {
		totalIter--
	}

	fullWeeks := totalIter / 7
	rem := int(totalIter % 7)
	count := fullWeeks * 5
	startWD := int(start.Weekday())
	for i := 0; i < rem; i++ {
		wd := time.Weekday((startWD + i) % 7)
		if wd != time.Saturday && wd != time.Sunday {
			count++
		}
	}
	return count, nil
}

func fnIsBusinessDay(args []any) (any, error) {
	dt, err := toTime(args[0])
	if err != nil {
		return nil, err
	}
	wd := dt.Weekday()
	return wd >= time.Monday && wd <= time.Friday, nil
}

func fnTimeBucket(args []any) (any, error) {
	return fnStartOf(args)
}

// convertDateFormat translates common format tokens to Go reference time layout.
func convertDateFormat(format string) string {
	r := strings.NewReplacer(
		"YYYY", "2006",
		"YY", "06",
		"MM", "01",
		"DD", "02",
		"HH", "15",
		"mm", "04",
		"ss", "05",
	)
	return r.Replace(format)
}
