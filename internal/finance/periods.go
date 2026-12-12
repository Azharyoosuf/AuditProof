package finance

import (
	"time"
)

// PeriodSpec defines civil-date boundaries independently of the current clock.
// Anchor is required only for consecutive 30-day windows.
type PeriodSpec struct {
	Kind     string `json:"kind"`
	Timezone string `json:"timezone"`
	Anchor   string `json:"anchor,omitempty"`
}

type Period struct {
	Kind           string    `json:"kind"`
	Timezone       string    `json:"timezone"`
	From           string    `json:"from"`
	To             string    `json:"to"`
	PaymentsBefore string    `json:"payments_before"`
	CloseAt        time.Time `json:"close_at"`
}

func ValidatePeriodSpec(spec PeriodSpec) error {
	loc, err := periodLocation(spec.Timezone)
	if err != nil {
		return err
	}
	switch spec.Kind {
	case "week", "year":
		if spec.Anchor != "" {
			return invalid("unexpected period anchor")
		}
	case "30_day":
		if !date(spec.Anchor) {
			return invalid("period anchor date")
		}
		anchor, _ := time.Parse(time.DateOnly, spec.Anchor)
		if _, err := periodMidnight(anchor, loc); err != nil {
			return err
		}
	default:
		return invalid("period kind")
	}
	return nil
}

func periodLocation(name string) (*time.Location, error) {
	if name == "" {
		name = "UTC"
	}
	if name == "Local" {
		return nil, invalid("period timezone")
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, invalid("period timezone")
	}
	return loc, nil
}

// PeriodContaining returns the complete period containing the asserted business
// date. Windows before a 30-day anchor use the same consecutive alignment.
func PeriodContaining(spec PeriodSpec, businessDate string) (Period, error) {
	if err := ValidatePeriodSpec(spec); err != nil {
		return Period{}, err
	}
	if !date(businessDate) {
		return Period{}, invalid("period business date")
	}
	d, _ := time.Parse(time.DateOnly, businessDate)
	loc, _ := periodLocation(spec.Timezone)
	if _, err := periodMidnight(d, loc); err != nil {
		return Period{}, err
	}
	switch spec.Kind {
	case "week":
		d = d.AddDate(0, 0, -(int(d.Weekday())+6)%7)
	case "year":
		d = time.Date(d.Year(), time.January, 1, 0, 0, 0, 0, time.UTC)
	case "30_day":
		anchor, _ := time.Parse(time.DateOnly, spec.Anchor)
		days := (d.Unix() - anchor.Unix()) / 86400
		remainder := (days%30 + 30) % 30
		d = d.AddDate(0, 0, -int(remainder))
	}
	return PeriodAt(spec, d.Format(time.DateOnly))
}

// PeriodAt requires an aligned inclusive start, with an exclusive end and a
// payment cutoff equal to that end. Both boundaries must be supported dates.
func PeriodAt(spec PeriodSpec, from string) (Period, error) {
	if err := ValidatePeriodSpec(spec); err != nil {
		return Period{}, err
	}
	if !date(from) {
		return Period{}, invalid("period start date")
	}
	start, _ := time.Parse(time.DateOnly, from)
	var end time.Time
	switch spec.Kind {
	case "week":
		if start.Weekday() != time.Monday {
			return Period{}, invalid("period week alignment")
		}
		end = start.AddDate(0, 0, 7)
	case "year":
		if start.Month() != time.January || start.Day() != 1 {
			return Period{}, invalid("period year alignment")
		}
		end = start.AddDate(1, 0, 0)
	case "30_day":
		anchor, _ := time.Parse(time.DateOnly, spec.Anchor)
		if (start.Unix()-anchor.Unix())/86400%30 != 0 {
			return Period{}, invalid("period window alignment")
		}
		end = start.AddDate(0, 0, 30)
	}
	if !date(end.Format(time.DateOnly)) {
		return Period{}, invalid("period end date")
	}
	loc, _ := periodLocation(spec.Timezone)
	if _, err := periodMidnight(start, loc); err != nil {
		return Period{}, err
	}
	closeAt, err := periodMidnight(end, loc)
	if err != nil {
		return Period{}, err
	}
	return Period{Kind: spec.Kind, Timezone: loc.String(), From: from, To: end.Format(time.DateOnly), PaymentsBefore: end.Format(time.DateOnly), CloseAt: closeAt}, nil
}

func NextPeriod(p Period) (Period, error) {
	spec := PeriodSpec{Kind: p.Kind, Timezone: p.Timezone}
	if p.Kind == "30_day" {
		spec.Anchor = p.From
	}
	expected, err := PeriodAt(spec, p.From)
	if err != nil {
		return Period{}, err
	}
	if p.Timezone != expected.Timezone || p.To != expected.To || p.PaymentsBefore != expected.PaymentsBefore || !p.CloseAt.Equal(expected.CloseAt) {
		return Period{}, invalid("period boundaries")
	}
	return PeriodAt(spec, p.To)
}

// Resolve midnight against every timezone interval around the civil date.
// time.Date alone silently normalizes nonexistent times and chooses one side
// of repeated times, neither of which is an acceptable report boundary.
func periodMidnight(day time.Time, loc *time.Location) (time.Time, error) {
	limit := day.Add(48 * time.Hour)
	seen := make(map[int]bool)
	var midnight time.Time
	matches := 0
	for cursor := day.Add(-48 * time.Hour); cursor.Before(limit); {
		local := cursor.In(loc)
		_, offset := local.Zone()
		if !seen[offset] {
			seen[offset] = true
			candidate := day.Add(-time.Duration(offset) * time.Second).In(loc)
			if candidate.Year() == day.Year() && candidate.Month() == day.Month() && candidate.Day() == day.Day() && candidate.Hour() == 0 && candidate.Minute() == 0 && candidate.Second() == 0 {
				midnight = candidate
				matches++
			}
		}
		_, end := local.ZoneBounds()
		if end.IsZero() || !end.Before(limit) {
			break
		}
		if !end.After(cursor) {
			return time.Time{}, invalid("period timezone transition")
		}
		cursor = end
	}
	if matches != 1 {
		return time.Time{}, invalid("nonexistent or ambiguous period midnight")
	}
	return midnight, nil
}
