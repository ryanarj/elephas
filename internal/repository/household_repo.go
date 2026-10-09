package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"elephas/internal/domain"
)

// HouseholdRepository manages persistence for household dynamics, emergency triage, and caregivers.
type HouseholdRepository struct {
	db *sql.DB
}

// NewHouseholdRepository initializes a new HouseholdRepository.
func NewHouseholdRepository(db *sql.DB) *HouseholdRepository {
	return &HouseholdRepository{db: db}
}

// GetHousehold retrieves the household profile for a user.
// Returns a sensible default profile if none has been explicitly saved yet.
func (r *HouseholdRepository) GetHousehold(ctx context.Context, userID string) (*domain.HouseholdProfile, error) {
	if r.db == nil {
		return nil, fmt.Errorf("database handle is nil")
	}

	query := `
		SELECT user_id, environment, has_children, yard_access, noise_level_rating, handling_rules, created_at, updated_at
		FROM user_households
		WHERE user_id = $1
	`

	var h domain.HouseholdProfile
	var env string
	var handlingRules sql.NullString

	err := r.db.QueryRowContext(ctx, query, userID).Scan(
		&h.UserID,
		&env,
		&h.HasChildren,
		&h.YardAccess,
		&h.NoiseLevelRating,
		&handlingRules,
		&h.CreatedAt,
		&h.UpdatedAt,
	)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			now := time.Now().UTC()
			return &domain.HouseholdProfile{
				UserID:           userID,
				Environment:      domain.EnvQuietSuburban,
				HasChildren:      false,
				YardAccess:       false,
				NoiseLevelRating: 2,
				HandlingRules:    "",
				CreatedAt:        now,
				UpdatedAt:        now,
			}, nil
		}
		return nil, err
	}

	h.Environment = domain.HouseholdEnvironment(env)
	if handlingRules.Valid {
		h.HandlingRules = handlingRules.String
	}

	return &h, nil
}

// UpsertHousehold inserts or updates the household dynamics profile for a user.
func (r *HouseholdRepository) UpsertHousehold(ctx context.Context, profile *domain.HouseholdProfile) (*domain.HouseholdProfile, error) {
	if r.db == nil {
		return nil, fmt.Errorf("database handle is nil")
	}
	if profile == nil || profile.UserID == "" {
		return nil, errors.New("cannot upsert household with empty user_id")
	}

	if profile.Environment == "" {
		profile.Environment = domain.EnvQuietSuburban
	}
	if profile.NoiseLevelRating < 1 || profile.NoiseLevelRating > 5 {
		profile.NoiseLevelRating = 2
	}

	query := `
		INSERT INTO user_households (
			user_id, environment, has_children, yard_access, noise_level_rating, handling_rules, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, NOW(), NOW())
		ON CONFLICT (user_id) DO UPDATE SET
			environment = EXCLUDED.environment,
			has_children = EXCLUDED.has_children,
			yard_access = EXCLUDED.yard_access,
			noise_level_rating = EXCLUDED.noise_level_rating,
			handling_rules = EXCLUDED.handling_rules,
			updated_at = NOW()
		RETURNING user_id, environment, has_children, yard_access, noise_level_rating, handling_rules, created_at, updated_at
	`

	var saved domain.HouseholdProfile
	var env string
	var handlingRules sql.NullString

	err := r.db.QueryRowContext(ctx, query,
		profile.UserID,
		string(profile.Environment),
		profile.HasChildren,
		profile.YardAccess,
		profile.NoiseLevelRating,
		profile.HandlingRules,
	).Scan(
		&saved.UserID,
		&env,
		&saved.HasChildren,
		&saved.YardAccess,
		&saved.NoiseLevelRating,
		&handlingRules,
		&saved.CreatedAt,
		&saved.UpdatedAt,
	)

	if err != nil {
		return nil, err
	}

	saved.Environment = domain.HouseholdEnvironment(env)
	if handlingRules.Valid {
		saved.HandlingRules = handlingRules.String
	}

	return &saved, nil
}

