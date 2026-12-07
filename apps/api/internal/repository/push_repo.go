package repository

import (
	"context"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"tiendas-multiples/api/internal/domain"
)

// PushTokenRepository manages FCM device push tokens for backoffice operators.
type PushTokenRepository struct {
	pool *pgxpool.Pool
}

func NewPushTokenRepository(pool *pgxpool.Pool) *PushTokenRepository {
	return &PushTokenRepository{pool: pool}
}

func (r *PushTokenRepository) UpsertToken(
	ctx context.Context,
	userID, token, platform string,
) (domain.DevicePushToken, error) {
	var dt domain.DevicePushToken
	err := r.pool.QueryRow(ctx, `
		INSERT INTO device_push_tokens (user_id, token, platform)
		VALUES ($1, $2, $3)
		ON CONFLICT (token) DO UPDATE SET
			user_id = EXCLUDED.user_id,
			platform = EXCLUDED.platform,
			updated_at = NOW()
		RETURNING id, user_id, token, platform, created_at, updated_at
	`, userID, strings.TrimSpace(token), strings.ToLower(strings.TrimSpace(platform))).Scan(
		&dt.ID, &dt.UserID, &dt.Token, &dt.Platform, &dt.CreatedAt, &dt.UpdatedAt,
	)
	return dt, err
}

func (r *PushTokenRepository) DeleteToken(ctx context.Context, userID, token string) error {
	_, err := r.pool.Exec(ctx, `
		DELETE FROM device_push_tokens
		WHERE user_id = $1 AND token = $2
	`, userID, strings.TrimSpace(token))
	return err
}

func (r *PushTokenRepository) DeleteTokenValue(ctx context.Context, token string) error {
	_, err := r.pool.Exec(ctx, `
		DELETE FROM device_push_tokens WHERE token = $1
	`, strings.TrimSpace(token))
	return err
}

func (r *PushTokenRepository) ListAllActiveTokens(ctx context.Context) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT d.token
		FROM device_push_tokens d
		JOIN users u ON u.id = d.user_id
		WHERE u.is_active = TRUE AND u.deleted_at IS NULL AND u.role IN ('admin', 'staff')
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tokens := make([]string, 0)
	for rows.Next() {
		var tok string
		if err := rows.Scan(&tok); err != nil {
			return nil, err
		}
		tokens = append(tokens, tok)
	}
	return tokens, rows.Err()
}

