package finance

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestPeriodLiteralBoundaries(t *testing.T) {
	tests := []struct {
		name, kind, zone, anchor, date, from, to, close string
	}{
		{"UTC Sunday", "week", "", "", "2026-12-13", "2026-12-07", "2026-12-14", "2026-12-14T00:00:00Z"},
		{"UTC Monday", "week", "UTC", "", "2026-12-14", "2026-12-14", "2026-12-21", "2026-12-21T00:00:00Z"},
		{"Kolkata year crossing", "week", "Asia/Kolkata", "", "2027-01-01", "2026-12-28", "2027-01-04", "2027-01-03T18:30:00Z"},
		{"spring DST", "week", "America/New_York", "", "2026-03-08", "2026-03-02", "2026-03-09", "2026-03-09T04:00:00Z"},
		{"fall DST", "week", "America/New_York", "", "2026-11-01", "2026-10-26", "2026-11-02", "2026-11-02T05:00:00Z"},
		{"leap annual", "year", "UTC", "", "2024-02-29", "2024-01-01", "2025-01-01", "2025-01-01T00:00:00Z"},
		{"Kolkata annual", "year", "Asia/Kolkata", "", "2026-12-31", "2026-01-01", "2027-01-01", "2026-12-31T18:30:00Z"},
		{"thirty year crossing", "30_day", "UTC", "2026-12-20", "2027-01-18", "2026-12-20", "2027-01-19", "2027-01-19T00:00:00Z"},
		{"thirty exclusive", "30_day", "UTC", "2026-12-20", "2027-01-19", "2027-01-19", "2027-02-18", "2027-02-18T00:00:00Z"},
		{"thirty before anchor", "30_day", "UTC", "2026-12-20", "2026-12-19", "2026-11-20", "2026-12-20", "2026-12-20T00:00:00Z"},
		{"thirty leap", "30_day", "UTC", "2024-02-01", "2024-02-29", "2024-02-01", "2024-03-02", "2024-03-02T00:00:00Z"},
		{"thirty DST", "30_day", "America/New_York", "2026-03-01", "2026-03-30", "2026-03-01", "2026-03-31", "2026-03-31T04:00:00Z"},
		{"lower bound", "week", "UTC", "", "1900-01-01", "1900-01-01", "1900-01-08", "1900-01-08T00:00:00Z"},
		{"last complete annual", "year", "UTC", "", "9998-12-31", "9998-01-01", "9999-01-01", "9999-01-01T00:00:00Z"},
		{"wide anchor difference", "30_day", "UTC", "1900-01-01", "9998-12-31", "9998-12-23", "9999-01-22", "9999-01-22T00:00:00Z"},
		{"wide reverse anchor", "30_day", "UTC", "9999-01-22", "1900-01-01", "1900-01-01", "1900-01-31", "1900-01-31T00:00:00Z"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			spec := PeriodSpec{Kind: tc.kind, Timezone: tc.zone, Anchor: tc.anchor}
			p, err := PeriodContaining(spec, tc.date)
			if err != nil {
				t.Fatal(err)
			}
			if p.From != tc.from || p.To != tc.to || p.PaymentsBefore != tc.to || p.Kind != tc.kind || p.CloseAt.UTC().Format(time.RFC3339) != tc.close {
				t.Fatalf("unexpected period: %+v", p)
			}
			zone := tc.zone
			if zone == "" {
				zone = "UTC"
			}
			if p.Timezone != zone {
				t.Fatalf("timezone %q", p.Timezone)
			}
			at, err := PeriodAt(spec, tc.from)
			if err != nil || at.Kind != p.Kind || at.Timezone != p.Timezone || at.From != p.From || at.To != p.To || at.PaymentsBefore != p.PaymentsBefore || !at.CloseAt.Equal(p.CloseAt) {
				t.Fatalf("PeriodAt differs: %+v %v", at, err)
			}
		})
	}
}

