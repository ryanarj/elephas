package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"elephas/internal/domain"
)

func TestMetricsSummaryEndpointStructure(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/pets/{pet_id}/metrics/summary", func(w http.ResponseWriter, r *http.Request) {
		petID := r.PathValue("pet_id")
		resp := domain.MetricsSummaryResponse{
			PetID:   petID,
			PetName: "Luna",
			Metrics: domain.MetricsSummary{
				CheckInStreakDays:                 12,
				WeeklyAverageFAS:                  1.8,
				WeeklyEnrichmentMinutes:           105,
				WeeklyIncidentCount:               1,
				CalmSuccessRatePercentage:         85.7,
				ConsecutiveCalmDepartures:         4,
				SuggestedDepartureDurationSeconds: 45,
				IsHighRiskBiteHistory:             false,
				BaselineFAS:                       2,
				DunbarBiteLevel:                   0,
			},
		}
		RespondJSON(w, http.StatusOK, resp)
	})

	req := httptest.NewRequest("GET", "/api/v1/pets/3fa85f64-5717-4562-b3fc-2c963f66afa6/metrics/summary", nil)
	rec := httptest.NewRecorder()

	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("Expected HTTP 200, got %d", rec.Code)
	}

	var resp domain.MetricsSummaryResponse
	if err := json.NewDecoder(rec.Body).Decode(&resp); err != nil {
		t.Fatalf("Failed to decode JSON response: %v", err)
	}

	if resp.PetID != "3fa85f64-5717-4562-b3fc-2c963f66afa6" {
		t.Errorf("Unexpected PetID: %s", resp.PetID)
	}
	if resp.Metrics.CheckInStreakDays != 12 {
		t.Errorf("Unexpected streak: %d", resp.Metrics.CheckInStreakDays)
	}
	if resp.Metrics.WeeklyAverageFAS != 1.8 {
		t.Errorf("Unexpected weekly avg FAS: %f", resp.Metrics.WeeklyAverageFAS)
	}
}
