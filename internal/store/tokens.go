package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

func (s *Store) CreateRefreshToken(ctx context.Context, id, userID, token string, expiresAt time.Time) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO "RefreshToken" ("id","userId","token","expiresAt","createdAt")
		VALUES ($1,$2,$3,$4,NOW())
	`, id, userID, token, expiresAt)
	return err
}

func (s *Store) FindRefreshToken(ctx context.Context, token string) (*RefreshToken, *User, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT r."id", r."userId", r."token", r."expiresAt", r."createdAt",
			u."id", u."email", u."phone", u."fullName", u."passwordHash", u."role", u."twoFASecret",
			u."twoFAEnabled", u."twoFAVerified", u."isActive", u."totpFailedAttempts", u."totpLockedUntil",
			u."createdAt", u."updatedAt"
		FROM "RefreshToken" r
		JOIN "User" u ON u."id"=r."userId"
		WHERE r."token"=$1
	`, token)

	var rt RefreshToken
	var u User
	err := row.Scan(
		&rt.ID, &rt.UserID, &rt.Token, &rt.ExpiresAt, &rt.CreatedAt,
		&u.ID, &u.Email, &u.Phone, &u.FullName, &u.PasswordHash, &u.Role, &u.TwoFASecret,
		&u.TwoFAEnabled, &u.TwoFAVerified, &u.IsActive, &u.TotpFailedAttempts, &u.TotpLockedUntil,
		&u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	return &rt, &u, nil
}

func (s *Store) RotateRefreshToken(ctx context.Context, oldID, newID, userID, newToken string, expiresAt time.Time) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM "RefreshToken" WHERE "id"=$1`, oldID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO "RefreshToken" ("id","userId","token","expiresAt","createdAt")
		VALUES ($1,$2,$3,$4,NOW())
	`, newID, userID, newToken, expiresAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) DeleteRefreshToken(ctx context.Context, token string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM "RefreshToken" WHERE "token"=$1`, token)
	return err
}
