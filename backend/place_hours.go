package main

import (
	"sort"
	"time"
)

// TomTom returns opening hours for the next seven days as local date-time
// ranges (search/2 with openingHours=nextSevenDays), already resolved per date,
// so there is no "Mo-Fr 08:00-18:00" rule to interpret.
type tomtomTime struct {
	Date   string `json:"date"`
	Hour   int    `json:"hour"`
	Minute int    `json:"minute"`
}

type tomtomOpeningHours struct {
	TimeRanges []struct {
		StartTime tomtomTime `json:"startTime"`
		EndTime   tomtomTime `json:"endTime"`
	} `json:"timeRanges"`
}

type openRange struct{ start, end time.Time }

func (t tomtomTime) in(zone *time.Location) (time.Time, bool) {
	day, err := time.ParseInLocation("2006-01-02", t.Date, zone)
	if err != nil || t.Hour < 0 || t.Hour > 24 || t.Minute < 0 || t.Minute > 59 {
		return time.Time{}, false
	}
	return day.Add(time.Duration(t.Hour)*time.Hour + time.Duration(t.Minute)*time.Minute), true
}

// openRanges converts TomTom's ranges to times in Brasília and joins ranges
// that touch (a place open all day is listed day by day), so 24h places are
// one long range.
func (h *tomtomOpeningHours) openRanges() []openRange {
	if h == nil {
		return nil
	}
	ranges := make([]openRange, 0, len(h.TimeRanges))
	for _, r := range h.TimeRanges {
		start, ok1 := r.StartTime.in(brt)
		end, ok2 := r.EndTime.in(brt)
		if ok1 && ok2 && end.After(start) {
			ranges = append(ranges, openRange{start, end})
		}
	}
	sort.Slice(ranges, func(i, j int) bool { return ranges[i].start.Before(ranges[j].start) })
	merged := ranges[:0]
	for _, r := range ranges {
		if n := len(merged); n > 0 && !r.start.After(merged[n-1].end.Add(time.Minute)) {
			if r.end.After(merged[n-1].end) {
				merged[n-1].end = r.end
			}
			continue
		}
		merged = append(merged, r)
	}
	return merged
}

// statusFromRanges gives the same answer as the DF search (#30): whether the
// place will be open when the person arrives, now plus the drive.
func statusFromRanges(ranges []openRange, now time.Time, travel time.Duration) string {
	if len(ranges) == 0 {
		return ""
	}
	arrival := now.Add(travel)
	for _, r := range ranges {
		if arrival.Before(r.start) || !arrival.Before(r.end) {
			continue
		}
		switch {
		case r.end.Sub(r.start) >= 24*time.Hour:
			return StatusAberto24h
		case r.end.Sub(arrival) <= fechandoEmBreveMin*time.Minute:
			return StatusFechandoEmBreve
		default:
			return StatusViavel
		}
	}
	return StatusFechado
}

// withOpeningStatus returns a copy of the places with the status computed for
// the current time, so a cached answer never shows a stale "open".
func withOpeningStatus(places []Place, now time.Time) []Place {
	out := make([]Place, len(places))
	copy(out, places)
	for i := range out {
		travel := time.Duration(0)
		if out[i].DurationS != nil {
			travel = time.Duration(*out[i].DurationS * float64(time.Second))
		}
		out[i].Status = statusFromRanges(out[i].openRanges, now, travel)
		if out[i].Status == "" && out[i].establishment {
			out[i].Status = StatusDesconhecido
		}
	}
	return out
}
