package repository

import (
	"database/sql"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"

	"elephas/internal/domain"
)

func TestCreateUser(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewPetRepository(db)

	mock.ExpectExec(regexp.QuoteMeta(`
		INSERT INTO users (user_id, email, created_at, updated_at)
		VALUES ($1, $2, NOW(), NOW())
		ON CONFLICT (user_id) DO NOTHING
	`)).
		WithArgs("usr_123", "usr_123@elephas.app").
		WillReturnResult(sqlmock.NewResult(1, 1))

	err = repo.CreateUser(&domain.User{
		UserID: "usr_123",
		Email:  "usr_123@elephas.app",
	})
	if err != nil {
		t.Fatalf("CreateUser failed: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unmet sqlmock expectations: %v", err)
	}
}

func TestCreatePet(t *testing.T) {
	t.Run("with explicit ID", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewPetRepository(db)
		now := time.Now()
		birthDate := "2020-01-01"
		age := 4

		pet := &domain.PetProfile{
			ID:              "103C8776-7B41-4ECB-A3E4-FC032EB1D743",
			UserID:          "usr_123",
			Name:            "Luna",
			Species:         domain.SpeciesDog,
			Breed:           "Golden Retriever",
			BirthDate:       &birthDate,
			Age:             &age,
			WeightLbs:       45.0,
			IsRescue:        true,
			BaselineFAS:     2,
			DunbarBiteLevel: 0,
			KnownBehaviors:  []string{"leash reactivity"},
			Notes:           "Friendly",
		}

		mock.ExpectQuery(regexp.QuoteMeta(`
			INSERT INTO pet_profiles (
				id, user_id, name, species, breed, birth_date, adoption_date, age, weight_lbs, is_rescue, baseline_fas, dunbar_bite_level, known_behaviors, notes, created_at, updated_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, NOW(), NOW())
			ON CONFLICT (id) DO UPDATE SET
				name = EXCLUDED.name,
				species = EXCLUDED.species,
				breed = EXCLUDED.breed,
				birth_date = EXCLUDED.birth_date,
				adoption_date = EXCLUDED.adoption_date,
				age = EXCLUDED.age,
				weight_lbs = EXCLUDED.weight_lbs,
				is_rescue = EXCLUDED.is_rescue,
				baseline_fas = EXCLUDED.baseline_fas,
				dunbar_bite_level = EXCLUDED.dunbar_bite_level,
				known_behaviors = EXCLUDED.known_behaviors,
				notes = EXCLUDED.notes,
				updated_at = NOW()
			RETURNING id, created_at, updated_at
		`)).
			WithArgs(
				pet.ID, pet.UserID, pet.Name, pet.Species, pet.Breed,
				pet.BirthDate, pet.AdoptionDate, pet.Age, pet.WeightLbs, pet.IsRescue,
				pet.BaselineFAS, pet.DunbarBiteLevel, sqlmock.AnyArg(), pet.Notes,
			).
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
				AddRow(pet.ID, now, now))

		err = repo.CreatePet(pet)
		if err != nil {
			t.Fatalf("CreatePet failed: %v", err)
		}
		if pet.CreatedAt.IsZero() || pet.UpdatedAt.IsZero() {
			t.Errorf("Expected CreatedAt and UpdatedAt to be populated")
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("without explicit ID (auto-generated UUID)", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewPetRepository(db)
		now := time.Now()
		generatedID := "203C8776-7B41-4ECB-A3E4-FC032EB1D744"

		pet := &domain.PetProfile{
			UserID:          "usr_123",
			Name:            "Milo",
			Species:         domain.SpeciesCat,
			Breed:           "Siamese",
			WeightLbs:       10.5,
			IsRescue:        false,
			BaselineFAS:     1,
			DunbarBiteLevel: 0,
			KnownBehaviors:  []string{},
		}

		mock.ExpectQuery(regexp.QuoteMeta(`
			INSERT INTO pet_profiles (
				user_id, name, species, breed, birth_date, adoption_date, age, weight_lbs, is_rescue, baseline_fas, dunbar_bite_level, known_behaviors, notes, created_at, updated_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, NOW(), NOW())
			RETURNING id, created_at, updated_at
		`)).
			WithArgs(
				pet.UserID, pet.Name, pet.Species, pet.Breed,
				pet.BirthDate, pet.AdoptionDate, pet.Age, pet.WeightLbs, pet.IsRescue,
				pet.BaselineFAS, pet.DunbarBiteLevel, sqlmock.AnyArg(), pet.Notes,
			).
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
				AddRow(generatedID, now, now))

		err = repo.CreatePet(pet)
		if err != nil {
			t.Fatalf("CreatePet failed: %v", err)
		}
		if pet.ID != generatedID {
			t.Errorf("Expected pet.ID %s, got %s", generatedID, pet.ID)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})
}

