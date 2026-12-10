package wallet

import (
	"context" 

	"paywallet/internal/apperr"
	"paywallet/internal/money"
	"paywallet/internal/store"
)

type Service struct {
	store *store.Store
}

func NewService(st *store.Store) *Service {
	return &Service{store: st}
}

type Balance struct {
	BalancePesewas  int     `json:"balancePesewas"`
	BalanceGHS      string  `json:"balanceGHS"`
	Formatted       string  `json:"formatted"`
	TotalDeposited  float64 `json:"totalDeposited"`
	TotalWithdrawn  float64 `json:"totalWithdrawn"`
}

func (s *Service) GetBalance(ctx context.Context, userID string) (*Balance, error) {
	w, err := s.store.GetWalletByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if w == nil {
		return nil, apperr.New(404, "Wallet not found")
	}
	depPesewas, err := s.store.SumUserSuccessfulTx(ctx, userID, store.TxDeposit)
	if err != nil {
		return nil, err
	}
	wdPesewas, err := s.store.SumUserSuccessfulTx(ctx, userID, store.TxWithdrawal)
	if err != nil {
		return nil, err
	}
	return &Balance{
		BalancePesewas: w.BalancePesewas,
		BalanceGHS:     money.ToGHS(w.BalancePesewas),
		Formatted:      money.FormatGHS(w.BalancePesewas),
		TotalDeposited: float64(depPesewas) / 100,
		TotalWithdrawn: float64(wdPesewas) / 100,
	}, nil
}

func (s *Service) ListTransactions(ctx context.Context, userID string, page, pageSize int) (map[string]any, error) {
	items, total, err := s.store.ListTransactions(ctx, userID, page, pageSize)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, 0, len(items))
	for _, t := range items {
		out = append(out, map[string]any{
			"id":                  t.ID,
			"type":                t.Type,
			"amountPesewas":       t.AmountPesewas,
			"balanceAfterPesewas": t.BalanceAfterPesewas,
			"status":              t.Status,
			"paystackReference":   t.PaystackReference,
			"description":         t.Description,
			"createdAt":           t.CreatedAt,
		})
	}
	return map[string]any{
		"items":    out,
		"total":    total,
		"page":     page,
		"pageSize": pageSize,
	}, nil
}
