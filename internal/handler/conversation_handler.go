package handler

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"elephas/internal/domain"
	"elephas/internal/middleware"
	"elephas/internal/repository"
)

type ConversationHandler struct {
	convRepo   *repository.ConversationRepository
	memoryRepo *repository.MemoryRepository
}

func NewConversationHandler(convRepo *repository.ConversationRepository, memoryRepo *repository.MemoryRepository) *ConversationHandler {
	return &ConversationHandler{
		convRepo:   convRepo,
		memoryRepo: memoryRepo,
	}
}

func (h *ConversationHandler) CreateConversation(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)

	var req struct {
		PetID string `json:"pet_id"`
		Title string `json:"title"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		RespondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}

	if req.PetID == "" {
		RespondError(w, http.StatusBadRequest, "Missing pet_id")
		return
	}

	convID := fmt.Sprintf("cnv_%d", time.Now().UnixNano())
	conv := domain.Conversation{
		ConversationID: convID,
		UserID:         userID,
		PetID:          req.PetID,
		Title:          req.Title,
		Status:         domain.ConversationStatusActive,
	}

	if err := h.convRepo.CreateConversation(&conv); err != nil {
		RespondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	RespondJSON(w, http.StatusCreated, conv)
}

func (h *ConversationHandler) ListConversations(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	petID := r.URL.Query().Get("pet_id")
	limitStr := r.URL.Query().Get("limit")

	limit := 20
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			limit = l
		}
	}

	convs, err := h.convRepo.GetConversationsByUser(userID, petID, limit)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if convs == nil {
		convs = []domain.Conversation{}
	}

	RespondJSON(w, http.StatusOK, map[string]interface{}{
		"conversations": convs,
		"has_more":      len(convs) >= limit,
	})
}

func (h *ConversationHandler) DeleteConversation(w http.ResponseWriter, r *http.Request) {
	convID := r.PathValue("conversation_id")
	if convID == "" {
		RespondError(w, http.StatusBadRequest, "Missing conversation_id")
		return
	}

	if err := h.convRepo.DeleteConversation(convID); err != nil {
		RespondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *ConversationHandler) GetMessages(w http.ResponseWriter, r *http.Request) {
	convID := r.PathValue("conversation_id")
	if convID == "" {
		RespondError(w, http.StatusBadRequest, "Missing conversation_id")
		return
	}

	limitStr := r.URL.Query().Get("limit")
	beforeID := r.URL.Query().Get("before_id")
	limit := 50
	if limitStr != "" {
		if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
			limit = l
		}
	}

	messages, err := h.convRepo.GetMessagesByConversation(convID, limit, beforeID)
	if err != nil {
		RespondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	if messages == nil {
		messages = []domain.Message{}
	}

	RespondJSON(w, http.StatusOK, map[string]interface{}{
		"messages": messages,
		"has_more": len(messages) >= limit,
	})
}

func (h *ConversationHandler) PostMessageStream(w http.ResponseWriter, r *http.Request) {
	convID := r.PathValue("conversation_id")
	if convID == "" {
		RespondError(w, http.StatusBadRequest, "Missing conversation_id")
		return
	}

	userID := middleware.GetUserID(r)

	conv, err := h.convRepo.GetConversationByID(convID)
	if err != nil {
		RespondError(w, http.StatusNotFound, "Conversation not found")
		return
	}

	var body struct {
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		RespondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}

	// 1. Save user message
	userMsgID := fmt.Sprintf("msg_%d_u", time.Now().UnixNano())
	userMsg := domain.Message{
		MessageID:      userMsgID,
		ConversationID: convID,
		UserID:         userID,
		PetID:          conv.PetID,
		Role:           domain.RoleUser,
		Content:        body.Content,
		TokenCount:     len(body.Content) / 4,
	}
	if err := h.convRepo.InsertMessageTx(&userMsg); err != nil {
		RespondError(w, http.StatusInternalServerError, err.Error())
		return
	}

	// 2. Set SSE Headers
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	flusher, ok := w.(http.Flusher)
	if !ok {
		RespondError(w, http.StatusInternalServerError, "Streaming unsupported")
		return
	}

	assistantMsgID := fmt.Sprintf("msg_%d_a", time.Now().UnixNano())
	nowStr := time.Now().Format(time.RFC3339)

	// Stream message_start
	startData, _ := json.Marshal(map[string]string{
		"message_id": assistantMsgID,
		"role":       "assistant",
		"created_at": nowStr,
	})
	fmt.Fprintf(w, "event: message_start\ndata: %s\n\n", startData)
	flusher.Flush()

	// Stream simulated response chunks
	deltas := []string{
		"We ",
		"can work on desensitization ",
		"and positive reinforcement to help address this behavior.",
	}

	fullResponse := ""
	for _, chunk := range deltas {
		fullResponse += chunk
		deltaData, _ := json.Marshal(map[string]string{"delta": chunk})
		fmt.Fprintf(w, "event: content_block_delta\ndata: %s\n\n", deltaData)
		flusher.Flush()
		time.Sleep(100 * time.Millisecond)
	}

	// Stream message_stop
	stopData, _ := json.Marshal(map[string]interface{}{
		"message_id":   assistantMsgID,
		"total_tokens": len(fullResponse) / 4,
		"stop_reason":  "end_turn",
	})
	fmt.Fprintf(w, "event: message_stop\ndata: %s\n\n", stopData)
	flusher.Flush()

	// Save assistant response message in background
	assistantMsg := domain.Message{
		MessageID:      assistantMsgID,
		ConversationID: convID,
		UserID:         userID,
		PetID:          conv.PetID,
		Role:           domain.RoleAssistant,
		Content:        fullResponse,
		TokenCount:     len(fullResponse) / 4,
	}
	_ = h.convRepo.InsertMessageTx(&assistantMsg)
}

func (h *ConversationHandler) GenerateAttachmentURL(w http.ResponseWriter, r *http.Request) {
	convID := r.PathValue("conversation_id")
	if convID == "" {
		RespondError(w, http.StatusBadRequest, "Missing conversation_id")
		return
	}

	var req struct {
		Filename      string `json:"filename"`
		MimeType      string `json:"mime_type"`
		FileSizeByes  int64  `json:"file_size_bytes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		RespondError(w, http.StatusBadRequest, "Invalid JSON body")
		return
	}

	attID := fmt.Sprintf("att_%d", time.Now().UnixNano())
	uploadURL := fmt.Sprintf("https://pet-app-media.s3.amazonaws.com/uploads/%s?expires=1700000000", attID)
	expiresAt := time.Now().Add(15 * time.Minute).Format(time.RFC3339)

	RespondJSON(w, http.StatusOK, map[string]interface{}{
		"attachment_id": attID,
		"upload_url":    uploadURL,
		"expires_at":    expiresAt,
	})
}