func TestPeriodRejectsInvalidInput(t *testing.T) {
	for _, spec := range []PeriodSpec{
		{}, {Kind: "month"}, {Kind: "week", Timezone: "Mars/Station"}, {Kind: "week", Timezone: "Local"},
		{Kind: "year", Timezone: "+05:30"}, {Kind: "week", Anchor: "2026-01-01"},
		{Kind: "30_day"}, {Kind: "30_day", Anchor: "2026-02-29"}, {Kind: "30_day", Anchor: "1899-12-31"},
	} {
		if err := ValidatePeriodSpec(spec); err == nil {
			t.Errorf("accepted spec %+v", spec)
		}
		if _, err := PeriodContaining(spec, "2026-01-01"); err == nil {
			t.Errorf("accepted containing spec %+v", spec)
		}
		if _, err := PeriodAt(spec, "2026-01-01"); err == nil {
			t.Errorf("accepted at spec %+v", spec)
		}
	}
	for _, d := range []string{"", "2026-1-01", "2026-01-1", "2026-02-29", "1900-02-29", "1899-12-31", "10000-01-01", "2026-01-01T00:00:00Z", " 2026-01-01"} {
		if _, err := PeriodContaining(PeriodSpec{Kind: "week"}, d); err == nil {
			t.Errorf("accepted containing date %q", d)
		}
		if _, err := PeriodAt(PeriodSpec{Kind: "week"}, d); err == nil {
			t.Errorf("accepted start date %q", d)
		}
	}
	for _, tc := range []struct {
		spec PeriodSpec
		from string
	}{
		{PeriodSpec{Kind: "week"}, "2026-12-08"},
		{PeriodSpec{Kind: "year"}, "2026-02-01"},
		{PeriodSpec{Kind: "30_day", Anchor: "2026-01-01"}, "2026-01-30"},
		{PeriodSpec{Kind: "year"}, "9999-01-01"},
		{PeriodSpec{Kind: "week"}, "9999-12-27"},
		{PeriodSpec{Kind: "30_day", Anchor: "9999-12-20"}, "9999-12-20"},
	} {
		if _, err := PeriodAt(tc.spec, tc.from); err == nil {
			t.Errorf("accepted unaligned or overflowing period %+v %q", tc.spec, tc.from)
		}
	}
	if _, err := PeriodContaining(PeriodSpec{Kind: "30_day", Anchor: "1900-01-02"}, "1900-01-01"); err == nil {
		t.Fatal("accepted containing window starting before supported dates")
	}
}

func TestPeriodNextUsesCivilDaysAndValidatesInput(t *testing.T) {
	for _, tc := range []struct {
		spec                    PeriodSpec
		from, nextTo, nextClose string
	}{
		{PeriodSpec{Kind: "week", Timezone: "America/New_York"}, "2026-02-23", "2026-03-09", "2026-03-09T04:00:00Z"},
		{PeriodSpec{Kind: "week", Timezone: "America/New_York"}, "2026-10-19", "2026-11-02", "2026-11-02T05:00:00Z"},
		{PeriodSpec{Kind: "30_day", Timezone: "America/New_York", Anchor: "2026-01-30"}, "2026-01-30", "2026-03-31", "2026-03-31T04:00:00Z"},
		{PeriodSpec{Kind: "year"}, "2023-01-01", "2025-01-01", "2025-01-01T00:00:00Z"},
	} {
		p, err := PeriodAt(tc.spec, tc.from)
		if err != nil {
			t.Fatal(err)
		}
		next, err := NextPeriod(p)
		if err != nil || next.From != p.To || next.To != tc.nextTo || next.CloseAt.UTC().Format(time.RFC3339) != tc.nextClose {
			t.Fatalf("unexpected next %+v %v", next, err)
		}
		for _, mutate := range []func(*Period){
			func(p *Period) { p.To = "2027-01-01" },
			func(p *Period) { p.PaymentsBefore = "2027-01-01" },
			func(p *Period) { p.CloseAt = p.CloseAt.Add(time.Second) },
			func(p *Period) { p.Timezone = "" },
			func(p *Period) { p.From = "bad" },
		} {
			bad := p
			mutate(&bad)
			if _, err := NextPeriod(bad); err == nil {
				t.Errorf("accepted forged period %+v", bad)
			}
		}
	}
}

func TestPeriodRejectsSkippedAndRepeatedMidnights(t *testing.T) {
	for _, tc := range []struct{ zone, day string }{
		{"Pacific/Apia", "2011-12-30"},
		{"America/Sao_Paulo", "2018-11-04"},
		{"America/Havana", "2020-11-01"},
	} {
		if err := ValidatePeriodSpec(PeriodSpec{Kind: "30_day", Timezone: tc.zone, Anchor: tc.day}); err == nil {
			t.Errorf("accepted invalid anchor midnight %s %s", tc.zone, tc.day)
		}
		if _, err := PeriodAt(PeriodSpec{Kind: "30_day", Timezone: tc.zone, Anchor: tc.day}, tc.day); err == nil {
			t.Errorf("accepted invalid midnight %s %s", tc.zone, tc.day)
		}
		if _, err := PeriodContaining(PeriodSpec{Kind: "week", Timezone: tc.zone}, tc.day); err == nil {
			t.Errorf("accepted invalid business midnight %s %s", tc.zone, tc.day)
		}
	}
	if _, err := PeriodAt(PeriodSpec{Kind: "30_day", Timezone: "Pacific/Apia", Anchor: "2011-11-30"}, "2011-11-30"); err == nil {
		t.Fatal("accepted skipped exclusive boundary")
	}
}

func TestPeriodJSON(t *testing.T) {
	p, err := PeriodAt(PeriodSpec{Kind: "week"}, "2026-12-07")
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"kind", "timezone", "from", "to", "payments_before", "close_at"} {
		if !strings.Contains(string(b), `"`+key+`":`) {
			t.Errorf("missing key %s: %s", key, b)
		}
	}
}
