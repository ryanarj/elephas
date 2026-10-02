package domain

import (
	"testing"
	"time"
)

func TestCalculateLifeStage(t *testing.T) {
	now := time.Now()

	// Cat: 4 months -> Kittenhood
	kittenBirth := now.AddDate(0, -4, 0)
	stage := CalculateLifeStage(kittenBirth, SpeciesCat, 8.0, now)
	if stage.Code != LifeStagePuppyOrKitten || stage.Title != "Kittenhood" {
		t.Errorf("Expected Kittenhood, got %v (%s)", stage.Code, stage.Title)
	}

	// Cat: 14 months -> Junior (Adolescent)
	juniorBirth := now.AddDate(0, -14, 0)
	stage = CalculateLifeStage(juniorBirth, SpeciesCat, 9.0, now)
	if stage.Code != LifeStageAdolescent || stage.Title != "Junior" {
		t.Errorf("Expected Junior, got %v (%s)", stage.Code, stage.Title)
	}

	// Cat: 5 years -> Adult
	adultCatBirth := now.AddDate(-5, 0, 0)
	stage = CalculateLifeStage(adultCatBirth, SpeciesCat, 10.0, now)
	if stage.Code != LifeStageAdult {
		t.Errorf("Expected Adult, got %v", stage.Code)
	}

	// Cat: 12 years -> Senior
	seniorCatBirth := now.AddDate(-12, 0, 0)
	stage = CalculateLifeStage(seniorCatBirth, SpeciesCat, 9.0, now)
	if stage.Code != LifeStageSenior {
		t.Errorf("Expected Senior, got %v", stage.Code)
	}

	// Small Dog: 10 months -> Adolescent
	smallDogBirth := now.AddDate(0, -10, 0)
	stage = CalculateLifeStage(smallDogBirth, SpeciesDog, 15.0, now)
	if stage.Code != LifeStageAdolescent {
		t.Errorf("Expected Adolescent for small dog at 10mo, got %v", stage.Code)
	}

	// Large Dog: 7 years -> Senior
	largeDogBirth := now.AddDate(-7, 0, 0)
	stage = CalculateLifeStage(largeDogBirth, SpeciesDog, 75.0, now)
	if stage.Code != LifeStageSenior {
		t.Errorf("Expected Senior for large dog at 7yr, got %v", stage.Code)
	}
}

func TestCalculateHumanAge(t *testing.T) {
	now := time.Now()

	// 1 year dog & cat -> 15 human years
	oneYearAgo := now.AddDate(-1, 0, 0)
	dog1 := CalculateHumanAge(oneYearAgo, SpeciesDog, 35.0, now)
	cat1 := CalculateHumanAge(oneYearAgo, SpeciesCat, 9.0, now)
	if dog1 != 15 {
		t.Errorf("Expected dog 1yr to be 15, got %d", dog1)
	}
	if cat1 != 15 {
		t.Errorf("Expected cat 1yr to be 15, got %d", cat1)
	}

	// 2 years dog & cat -> 24 human years
	twoYearsAgo := now.AddDate(-2, 0, 0)
	dog2 := CalculateHumanAge(twoYearsAgo, SpeciesDog, 45.0, now)
	cat2 := CalculateHumanAge(twoYearsAgo, SpeciesCat, 10.0, now)
	if dog2 != 24 {
		t.Errorf("Expected dog 2yr to be 24, got %d", dog2)
	}
	if cat2 != 24 {
		t.Errorf("Expected cat 2yr to be 24, got %d", cat2)
	}

	// 5 years medium dog -> 24 + (3 * 5) = 39
	fiveYearsAgo := now.AddDate(-5, 0, 0)
	dog5 := CalculateHumanAge(fiveYearsAgo, SpeciesDog, 40.0, now)
	if dog5 != 39 {
		t.Errorf("Expected medium dog 5yr to be 39, got %d", dog5)
	}
}

func TestCalculateRescuePhase(t *testing.T) {
	now := time.Now()

	// Day 2 -> Decompression (Phase 1)
	adoption2DaysAgo := now.AddDate(0, 0, -1)
	phaseNum, title, daysIn, _ := CalculateRescuePhase(adoption2DaysAgo, now)
	if phaseNum != 1 || daysIn != 2 {
		t.Errorf("Expected Phase 1 Day 2, got Phase %d Day %d (%s)", phaseNum, daysIn, title)
	}

	// Day 14 -> Learning the Routine (Phase 2)
	adoption14DaysAgo := now.AddDate(0, 0, -13)
	phaseNum, title, daysIn, _ = CalculateRescuePhase(adoption14DaysAgo, now)
	if phaseNum != 2 || daysIn != 14 {
		t.Errorf("Expected Phase 2 Day 14, got Phase %d Day %d (%s)", phaseNum, daysIn, title)
	}

	// Day 45 -> Building Trust (Phase 3)
	adoption45DaysAgo := now.AddDate(0, 0, -44)
	phaseNum, title, daysIn, _ = CalculateRescuePhase(adoption45DaysAgo, now)
	if phaseNum != 3 || daysIn != 45 {
		t.Errorf("Expected Phase 3 Day 45, got Phase %d Day %d (%s)", phaseNum, daysIn, title)
	}

	// Day 120 -> Forever Family (Phase 4)
	adoption120DaysAgo := now.AddDate(0, 0, -119)
	phaseNum, title, daysIn, _ = CalculateRescuePhase(adoption120DaysAgo, now)
	if phaseNum != 4 || daysIn != 120 {
		t.Errorf("Expected Phase 4 Day 120, got Phase %d Day %d (%s)", phaseNum, daysIn, title)
	}
}

func TestCalculateHarmonyProgress(t *testing.T) {
	// Level 1: 50 XP
	h1 := CalculateHarmonyProgress(50)
	if h1.Level != 1 || h1.LevelTitle != "Seedling Bond" {
		t.Errorf("Expected Level 1 Seedling Bond, got Level %d (%s)", h1.Level, h1.LevelTitle)
	}

	// Level 2: 200 XP
	h2 := CalculateHarmonyProgress(200)
	if h2.Level != 2 || h2.LevelTitle != "Budding Trust" {
		t.Errorf("Expected Level 2 Budding Trust, got Level %d (%s)", h2.Level, h2.LevelTitle)
	}

	// Level 15: 5500 XP
	h15 := CalculateHarmonyProgress(5500)
	if h15.Level != 15 || h15.LevelTitle != "Lifetime Soulmate" {
		t.Errorf("Expected Level 15 Lifetime Soulmate, got Level %d (%s)", h15.Level, h15.LevelTitle)
	}
}