// GetEmergencyContacts retrieves emergency veterinary contacts for a user.
// Returns default poison control hotline if no record exists yet.
func (r *HouseholdRepository) GetEmergencyContacts(ctx context.Context, userID string) (*domain.EmergencyContacts, error) {
	if r.db == nil {
		return nil, fmt.Errorf("database handle is nil")
	}

	query := `
		SELECT user_id, primary_clinic_name, primary_clinic_phone, primary_clinic_address,
		       emergency_hospital_name, emergency_hospital_phone, emergency_hospital_address,
		       assigned_specialist_name, assigned_specialist_phone, poison_control_phone,
		       created_at, updated_at
		FROM emergency_contacts
		WHERE user_id = $1
	`

	var ec domain.EmergencyContacts
	var priClinic, priPhone, priAddr sql.NullString
	var emgHosp, emgPhone, emgAddr sql.NullString
	var specName, specPhone, poisonPhone sql.NullString

	err := r.db.QueryRowContext(ctx, query, userID).Scan(
		&ec.UserID,
		&priClinic,
		&priPhone,
		&priAddr,
		&emgHosp,
		&emgPhone,
		&emgAddr,
		&specName,
		&specPhone,
		&poisonPhone,
		&ec.CreatedAt,
		&ec.UpdatedAt,
	)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			now := time.Now().UTC()
			return &domain.EmergencyContacts{
				UserID:             userID,
				PoisonControlPhone: "888-426-4435",
				CreatedAt:          now,
				UpdatedAt:          now,
			}, nil
		}
		return nil, err
	}

	if priClinic.Valid {
		ec.PrimaryClinicName = priClinic.String
	}
	if priPhone.Valid {
		ec.PrimaryClinicPhone = priPhone.String
	}
	if priAddr.Valid {
		ec.PrimaryClinicAddress = priAddr.String
	}
	if emgHosp.Valid {
		ec.EmergencyHospitalName = emgHosp.String
	}
	if emgPhone.Valid {
		ec.EmergencyHospitalPhone = emgPhone.String
	}
	if emgAddr.Valid {
		ec.EmergencyHospitalAddress = emgAddr.String
	}
	if specName.Valid {
		ec.AssignedSpecialistName = specName.String
	}
	if specPhone.Valid {
		ec.AssignedSpecialistPhone = specPhone.String
	}
	if poisonPhone.Valid {
		ec.PoisonControlPhone = poisonPhone.String
	} else {
		ec.PoisonControlPhone = "888-426-4435"
	}

	return &ec, nil
}

