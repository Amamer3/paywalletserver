package admin

import (
	"context"
	"fmt"
	"time" 

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"paywallet/internal/apperr"
	"paywallet/internal/notify"
	"paywallet/internal/paystack"
	"paywallet/internal/store"
	"paywallet/internal/transfer"
)

type Service struct {
	store    *store.Store
	paystack *paystack.Client
	transfer *transfer.Service
	notify   *notify.Notifier
}

func NewService(st *store.Store, ps *paystack.Client, tr *transfer.Service, n *notify.Notifier) *Service {
	return &Service{store: st, paystack: ps, transfer: tr, notify: n}
}

func (s *Service) Dashboard(ctx context.Context) (map[string]any, error) {
	now := time.Now().UTC()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	dep, wd, pending, total, err := s.store.DashboardStats(ctx, start)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"todayDepositsPesewas":    dep,
		"todayWithdrawalsPesewas": wd,
		"pendingTransfers":        pending,
		"totalWalletBalancePesewas": total,
	}, nil
}

func (s *Service) ListUsers(ctx context.Context, page, pageSize int) (map[string]any, error) {
	items, total, err := s.store.ListUsers(ctx, page, pageSize)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(items))
	for _, it := range items {
		row := map[string]any{
			"id": it.ID, "email": it.Email, "phone": it.Phone, "fullName": it.FullName,
			"role": it.Role, "isActive": it.IsActive, "createdAt": it.CreatedAt,
		}
		if it.BalancePesewas != nil {
			row["wallet"] = map[string]any{"balancePesewas": *it.BalancePesewas}
		}
		out = append(out, row)
	}
	return map[string]any{"items": out, "total": total, "page": page, "pageSize": pageSize}, nil
}

func (s *Service) ListReconciliation(ctx context.Context, page, pageSize int) (map[string]any, error) {
	items, total, err := s.store.ListReconciliationLogs(ctx, page, pageSize)
	if err != nil {
		return nil, err
	}
	return map[string]any{"items": items, "total": total, "page": page, "pageSize": pageSize}, nil
}

func (s *Service) RunReconciliation(ctx context.Context) error {
	var env struct {
		Status bool `json:"status"`
		Data   []struct {
			Currency string `json:"currency"`
			Balance  int    `json:"balance"`
		} `json:"data"`
	}
	if err := s.paystack.Get(ctx, "/balance", &env); err != nil {
		return err
	}
	paystackBal := 0
	for _, d := range env.Data {
		if d.Currency == "GHS" {
			paystackBal = d.Balance
			break
		}
	}
	dbTotal, err := s.store.SumWalletBalances(ctx)
	if err != nil {
		return err
	}
	disc := paystackBal - dbTotal
	flagged := disc != 0
	if err := s.store.CreateReconciliationLog(ctx, uuid.NewString(), paystackBal, dbTotal, disc, flagged); err != nil {
		return err
	}
	if flagged {
		s.notify.AdminAlert(fmt.Sprintf("RECONCILIATION ALERT: Discrepancy of %d pesewas detected", disc))
	}
	return nil
}

func (s *Service) ListPendingTransfers(ctx context.Context) ([]store.PendingTransferItem, error) {
	return s.store.ListPendingTransfers(ctx)
}

func (s *Service) ResolveTransfer(ctx context.Context, id string) error {
	tr, err := s.store.GetTransferByID(ctx, id)
	if err != nil {
		return err
	}
	if tr == nil {
		return apperr.New(404, "Transfer not found")
	}
	if tr.Status != store.TransferPending {
		return apperr.New(400, "Transfer is not pending")
	}
	return s.transfer.FinalizeFromPaystack(ctx, *tr, true)
}

func (s *Service) SuspendUser(ctx context.Context, userID string) error {
	err := s.store.SuspendUser(ctx, userID)
	if err == pgx.ErrNoRows {
		return apperr.New(404, "User not found")
	}
	return err
}
