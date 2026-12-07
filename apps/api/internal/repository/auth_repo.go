package repository

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"tiendas-multiples/api/internal/domain"
)

var (
	ErrInvalidRefreshToken = errors.New("invalid or expired refresh token")
	ErrDuplicateEmail      = errors.New("email already exists")
)

// AuthRepository manages backoffice authentication, rotating refresh tokens, and staff/admin users.
type AuthRepository struct {
	pool *pgxpool.Pool
}

func NewAuthRepository(pool *pgxpool.Pool) *AuthRepository {
	return &AuthRepository{pool: pool}
}

func (r *AuthRepository) FindBackofficeUserByEmail(ctx context.Context, email string) (domain.User, error) {
	var u domain.User
	err := r.pool.QueryRow(ctx, `
		SELECT id, email, name, dni, phone, address, role, password_hash, is_active, created_at
		FROM users
		WHERE LOWER(email) = LOWER($1)
		  AND role IN ('admin', 'staff')
		  AND is_active = TRUE
		  AND deleted_at IS NULL
	`, strings.TrimSpace(email)).Scan(
		&u.ID, &u.Email, &u.Name, &u.DNI, &u.Phone, &u.Address,
		&u.Role, &u.PasswordHash, &u.IsActive, &u.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, ErrNotFound
	}
	return u, err
}

func (r *AuthRepository) FindBackofficeUserByID(ctx context.Context, userID string) (domain.User, error) {
	var u domain.User
	err := r.pool.QueryRow(ctx, `
		SELECT id, email, name, dni, phone, address, role, password_hash, is_active, created_at
		FROM users
		WHERE id = $1
		  AND role IN ('admin', 'staff')
		  AND is_active = TRUE
		  AND deleted_at IS NULL
	`, userID).Scan(
		&u.ID, &u.Email, &u.Name, &u.DNI, &u.Phone, &u.Address,
		&u.Role, &u.PasswordHash, &u.IsActive, &u.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, ErrNotFound
	}
	return u, err
}

func (r *AuthRepository) CreateRefreshToken(
	ctx context.Context,
	userID, tokenHash, deviceInfo string,
	expiresAt time.Time,
) (domain.RefreshToken, error) {
	var rt domain.RefreshToken
	err := r.pool.QueryRow(ctx, `
		INSERT INTO refresh_tokens (user_id, token_hash, family_id, device_info, expires_at)
		VALUES ($1, $2, gen_random_uuid(), $3, $4)
		RETURNING id, user_id, token_hash, family_id, device_info, expires_at, revoked_at, replaced_by, created_at
	`, userID, tokenHash, strings.TrimSpace(deviceInfo), expiresAt).Scan(
		&rt.ID, &rt.UserID, &rt.TokenHash, &rt.FamilyID, &rt.DeviceInfo,
		&rt.ExpiresAt, &rt.RevokedAt, &rt.ReplacedBy, &rt.CreatedAt,
	)
	return rt, err
}

