package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

func (s *Store) InitiateTransferDebit(ctx context.Context, transfer Transfer, txRow Transaction) error {
	dbtx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer dbtx.Rollback(ctx)

	var bal int
	err = dbtx.QueryRow(ctx, `
		UPDATE "Wallet" SET "balancePesewas"="balancePesewas"-$2, "updatedAt"=NOW()
		WHERE "userId"=$1 AND "balancePesewas">=$2
		RETURNING "balancePesewas"
	`, transfer.UserID, transfer.AmountPesewas).Scan(&bal)
	if errors.Is(err, pgx.ErrNoRows) {
		return errInsufficient
	}
	if err != nil {
		return err
	}

	_, err = dbtx.Exec(ctx, `
		INSERT INTO "Transaction" (
			"id","userId","type","amountPesewas","balanceAfterPesewas","status",
			"paystackReference","description","createdAt","updatedAt"
		) VALUES ($1,$2,'WITHDRAWAL',$3,$4,'PENDING',$5,$6,NOW(),NOW())
	`, txRow.ID, txRow.UserID, txRow.AmountPesewas, bal, txRow.PaystackReference, txRow.Description)
	if err != nil {
		return err
	}

	_, err = dbtx.Exec(ctx, `
		INSERT INTO "Transfer" (
			"id","userId","amountPesewas","momoNumber","momoNetwork","status",
			"paystackTransferRef","transactionId","createdAt","updatedAt"
		) VALUES ($1,$2,$3,$4,$5,'INITIATED',$6,$7,NOW(),NOW())
	`, transfer.ID, transfer.UserID, transfer.AmountPesewas, transfer.MomoNumber, transfer.MomoNetwork,
		transfer.PaystackTransferRef, txRow.ID)
	if err != nil {
		return err
	}
	return dbtx.Commit(ctx)
}

var errInsufficient = errors.New("insufficient funds")

func IsInsufficient(err error) bool { return errors.Is(err, errInsufficient) }

func (s *Store) MarkTransferPending(ctx context.Context, transferID, recipientCode, transferCode string) error {
	_, err := s.Pool.Exec(ctx, `
		UPDATE "Transfer" SET "recipientCode"=$2, "transferCode"=$3, "status"='PENDING', "updatedAt"=NOW()
		WHERE "id"=$1
	`, transferID, recipientCode, transferCode)
	return err
}

func (s *Store) FailTransferRefund(ctx context.Context, transferID, userID, transactionID string, amount int, reason string) error {
	dbtx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer dbtx.Rollback(ctx)

	_, err = dbtx.Exec(ctx, `
		UPDATE "Wallet" SET "balancePesewas"="balancePesewas"+$2, "updatedAt"=NOW() WHERE "userId"=$1
	`, userID, amount)
	if err != nil {
		return err
	}
	_, err = dbtx.Exec(ctx, `
		UPDATE "Transfer" SET "status"='FAILED', "failureReason"=$2, "resolvedAt"=NOW(), "updatedAt"=NOW()
		WHERE "id"=$1
	`, transferID, reason)
	if err != nil {
		return err
	}
	_, err = dbtx.Exec(ctx, `
		UPDATE "Transaction" SET "status"='FAILED', "updatedAt"=NOW() WHERE "id"=$1
	`, transactionID)
	if err != nil {
		return err
	}
	return dbtx.Commit(ctx)
}

func (s *Store) GetTransferByID(ctx context.Context, id string) (*Transfer, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT "id","userId","amountPesewas","momoNumber","momoNetwork","recipientCode","paystackTransferRef",
			"transferCode","status","failureReason","resolvedAt","createdAt","updatedAt","transactionId"
		FROM "Transfer" WHERE "id"=$1
	`, id)
	return scanTransfer(row)
}

func (s *Store) GetTransferByUserAndID(ctx context.Context, userID, id string) (*Transfer, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT "id","userId","amountPesewas","momoNumber","momoNetwork","recipientCode","paystackTransferRef",
			"transferCode","status","failureReason","resolvedAt","createdAt","updatedAt","transactionId"
		FROM "Transfer" WHERE "id"=$1 AND "userId"=$2
	`, id, userID)
	return scanTransfer(row)
}

func (s *Store) GetTransferByPaystackRef(ctx context.Context, ref string) (*Transfer, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT "id","userId","amountPesewas","momoNumber","momoNetwork","recipientCode","paystackTransferRef",
			"transferCode","status","failureReason","resolvedAt","createdAt","updatedAt","transactionId"
		FROM "Transfer" WHERE "paystackTransferRef"=$1
	`, ref)
	return scanTransfer(row)
}

func (s *Store) ListTransfers(ctx context.Context, userID string, page, pageSize int) ([]Transfer, int, error) {
	var total int
	if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM "Transfer" WHERE "userId"=$1`, userID).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * pageSize
	rows, err := s.Pool.Query(ctx, `
		SELECT "id","userId","amountPesewas","momoNumber","momoNetwork","recipientCode","paystackTransferRef",
			"transferCode","status","failureReason","resolvedAt","createdAt","updatedAt","transactionId"
		FROM "Transfer" WHERE "userId"=$1
		ORDER BY "createdAt" DESC LIMIT $2 OFFSET $3
	`, userID, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var items []Transfer
	for rows.Next() {
		t, err := scanTransfer(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, *t)
	}
	return items, total, rows.Err()
}

