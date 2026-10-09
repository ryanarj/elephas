package repository

import (
	"context"
	"testing"
	"time"

	"elephas/internal/domain"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestHouseholdRepository_GetHousehold(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewHouseholdRepository(db)
	userID := "usr_house_1"
	now := time.Now()

	t.Run("found existing profile", func(t *testing.T) {
		rows := sqlmock.NewRows([]string{
			"user_id", "environment", "has_children", "yard_access", "noise_level_rating", "handling_rules", "created_at", "updated_at",
		}).AddRow(
			userID, "busy_urban_apartment", true, false, 4, "No doorbell reactions", now, now,
		)

		mock.ExpectQuery("SELECT user_id, environment, has_children").
			WithArgs(userID).
			WillReturnRows(rows)

		h, err := repo.GetHousehold(context.Background(), userID)
		if err != nil {
			t.Fatalf("GetHousehold failed: %v", err)
		}
		if h.Environment != domain.EnvBusyUrbanApartment || !h.HasChildren || h.YardAccess || h.NoiseLevelRating != 4 || h.HandlingRules != "No doorbell reactions" {
			t.Errorf("Unexpected household fields: %+v", h)
		}
	})

	t.Run("not found returns default", func(t *testing.T) {
		mock.ExpectQuery("SELECT user_id, environment, has_children").
			WithArgs("usr_house_default").
			WillReturnRows(sqlmock.NewRows([]string{
				"user_id", "environment", "has_children", "yard_access", "noise_level_rating", "handling_rules", "created_at", "updated_at",
			}))

		h, err := repo.GetHousehold(context.Background(), "usr_house_default")
		if err != nil {
			t.Fatalf("GetHousehold failed: %v", err)
		}
		if h.Environment != domain.EnvQuietSuburban || h.NoiseLevelRating != 2 {
			t.Errorf("Expected default values, got: %+v", h)
		}
	})
}

func TestHouseholdRepository_UpsertHousehold(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewHouseholdRepository(db)
	now := time.Now()
	input := &domain.HouseholdProfile{
		UserID:           "usr_house_upsert",
		Environment:      domain.EnvHomeWithKids,
		HasChildren:      true,
		YardAccess:       true,
		NoiseLevelRating: 3,
		HandlingRules:    "Reward calm behavior near kitchen",
	}

	rows := sqlmock.NewRows([]string{
		"user_id", "environment", "has_children", "yard_access", "noise_level_rating", "handling_rules", "created_at", "updated_at",
	}).AddRow(
		input.UserID, string(input.Environment), input.HasChildren, input.YardAccess, input.NoiseLevelRating, input.HandlingRules, now, now,
	)

	mock.ExpectQuery("INSERT INTO user_households").
		WithArgs(
			input.UserID,
			string(input.Environment),
			input.HasChildren,
			input.YardAccess,
			input.NoiseLevelRating,
			input.HandlingRules,
		).
		WillReturnRows(rows)

	res, err := repo.UpsertHousehold(context.Background(), input)
	if err != nil {
		t.Fatalf("UpsertHousehold failed: %v", err)
	}
	if res.Environment != domain.EnvHomeWithKids || !res.YardAccess {
		t.Errorf("Unexpected result: %+v", res)
	}
}

func TestHouseholdRepository_EmergencyContacts(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewHouseholdRepository(db)
	userID := "usr_emg_1"
	now := time.Now()

	t.Run("upsert and get", func(t *testing.T) {
		input := &domain.EmergencyContacts{
			UserID:                   userID,
			PrimaryClinicName:        "City Vet",
			PrimaryClinicPhone:       "555-1111",
			PrimaryClinicAddress:     "123 Main St",
			EmergencyHospitalName:    "BluePearl 24/7",
			EmergencyHospitalPhone:   "555-9999",
			EmergencyHospitalAddress: "456 Emergency Ave",
			AssignedSpecialistName:   "Dr. Smith, DACVB",
			AssignedSpecialistPhone:  "555-3333",
			PoisonControlPhone:       "888-426-4435",
		}

		rows := sqlmock.NewRows([]string{
			"user_id", "primary_clinic_name", "primary_clinic_phone", "primary_clinic_address",
			"emergency_hospital_name", "emergency_hospital_phone", "emergency_hospital_address",
			"assigned_specialist_name", "assigned_specialist_phone", "poison_control_phone",
			"created_at", "updated_at",
		}).AddRow(
			input.UserID, input.PrimaryClinicName, input.PrimaryClinicPhone, input.PrimaryClinicAddress,
			input.EmergencyHospitalName, input.EmergencyHospitalPhone, input.EmergencyHospitalAddress,
			input.AssignedSpecialistName, input.AssignedSpecialistPhone, input.PoisonControlPhone,
			now, now,
		)

		mock.ExpectQuery("INSERT INTO emergency_contacts").
			WithArgs(
				input.UserID, input.PrimaryClinicName, input.PrimaryClinicPhone, input.PrimaryClinicAddress,
				input.EmergencyHospitalName, input.EmergencyHospitalPhone, input.EmergencyHospitalAddress,
				input.AssignedSpecialistName, input.AssignedSpecialistPhone, input.PoisonControlPhone,
			).
			WillReturnRows(rows)

		saved, err := repo.UpsertEmergencyContacts(context.Background(), input)
		if err != nil {
			t.Fatalf("UpsertEmergencyContacts failed: %v", err)
		}
		if saved.PrimaryClinicName != "City Vet" || saved.EmergencyHospitalName != "BluePearl 24/7" {
			t.Errorf("Unexpected saved contacts: %+v", saved)
		}

		// GET contacts
		getRows := sqlmock.NewRows([]string{
			"user_id", "primary_clinic_name", "primary_clinic_phone", "primary_clinic_address",
			"emergency_hospital_name", "emergency_hospital_phone", "emergency_hospital_address",
			"assigned_specialist_name", "assigned_specialist_phone", "poison_control_phone",
			"created_at", "updated_at",
		}).AddRow(
			input.UserID, input.PrimaryClinicName, input.PrimaryClinicPhone, input.PrimaryClinicAddress,
			input.EmergencyHospitalName, input.EmergencyHospitalPhone, input.EmergencyHospitalAddress,
			input.AssignedSpecialistName, input.AssignedSpecialistPhone, input.PoisonControlPhone,
			now, now,
		)

		mock.ExpectQuery("SELECT user_id, primary_clinic_name").
			WithArgs(userID).
			WillReturnRows(getRows)

		got, err := repo.GetEmergencyContacts(context.Background(), userID)
		if err != nil {
			t.Fatalf("GetEmergencyContacts failed: %v", err)
		}
		if got.AssignedSpecialistName != "Dr. Smith, DACVB" {
			t.Errorf("Unexpected got contacts: %+v", got)
		}
	})
}

func TestHouseholdRepository_Caregivers(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewHouseholdRepository(db)
	userID := "usr_care_1"
	now := time.Now()

	t.Run("add caregiver", func(t *testing.T) {
		input := &domain.HouseholdCaregiver{
			UserID:          userID,
			Name:            "Alex Partner",
			Role:            "Co-owner",
			Phone:           "555-1234",
			Email:           "alex@example.com",
			CanLogIncidents: true,
		}

		rows := sqlmock.NewRows([]string{
			"id", "user_id", "name", "role", "phone", "email", "can_log_incidents", "created_at",
		}).AddRow(
			"cg-uuid-1", input.UserID, input.Name, input.Role, input.Phone, input.Email, input.CanLogIncidents, now,
		)

		mock.ExpectQuery("INSERT INTO household_caregivers").
			WithArgs(
				input.UserID, input.Name, input.Role, input.Phone, input.Email, input.CanLogIncidents,
			).
			WillReturnRows(rows)

		added, err := repo.AddCaregiver(context.Background(), input)
		if err != nil {
			t.Fatalf("AddCaregiver failed: %v", err)
		}
		if added.ID != "cg-uuid-1" || added.Name != "Alex Partner" {
			t.Errorf("Unexpected added caregiver: %+v", added)
		}
	})

	t.Run("list caregivers", func(t *testing.T) {
		rows := sqlmock.NewRows([]string{
			"id", "user_id", "name", "role", "phone", "email", "can_log_incidents", "created_at",
		}).AddRow(
			"cg-uuid-1", userID, "Alex Partner", "Co-owner", "555-1234", "alex@example.com", true, now,
		).AddRow(
			"cg-uuid-2", userID, "Sam Walker", "Dog Walker", "555-5678", "sam@example.com", false, now,
		)

		mock.ExpectQuery("SELECT id, user_id, name, role").
			WithArgs(userID).
			WillReturnRows(rows)

		list, err := repo.ListCaregivers(context.Background(), userID)
		if err != nil {
			t.Fatalf("ListCaregivers failed: %v", err)
		}
		if len(list) != 2 || list[1].Role != "Dog Walker" {
			t.Errorf("Unexpected list: %+v", list)
		}
	})

	t.Run("delete caregiver", func(t *testing.T) {
		mock.ExpectExec("DELETE FROM household_caregivers WHERE id = \\$1 AND user_id = \\$2").
			WithArgs("cg-uuid-1", userID).
			WillReturnResult(sqlmock.NewResult(1, 1))

		err := repo.DeleteCaregiver(context.Background(), userID, "cg-uuid-1")
		if err != nil {
			t.Fatalf("DeleteCaregiver failed: %v", err)
		}
	})
}

func TestHouseholdRepository_GetAggregateStats(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewHouseholdRepository(db)
	userID := "usr_agg_1"

	// 1. Pets
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM pet_profiles WHERE user_id = \\$1").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))

	// 2. Training
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM training_sessions").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(15))

	// 3. Badges
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM pet_lifetime_badges").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(6))

	// 4. Streak dates
	today := time.Now().Format("2006-01-02")
	yesterday := time.Now().AddDate(0, 0, -1).Format("2006-01-02")
	mock.ExpectQuery("SELECT DISTINCT check_in_date FROM daily_check_ins").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"check_in_date"}).AddRow(today).AddRow(yesterday))

	stats, err := repo.GetAggregateStats(context.Background(), userID)
	if err != nil {
		t.Fatalf("GetAggregateStats failed: %v", err)
	}

	if stats.TotalPetsEnrolled != 2 {
		t.Errorf("Expected 2 pets, got %d", stats.TotalPetsEnrolled)
	}
	if stats.TotalTrainingSessions != 15 {
		t.Errorf("Expected 15 sessions, got %d", stats.TotalTrainingSessions)
	}
	if stats.TotalBadgesUnlocked != 6 {
		t.Errorf("Expected 6 badges, got %d", stats.TotalBadgesUnlocked)
	}
	if stats.CurrentCheckInStreakDays != 2 {
		t.Errorf("Expected 2 streak days, got %d", stats.CurrentCheckInStreakDays)
	}
}
