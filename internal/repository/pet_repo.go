package repository

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"elephas/internal/domain"
)

type PetRepository struct {
	db *sql.DB
}

func NewPetRepository(db *sql.DB) *PetRepository {
	return &PetRepository{db: db}
}

func (r *PetRepository) CreateUser(user *domain.User) error {
	query := `
		INSERT INTO users (user_id, email, created_at, updated_at)
		VALUES ($1, $2, NOW(), NOW())
		ON CONFLICT (user_id) DO NOTHING
	`
	_, err := r.db.Exec(query, user.UserID, user.Email)
	return err
}

func (r *PetRepository) CreatePet(pet *domain.PetProfile) error {
	behaviorsJSON, err := json.Marshal(pet.KnownBehaviors)
	if err != nil {
		behaviorsJSON = []byte("[]")
	}

	var query string
	var args []interface{}

	if pet.ID != "" {
		query = `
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
		`
		args = []interface{}{
			pet.ID,
			pet.UserID,
			pet.Name,
			pet.Species,
			pet.Breed,
			pet.BirthDate,
			pet.AdoptionDate,
			pet.Age,
			pet.WeightLbs,
			pet.IsRescue,
			pet.BaselineFAS,
			pet.DunbarBiteLevel,
			behaviorsJSON,
			pet.Notes,
		}
	} else {
		query = `
			INSERT INTO pet_profiles (
				user_id, name, species, breed, birth_date, adoption_date, age, weight_lbs, is_rescue, baseline_fas, dunbar_bite_level, known_behaviors, notes, created_at, updated_at
			)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, NOW(), NOW())
			RETURNING id, created_at, updated_at
		`
		args = []interface{}{
			pet.UserID,
			pet.Name,
			pet.Species,
			pet.Breed,
			pet.BirthDate,
			pet.AdoptionDate,
			pet.Age,
			pet.WeightLbs,
			pet.IsRescue,
			pet.BaselineFAS,
			pet.DunbarBiteLevel,
			behaviorsJSON,
			pet.Notes,
		}
	}

	return r.db.QueryRow(query, args...).Scan(&pet.ID, &pet.CreatedAt, &pet.UpdatedAt)
}

func (r *PetRepository) UpdatePet(pet *domain.PetProfile) error {
	behaviorsJSON, err := json.Marshal(pet.KnownBehaviors)
	if err != nil {
		behaviorsJSON = []byte("[]")
	}

	query := `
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
	`
	err = r.db.QueryRow(
		query,
		pet.Name,
		pet.Species,
		pet.Breed,
		pet.BirthDate,
		pet.AdoptionDate,
		pet.Age,
		pet.WeightLbs,
		pet.IsRescue,
		pet.BaselineFAS,
		pet.DunbarBiteLevel,
		behaviorsJSON,
		pet.Notes,
		pet.ID,
		pet.UserID,
	).Scan(&pet.ID, &pet.CreatedAt, &pet.UpdatedAt)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("pet not found")
		}
		return err
	}
	return nil
}

func (r *PetRepository) GetPetByID(petID string) (*domain.PetProfile, error) {
	query := `
		SELECT id, user_id, name, species, breed, birth_date, adoption_date, age, weight_lbs, is_rescue, baseline_fas, dunbar_bite_level, known_behaviors, notes, created_at, updated_at
		FROM pet_profiles
		WHERE id = $1
	`

	var pet domain.PetProfile
	var behaviorsRaw []byte
	var birthDate sql.NullString
	var adoptionDate sql.NullString
	var age sql.NullInt32

	err := r.db.QueryRow(query, petID).Scan(
		&pet.ID,
		&pet.UserID,
		&pet.Name,
		&pet.Species,
		&pet.Breed,
		&birthDate,
		&adoptionDate,
		&age,
		&pet.WeightLbs,
		&pet.IsRescue,
		&pet.BaselineFAS,
		&pet.DunbarBiteLevel,
		&behaviorsRaw,
		&pet.Notes,
		&pet.CreatedAt,
		&pet.UpdatedAt,
	)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("pet not found")
		}
		return nil, err
	}

	if birthDate.Valid {
		pet.BirthDate = &birthDate.String
	}
	if adoptionDate.Valid {
		pet.AdoptionDate = &adoptionDate.String
	}
	if age.Valid {
		a := int(age.Int32)
		pet.Age = &a
	}

	if len(behaviorsRaw) > 0 {
		_ = json.Unmarshal(behaviorsRaw, &pet.KnownBehaviors)
	}

	return &pet, nil
}

func (r *PetRepository) ListPetsByUser(userID string) ([]domain.PetProfile, error) {
	query := `
		SELECT id, user_id, name, species, breed, birth_date, adoption_date, age, weight_lbs, is_rescue, baseline_fas, dunbar_bite_level, known_behaviors, notes, created_at, updated_at
		FROM pet_profiles
		WHERE user_id = $1
		ORDER BY created_at DESC
	`

	rows, err := r.db.Query(query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var pets []domain.PetProfile
	for rows.Next() {
		var pet domain.PetProfile
		var behaviorsRaw []byte
		var birthDate sql.NullString
		var adoptionDate sql.NullString
		var age sql.NullInt32

		if err := rows.Scan(
			&pet.ID,
			&pet.UserID,
			&pet.Name,
			&pet.Species,
			&pet.Breed,
			&birthDate,
			&adoptionDate,
			&age,
			&pet.WeightLbs,
			&pet.IsRescue,
			&pet.BaselineFAS,
			&pet.DunbarBiteLevel,
			&behaviorsRaw,
			&pet.Notes,
			&pet.CreatedAt,
			&pet.UpdatedAt,
		); err != nil {
			return nil, err
		}

		if birthDate.Valid {
			pet.BirthDate = &birthDate.String
		}
		if adoptionDate.Valid {
			pet.AdoptionDate = &adoptionDate.String
		}
		if age.Valid {
			a := int(age.Int32)
			pet.Age = &a
		}
		if len(behaviorsRaw) > 0 {
			_ = json.Unmarshal(behaviorsRaw, &pet.KnownBehaviors)
		}

		pets = append(pets, pet)
	}

	return pets, nil
}

func (r *PetRepository) DeletePet(petID string) error {
	query := `DELETE FROM pet_profiles WHERE id = $1`
	_, err := r.db.Exec(query, petID)
	return err
}
