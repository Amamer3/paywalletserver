package store

import ( 
	"context"
	"time"
)

func (s *Store) DashboardStats(ctx context.Context, startUTC time.Time) (deposits, withdrawals, pending int, walletTotal int, err error) {
	err = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(SUM("amountPesewas"),0) FROM "Transaction"
		WHERE "type"='DEPOSIT' AND "status"='SUCCESS' AND "createdAt">=$1
	`, startUTC).Scan(&deposits)
	if err != nil {
		return
	}
	err = s.Pool.QueryRow(ctx, `
		SELECT COALESCE(SUM("amountPesewas"),0) FROM "Transaction"
		WHERE "type"='WITHDRAWAL' AND "status"='SUCCESS' AND "createdAt">=$1
	`, startUTC).Scan(&withdrawals)
	if err != nil {
		return
	}
	err = s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM "Transfer" WHERE "status"='PENDING'`).Scan(&pending)
	if err != nil {
		return
	}
	walletTotal, err = s.SumWalletBalances(ctx)
	return
}

func (s *Store) CreateReconciliationLog(ctx context.Context, id string, paystackBal, dbTotal, discrepancy int, flagged bool) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO "ReconciliationLog" (
			"id","paystackBalancePesewas","dbWalletTotalPesewas","discrepancyPesewas","flagged","checkedAt"
		) VALUES ($1,$2,$3,$4,$5,NOW())
	`, id, paystackBal, dbTotal, discrepancy, flagged)
	return err
}

func (s *Store) ListReconciliationLogs(ctx context.Context, page, pageSize int) ([]ReconciliationLog, int, error) {
	var total int
	if err := s.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM "ReconciliationLog"`).Scan(&total); err != nil {
		return nil, 0, err
	}
	offset := (page - 1) * pageSize
	rows, err := s.Pool.Query(ctx, `
		SELECT "id","paystackBalancePesewas","dbWalletTotalPesewas","discrepancyPesewas","flagged","note","checkedAt"
		FROM "ReconciliationLog" ORDER BY "checkedAt" DESC LIMIT $1 OFFSET $2
	`, pageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var items []ReconciliationLog
	for rows.Next() {
		var r ReconciliationLog
		if err := rows.Scan(&r.ID, &r.PaystackBalancePesewas, &r.DBWalletTotalPesewas, &r.DiscrepancyPesewas, &r.Flagged, &r.Note, &r.CheckedAt); err != nil {
			return nil, 0, err
		}
		items = append(items, r)
	}
	return items, total, rows.Err()
}
