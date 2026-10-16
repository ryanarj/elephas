package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"elephas/internal/domain"
	"elephas/internal/llm"
	"elephas/internal/logger"
	"elephas/internal/middleware"
	"elephas/internal/repository"
	"elephas/internal/subscription"
)

type ConversationHandler struct {
	convRepo     *repository.ConversationRepository
	memoryRepo   *repository.MemoryRepository
	petRepo      *repository.PetRepository
	lifetimeRepo *repository.LifetimeRepository
	quotaSvc     *subscription.QuotaService
	llmClient    llm.Client
}

func NewConversationHandler(convRepo *repository.ConversationRepository, memoryRepo *repository.MemoryRepository) *ConversationHandler {
	return &ConversationHandler{
		convRepo:   convRepo,
		memoryRepo: memoryRepo,
	}
}

func (h *ConversationHandler) WithQuotaService(quotaSvc *subscription.QuotaService) *ConversationHandler {
	h.quotaSvc = quotaSvc
	return h
}

func (h *ConversationHandler) WithLifetime(petRepo *repository.PetRepository, lifetimeRepo *repository.LifetimeRepository) *ConversationHandler {
	h.petRepo = petRepo
	h.lifetimeRepo = lifetimeRepo
	return h
}

func (h *ConversationHandler) WithLLM(llmClient llm.Client) *ConversationHandler {
	h.llmClient = llmClient
	return h
}

func (h *ConversationHandler) BuildLifetimePromptContext(petID string) string {
	if h.petRepo == nil {
		return ""
	}
	pet, err := h.petRepo.GetPetByID(petID)
	if err != nil || pet == nil {
		return ""
	}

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

	stage := domain.CalculateLifeStage(birthDate, pet.Species, pet.WeightLbs, now)
	humanAge := domain.CalculateHumanAge(birthDate, pet.Species, pet.WeightLbs, now)

	ctx := fmt.Sprintf("\n[Pet Clinical Signalment: %s, Species: %s, Life Stage: %s (%s), Equiv Human Age: %d yrs]",
		pet.Name, pet.Species, stage.Title, stage.Code, humanAge)

	if pet.IsRescue && h.lifetimeRepo != nil {
		earliestDate, _ := h.lifetimeRepo.GetEarliestActivityDate(petID)
		effectiveDate := earliestDate
		if pet.AdoptionDate != nil && *pet.AdoptionDate != "" {
			if parsed, err := time.Parse("2006-01-02", *pet.AdoptionDate); err == nil {
				effectiveDate = parsed
			}
		}
		if !effectiveDate.IsZero() {
			phaseNum, phaseTitle, daysIn, _ := domain.CalculateRescuePhase(effectiveDate, now)
			ctx += fmt.Sprintf("\n[Rescue Status: 3-3-3 Decompression Phase %d - %s, Day %d]", phaseNum, phaseTitle, daysIn)
		}
	}

	if h.lifetimeRepo != nil {
		xp, _ := h.lifetimeRepo.GetTotalHarmonyXP(petID)
		harmony := domain.CalculateHarmonyProgress(xp)
		ctx += fmt.Sprintf("\n[Bond Harmony: Level %d - %s (%d XP)]", harmony.Level, harmony.LevelTitle, harmony.TotalXP)
	}

	return ctx
}