// UpsertEmergencyContacts saves emergency contacts for a user.
func (r *HouseholdRepository) UpsertEmergencyContacts(ctx context.Context, contacts *domain.EmergencyContacts) (*domain.EmergencyContacts, error) {
	if r.db == nil {
		return nil, fmt.Errorf("database handle is nil")
	}
	if contacts == nil || contacts.UserID == "" {
		return nil, errors.New("cannot upsert emergency contacts with empty user_id")
	}

	if contacts.PoisonControlPhone == "" {
		contacts.PoisonControlPhone = "888-426-4435"
	}

	query := `
		INSERT INTO emergency_contacts (
			user_id, primary_clinic_name, primary_clinic_phone, primary_clinic_address,
			emergency_hospital_name, emergency_hospital_phone, emergency_hospital_address,
			assigned_specialist_name, assigned_specialist_phone, poison_control_phone,
			created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NOW(), NOW())
		ON CONFLICT (user_id) DO UPDATE SET
			primary_clinic_name = EXCLUDED.primary_clinic_name,
			primary_clinic_phone = EXCLUDED.primary_clinic_phone,
			primary_clinic_address = EXCLUDED.primary_clinic_address,
			emergency_hospital_name = EXCLUDED.emergency_hospital_name,
			emergency_hospital_phone = EXCLUDED.emergency_hospital_phone,
			emergency_hospital_address = EXCLUDED.emergency_hospital_address,
			assigned_specialist_name = EXCLUDED.assigned_specialist_name,
			assigned_specialist_phone = EXCLUDED.assigned_specialist_phone,
			poison_control_phone = EXCLUDED.poison_control_phone,
			updated_at = NOW()
		RETURNING user_id, primary_clinic_name, primary_clinic_phone, primary_clinic_address,
		          emergency_hospital_name, emergency_hospital_phone, emergency_hospital_address,
		          assigned_specialist_name, assigned_specialist_phone, poison_control_phone,
		          created_at, updated_at
	`

	var saved domain.EmergencyContacts
	var priClinic, priPhone, priAddr sql.NullString
	var emgHosp, emgPhone, emgAddr sql.NullString
	var specName, specPhone, poisonPhone sql.NullString

	err := r.db.QueryRowContext(ctx, query,
		contacts.UserID,
		contacts.PrimaryClinicName,
		contacts.PrimaryClinicPhone,
		contacts.PrimaryClinicAddress,
		contacts.EmergencyHospitalName,
		contacts.EmergencyHospitalPhone,
		contacts.EmergencyHospitalAddress,
		contacts.AssignedSpecialistName,
		contacts.AssignedSpecialistPhone,
		contacts.PoisonControlPhone,
	).Scan(
		&saved.UserID,
		&priClinic,
		&priPhone,
		&priAddr,
		&emgHosp,
		&emgPhone,
		&emgAddr,
		&specName,
		&specPhone,
		&poisonPhone,
		&saved.CreatedAt,
		&saved.UpdatedAt,
	)

	if err != nil {
		return nil, err
	}

	if priClinic.Valid {
		saved.PrimaryClinicName = priClinic.String
	}
	if priPhone.Valid {
		saved.PrimaryClinicPhone = priPhone.String
	}
	if priAddr.Valid {
		saved.PrimaryClinicAddress = priAddr.String
	}
	if emgHosp.Valid {
		saved.EmergencyHospitalName = emgHosp.String
	}
	if emgPhone.Valid {
		saved.EmergencyHospitalPhone = emgPhone.String
	}
	if emgAddr.Valid {
		saved.EmergencyHospitalAddress = emgAddr.String
	}
	if specName.Valid {
		saved.AssignedSpecialistName = specName.String
	}
	if specPhone.Valid {
		saved.AssignedSpecialistPhone = specPhone.String
	}
	if poisonPhone.Valid {
		saved.PoisonControlPhone = poisonPhone.String
	}

	return &saved, nil
}

// ListCaregivers retrieves all authorized caregivers for a user.
func (r *HouseholdRepository) ListCaregivers(ctx context.Context, userID string) ([]domain.HouseholdCaregiver, error) {
	if r.db == nil {
		return nil, fmt.Errorf("database handle is nil")
	}

	query := `
		SELECT id, user_id, name, role, phone, email, can_log_incidents, created_at
		FROM household_caregivers
		WHERE user_id = $1
		ORDER BY created_at ASC
	`

	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	caregivers := make([]domain.HouseholdCaregiver, 0)
	for rows.Next() {
		var c domain.HouseholdCaregiver
		var phone, email sql.NullString
		if err := rows.Scan(
			&c.ID,
			&c.UserID,
			&c.Name,
			&c.Role,
			&phone,
			&email,
			&c.CanLogIncidents,
			&c.CreatedAt,
		); err != nil {
			return nil, err
		}
		if phone.Valid {
			c.Phone = phone.String
		}
		if email.Valid {
			c.Email = email.String
		}
		caregivers = append(caregivers, c)
	}

	return caregivers, rows.Err()
}

