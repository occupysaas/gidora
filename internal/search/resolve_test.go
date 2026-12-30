package search

import (
	"testing"
	"time"

	"github.com/occupysaas/gidora/internal/jql"
)

func TestStartDate(t *testing.T) {
	for _, tt := range []struct {
		now, want time.Time
		name      string
		ok        bool
	}{
		{time.Date(2026, 12, 29, 15, 4, 5, 0, time.UTC), time.Date(2026, 12, 29, 0, 0, 0, 0, time.UTC), "startOfDay()", true},
		{time.Date(2026, 12, 27, 23, 59, 59, 0, time.UTC), time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC), "startOfWeek()", true},
		{time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), "startOfWeek()", true},
		{time.Date(2026, 12, 29, 15, 4, 5, 0, time.UTC), time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), "startOfMonth()", true},
		{time.Date(2026, 12, 29, 15, 4, 5, 0, time.UTC), time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), "startOfYear()", true},
		{time.Date(2026, 12, 29, 15, 4, 5, 0, time.UTC), time.Time{}, "startOfQuarter()", false},
	} {
		got, ok := dateValue(tt.now, jql.Value{Kind: jql.StartOf, Text: tt.name})
		if ok != tt.ok || !got.Equal(tt.want) {
			t.Errorf("%s at %v = %v, %v; want %v, %v", tt.name, tt.now, got, ok, tt.want, tt.ok)
		}
	}
}
