package store

import ( 
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

func (s *Store) GetWalletByUserID(ctx context.Context, userID string) (*Wallet, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT "id","userId","balancePesewas","createdAt","updatedAt" FROM "Wallet" WHERE "userId"=$1
	`, userID)
	var w Wallet
	err := row.Scan(&w.ID, &w.UserID, &w.BalancePesewas, &w.CreatedAt, &w.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &w, nil
}

func (s *Store) SumWalletBalances(ctx context.Context) (int, error) {
	var total *int
	err := s.Pool.QueryRow(ctx, `SELECT COALESCE(SUM("balancePesewas"),0) FROM "Wallet"`).Scan(&total)
	if err != nil {
		return 0, err
	}
	if total == nil {
		return 0, nil
	}
	return *total, nil
}

func (s *Store) SumUserSuccessfulTx(ctx context.Context, userID string, txType TransactionType) (int, error) {
	var total int
	err := s.Pool.QueryRow(ctx, `
		SELECT COALESCE(SUM("amountPesewas"),0) FROM "Transaction"
		WHERE "userId"=$1 AND "type"=$2 AND "status"='SUCCESS'
	`, userID, txType).Scan(&total)
	return total, err
}

func (s *Store) ListTransactions(ctx context.Context, userID string, page, pageSize int) ([]Transaction, int, error) {
	var total int
	if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM "Transaction" WHERE "userId"=$1`, userID).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * pageSize
	rows, err := s.Pool.Query(ctx, `
		SELECT "id","userId","type","amountPesewas","balanceAfterPesewas","status","paystackReference",
			"description","metadata","createdAt","updatedAt"
		FROM "Transaction"
		WHERE "userId"=$1
		ORDER BY "createdAt" DESC
		LIMIT $2 OFFSET $3
	`, userID, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var items []Transaction
	for rows.Next() {
		var t Transaction
		if err := rows.Scan(
			&t.ID, &t.UserID, &t.Type, &t.AmountPesewas, &t.BalanceAfterPesewas, &t.Status,
			&t.PaystackReference, &t.Description, &t.Metadata, &t.CreatedAt, &t.UpdatedAt,
		); err != nil {
			return nil, 0, err
		}
		items = append(items, t)
	}
	return items, total, rows.Err()
}

func (s *Store) CreatePendingDeposit(ctx context.Context, t Transaction) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO "Transaction" (
			"id","userId","type","amountPesewas","balanceAfterPesewas","status",
			"paystackReference","description","createdAt","updatedAt"
		) VALUES ($1,$2,'DEPOSIT',$3,$4,'PENDING',$5,$6,NOW(),NOW())
	`, t.ID, t.UserID, t.AmountPesewas, t.BalanceAfterPesewas, t.PaystackReference, t.Description)
	return err
}

func (s *Store) GetDepositByReference(ctx context.Context, userID, reference string) (*Transaction, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT "id","userId","type","amountPesewas","balanceAfterPesewas","status","paystackReference",
			"description","metadata","createdAt","updatedAt"
		FROM "Transaction"
		WHERE "userId"=$1 AND "paystackReference"=$2 AND "type"='DEPOSIT'
	`, userID, reference)
	return scanTx(row)
}

func (s *Store) GetTransactionByPaystackRef(ctx context.Context, reference string) (*Transaction, error) {
	row := s.Pool.QueryRow(ctx, `
		SELECT "id","userId","type","amountPesewas","balanceAfterPesewas","status","paystackReference",
			"description","metadata","createdAt","updatedAt"
		FROM "Transaction" WHERE "paystackReference"=$1
	`, reference)
	return scanTx(row)
}

func scanTx(row scannable) (*Transaction, error) {
	var t Transaction
	err := row.Scan(
		&t.ID, &t.UserID, &t.Type, &t.AmountPesewas, &t.BalanceAfterPesewas, &t.Status,
		&t.PaystackReference, &t.Description, &t.Metadata, &t.CreatedAt, &t.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// ApplyDepositChargeSuccess credits wallet idempotently.
func (s *Store) ApplyDepositChargeSuccess(ctx context.Context, reference, idempotencyID, idempotencyKey string, metadata []byte) (userID string, status string, err error) {
	pending, err := s.GetTransactionByPaystackRef(ctx, reference)
	if err != nil {
		return "", "", err
	}
	if pending == nil || pending.Status != TxPending || pending.Type != TxDeposit {
		return "", "noop", nil
	}

	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback(ctx)

	_, err = tx.Exec(ctx, `INSERT INTO "IdempotencyKey" ("id","key","processedAt") VALUES ($1,$2,NOW())`, idempotencyID, idempotencyKey)
	if err != nil {
		if IsUniqueViolation(err) {
			return "", "duplicate", nil
		}
		return "", "", err
	}

	var bal int
	err = tx.QueryRow(ctx, `
		UPDATE "Wallet" SET "balancePesewas"="balancePesewas"+$2, "updatedAt"=NOW()
		WHERE "userId"=$1 RETURNING "balancePesewas"
	`, pending.UserID, pending.AmountPesewas).Scan(&bal)
	if err != nil {
		return "", "", err
	}

	_, err = tx.Exec(ctx, `
		UPDATE "Transaction" SET "status"='SUCCESS', "balanceAfterPesewas"=$2, "metadata"=$3, "updatedAt"=NOW()
		WHERE "id"=$1
	`, pending.ID, bal, metadata)
	if err != nil {
		return "", "", err
	}

	if err := tx.Commit(ctx); err != nil {
		return "", "", err
	}
	return pending.UserID, "credited", nil
}
