package handler

import (
	"net/http"
	"strconv"
	"time"

	"elephas/internal/domain"
	"elephas/internal/logger"
	"elephas/internal/middleware"
	"elephas/internal/repository"
	"elephas/internal/subscription"
)

type AnalyticsHandler struct {
	petRepo      *repository.PetRepository
	checkInRepo  *repository.CheckInRepository
	incidentRepo *repository.IncidentRepository
	trainingRepo *repository.TrainingRepository
	resolver     *subscription.EntitlementResolver
}

func (h *AnalyticsHandler) WithEntitlementResolver(resolver *subscription.EntitlementResolver) *AnalyticsHandler {
	h.resolver = resolver
	return h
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
	l := logger.FromContext(r.Context())
	petID := r.PathValue("pet_id")
	if petID == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing pet_id", nil)
		return
	}

	pet, err := h.petRepo.GetPetByID(petID)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusNotFound, "Pet not found", err)
		return
	}

	dates, _ := h.checkInRepo.GetCheckInDatesDescendingContext(r.Context(), petID)
	streak := domain.CalculateStreak(dates, time.Now())

	checkIns7d, _ := h.checkInRepo.GetCheckInsByPetIDContext(r.Context(), petID, 7)
	weeklyFAS := domain.CalculateAverageFAS(checkIns7d)

	weeklyEnrichment := 0
	for _, ci := range checkIns7d {
		weeklyEnrichment += ci.MentalEnrichmentMinutes
	}

	weeklyIncidents, _ := h.incidentRepo.GetIncidentCountContext(r.Context(), petID, 7)

	sessions, _ := h.trainingRepo.GetSessionsByPetIDContext(r.Context(), petID)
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

	l.Debug("Generated metrics summary",
		"pet_id", petID,
		"streak_days", streak,
		"weekly_fas", weeklyFAS,
		"calm_success_rate", calmSuccessRate,
		"suggested_duration_seconds", suggestedDuration,
	)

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
	l := logger.FromContext(r.Context())
	petID := r.PathValue("pet_id")
	if petID == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing pet_id", nil)
		return
	}

	daysStr := r.URL.Query().Get("days")
	rangeParam := r.URL.Query().Get("range")
	days := 30
	if rangeParam == "lifetime" {
		days = 0
	} else if daysStr != "" {
		if d, err := strconv.Atoi(daysStr); err == nil && d >= 0 {
			days = d
		}
	}

	checkIns, err := h.checkInRepo.GetCheckInsByPetIDContext(r.Context(), petID, days)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, err.Error(), err)
		return
	}

	trendDir, trendMsg, avgFAS := domain.EvaluateFASTrend(checkIns)

	l.Debug("Evaluated FAS trend",
		"pet_id", petID,
		"timeframe_days", days,
		"trend_direction", trendDir,
		"average_fas", avgFAS,
		"total_checkins", len(checkIns),
	)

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
	l := logger.FromContext(r.Context())
	petID := r.PathValue("pet_id")
	if petID == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing pet_id", nil)
		return
	}

	topTriggers, total, err := h.incidentRepo.GetTopTriggersContext(r.Context(), petID)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, err.Error(), err)
		return
	}

	if topTriggers == nil {
		topTriggers = []domain.TriggerFrequencyItem{}
	}

	l.Debug("Calculated trigger frequency",
		"pet_id", petID,
		"total_incidents", total,
		"unique_triggers_count", len(topTriggers),
	)

	resp := domain.TriggerFrequencyResponse{
		PetID:                petID,
		TotalIncidentsLogged: total,
		TopTriggers:          topTriggers,
	}

	RespondJSON(w, http.StatusOK, resp)
}

func (h *AnalyticsHandler) GetClinicalReport(w http.ResponseWriter, r *http.Request) {
	l := logger.FromContext(r.Context())
	petID := r.PathValue("pet_id")
	if petID == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing pet_id", nil)
		return
	}

	userID := middleware.GetUserID(r)
	if h.resolver != nil && userID != "" {
		snap, err := h.resolver.ResolveEntitlements(r.Context(), userID)
		if err == nil && !snap.Features["clinical_report_view"] {
			middleware.Respond402(w, domain.PaymentRequiredDetail{
				Code:         domain.ErrCodeFeatureLocked,
				Message:      "Clinical veterinary behavioral report requires Calm or Thrive tier.",
				Feature:      "clinical_report_view",
				RequiredTier: domain.TierCalm,
				CurrentTier:  snap.Tier,
			})
			return
		}
	}

	pet, err := h.petRepo.GetPetByID(petID)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusNotFound, "Pet not found", err)
		return
	}

	checkIns, _ := h.checkInRepo.GetCheckInsByPetIDContext(r.Context(), petID, 30)
	trendDir, trendMsg, avgFAS := domain.EvaluateFASTrend(checkIns)

	topTriggers, totalIncidents, _ := h.incidentRepo.GetTopTriggersContext(r.Context(), petID)
	sessions, _ := h.trainingRepo.GetSessionsByPetIDContext(r.Context(), petID)

	now := time.Now()
	var birthDate time.Time
	if pet.BirthDate != nil && *pet.BirthDate != "" {
		if parsed, err := time.Parse("2006-01-02", *pet.BirthDate); err == nil {
			birthDate = parsed
		}
	}
	if birthDate.IsZero() {
		birthDate = pet.CreatedAt
	}
	lifeStage := domain.CalculateLifeStage(birthDate, pet.Species, pet.WeightLbs, now)
	humanAge := domain.CalculateHumanAge(birthDate, pet.Species, pet.WeightLbs, now)

	l.Info("Generated clinical report",
		"pet_id", petID,
		"trend_direction", trendDir,
		"total_checkins_30d", len(checkIns),
		"total_incidents_30d", totalIncidents,
		"total_sessions", len(sessions),
	)

	report := map[string]interface{}{
		"generatedAt": time.Now().Format(time.RFC3339),
		"petProfile":  pet,
		"signalment": map[string]interface{}{
			"lifeStage":          lifeStage.Title,
			"lifeStageCode":      lifeStage.Code,
			"humanAgeEquivalent": humanAge,
			"isRescue":           pet.IsRescue,
		},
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

func (h *AnalyticsHandler) GetClinicalReportPDF(w http.ResponseWriter, r *http.Request) {
	l := logger.FromContext(r.Context())
	petID := r.PathValue("pet_id")
	if petID == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing pet_id", nil)
		return
	}

	userID := middleware.GetUserID(r)
	if h.resolver != nil && userID != "" {
		snap, err := h.resolver.ResolveEntitlements(r.Context(), userID)
		if err == nil && !snap.Features["clinical_pdf_export"] {
			middleware.Respond402(w, domain.PaymentRequiredDetail{
				Code:         domain.ErrCodeFeatureLocked,
				Message:      "Clinical report PDF export requires Calm or Thrive tier.",
				Feature:      "clinical_pdf_export",
				RequiredTier: domain.TierCalm,
				CurrentTier:  snap.Tier,
			})
			return
		}
	}

	pet, err := h.petRepo.GetPetByID(petID)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusNotFound, "Pet not found", err)
		return
	}

	l.Info("Generated clean clinical PDF export",
		"pet_id", petID,
		"pet_name", pet.Name,
		"watermark", false,
	)

	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="clinical_report_`+pet.Name+`.pdf"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("%PDF-1.4 simulated clean clinical report pdf without watermark"))
}

