package issues

import (
	"encoding/json"

	"github.com/occupysaas/gidora/internal/api"
	"github.com/occupysaas/gidora/internal/worktime"
)

func setTracking(i *issue, raw json.RawMessage) string {
	if isNull(raw) {
		i.original, i.remaining = nil, nil
		return ""
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || len(fields) == 0 {
		return "Send an original or remaining estimate."
	}
	for key, value := range fields {
		var target **int64
		switch key {
		case "originalEstimate":
			target = &i.original
		case "remainingEstimate":
			target = &i.remaining
		default:
			return "Only originalEstimate and remainingEstimate can be set."
		}
		if isNull(value) {
			*target = nil
			continue
		}
		var text string
		if json.Unmarshal(value, &text) != nil {
			return "Enter a duration."
		}
		seconds, ok := worktime.Parse(text)
		if !ok {
			return "Enter a duration such as 1d 2h."
		}
		*target = &seconds
	}
	if _, sent := fields["remainingEstimate"]; !sent && i.remaining == nil {
		i.remaining = i.original
	}
	return ""
}

func formatted(seconds *int64) *string {
	if seconds == nil {
		return nil
	}
	return new(worktime.Format(*seconds))
}

// worked is the time spent, if there is any work.
func (i issue) worked() *int64 {
	if i.spent == 0 {
		return nil
	}
	return &i.spent
}

func (i issue) tracking() *api.TimeTrackingDetails {
	return &api.TimeTrackingDetails{
		OriginalEstimate: formatted(i.original), OriginalEstimateSeconds: i.original,
		RemainingEstimate: formatted(i.remaining), RemainingEstimateSeconds: i.remaining,
		TimeSpent: formatted(i.worked()), TimeSpentSeconds: i.worked(),
	}
}