func (h *ConversationHandler) CreateConversation(w http.ResponseWriter, r *http.Request) {
	l := logger.FromContext(r.Context())
	userID := middleware.GetUserID(r)

	var req struct {
		PetID string `json:"pet_id"`
		Title string `json:"title"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Invalid JSON body", err)
		return
	}

	if req.PetID == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing pet_id", nil)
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

	if err := h.convRepo.CreateConversationContext(r.Context(), &conv); err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, err.Error(), err)
		return
	}

	l.Info("Conversation created",
		"conversation_id", conv.ConversationID,
		"user_id", conv.UserID,
		"pet_id", conv.PetID,
		"title", conv.Title,
	)

	RespondJSON(w, http.StatusCreated, conv)
}

func (h *ConversationHandler) ListConversations(w http.ResponseWriter, r *http.Request) {
	l := logger.FromContext(r.Context())
	userID := middleware.GetUserID(r)
	petID := r.URL.Query().Get("pet_id")
	limitStr := r.URL.Query().Get("limit")

	limit := 20
	if limitStr != "" {
		if lVal, err := strconv.Atoi(limitStr); err == nil && lVal > 0 {
			limit = lVal
		}
	}

	convs, err := h.convRepo.GetConversationsByUserContext(r.Context(), userID, petID, limit)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, err.Error(), err)
		return
	}

	if convs == nil {
		convs = []domain.Conversation{}
	}

	l.Debug("Listed conversations for user",
		"user_id", userID,
		"pet_id", petID,
		"count", len(convs),
	)

	RespondJSON(w, http.StatusOK, map[string]interface{}{
		"conversations": convs,
		"has_more":      len(convs) >= limit,
	})
}

func (h *ConversationHandler) DeleteConversation(w http.ResponseWriter, r *http.Request) {
	l := logger.FromContext(r.Context())
	convID := r.PathValue("conversation_id")
	if convID == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing conversation_id", nil)
		return
	}

	if err := h.convRepo.DeleteConversationContext(r.Context(), convID); err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, err.Error(), err)
		return
	}

	l.Info("Conversation deleted", "conversation_id", convID)

	w.WriteHeader(http.StatusNoContent)
}

func (h *ConversationHandler) GetMessages(w http.ResponseWriter, r *http.Request) {
	l := logger.FromContext(r.Context())
	convID := r.PathValue("conversation_id")
	if convID == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing conversation_id", nil)
		return
	}

	limitStr := r.URL.Query().Get("limit")
	beforeID := r.URL.Query().Get("before_id")
	limit := 50
	if limitStr != "" {
		if lVal, err := strconv.Atoi(limitStr); err == nil && lVal > 0 {
			limit = lVal
		}
	}

	messages, err := h.convRepo.GetMessagesByConversationContext(r.Context(), convID, limit, beforeID)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, err.Error(), err)
		return
	}

	if messages == nil {
		messages = []domain.Message{}
	}

	l.Debug("Retrieved conversation messages",
		"conversation_id", convID,
		"limit", limit,
		"before_id", beforeID,
		"count", len(messages),
	)

	RespondJSON(w, http.StatusOK, map[string]interface{}{
		"messages": messages,
		"has_more": len(messages) >= limit,
	})
}

func (h *ConversationHandler) PostMessageStream(w http.ResponseWriter, r *http.Request) {
	l := logger.FromContext(r.Context())
	convID := r.PathValue("conversation_id")
	if convID == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing conversation_id", nil)
		return
	}

	userID := middleware.GetUserID(r)

	conv, err := h.convRepo.GetConversationByIDContext(r.Context(), convID)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusNotFound, "Conversation not found", err)
		return
	}

	var body struct {
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Invalid JSON body", err)
		return
	}

	// Check and reserve ai_messages quota
	if h.quotaSvc != nil && userID != "" {
		allowed, resetsAt, err := h.quotaSvc.ReserveQuota(r.Context(), userID, "ai_messages", "")
		if err == nil && !allowed {
			middleware.Respond402(w, domain.PaymentRequiredDetail{
				Code:         domain.ErrCodeQuotaExceeded,
				Message:      "Daily AI copilot message allowance reached for current tier. Upgrade to Calm for expanded messaging.",
				Feature:      "ai_messages",
				RequiredTier: domain.TierCalm,
				CurrentTier:  domain.TierFree,
				Quota: &domain.QuotaStatusError{
					Allowed:  3,
					Used:     3,
					ResetsAt: resetsAt,
				},
			})
			return
		}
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
	if err := h.convRepo.InsertMessageTxContext(r.Context(), &userMsg); err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, err.Error(), err)
		return
	}

	// 2. Set SSE Headers
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	// Disable write deadline for long-running SSE stream
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})

	flusher, ok := w.(http.Flusher)
	if !ok {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, "Streaming unsupported", nil)
		return
	}

	assistantMsgID := fmt.Sprintf("msg_%d_a", time.Now().UnixNano())
	nowStr := time.Now().Format(time.RFC3339)

	l.Info("Started SSE message stream",
		"conversation_id", convID,
		"user_message_id", userMsgID,
		"user_tokens", userMsg.TokenCount,
		"assistant_message_id", assistantMsgID,
	)

	// Stream message_start
	startData, _ := json.Marshal(map[string]string{
		"message_id": assistantMsgID,
		"role":       "assistant",
		"created_at": nowStr,
	})
	fmt.Fprintf(w, "event: message_start\ndata: %s\n\n", startData)
	flusher.Flush()

	// Resolve LLM Client (defaults to fast MockClient if not explicitly provided)
	llmClient := h.llmClient
	if llmClient == nil {
		llmClient = llm.NewMockClient().WithChunkDelay(5 * time.Millisecond)
	}

	// Build Veterinary Signalment & Memory Context
	signalment := h.BuildLifetimePromptContext(conv.PetID)

	var dunbarLevel int
	var baselineFAS int
	if h.petRepo != nil {
		if pet, err := h.petRepo.GetPetByID(conv.PetID); err == nil && pet != nil {
			dunbarLevel = pet.DunbarBiteLevel
			baselineFAS = pet.BaselineFAS
		}
	}

	var memoryStrings []string
	if h.memoryRepo != nil {
		if memories, err := h.memoryRepo.GetMemoriesByPetContext(r.Context(), conv.PetID, "ACTIVE", ""); err == nil {
			for _, m := range memories {
				memoryStrings = append(memoryStrings, fmt.Sprintf("[%s] %s", m.Type, m.Value))
				if len(memoryStrings) >= 5 {
					break
				}
			}
		}
	}

	// Safety triage & Tier selection
	tier := llm.DetermineTier(dunbarLevel, baselineFAS, body.Content)
	systemPrompt := llm.BuildSystemPrompt(signalment, memoryStrings)

	isUrgentRisk, riskNotice := llm.CheckSafetyRisk(dunbarLevel, body.Content)
	if isUrgentRisk {
		systemPrompt += fmt.Sprintf("\n\n[CLINICAL SAFETY ALERT]: %s Ensure your response highlights this immediately.", riskNotice)
	}

	// Prepare LLM message history
	llmMsgs := []llm.Message{
		{Role: llm.RoleSystem, Content: systemPrompt},
	}

	// Fetch recent conversation turns if repo available
	if pastMsgs, err := h.convRepo.GetMessagesByConversationContext(r.Context(), convID, 6, ""); err == nil && len(pastMsgs) > 0 {
		// Reverse to chronological order (excluding the message we just inserted)
		for i := len(pastMsgs) - 1; i >= 0; i-- {
			pm := pastMsgs[i]
			if pm.MessageID == userMsgID {
				continue
			}
			llmRole := llm.RoleUser
			if pm.Role == domain.RoleAssistant {
				llmRole = llm.RoleAssistant
			}
			llmMsgs = append(llmMsgs, llm.Message{Role: llmRole, Content: pm.Content})
		}
	}
	llmMsgs = append(llmMsgs, llm.Message{Role: llm.RoleUser, Content: body.Content})

	// Stream via LLM Client
	fullResponse := ""
	streamResp, streamErr := llmClient.StreamCompletion(r.Context(), llm.CompletionRequest{
		Messages:    llmMsgs,
		Tier:        tier,
		Temperature: 0.7,
		MaxTokens:   1024,
	}, func(chunk string) error {
		select {
		case <-r.Context().Done():
			return r.Context().Err()
		default:
		}

		fullResponse += chunk
		deltaData, _ := json.Marshal(map[string]string{"delta": chunk})
		fmt.Fprintf(w, "event: content_block_delta\ndata: %s\n\n", deltaData)
		flusher.Flush()
		return nil
	})

	if streamErr != nil {
		if errors.Is(streamErr, context.Canceled) || r.Context().Err() != nil {
			l.Warn("SSE streaming aborted by client disconnect", "conversation_id", convID)
			return
		}
		l.Error("LLM streaming failed", "conversation_id", convID, "error", streamErr)
		errData, _ := json.Marshal(map[string]string{"error": "Failed to complete AI stream"})
		fmt.Fprintf(w, "event: error\ndata: %s\n\n", errData)
		flusher.Flush()
		return
	}

	if streamResp != nil && streamResp.Content != "" {
		fullResponse = streamResp.Content
	}

	// Stream message_stop
	stopReason := "end_turn"
	if streamResp != nil && streamResp.StopReason != "" {
		stopReason = streamResp.StopReason
	}
	stopData, _ := json.Marshal(map[string]interface{}{
		"message_id":   assistantMsgID,
		"total_tokens": len(fullResponse) / 4,
		"stop_reason":  stopReason,
	})
	fmt.Fprintf(w, "event: message_stop\ndata: %s\n\n", stopData)
	flusher.Flush()

	// Save assistant response message with detached context to survive client disconnect
	persistCtx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Second)
	defer cancel()

	assistantMsg := domain.Message{
		MessageID:      assistantMsgID,
		ConversationID: convID,
		UserID:         userID,
		PetID:          conv.PetID,
		Role:           domain.RoleAssistant,
		Content:        fullResponse,
		TokenCount:     len(fullResponse) / 4,
	}
	if err := h.convRepo.InsertMessageTxContext(persistCtx, &assistantMsg); err != nil {
		l.Error("Failed to persist assistant message", "conversation_id", convID, "error", err)
	}

	l.Info("Completed SSE message stream",
		"conversation_id", convID,
		"assistant_message_id", assistantMsgID,
		"assistant_tokens", assistantMsg.TokenCount,
		"tier", tier,
	)
}

func (h *ConversationHandler) GenerateAttachmentURL(w http.ResponseWriter, r *http.Request) {
	l := logger.FromContext(r.Context())
	convID := r.PathValue("conversation_id")
	if convID == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing conversation_id", nil)
		return
	}

	var req struct {
		Filename     string `json:"filename"`
		MimeType     string `json:"mime_type"`
		FileSizeByes int64  `json:"file_size_bytes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Invalid JSON body", err)
		return
	}

	attID := fmt.Sprintf("att_%d", time.Now().UnixNano())
	uploadURL := fmt.Sprintf("https://pet-app-media.s3.amazonaws.com/uploads/%s?expires=1700000000", attID)
	expiresAt := time.Now().Add(15 * time.Minute).Format(time.RFC3339)

	l.Info("Generated attachment upload URL",
		"conversation_id", convID,
		"attachment_id", attID,
		"filename", req.Filename,
		"file_size_bytes", req.FileSizeByes,
	)

	RespondJSON(w, http.StatusOK, map[string]interface{}{
		"attachment_id": attID,
		"upload_url":    uploadURL,
		"expires_at":    expiresAt,
	})
}
