package cmd

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/alexeyco/simpletable"
	"github.com/fefeme/workingon/toggl"
	"github.com/fefeme/workingon/workingon"
)

// projectsWidth is as much of a day's projects as a row will carry. The hours
// are what this listing is about, and a week of full project names would push
// them off the side of the terminal.
const projectsWidth = 44

// defaultWeekStart is the week nobody configured. Countries disagree about
// where a week begins, and Monday is the one work is planned and billed in
// whichever day the calendar on the wall starts with.
const defaultWeekStart = time.Monday

// parseWeekStart reads the week_starts setting, which is a weekday name -
// "sunday", or "sun". Left empty it is Monday.
func parseWeekStart(value string) (time.Weekday, error) {
	name := strings.ToLower(strings.TrimSpace(value))
	if name == "" {
		return defaultWeekStart, nil
	}

	day, known := weekdays[name]
	if !known {
		return 0, fmt.Errorf("week_starts %q is not a day of the week", value)
	}

	return day, nil
}

// weekStart is the first day of the week a day falls in, counting back to
// whichever weekday the week is read from.
func weekStart(day time.Time, loc *time.Location, starts time.Weekday) time.Time {
	start := startOfDay(day, loc)

	// How far into its own week the day is. A week read from Monday puts
	// Sunday six days along rather than none, and one read from Sunday does
	// the same to Saturday.
	into := (int(start.Weekday()) - int(starts) + 7) % 7

	return startOfDay(start.AddDate(0, 0, -into), loc)
}

// weekRange is the first day to summarise and the day after the last one. It is
// the week today falls in unless from or to name dates of their own, and the
// date given as to is part of the range.
func weekRange(today time.Time, from, to string, starts time.Weekday,
	cfg *workingon.Config) (time.Time, time.Time, error) {

	loc := &cfg.Settings.Location

	if from == "" && to == "" {
		start := weekStart(today, loc, starts)
		return start, start.AddDate(0, 0, 7), nil
	}

	last := startOfDay(today, loc)
	if to != "" {
		parsed, err := ParseDateFromArg(to, cfg)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("--to: %w", err)
		}
		last = parsed
	}

	first := weekStart(last, loc, starts)
	if from != "" {
		parsed, err := ParseDateFromArg(from, cfg)
		if err != nil {
			return time.Time{}, time.Time{}, fmt.Errorf("--from: %w", err)
		}
		first = parsed
	}

	if last.Before(first) {
		return time.Time{}, time.Time{}, fmt.Errorf("the range ends on %s, before it starts on %s",
			last.Format(dateLayout(cfg)), first.Format(dateLayout(cfg)))
	}

	return first, last.AddDate(0, 0, 1), nil
}

// dayTotal is one day of the range as the summary reads it.
type dayTotal struct {
	Day      time.Time
	Entries  int
	Tracked  time.Duration
	Projects []string
	Running  bool
}

// daysOf places entries on the days they were started on, which is the day wo
// files an entry under everywhere else. Anything that began outside the range
// is left out rather than folded into an end of it.
func daysOf(start, end time.Time, entries []toggl.TimeEntry,
	resolve func(*toggl.TimeEntry) entryNames) []dayTotal {

	loc := start.Location()

	var days []dayTotal
	onDate := make(map[string]int)
	for day := startOfDay(start, loc); day.Before(end); day = startOfDay(day.AddDate(0, 0, 1), loc) {
		// Dates rather than a count of hours since the start: a week with the
		// clocks going forward in it does not hold seven equal days.
		onDate[day.Format("2006-01-02")] = len(days)
		days = append(days, dayTotal{Day: day})
	}

	for i := range entries {
		entry := &entries[i]
		if entry.Start == nil {
			continue
		}

		index, within := onDate[entry.Start.In(loc).Format("2006-01-02")]
		if !within {
			continue
		}

		day := &days[index]
		day.Entries++
		day.Tracked += entryDuration(entry)
		day.Running = day.Running || entry.IsRunning()

		if project := resolve(entry).project; project != "" {
			day.Projects = appendOnce(day.Projects, project)
		}
	}

	return days
}

// appendOnce keeps the order the projects were met in, which is the order the
// day happened in - a set would hand back a different week every time.
func appendOnce(names []string, name string) []string {
	for _, already := range names {
		if already == name {
			return names
		}
	}

	return append(names, name)
}

// RenderWeek is the week, or whichever range was asked for, as a day per row.
// Days with nothing on them are rows too: a blank Wednesday is something you
// want to see.
func RenderWeek(week []dayTotal, cfg *workingon.Config) string {
	first, last := week[0], week[len(week)-1]

	from := first.Day.Format(dateLayout(cfg))
	until := last.Day.Format(dateLayout(cfg))

	var (
		total       time.Duration
		entries     int
		anyRunning  bool
		hasProjects bool
	)
	for _, day := range week {
		total += day.Tracked
		entries += day.Entries
		anyRunning = anyRunning || day.Running
		hasProjects = hasProjects || len(day.Projects) > 0
	}

	if entries == 0 {
		return fmt.Sprintf("⏲  Nothing tracked between %s and %s.\n", from, until)
	}

	table := simpletable.New()
	table.SetStyle(simpletable.StyleCompactLite)

	headings := []string{"Day", "Date", "Entries", "Tracked"}
	if hasProjects {
		headings = append(headings, "Projects")
	}

	for _, text := range headings {
		table.Header.Cells = append(table.Header.Cells,
			&simpletable.Cell{Align: simpletable.AlignLeft, Text: text})
	}

	for _, day := range week {
		values := []string{
			day.Day.Format("Monday"),
			day.Day.Format(dateLayout(cfg)),
			countOrNothing(day.Entries),
			trackedOrNothing(day.Tracked, day.Entries),
		}
		if hasProjects {
			values = append(values, shortened(strings.Join(day.Projects, ", "), projectsWidth))
		}

		var cells []*simpletable.Cell
		for _, value := range values {
			cells = append(cells, &simpletable.Cell{Align: simpletable.AlignLeft, Text: value})
		}
		table.Body.Cells = append(table.Body.Cells, cells)
	}

	footer := []string{"", "Total", strconv.Itoa(entries), tableDuration(total)}
	for len(footer) < len(headings) {
		footer = append(footer, "")
	}
	for _, text := range footer {
		table.Footer.Cells = append(table.Footer.Cells,
			&simpletable.Cell{Align: simpletable.AlignLeft, Text: text})
	}

	var out strings.Builder
	fmt.Fprintf(&out, "⏲  %s to %s\n\n", from, until)
	out.WriteString(table.String())
	out.WriteString("\n")

	if anyRunning {
		out.WriteString("\nA timer is still running, so the total is what it is right now.\n")
	}

	return out.String()
}

// A day nobody worked reads better as a dash than as a nought: none of these
// rows is a measurement of zero, they are days there is nothing to report on.
func countOrNothing(entries int) string {
	if entries == 0 {
		return "-"
	}
	return strconv.Itoa(entries)
}

func trackedOrNothing(tracked time.Duration, entries int) string {
	if entries == 0 {
		return "-"
	}
	return tableDuration(tracked)
}

func dateLayout(cfg *workingon.Config) string {
	if cfg.Settings.DateLayout == "" {
		return "2.1.2006"
	}
	return cfg.Settings.DateLayout
}