func TestGetPetByID(t *testing.T) {
	t.Run("pet found with nullable fields", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewPetRepository(db)
		now := time.Now()
		petID := "103C8776-7B41-4ECB-A3E4-FC032EB1D743"

		cols := []string{
			"id", "user_id", "name", "species", "breed", "birth_date", "adoption_date", "age",
			"weight_lbs", "is_rescue", "baseline_fas", "dunbar_bite_level",
			"known_behaviors", "notes", "created_at", "updated_at",
		}

		mock.ExpectQuery(regexp.QuoteMeta(`
			SELECT id, user_id, name, species, breed, birth_date, adoption_date, age, weight_lbs, is_rescue, baseline_fas, dunbar_bite_level, known_behaviors, notes, created_at, updated_at
			FROM pet_profiles
			WHERE id = $1
		`)).
			WithArgs(petID).
			WillReturnRows(sqlmock.NewRows(cols).AddRow(
				petID, "usr_123", "Luna", "Dog", "Golden Retriever", "2020-05-10", nil, 4,
				45.0, true, 2, 0, []byte(`["separation anxiety"]`), "Gentle", now, now,
			))

		pet, err := repo.GetPetByID(petID)
		if err != nil {
			t.Fatalf("GetPetByID failed: %v", err)
		}
		if pet.Name != "Luna" || *pet.Age != 4 || *pet.BirthDate != "2020-05-10" {
			t.Errorf("Unexpected pet data: %+v", pet)
		}
		if len(pet.KnownBehaviors) != 1 || pet.KnownBehaviors[0] != "separation anxiety" {
			t.Errorf("Unexpected known behaviors: %+v", pet.KnownBehaviors)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("pet not found", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewPetRepository(db)
		petID := "non-existent-id"

		mock.ExpectQuery(regexp.QuoteMeta(`
			SELECT id, user_id, name, species, breed, birth_date, adoption_date, age, weight_lbs, is_rescue, baseline_fas, dunbar_bite_level, known_behaviors, notes, created_at, updated_at
			FROM pet_profiles
			WHERE id = $1
		`)).
			WithArgs(petID).
			WillReturnError(sql.ErrNoRows)

		pet, err := repo.GetPetByID(petID)
		if err == nil {
			t.Fatalf("Expected error for non-existent pet, got nil")
		}
		if err.Error() != "pet not found" {
			t.Errorf("Expected 'pet not found', got '%v'", err)
		}
		if pet != nil {
			t.Errorf("Expected nil pet, got %+v", pet)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})
}

func TestListPetsByUser(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewPetRepository(db)
	now := time.Now()
	userID := "usr_123"

	cols := []string{
		"id", "user_id", "name", "species", "breed", "birth_date", "adoption_date", "age",
		"weight_lbs", "is_rescue", "baseline_fas", "dunbar_bite_level",
		"known_behaviors", "notes", "created_at", "updated_at",
	}

	mock.ExpectQuery(regexp.QuoteMeta(`
		SELECT id, user_id, name, species, breed, birth_date, adoption_date, age, weight_lbs, is_rescue, baseline_fas, dunbar_bite_level, known_behaviors, notes, created_at, updated_at
		FROM pet_profiles
		WHERE user_id = $1
		ORDER BY created_at DESC
	`)).
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows(cols).
			AddRow("id-1", userID, "Luna", "Dog", "Lab", nil, nil, nil, 50.0, true, 2, 0, []byte("[]"), "", now, now).
			AddRow("id-2", userID, "Bella", "Cat", "Domestic", nil, nil, nil, 8.0, false, 1, 0, []byte("[]"), "", now, now))

	pets, err := repo.ListPetsByUser(userID)
	if err != nil {
		t.Fatalf("ListPetsByUser failed: %v", err)
	}
	if len(pets) != 2 {
		t.Errorf("Expected 2 pets, got %d", len(pets))
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unmet sqlmock expectations: %v", err)
	}
}

func TestDeletePet(t *testing.T) {
	t.Run("success", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewPetRepository(db)
		petID := "103C8776-7B41-4ECB-A3E4-FC032EB1D743"

		mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM pet_profiles WHERE id = $1`)).
			WithArgs(petID).
			WillReturnResult(sqlmock.NewResult(1, 1))

		err = repo.DeletePet(petID)
		if err != nil {
			t.Fatalf("DeletePet failed: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})

	t.Run("db failure", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatalf("Failed to open mock sql: %v", err)
		}
		defer db.Close()

		repo := NewPetRepository(db)
		petID := "103C8776-7B41-4ECB-A3E4-FC032EB1D743"

		mock.ExpectExec(regexp.QuoteMeta(`DELETE FROM pet_profiles WHERE id = $1`)).
			WithArgs(petID).
			WillReturnError(errors.New("db connection lost"))

		err = repo.DeletePet(petID)
		if err == nil {
			t.Fatalf("Expected error, got nil")
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("Unmet sqlmock expectations: %v", err)
		}
	})
}

func TestUpdatePet(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("Failed to open mock sql: %v", err)
	}
	defer db.Close()

	repo := NewPetRepository(db)
	now := time.Now()
	petID := "103C8776-7B41-4ECB-A3E4-FC032EB1D743"
	userID := "usr_123"

	pet := &domain.PetProfile{
		ID:              petID,
		UserID:          userID,
		Name:            "Luna Updated",
		Species:         domain.SpeciesDog,
		Breed:           "Golden Retriever",
		WeightLbs:       48.0,
		IsRescue:        true,
		BaselineFAS:     3,
		DunbarBiteLevel: 1,
		KnownBehaviors:  []string{"sound sensitivity"},
		Notes:           "Updated notes",
	}

	mock.ExpectQuery(regexp.QuoteMeta(`
		UPDATE pet_profiles SET
			name = $1,
			species = $2,
			breed = $3,
			birth_date = $4,
			adoption_date = $5,
			age = $6,
			weight_lbs = $7,
			is_rescue = $8,
			baseline_fas = $9,
			dunbar_bite_level = $10,
			known_behaviors = $11,
			notes = $12,
			updated_at = NOW()
		WHERE id = $13 AND user_id = $14
		RETURNING id, created_at, updated_at
	`)).
		WithArgs(
			pet.Name, pet.Species, pet.Breed, pet.BirthDate, pet.AdoptionDate, pet.Age,
			pet.WeightLbs, pet.IsRescue, pet.BaselineFAS, pet.DunbarBiteLevel,
			sqlmock.AnyArg(), pet.Notes, pet.ID, pet.UserID,
		).
		WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
			AddRow(pet.ID, now, now))

	err = repo.UpdatePet(pet)
	if err != nil {
		t.Fatalf("UpdatePet failed: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Errorf("Unmet sqlmock expectations: %v", err)
	}
}