// AddCaregiver creates a new caregiver for the household.
func (r *HouseholdRepository) AddCaregiver(ctx context.Context, caregiver *domain.HouseholdCaregiver) (*domain.HouseholdCaregiver, error) {
	if r.db == nil {
		return nil, fmt.Errorf("database handle is nil")
	}
	if caregiver == nil || caregiver.UserID == "" {
		return nil, errors.New("cannot add caregiver with empty user_id")
	}
	if caregiver.Name == "" || caregiver.Role == "" {
		return nil, errors.New("caregiver name and role are required")
	}

	query := `
		INSERT INTO household_caregivers (
			user_id, name, role, phone, email, can_log_incidents, created_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, NOW())
		RETURNING id, user_id, name, role, phone, email, can_log_incidents, created_at
	`

	var saved domain.HouseholdCaregiver
	var phone, email sql.NullString

	err := r.db.QueryRowContext(ctx, query,
		caregiver.UserID,
		caregiver.Name,
		caregiver.Role,
		caregiver.Phone,
		caregiver.Email,
		caregiver.CanLogIncidents,
	).Scan(
		&saved.ID,
		&saved.UserID,
		&saved.Name,
		&saved.Role,
		&phone,
		&email,
		&saved.CanLogIncidents,
		&saved.CreatedAt,
	)

	if err != nil {
		return nil, err
	}

	if phone.Valid {
		saved.Phone = phone.String
	}
	if email.Valid {
		saved.Email = email.String
	}

	return &saved, nil
}

// DeleteCaregiver removes a caregiver belonging to the user.
func (r *HouseholdRepository) DeleteCaregiver(ctx context.Context, userID string, caregiverID string) error {
	if r.db == nil {
		return fmt.Errorf("database handle is nil")
	}

	query := `
		DELETE FROM household_caregivers
		WHERE id = $1 AND user_id = $2
	`

	res, err := r.db.ExecContext(ctx, query, caregiverID, userID)
	if err != nil {
		return err
	}

	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return errors.New("caregiver not found")
	}

	return nil
}

// GetAggregateStats computes household-level metrics across all enrolled pets.
func (r *HouseholdRepository) GetAggregateStats(ctx context.Context, userID string) (*domain.AggregateHouseholdStats, error) {
	if r.db == nil {
		return nil, fmt.Errorf("database handle is nil")
	}

	stats := &domain.AggregateHouseholdStats{
		UserID: userID,
	}

	// 1. Total pets enrolled
	petQuery := `SELECT COUNT(*) FROM pet_profiles WHERE user_id = $1`
	if err := r.db.QueryRowContext(ctx, petQuery, userID).Scan(&stats.TotalPetsEnrolled); err != nil {
		return nil, fmt.Errorf("failed to count pets: %w", err)
	}

	// 2. Total training sessions completed
	trainQuery := `
		SELECT COUNT(*)
		FROM training_sessions ts
		JOIN pet_profiles p ON ts.pet_id = p.id
		WHERE p.user_id = $1
	`
	if err := r.db.QueryRowContext(ctx, trainQuery, userID).Scan(&stats.TotalTrainingSessions); err != nil {
		return nil, fmt.Errorf("failed to count training sessions: %w", err)
	}

	// 3. Total lifetime badges unlocked
	badgeQuery := `
		SELECT COUNT(*)
		FROM pet_lifetime_badges plb
		JOIN pet_profiles p ON plb.pet_id = p.id
		WHERE p.user_id = $1
	`
	if err := r.db.QueryRowContext(ctx, badgeQuery, userID).Scan(&stats.TotalBadgesUnlocked); err != nil {
		return nil, fmt.Errorf("failed to count badges: %w", err)
	}

	// 4. Distinct check-in dates across all pets for household streak
	streakQuery := `
		SELECT DISTINCT check_in_date
		FROM daily_check_ins dci
		JOIN pet_profiles p ON dci.pet_id = p.id
		WHERE p.user_id = $1
		ORDER BY check_in_date DESC
	`
	rows, err := r.db.QueryContext(ctx, streakQuery, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to query checkin dates: %w", err)
	}
	defer rows.Close()

	var dates []string
	for rows.Next() {
		var d string
		if err := rows.Scan(&d); err == nil {
			dates = append(dates, d)
		}
	}

	stats.CurrentCheckInStreakDays = domain.CalculateStreak(dates, time.Now())

	return stats, nil
}
