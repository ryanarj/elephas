package domain

import (
	"math"
	"time"
)

// CalculateStreak computes consecutive days with daily check-ins up to today or yesterday.
// checkInDates should be formatted as YYYY-MM-DD string slice sorted descending.
func CalculateStreak(checkInDates []string, refTime time.Time) int {
	if len(checkInDates) == 0 {
		return 0
	}

	dateMap := make(map[string]bool)
	for _, d := range checkInDates {
		dateMap[d] = true
	}

	todayStr := refTime.Format("2006-01-02")
	yesterdayStr := refTime.AddDate(0, 0, -1).Format("2006-01-02")

	var current time.Time
	if dateMap[todayStr] {
		current = refTime
	} else if dateMap[yesterdayStr] {
		current = refTime.AddDate(0, 0, -1)
	} else {
		return 0
	}

	streak := 0
	for {
		dateStr := current.Format("2006-01-02")
		if dateMap[dateStr] {
			streak++
			current = current.AddDate(0, 0, -1)
		} else {
			break
		}
	}

	return streak
}

// CalculateAverageFAS computes the arithmetic mean of FAS scores.
func CalculateAverageFAS(checkIns []DailyCheckIn) float64 {
	if len(checkIns) == 0 {
		return 0.0
	}
	var sum int
	for _, ci := range checkIns {
		sum += ci.FASScore
	}
	mean := float64(sum) / float64(len(checkIns))
	return math.Round(mean*10) / 10
}

// EvaluateFASTrend compares the mean of the first half vs second half of check-ins.
// checkIns are assumed to be chronologically ordered (oldest to newest).
func EvaluateFASTrend(checkIns []DailyCheckIn) (direction string, message string, avg float64) {
	if len(checkIns) == 0 {
		return "stable", "→ Behavior stable", 0.0
	}

	totalAvg := CalculateAverageFAS(checkIns)
	n := len(checkIns)

	if n == 1 {
		return "stable", "→ Behavior stable", totalAvg
	}

	mid := n / 2
	firstHalf := checkIns[:mid]
	secondHalf := checkIns[mid:]

	mean1 := CalculateAverageFAS(firstHalf)
	mean2 := CalculateAverageFAS(secondHalf)

	if mean2 < mean1-0.3 {
		return "improving", "↓ Desensitization improving", totalAvg
	} else if mean2 > mean1+0.3 {
		return "elevated", "↑ Stress elevated", totalAvg
	}

	return "stable", "→ Behavior stable", totalAvg
}

// RoundToMultipleOfFive rounds an integer to the nearest multiple of 5.
func RoundToMultipleOfFive(val int) int {
	return int(math.Round(float64(val)/5.0) * 5)
}

// CalculateAdaptiveDepartureDuration implements Julie Naismith subthreshold progression:
// - If latest session = "distressed" => max(15, round_5(0.7 * actualDuration))
// - If consecutiveCalm >= 3 => round_5(target + max(15, 0.15 * target))
// - Else => target
func CalculateAdaptiveDepartureDuration(latestOutcome SessionOutcome, actualDuration int, targetDuration int, consecutiveCalm int) int {
	if latestOutcome == OutcomeDistressed {
		reduced := int(0.7 * float64(actualDuration))
		rounded := RoundToMultipleOfFive(reduced)
		if rounded < 15 {
			return 15
		}
		return rounded
	}

	if consecutiveCalm >= 3 {
		step := int(0.15 * float64(targetDuration))
		if step < 15 {
			step = 15
		}
		newTarget := targetDuration + step
		return RoundToMultipleOfFive(newTarget)
	}

	if targetDuration <= 0 {
		return 15
	}
	return targetDuration
}

// CalculateCalmSuccessRate calculates (calm count / total sessions) * 100
func CalculateCalmSuccessRate(sessions []TrainingSession) float64 {
	if len(sessions) == 0 {
		return 0.0
	}
	calmCount := 0
	for _, s := range sessions {
		if s.OutcomeRating == OutcomeCalm {
			calmCount++
		}
	}
	rate := (float64(calmCount) / float64(len(sessions))) * 100.0
	return math.Round(rate*10) / 10
}

// CalculateConsecutiveCalmDepartures counts consecutive departure sessions rated "calm", ordered by timestamp desc.
func CalculateConsecutiveCalmDepartures(sessions []TrainingSession) int {
	count := 0
	for _, s := range sessions {
		if s.ToolType == ToolDeparture {
			if s.OutcomeRating == OutcomeCalm {
				count++
			} else {
				break
			}
		}
	}
	return count
}
