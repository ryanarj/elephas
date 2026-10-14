package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"elephas/internal/domain"
	"elephas/internal/logger"
	"elephas/internal/middleware"
	"elephas/internal/repository"
)

type MemoryHandler struct {
	memoryRepo *repository.MemoryRepository
}

func NewMemoryHandler(memoryRepo *repository.MemoryRepository) *MemoryHandler {
	return &MemoryHandler{memoryRepo: memoryRepo}
}

func (h *MemoryHandler) GetMemories(w http.ResponseWriter, r *http.Request) {
	l := logger.FromContext(r.Context())
	petID := r.PathValue("pet_id")
	if petID == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing pet_id", nil)
		return
	}

	status := r.URL.Query().Get("status")
	memType := r.URL.Query().Get("type")

	memories, err := h.memoryRepo.GetMemoriesByPetContext(r.Context(), petID, status, memType)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, err.Error(), err)
		return
	}

	if memories == nil {
		memories = []domain.Memory{}
	}

	l.Debug("Retrieved memories for pet",
		"pet_id", petID,
		"status", status,
		"type", memType,
		"count", len(memories),
	)

	RespondJSON(w, http.StatusOK, map[string]interface{}{
		"memories": memories,
	})
}

func (h *MemoryHandler) PutMemory(w http.ResponseWriter, r *http.Request) {
	l := logger.FromContext(r.Context())
	userID := middleware.GetUserID(r)
	memoryID := r.PathValue("memory_id")
	if memoryID == "" {
		memoryID = fmt.Sprintf("mem_%d", time.Now().UnixNano())
	}

	var m domain.Memory
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Invalid JSON body", err)
		return
	}

	m.MemoryID = memoryID
	m.UserID = userID
	if m.Status == "" {
		m.Status = domain.MemoryStatusActive
	}
	if m.Type == "" {
		m.Type = domain.MemoryBehavior
	}

	if err := h.memoryRepo.SaveMemoryContext(r.Context(), &m); err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, err.Error(), err)
		return
	}

	l.Info("Memory saved",
		"memory_id", m.MemoryID,
		"pet_id", m.PetID,
		"user_id", m.UserID,
		"type", m.Type,
		"status", m.Status,
	)

	RespondJSON(w, http.StatusOK, m)
}

func (h *MemoryHandler) DeleteMemory(w http.ResponseWriter, r *http.Request) {
	l := logger.FromContext(r.Context())
	memoryID := r.PathValue("memory_id")
	if memoryID == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing memory_id", nil)
		return
	}

	if err := h.memoryRepo.DeleteMemoryContext(r.Context(), memoryID); err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, err.Error(), err)
		return
	}

	l.Info("Memory deleted", "memory_id", memoryID)

	w.WriteHeader(http.StatusNoContent)
}
