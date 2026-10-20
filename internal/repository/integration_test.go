//go:build integration

package repository

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"

	"elephas/internal/domain"
)

func getTestDB(t *testing.T) *sql.DB {
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5432/elephas_db?sslmode=disable"
	}

	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		t.Fatalf("Failed to open database: %v", err)
	}

	if err := db.Ping(); err != nil {
		t.Fatalf("Failed to ping database: %v", err)
	}

	return db
}

func TestLiveDatabaseIntegration(t *testing.T) {
	db := getTestDB(t)
	defer db.Close()

	// Initialize all repositories
	petRepo := NewPetRepository(db)
	checkInRepo := NewCheckInRepository(db)
	incidentRepo := NewIncidentRepository(db)
	trainingRepo := NewTrainingRepository(db)
	convRepo := NewConversationRepository(db)
	memoryRepo := NewMemoryRepository(db)

	uniqueID := fmt.Sprintf("%d", time.Now().UnixNano())
	testUserID := "usr_test_" + uniqueID
	testEmail := testUserID + "@integration-test.elephas.app"

	// 1. Create User
	user := &domain.User{
		UserID: testUserID,
		Email:  testEmail,
	}
	if err := petRepo.CreateUser(user); err != nil {
		t.Fatalf("Live CreateUser failed: %v", err)
	}

	// Ensure cleanup at end
	defer func() {
		_, _ = db.Exec("DELETE FROM users WHERE user_id = $1", testUserID)
	}()

	// 2. Create Pet
	birthDate := "2021-06-15"
	age := 3
	pet := &domain.PetProfile{
		UserID:          testUserID,
		Name:            "IntegrationTestDog",
		Species:         domain.SpeciesDog,
		Breed:           "Border Collie",
		BirthDate:       &birthDate,
		Age:             &age,
		WeightLbs:       38.5,
		IsRescue:        true,
		BaselineFAS:     2,
		DunbarBiteLevel: 0,
		KnownBehaviors:  []string{"herding", "sound sensitivity"},
		Notes:           "Automated integration test",
	}

	if err := petRepo.CreatePet(pet); err != nil {
		t.Fatalf("Live CreatePet failed: %v", err)
	}
	if pet.ID == "" {
		t.Fatalf("Expected pet.ID to be assigned by Postgres RETURNING")
	}

	// 3. GetPetByID
	fetchedPet, err := petRepo.GetPetByID(pet.ID)
	if err != nil {
		t.Fatalf("Live GetPetByID failed: %v", err)
	}
	if fetchedPet.Name != pet.Name || fetchedPet.Species != domain.SpeciesDog {
		t.Errorf("Mismatch in fetched pet: %+v", fetchedPet)
	}
	if len(fetchedPet.KnownBehaviors) != 2 {
		t.Errorf("Expected 2 behaviors, got %v", fetchedPet.KnownBehaviors)
	}

	// 4. ListPetsByUser
	petsList, err := petRepo.ListPetsByUser(testUserID)
	if err != nil {
		t.Fatalf("Live ListPetsByUser failed: %v", err)
	}
	if len(petsList) != 1 || petsList[0].ID != pet.ID {
		t.Errorf("Unexpected pets list: %+v", petsList)
	}

	// 5. CheckInRepository Tests
	today := time.Now().Format("2006-01-02")
	checkIn := &domain.DailyCheckIn{
		PetID:                   pet.ID,
		CheckInDate:             today,
		FASScore:                2,
		ExerciseMinutes:         45,
		MentalEnrichmentMinutes: 20,
		SleepQuality:            domain.SleepQualityGreat,
		RawTags:                 "walk,puzzle",
		Notes:                   "Great progress today",
	}
	if err := checkInRepo.UpsertCheckIn(checkIn); err != nil {
		t.Fatalf("Live UpsertCheckIn failed: %v", err)
	}
	if checkIn.ID == "" {
		t.Fatalf("Expected checkIn.ID to be assigned")
	}

	// Upsert again to test ON CONFLICT DO UPDATE
	checkIn.FASScore = 1
	if err := checkInRepo.UpsertCheckIn(checkIn); err != nil {
		t.Fatalf("Live UpsertCheckIn update failed: %v", err)
	}

	checkIns, err := checkInRepo.GetCheckInsByPetID(pet.ID, 7)
	if err != nil {
		t.Fatalf("Live GetCheckInsByPetID failed: %v", err)
	}
	if len(checkIns) != 1 || checkIns[0].FASScore != 1 {
		t.Errorf("Expected updated FAS score 1, got %v", checkIns)
	}

	dates, err := checkInRepo.GetCheckInDatesDescending(pet.ID)
	if err != nil {
		t.Fatalf("Live GetCheckInDatesDescending failed: %v", err)
	}
	if len(dates) != 1 || dates[0] != today {
		t.Errorf("Unexpected dates descending: %v", dates)
	}

	// 6. IncidentRepository Tests
	dist := 10.0
	inc := &domain.TriggerIncident{
		PetID:                pet.ID,
		IncidentTimestamp:    time.Now(),
		TriggerName:          "Vacuum Cleaner",
		ReactionSeverity:     3,
		DistanceMeters:       &dist,
		RecoveryMinutes:      4,
		DeescalationStrategy: "U-turn and treat scatter",
		Notes:                "Integration incident",
	}
	if err := incidentRepo.CreateIncident(inc); err != nil {
		t.Fatalf("Live CreateIncident failed: %v", err)
	}
	if inc.ID == "" {
		t.Fatalf("Expected incident.ID to be assigned")
	}

	incCount, err := incidentRepo.GetIncidentCount(pet.ID, 7)
	if err != nil {
		t.Fatalf("Live GetIncidentCount failed: %v", err)
	}
	if incCount != 1 {
		t.Errorf("Expected incident count 1, got %d", incCount)
	}

	triggers, totalTriggers, err := incidentRepo.GetTopTriggers(pet.ID)
	if err != nil {
		t.Fatalf("Live GetTopTriggers failed: %v", err)
	}
	if totalTriggers != 1 || len(triggers) != 1 || triggers[0].TriggerName != "Vacuum Cleaner" {
		t.Errorf("Unexpected triggers result: total=%d, triggers=%+v", totalTriggers, triggers)
	}

	// 7. TrainingRepository Tests
	sound := "Doorbell"
	startVol := 0.2
	endVol := 0.4
	clicks := 5
	treats := 8
	session := &domain.TrainingSession{
		PetID:                 pet.ID,
		SessionTimestamp:      time.Now(),
		ToolType:              domain.ToolSoundDesensitization,
		Title:                 "Doorbell audio desensitization",
		TargetDurationSeconds: 60,
		ActualDurationSeconds: 60,
		OutcomeRating:         domain.OutcomeCalm,
		SoundTriggerName:      &sound,
		StartingVolume:        &startVol,
		EndingVolume:          &endVol,
		ClickCount:            &clicks,
		TreatsCount:           &treats,
		Notes:                 "Calm throughout",
	}
	if err := trainingRepo.CreateTrainingSession(session); err != nil {
		t.Fatalf("Live CreateTrainingSession failed: %v", err)
	}
	if session.ID == "" {
		t.Fatalf("Expected session.ID to be assigned")
	}

	sessions, err := trainingRepo.GetSessionsByPetID(pet.ID)
	if err != nil {
		t.Fatalf("Live GetSessionsByPetID failed: %v", err)
	}
	if len(sessions) != 1 || sessions[0].Title != "Doorbell audio desensitization" {
		t.Errorf("Unexpected sessions: %+v", sessions)
	}

	// 8. ConversationRepository Tests
	convID := "cnv_test_" + uniqueID
	conv := &domain.Conversation{
		ConversationID: convID,
		UserID:         testUserID,
		PetID:          pet.ID,
		Title:          "Separation anxiety check",
		Summary:        "Initial discussion",
		Status:         domain.ConversationStatusActive,
	}
	if err := convRepo.CreateConversation(conv); err != nil {
		t.Fatalf("Live CreateConversation failed: %v", err)
	}

	// Insert Message in Transaction
	msgID := "msg_test_" + uniqueID
	msg := &domain.Message{
		MessageID:      msgID,
		ConversationID: convID,
		UserID:         testUserID,
		PetID:          pet.ID,
		Role:           domain.RoleUser,
		Content:        "How do I help with doorbell barking?",
		TokenCount:     10,
	}
	if err := convRepo.InsertMessageTx(msg); err != nil {
		t.Fatalf("Live InsertMessageTx failed: %v", err)
	}
	if msg.SequenceNumber != 1 {
		t.Errorf("Expected sequence_number 1, got %d", msg.SequenceNumber)
	}

	// Fetch messages
	msgs, err := convRepo.GetMessagesByConversation(convID, 10, "")
	if err != nil {
		t.Fatalf("Live GetMessagesByConversation failed: %v", err)
	}
	if len(msgs) != 1 || msgs[0].Content != msg.Content {
		t.Errorf("Unexpected messages: %+v", msgs)
	}

	// Fetch conversations
	convs, err := convRepo.GetConversationsByUser(testUserID, pet.ID, 10)
	if err != nil {
		t.Fatalf("Live GetConversationsByUser failed: %v", err)
	}
	if len(convs) != 1 || convs[0].ConversationID != convID {
		t.Errorf("Unexpected conversations: %+v", convs)
	}

	// 9. MemoryRepository Tests
	memID := "mem_test_" + uniqueID
	mem := &domain.Memory{
		MemoryID:   memID,
		UserID:     testUserID,
		PetID:      pet.ID,
		Type:       domain.MemoryBehavior,
		Value:      "Alert barks at doorbells but calms with scatter feeding",
		Status:     domain.MemoryStatusActive,
		Importance: 0.9,
		Confidence: 0.85,
	}
	if err := memoryRepo.SaveMemory(mem); err != nil {
		t.Fatalf("Live SaveMemory failed: %v", err)
	}

	// Update memory with 1536-dim vector for pgvector test
	dim1536 := make([]string, 1536)
	for i := range dim1536 {
		dim1536[i] = "0.01"
	}
	vectorStr := "[" + strings.Join(dim1536, ",") + "]"
	_, err = db.Exec("UPDATE memories SET embedding = $1::vector WHERE memory_id = $2", vectorStr, memID)
	if err != nil {
		t.Fatalf("Live pgvector update failed: %v", err)
	}

	// Query pgvector
	vResults, err := memoryRepo.VectorSearch(testUserID, pet.ID, vectorStr, 5)
	if err != nil {
		t.Fatalf("Live VectorSearch failed: %v", err)
	}
	if len(vResults) != 1 || vResults[0].MemoryID != memID {
		t.Errorf("Unexpected vector search results: %+v", vResults)
	}

	// GetMemoriesByPet
	mems, err := memoryRepo.GetMemoriesByPet(pet.ID, "ACTIVE", "BEHAVIOR")
	if err != nil {
		t.Fatalf("Live GetMemoriesByPet failed: %v", err)
	}
	if len(mems) != 1 || mems[0].MemoryID != memID {
		t.Errorf("Unexpected memories: %+v", mems)
	}

	// Soft delete memory
	if err := memoryRepo.DeleteMemory(memID); err != nil {
		t.Fatalf("Live DeleteMemory failed: %v", err)
	}

	// 10. Delete Pet and verify CASCADE
	if err := petRepo.DeletePet(pet.ID); err != nil {
		t.Fatalf("Live DeletePet failed: %v", err)
	}

	// Confirm pet is gone
	_, err = petRepo.GetPetByID(pet.ID)
	if err == nil || err.Error() != "pet not found" {
		t.Errorf("Expected 'pet not found' after pet deletion, got: %v", err)
	}

	// Confirm cascaded delete of daily_check_ins
	var count int
	_ = db.QueryRow("SELECT COUNT(*) FROM daily_check_ins WHERE pet_id = $1", pet.ID).Scan(&count)
	if count != 0 {
		t.Errorf("Expected 0 check-ins after cascade, got %d", count)
	}
}

