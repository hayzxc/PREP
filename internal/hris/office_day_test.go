package hris

import (
	"testing"
	"time"
)

func TestHRIS05_WorkDayFollowsOfficeTimezone(t *testing.T) {
	office, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Fatalf("load location: %v", err)
	}
	svc := &Service{office: office}
	cases := map[string]string{
		"2026-12-20T16:59:00Z": "2026-12-20",
		"2026-12-20T17:00:00Z": "2026-12-21",
		"2026-12-20T23:30:00Z": "2026-12-21",
	}
	for instant, want := range cases {
		now, err := time.Parse(time.RFC3339, instant)
		if err != nil {
			t.Fatalf("parse %s: %v", instant, err)
		}
		svc.now = func() time.Time { return now }
		if got := svc.today().Format(time.DateOnly); got != want {
			t.Errorf("work day at %s = %s, want %s", instant, got, want)
		}
	}
}
