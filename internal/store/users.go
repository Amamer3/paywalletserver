package store

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func IsUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func (s *Store) CreateUserWithWallet(ctx context.Context, u User, walletID string) error {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `
		INSERT INTO "User" (
			"id","email","phone","fullName","passwordHash","role",
			"twoFAEnabled","twoFAVerified","isActive","totpFailedAttempts","createdAt","updatedAt"
		) VALUES ($1,$2,$3,$4,$5,$6,false,false,true,0,NOW(),NOW())
	`, u.ID, u.Email, u.Phone, u.FullName, u.PasswordHash, u.Role)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO "Wallet" ("id","userId","balancePesewas","createdAt","updatedAt")
		VALUES ($1,$2,0,NOW(),NOW())
	`, walletID, u.ID)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) PhoneTaken(ctx context.Context, phone string) (bool, error) {
	variants := phoneVariants(phone)
	if len(variants) == 0 {
		return false, nil
	}
	for _, p := range variants {
		var n int
		if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM "User" WHERE "phone"=$1`, p).Scan(&n); err != nil {
			return false, err
		}
		if n > 0 {
			return true, nil
		}
	}
	return false, nil
}

func (s *Store) EmailTaken(ctx context.Context, email string) (bool, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM "User" WHERE "email"=$1`, strings.ToLower(email)).Scan(&n)
	return n > 0, err
}

func phoneVariants(phone string) []string {
	d := regexp.MustCompile(`\D+`).ReplaceAllString(strings.TrimSpace(phone), "")
	var core string
	switch {
	case strings.HasPrefix(d, "233") && len(d) == 12:
		core = d[3:]
	case strings.HasPrefix(d, "0") && len(d) == 10:
		core = d[1:]
	case len(d) == 9:
		core = d
	default:
		if phone != "" {
			return []string{phone}
		}
		return nil
	}
	return []string{"0" + core, "+233" + core, "233" + core}
}

func (s *Store) GetUserByEmail(ctx context.Context, email string) (*User, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT "id","email","phone","fullName","passwordHash","role","twoFASecret",
			"twoFAEnabled","twoFAVerified","isActive","totpFailedAttempts","totpLockedUntil","createdAt","updatedAt"
		FROM "User" WHERE "email"=$1
	`, email)
	return scanUser(row)
}

func (s *Store) GetUserByID(ctx context.Context, id string) (*User, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT "id","email","phone","fullName","passwordHash","role","twoFASecret",
			"twoFAEnabled","twoFAVerified","isActive","totpFailedAttempts","totpLockedUntil","createdAt","updatedAt"
		FROM "User" WHERE "id"=$1
	`, id)
	return scanUser(row)
}

func (s *Store) CountAdmins(ctx context.Context) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM "User" WHERE "role"='ADMIN'`).Scan(&n)
	return n, err
}

func (s *Store) UpdateTOTPSetup(ctx context.Context, userID, encryptedSecret string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE "User" SET "twoFASecret"=$2, "twoFAEnabled"=false, "twoFAVerified"=false, "updatedAt"=NOW()
		WHERE "id"=$1
	`, userID, encryptedSecret)
	return err
}

func (s *Store) ConfirmTOTP(ctx context.Context, userID string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE "User" SET "twoFAEnabled"=true, "twoFAVerified"=true, "updatedAt"=NOW() WHERE "id"=$1
	`, userID)
	return err
}

func (s *Store) DisableTOTP(ctx context.Context, userID string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE "User" SET "twoFAEnabled"=false, "twoFAVerified"=false, "twoFASecret"=NULL,
			"totpFailedAttempts"=0, "totpLockedUntil"=NULL, "updatedAt"=NOW()
		WHERE "id"=$1
	`, userID)
	return err
}

func (s *Store) UpdateTOTPFail(ctx context.Context, userID string, fails int, lockedUntil *time.Time) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE "User" SET "totpFailedAttempts"=$2, "totpLockedUntil"=$3, "updatedAt"=NOW() WHERE "id"=$1
	`, userID, fails, lockedUntil)
	return err
}

func (s *Store) ClearTOTPFail(ctx context.Context, userID string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE "User" SET "totpFailedAttempts"=0, "totpLockedUntil"=NULL, "updatedAt"=NOW() WHERE "id"=$1
	`, userID)
	return err
}

func (s *Store) SuspendUser(ctx context.Context, userID string) error {
	cmd, err := s.Pool.Exec(ctx, `UPDATE "User" SET "isActive"=false, "updatedAt"=NOW() WHERE "id"=$1`, userID)
	if err != nil {
		return err
	}
	if cmd.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (s *Store) ListUsers(ctx context.Context, page, pageSize int) ([]UserListItem, int, error) {
	var total int
	if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM "User"`).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * pageSize
	rows, err := s.Pool.Query(ctx, `
		SELECT u."id", u."email", u."phone", u."fullName", u."role", u."isActive", u."createdAt", w."balancePesewas"
		FROM "User" u
		LEFT JOIN "Wallet" w ON w."userId"=u."id"
		ORDER BY u."createdAt" DESC
		LIMIT $1 OFFSET $2
	`, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var items []UserListItem
	for rows.Next() {
		var it UserListItem
		var bal *int
		if err := rows.Scan(&it.ID, &it.Email, &it.Phone, &it.FullName, &it.Role, &it.IsActive, &it.CreatedAt, &bal); err != nil {
			return nil, 0, err
		}
		it.BalancePesewas = bal
		items = append(items, it)
	}
	return items, total, rows.Err()
}

type scannable interface {
	Scan(dest ...any) error
}

func scanUser(row scannable) (*User, error) {
	var u User
	err := row.Scan(
		&u.ID, &u.Email, &u.Phone, &u.FullName, &u.PasswordHash, &u.Role, &u.TwoFASecret,
		&u.TwoFAEnabled, &u.TwoFAVerified, &u.IsActive, &u.TotpFailedAttempts, &u.TotpLockedUntil,
		&u.CreatedAt, &u.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}