func TestTierCatalogSeedIntegration(t *testing.T) {
	db := getTestDB(t)
	defer db.Close()

	catalogRepo := NewTierCatalogRepository(db)
	ctx := context.Background()

	tiers, err := catalogRepo.GetAllTiers(ctx)
	if err != nil {
		t.Fatalf("GetAllTiers failed: %v", err)
	}
	if len(tiers) != 3 {
		t.Fatalf("expected 3 seeded tiers, got %d", len(tiers))
	}
	for _, tr := range tiers {
		if gotRank := domain.TierRank(tr.TierID); gotRank != tr.Rank {
			t.Errorf("tier %q rank in DB = %d, domain.TierRank = %d", tr.TierID, tr.Rank, gotRank)
		}
	}

	requiredFeatures := []string{
		"clinical_report_view",
		"clinical_pdf_export",
		"specialist_dossier",
		"medication_efficacy_report",
		"cross_pet_report",
		"csv_export",
		"departure_trainer",
		"audio_soundscape",
		"live_activities",
		"daily_check_ins",
		"ai_messages",
		"max_pets",
		"max_triggers",
		"max_medications",
		"max_caregivers",
		"history_days",
	}
	if err := catalogRepo.ValidateCompleteness(ctx, requiredFeatures); err != nil {
		t.Fatalf("ValidateCompleteness against live seeded catalog failed: %v", err)
	}
}