func (s *Store) ListPendingTransfers(ctx context.Context) ([]PendingTransferItem, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT t."id", t."userId", t."amountPesewas", t."momoNumber", t."momoNetwork", t."recipientCode",
			t."paystackTransferRef", t."transferCode", t."status", t."failureReason", t."resolvedAt",
			t."createdAt", t."updatedAt", t."transactionId", u."email", u."fullName"
		FROM "Transfer" t
		JOIN "User" u ON u."id"=t."userId"
		WHERE t."status" IN ('PENDING','INITIATED')
		ORDER BY t."createdAt" ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []PendingTransferItem
	for rows.Next() {
		var it PendingTransferItem
		err := rows.Scan(
			&it.ID, &it.UserID, &it.AmountPesewas, &it.MomoNumber, &it.MomoNetwork, &it.RecipientCode,
			&it.PaystackTransferRef, &it.TransferCode, &it.Status, &it.FailureReason, &it.ResolvedAt,
			&it.CreatedAt, &it.UpdatedAt, &it.TransactionID, &it.UserEmail, &it.UserFullName,
		)
		if err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	return items, rows.Err()
}

func (s *Store) ListStuckTransfers(ctx context.Context, cutoff time.Time) ([]Transfer, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT "id","userId","amountPesewas","momoNumber","momoNetwork","recipientCode","paystackTransferRef",
			"transferCode","status","failureReason","resolvedAt","createdAt","updatedAt","transactionId"
		FROM "Transfer"
		WHERE ("status"='PENDING' OR "status"='INITIATED') AND "createdAt"<$1
		ORDER BY "createdAt" ASC
	`, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var items []Transfer
	for rows.Next() {
		t, err := scanTransfer(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *t)
	}
	return items, rows.Err()
}

// MarkTransferSuccess updates transfer and linked withdrawal transaction to SUCCESS.
func (s *Store) MarkTransferSuccess(ctx context.Context, transferID string, transactionID *string, idemKey, idemID string) error {
	dbtx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer dbtx.Rollback(ctx)

	if idemKey != "" {
		_, err = dbtx.Exec(ctx, `INSERT INTO "IdempotencyKey" ("id","key","processedAt") VALUES ($1,$2,NOW())`, idemID, idemKey)
		if err != nil {
			if IsUniqueViolation(err) {
				return nil
			}
			return err
		}
	}

	_, err = dbtx.Exec(ctx, `
		UPDATE "Transfer" SET "status"='SUCCESS', "resolvedAt"=NOW(), "updatedAt"=NOW() WHERE "id"=$1 AND "status"='PENDING'
	`, transferID)
	if err != nil {
		return err
	}
	if transactionID != nil && *transactionID != "" {
		_, err = dbtx.Exec(ctx, `
			UPDATE "Transaction" SET "status"='SUCCESS', "updatedAt"=NOW() WHERE "id"=$1
		`, *transactionID)
		if err != nil {
			return err
		}
	}
	return dbtx.Commit(ctx)
}

func (s *Store) RefundFailedTransfer(ctx context.Context, tr Transfer, failedStatus TransferStatus, txStatus TransactionStatus, reason, idemKey, idemID string) error {
	dbtx, err := s.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer dbtx.Rollback(ctx)

	if idemKey != "" {
		_, err = dbtx.Exec(ctx, `INSERT INTO "IdempotencyKey" ("id","key","processedAt") VALUES ($1,$2,NOW())`, idemID, idemKey)
		if err != nil {
			if IsUniqueViolation(err) {
				return nil
			}
			return err
		}
	}

	var status TransferStatus
	err = dbtx.QueryRow(ctx, `SELECT "status" FROM "Transfer" WHERE "id"=$1 FOR UPDATE`, tr.ID).Scan(&status)
	if err != nil {
		return err
	}
	if status != TransferPending {
		return nil
	}

	_, err = dbtx.Exec(ctx, `
		UPDATE "Wallet" SET "balancePesewas"="balancePesewas"+$2, "updatedAt"=NOW() WHERE "userId"=$1
	`, tr.UserID, tr.AmountPesewas)
	if err != nil {
		return err
	}
	_, err = dbtx.Exec(ctx, `
		UPDATE "Transfer" SET "status"=$2, "failureReason"=$3, "resolvedAt"=NOW(), "updatedAt"=NOW() WHERE "id"=$1
	`, tr.ID, failedStatus, reason)
	if err != nil {
		return err
	}
	if tr.TransactionID != nil {
		_, err = dbtx.Exec(ctx, `UPDATE "Transaction" SET "status"=$2, "updatedAt"=NOW() WHERE "id"=$1`, *tr.TransactionID, txStatus)
		if err != nil {
			return err
		}
	}
	return dbtx.Commit(ctx)
}

func scanTransfer(row scannable) (*Transfer, error) {
	var t Transfer
	err := row.Scan(
		&t.ID, &t.UserID, &t.AmountPesewas, &t.MomoNumber, &t.MomoNetwork, &t.RecipientCode,
		&t.PaystackTransferRef, &t.TransferCode, &t.Status, &t.FailureReason, &t.ResolvedAt,
		&t.CreatedAt, &t.UpdatedAt, &t.TransactionID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}
