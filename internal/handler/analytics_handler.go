package handler

import (
	"net/http"
	"strconv"
	"time"

	"elephas/internal/domain"
	"elephas/internal/repository"
)

type AnalyticsHandler struct {
	petRepo      *repository.PetRepository
	checkInRepo  *repository.CheckInRepository
	incidentRepo *repository.IncidentRepository
	trainingRepo *repository.TrainingRepository
}

func NewAnalyticsHandler(
	petRepo *repository.PetRepository,
	checkInRepo *repository.CheckInRepository,
	incidentRepo *repository.IncidentRepository,
	trainingRepo *repository.TrainingRepository,
) *AnalyticsHandler {
	return &AnalyticsHandler{
		petRepo:      petRepo,
		checkInRepo:  checkInRepo,
		incidentRepo: incidentRepo,
		trainingRepo: trainingRepo,
	}
}

func (h *AnalyticsHandler) GetMetricsSummary(w http.ResponseWriter, r *http.Request) {
	petID := r.PathValue("pet_id")
	if petID == "" {
		RespondError(w, http.StatusBadRequest, "Missing pet_id")
		return
	}

	pet, err := h.petRepo.GetPetByID(petID)
	if err != nil {
		RespondError(w, http.StatusNotFound, "Pet not found")
		return
	}

	dates, _ := h.checkInRepo.GetCheckInDatesDescending(petID)
	streak := domain.CalculateStreak(dates, time.Now())

	checkIns7d, _ := h.checkInRepo.GetCheckInsByPetID(petID, 7)
	weeklyFAS := domain.CalculateAverageFAS(checkIns7d)

	weeklyEnrichment := 0
	for _, ci := range checkIns7d {
		weeklyEnrichment += ci.MentalEnrichmentMinutes
	}

	weeklyIncidents, _ := h.incidentRepo.GetIncidentCount(petID, 7)

	sessions, _ := h.trainingRepo.GetSessionsByPetID(petID)
	calmSuccessRate := domain.CalculateCalmSuccessRate(sessions)
	consecutiveCalm := domain.CalculateConsecutiveCalmDepartures(sessions)

	targetDur := 30
	var lastOutcome domain.SessionOutcome = domain.OutcomeCalm
	var lastActual int = 30
	if len(sessions) > 0 {
		targetDur = sessions[0].TargetDurationSeconds
		lastOutcome = sessions[0].OutcomeRating
		lastActual = sessions[0].ActualDurationSeconds
	}
	suggestedDuration := domain.CalculateAdaptiveDepartureDuration(lastOutcome, lastActual, targetDur, consecutiveCalm)

	resp := domain.MetricsSummaryResponse{
		PetID:   pet.ID,
		PetName: pet.Name,
		Metrics: domain.MetricsSummary{
			CheckInStreakDays:                 streak,
			WeeklyAverageFAS:                  weeklyFAS,
			WeeklyEnrichmentMinutes:           weeklyEnrichment,
			WeeklyIncidentCount:               weeklyIncidents,
			CalmSuccessRatePercentage:         calmSuccessRate,
			ConsecutiveCalmDepartures:         consecutiveCalm,
			SuggestedDepartureDurationSeconds: suggestedDuration,
			IsHighRiskBiteHistory:             pet.DunbarBiteLevel >= 3,
			BaselineFAS:                       pet.BaselineFAS,
			DunbarBiteLevel:                   pet.DunbarBiteLevel,
		},
	}

	RespondJSON(w, http.StatusOK, resp)
}

func (h *AnalyticsHandler) GetFASTrend(w http.ResponseWriter, r *http.Request) {
	petID := r.PathValue("pet_id")
	if petID == "" {
		RespondError(w, http.StatusBadRequest, "Missing pet_id")
		return
	}

	daysStr := r.URL.Query().Get("days")
	days := 30
	if daysStr != "" {
		if d, err := strconv.Atoi(daysStr); err == nil && d > 0 {
			days = d
		}
	}

	checkIns, err := h.checkInRepo.GetCheckInsByPetID(petID, days)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	trendDir, trendMsg, avgFAS := domain.EvaluateFASTrend(checkIns)

	dataPoints := make([]domain.DailyCheckInPoint, 0, len(checkIns))
	for _, ci := range checkIns {
		dataPoints = append(dataPoints, domain.DailyCheckInPoint{
			Date:                    ci.CheckInDate,
			FASScore:                ci.FASScore,
			ExerciseMinutes:         ci.ExerciseMinutes,
			MentalEnrichmentMinutes: ci.MentalEnrichmentMinutes,
			SleepQuality:            ci.SleepQuality,
		})
	}

	resp := domain.FASTrendResponse{
		PetID:         petID,
		TimeframeDays: days,
		Summary: domain.FASTrendSummary{
			AverageFAS:     avgFAS,
			TrendDirection: trendDir,
			TrendMessage:   trendMsg,
			TotalCheckIns:  len(checkIns),
		},
		DataPoints: dataPoints,
	}

	RespondJSON(w, http.StatusOK, resp)
}

func (h *AnalyticsHandler) GetTriggerFrequency(w http.ResponseWriter, r *http.Request) {
	petID := r.PathValue("pet_id")
	if petID == "" {
		RespondError(w, http.StatusBadRequest, "Missing pet_id")
		return
	}

	topTriggers, total, err := h.incidentRepo.GetTopTriggers(petID)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if topTriggers == nil {
		topTriggers = []domain.TriggerFrequencyItem{}
	}

	resp := domain.TriggerFrequencyResponse{
		PetID:                petID,
		TotalIncidentsLogged: total,
		TopTriggers:          topTriggers,
	}

	RespondJSON(w, http.StatusOK, resp)
}

func (h *AnalyticsHandler) GetClinicalReport(w http.ResponseWriter, r *http.Request) {
	petID := r.PathValue("pet_id")
	if petID == "" {
		RespondError(w, http.StatusBadRequest, "Missing pet_id")
		return
	}

	pet, err := h.petRepo.GetPetByID(petID)
	if err != nil {
		RespondError(w, http.StatusNotFound, "Pet not found")
		return
	}

	checkIns, _ := h.checkInRepo.GetCheckInsByPetID(petID, 30)
	trendDir, trendMsg, avgFAS := domain.EvaluateFASTrend(checkIns)

	topTriggers, totalIncidents, _ := h.incidentRepo.GetTopTriggers(petID)
	sessions, _ := h.trainingRepo.GetSessionsByPetID(petID)

	report := map[string]interface{}{
		"generatedAt": time.Now().Format(time.RFC3339),
		"petProfile":  pet,
		"longitudinal30DaySummary": map[string]interface{}{
			"averageFAS":     avgFAS,
			"trendDirection": trendDir,
			"trendMessage":   trendMsg,
			"totalCheckIns":  len(checkIns),
		},
		"triggerIncidentOverview": map[string]interface{}{
			"totalIncidentsLogged": totalIncidents,
			"topTriggers":          topTriggers,
		},
		"trainingPerformance": map[string]interface{}{
			"totalSessions":   len(sessions),
			"calmSuccessRate": domain.CalculateCalmSuccessRate(sessions),
		},
	}

	RespondJSON(w, http.StatusOK, report)
}
