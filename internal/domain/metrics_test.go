package domain

import (
	"testing"
	"time"
)

func TestCalculateStreak(t *testing.T) {
	refTime, _ := time.Parse("2006-01-02", "2026-09-26")

	tests := []struct {
		name     string
		dates    []string
		expected int
	}{
		{
			name:     "Empty check-ins",
			dates:    []string{},
			expected: 0,
		},
		{
			name:     "Check-in today only",
			dates:    []string{"2026-09-26"},
			expected: 1,
		},
		{
			name:     "Check-in 3 consecutive days including today",
			dates:    []string{"2026-09-26", "2026-09-25", "2026-09-24"},
			expected: 3,
		},
		{
			name:     "Check-in 2 consecutive days starting yesterday",
			dates:    []string{"2026-09-25", "2026-09-24"},
			expected: 2,
		},
		{
			name:     "Broken streak 2 days ago",
			dates:    []string{"2026-09-26", "2026-09-24"},
			expected: 1,
		},
		{
			name:     "Expired streak",
			dates:    []string{"2026-09-20"},
			expected: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CalculateStreak(tt.dates, refTime)
			if got != tt.expected {
				t.Errorf("CalculateStreak() = %v, want %v", got, tt.expected)
			}
		})
	}
}

func TestCalculateAverageFAS(t *testing.T) {
	if got := CalculateAverageFAS(nil); got != 0.0 {
		t.Errorf("Expected 0.0 for nil check-ins, got %f", got)
	}

	checkIns := []DailyCheckIn{
		{FASScore: 2},
		{FASScore: 3},
		{FASScore: 4},
	}
	if got := CalculateAverageFAS(checkIns); got != 3.0 {
		t.Errorf("Expected 3.0 for avg FAS, got %f", got)
	}
}

func TestCalculateAdaptiveDepartureDuration(t *testing.T) {
	// Distressed case
	got := CalculateAdaptiveDepartureDuration(OutcomeDistressed, 40, 60, 0)
	// 0.7 * 40 = 28 => round to nearest 5 => 30
	if got != 30 {
		t.Errorf("Distressed duration = %v, want 30", got)
	}

	// Distressed case with small actual duration
	gotMin := CalculateAdaptiveDepartureDuration(OutcomeDistressed, 10, 30, 0)
	// 0.7 * 10 = 7 => round to nearest 5 => 5, but min is 15
	if gotMin != 15 {
		t.Errorf("Distressed min duration = %v, want 15", gotMin)
	}

	// 3 consecutive calm departures => increase target
	gotCalm := CalculateAdaptiveDepartureDuration(OutcomeCalm, 30, 30, 3)
	// 0.15 * 30 = 4.5 => min step 15 => newTarget = 45 => rounded to 5 = 45
	if gotCalm != 45 {
		t.Errorf("3 calm departures duration = %v, want 45", gotCalm)
	}

	// Normal calm case (< 3 consecutive calm)
	gotNormal := CalculateAdaptiveDepartureDuration(OutcomeCalm, 30, 30, 2)
	if gotNormal != 30 {
		t.Errorf("Normal calm duration = %v, want 30", gotNormal)
	}

	// Target duration <= 0
	if gotZero := CalculateAdaptiveDepartureDuration(OutcomeAlert, 0, 0, 0); gotZero != 15 {
		t.Errorf("Expected 15 for zero target, got %d", gotZero)
	}
}

func TestEvaluateFASTrend(t *testing.T) {
	// Empty check-ins
	dirEmpty, _, avgEmpty := EvaluateFASTrend(nil)
	if dirEmpty != "stable" || avgEmpty != 0.0 {
		t.Errorf("Expected stable for empty check-ins")
	}

	// Single check-in
	dirSingle, _, avgSingle := EvaluateFASTrend([]DailyCheckIn{{FASScore: 3}})
	if dirSingle != "stable" || avgSingle != 3.0 {
		t.Errorf("Expected stable for single check-in")
	}

	// Improving trend: first half higher FAS, second half lower FAS
	checkIns := []DailyCheckIn{
		{FASScore: 4},
		{FASScore: 4},
		{FASScore: 1},
		{FASScore: 1},
	}
	dir, _, avg := EvaluateFASTrend(checkIns)
	if dir != "improving" {
		t.Errorf("EvaluateFASTrend() dir = %v, want improving", dir)
	}
	if avg != 2.5 {
		t.Errorf("EvaluateFASTrend() avg = %v, want 2.5", avg)
	}

	// Elevated trend: first half lower FAS, second half higher FAS
	elevatedCheckIns := []DailyCheckIn{
		{FASScore: 1},
		{FASScore: 1},
		{FASScore: 4},
		{FASScore: 4},
	}
	dirElevated, _, _ := EvaluateFASTrend(elevatedCheckIns)
	if dirElevated != "elevated" {
		t.Errorf("EvaluateFASTrend() dir = %v, want elevated", dirElevated)
	}

	// Stable trend: negligible difference between halves
	stableCheckIns := []DailyCheckIn{
		{FASScore: 2},
		{FASScore: 2},
		{FASScore: 2},
		{FASScore: 2},
	}
	dirStable, _, _ := EvaluateFASTrend(stableCheckIns)
	if dirStable != "stable" {
		t.Errorf("EvaluateFASTrend() dir = %v, want stable", dirStable)
	}
}

func TestCalculateCalmSuccessRate(t *testing.T) {
	if got := CalculateCalmSuccessRate(nil); got != 0.0 {
		t.Errorf("Expected 0.0 for nil sessions, got %f", got)
	}

	sessions := []TrainingSession{
		{OutcomeRating: OutcomeCalm},
		{OutcomeRating: OutcomeAlert},
		{OutcomeRating: OutcomeCalm},
		{OutcomeRating: OutcomeDistressed},
	}
	// 2/4 = 50.0%
	if got := CalculateCalmSuccessRate(sessions); got != 50.0 {
		t.Errorf("Expected 50.0, got %f", got)
	}
}

func TestCalculateConsecutiveCalmDepartures(t *testing.T) {
	sessions := []TrainingSession{
		{ToolType: ToolDeparture, OutcomeRating: OutcomeCalm},
		{ToolType: ToolDeparture, OutcomeRating: OutcomeCalm},
		{ToolType: ToolSoundDesensitization, OutcomeRating: OutcomeAlert}, // Ignored because toolType != departure
		{ToolType: ToolDeparture, OutcomeRating: OutcomeCalm},
		{ToolType: ToolDeparture, OutcomeRating: OutcomeDistressed}, // Breaks the streak
		{ToolType: ToolDeparture, OutcomeRating: OutcomeCalm},
	}

	if got := CalculateConsecutiveCalmDepartures(sessions); got != 3 {
		t.Errorf("Expected 3 consecutive calm departures, got %d", got)
	}
}
