package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"elephas/internal/domain"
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
	petID := r.PathValue("pet_id")
	if petID == "" {
		RespondError(w, http.StatusBadRequest, "Missing pet_id")
		return
	}

	status := r.URL.Query().Get("status")
	memType := r.URL.Query().Get("type")

	memories, err := h.memoryRepo.GetMemoriesByPet(petID, status, memType)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if memories == nil {
		memories = []domain.Memory{}
	}

	RespondJSON(w, http.StatusOK, map[string]interface{}{
		"memories": memories,
	})
}

func (h *MemoryHandler) PutMemory(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	memoryID := r.PathValue("memory_id")
	if memoryID == "" {
		memoryID = fmt.Sprintf("mem_%d", time.Now().UnixNano())
	}

	var m domain.Memory
	if err := json.NewDecoder(r.Body).Decode(&m); err != nil {
		RespondError(w, http.StatusBadRequest, "Invalid JSON body")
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

	if err := h.memoryRepo.SaveMemory(&m); err != nil {
		RespondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	RespondJSON(w, http.StatusOK, m)
}

func (h *MemoryHandler) DeleteMemory(w http.ResponseWriter, r *http.Request) {
	memoryID := r.PathValue("memory_id")
	if memoryID == "" {
		RespondError(w, http.StatusBadRequest, "Missing memory_id")
		return
	}

	if err := h.memoryRepo.DeleteMemory(memoryID); err != nil {
		RespondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