// RotateRefreshToken atomically validates, revokes, and replaces a refresh token.
// If reuse of an already-revoked token is detected, the entire token family is revoked.
func (r *AuthRepository) RotateRefreshToken(
	ctx context.Context,
	currentTokenHash, newTokenHash string,
	newExpiresAt time.Time,
) (domain.User, domain.RefreshToken, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.User{}, domain.RefreshToken{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var current domain.RefreshToken
	err = tx.QueryRow(ctx, `
		SELECT id, user_id, family_id, device_info, expires_at, revoked_at
		FROM refresh_tokens
		WHERE token_hash = $1
		FOR UPDATE
	`, currentTokenHash).Scan(
		&current.ID, &current.UserID, &current.FamilyID, &current.DeviceInfo,
		&current.ExpiresAt, &current.RevokedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, domain.RefreshToken{}, ErrInvalidRefreshToken
	}
	if err != nil {
		return domain.User{}, domain.RefreshToken{}, err
	}

	// Reuse detection: revoke all active tokens in this family and persist before returning 401.
	if current.RevokedAt != nil {
		if _, err := tx.Exec(ctx, `
			UPDATE refresh_tokens
			SET revoked_at = NOW()
			WHERE family_id = $1 AND revoked_at IS NULL
		`, current.FamilyID); err != nil {
			return domain.User{}, domain.RefreshToken{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return domain.User{}, domain.RefreshToken{}, err
		}
		return domain.User{}, domain.RefreshToken{}, ErrInvalidRefreshToken
	}

	if current.ExpiresAt.Before(time.Now()) {
		return domain.User{}, domain.RefreshToken{}, ErrInvalidRefreshToken
	}

	var user domain.User
	err = tx.QueryRow(ctx, `
		SELECT id, email, name, dni, phone, address, role, is_active, created_at
		FROM users
		WHERE id = $1
		  AND role IN ('admin', 'staff')
		  AND is_active = TRUE
		  AND deleted_at IS NULL
	`, current.UserID).Scan(
		&user.ID, &user.Email, &user.Name, &user.DNI, &user.Phone, &user.Address,
		&user.Role, &user.IsActive, &user.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, domain.RefreshToken{}, ErrInvalidRefreshToken
	}
	if err != nil {
		return domain.User{}, domain.RefreshToken{}, err
	}

	var next domain.RefreshToken
	err = tx.QueryRow(ctx, `
		INSERT INTO refresh_tokens (user_id, token_hash, family_id, device_info, expires_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, user_id, token_hash, family_id, device_info, expires_at, revoked_at, replaced_by, created_at
	`, current.UserID, newTokenHash, current.FamilyID, current.DeviceInfo, newExpiresAt).Scan(
		&next.ID, &next.UserID, &next.TokenHash, &next.FamilyID, &next.DeviceInfo,
		&next.ExpiresAt, &next.RevokedAt, &next.ReplacedBy, &next.CreatedAt,
	)
	if err != nil {
		return domain.User{}, domain.RefreshToken{}, err
	}

	if _, err := tx.Exec(ctx, `
		UPDATE refresh_tokens
		SET revoked_at = NOW(), replaced_by = $1
		WHERE id = $2
	`, next.ID, current.ID); err != nil {
		return domain.User{}, domain.RefreshToken{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.User{}, domain.RefreshToken{}, err
	}

	return user, next, nil
}

func (r *AuthRepository) RevokeRefreshToken(ctx context.Context, tokenHash string) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE refresh_tokens
		SET revoked_at = NOW()
		WHERE token_hash = $1 AND revoked_at IS NULL
	`, tokenHash)
	return err
}

func (r *AuthRepository) ListBackofficeUsers(ctx context.Context) ([]domain.User, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT id, email, name, dni, phone, address, role, is_active, created_at
		FROM users
		WHERE role IN ('admin', 'staff') AND deleted_at IS NULL
		ORDER BY created_at ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := make([]domain.User, 0)
	for rows.Next() {
		var u domain.User
		if err := rows.Scan(
			&u.ID, &u.Email, &u.Name, &u.DNI, &u.Phone, &u.Address,
			&u.Role, &u.IsActive, &u.CreatedAt,
		); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

func (r *AuthRepository) CreateBackofficeUser(
	ctx context.Context,
	email, name, role, passwordHash string,
) (domain.User, error) {
	var u domain.User
	err := r.pool.QueryRow(ctx, `
		INSERT INTO users (email, name, role, password_hash, is_active)
		VALUES (LOWER($1), $2, $3, $4, TRUE)
		RETURNING id, email, name, dni, phone, address, role, is_active, created_at
	`, strings.TrimSpace(email), strings.TrimSpace(name), role, passwordHash).Scan(
		&u.ID, &u.Email, &u.Name, &u.DNI, &u.Phone, &u.Address,
		&u.Role, &u.IsActive, &u.CreatedAt,
	)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return domain.User{}, ErrDuplicateEmail
		}
		return domain.User{}, err
	}
	return u, nil
}

func (r *AuthRepository) UpdateBackofficeUserStatus(ctx context.Context, userID string, isActive bool) (domain.User, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return domain.User{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var u domain.User
	err = tx.QueryRow(ctx, `
		UPDATE users
		SET is_active = $1
		WHERE id = $2 AND role IN ('admin', 'staff') AND deleted_at IS NULL
		RETURNING id, email, name, dni, phone, address, role, is_active, created_at
	`, isActive, userID).Scan(
		&u.ID, &u.Email, &u.Name, &u.DNI, &u.Phone, &u.Address,
		&u.Role, &u.IsActive, &u.CreatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, ErrNotFound
	}
	if err != nil {
		return domain.User{}, err
	}

	if !isActive {
		if _, err := tx.Exec(ctx, `
			UPDATE refresh_tokens
			SET revoked_at = NOW()
			WHERE user_id = $1 AND revoked_at IS NULL
		`, userID); err != nil {
			return domain.User{}, err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return domain.User{}, err
	}
	return u, nil
}

