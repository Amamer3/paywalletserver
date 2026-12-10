package deposit
 
import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"time"

	"github.com/google/uuid"

	"paywallet/internal/apperr"
	"paywallet/internal/config"
	"paywallet/internal/money"
	"paywallet/internal/notify"
	"paywallet/internal/paystack"
	"paywallet/internal/store"
	"paywallet/internal/wallet"
)

type Service struct {
	cfg      *config.Config
	store    *store.Store
	paystack *paystack.Client
	wallet   *wallet.Service
	notify   *notify.Notifier
}

func NewService(cfg *config.Config, st *store.Store, ps *paystack.Client, w *wallet.Service, n *notify.Notifier) *Service {
	return &Service{cfg: cfg, store: st, paystack: ps, wallet: w, notify: n}
}

func DepositChargeIdempotencyKey(reference string) string {
	return "charge.success:" + reference
}

func (s *Service) Initiate(ctx context.Context, userID, amountGHS string) (map[string]any, error) {
	amountPesewas, err := money.ToPesewas(amountGHS)
	if err != nil || !money.IsValidAmountPesewas(amountPesewas) {
		return nil, apperr.New(400, "Amount must be between GHS 1.00 and GHS 10,000.00")
	}
	w, err := s.store.GetWalletByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if w == nil {
		return nil, apperr.New(404, "Wallet not found")
	}
	u, err := s.store.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, apperr.New(404, "User not found")
	}
	ref := fmt.Sprintf("DEP_%s_%d", userID, time.Now().UnixMilli())
	desc := "Card deposit"
	err = s.store.CreatePendingDeposit(ctx, store.Transaction{
		ID:                  uuid.NewString(),
		UserID:              userID,
		AmountPesewas:       amountPesewas,
		BalanceAfterPesewas: w.BalancePesewas,
		PaystackReference:   &ref,
		Description:         &desc,
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"reference":     ref,
		"amountPesewas": amountPesewas,
		"publicKey":     s.cfg.PaystackPublicKey,
		"email":         u.Email,
		"currency":      "GHS",
	}, nil
}

type verifyEnvelope struct {
	Status  bool   `json:"status"`
	Message string `json:"message"`
	Data    *struct {
		Status    string `json:"status"`
		Reference string `json:"reference"`
		Amount    int    `json:"amount"`
		Currency  string `json:"currency"`
	} `json:"data"`
}

func (s *Service) Verify(ctx context.Context, userID, reference string) (map[string]any, error) {
	row, err := s.store.GetDepositByReference(ctx, userID, reference)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, apperr.New(404, "Deposit not found for this reference")
	}
	bal, err := s.wallet.GetBalance(ctx, userID)
	if err != nil {
		return nil, err
	}
	if row.Status == store.TxSuccess {
		return balancePayload("already_success", bal), nil
	}
	if row.Status != store.TxPending {
		return nil, apperr.New(400, "Deposit cannot be verified in its current state")
	}

	var env verifyEnvelope
	path := "/transaction/verify/" + url.PathEscape(reference)
	if err := s.paystack.Get(ctx, path, &env); err != nil {
		return nil, apperr.New(502, err.Error())
	}
	if !env.Status || env.Data == nil {
		msg := env.Message
		if msg == "" {
			msg = "Paystack verification failed"
		}
		return nil, apperr.New(502, msg)
	}
	d := env.Data
	if d.Reference != reference {
		return nil, apperr.New(502, "Paystack reference mismatch")
	}
	if d.Status != "success" {
		outcome := "still_pending"
		if d.Status == "failed" {
			outcome = "failed_on_paystack"
		}
		return balancePayload(outcome, bal), nil
	}
	if d.Currency != "" && d.Currency != "GHS" {
		return nil, apperr.New(400, "Unexpected currency from Paystack")
	}
	if d.Amount != row.AmountPesewas {
		return nil, apperr.New(409, "Verified amount does not match pending deposit")
	}
	meta, _ := json.Marshal(d)
	_, status, err := s.store.ApplyDepositChargeSuccess(ctx, reference, uuid.NewString(), DepositChargeIdempotencyKey(reference), meta)
	if err != nil {
		return nil, err
	}
	bal, err = s.wallet.GetBalance(ctx, userID)
	if err != nil {
		return nil, err
	}
	outcome := "credited"
	if status == "noop" || status == "duplicate" {
		outcome = "already_success"
	}
	return balancePayload(outcome, bal), nil
}

func balancePayload(outcome string, bal *wallet.Balance) map[string]any {
	return map[string]any{
		"outcome":         outcome,
		"balancePesewas":  bal.BalancePesewas,
		"balanceGHS":      bal.BalanceGHS,
		"formatted":       bal.Formatted,
		"totalDeposited":  bal.TotalDeposited,
		"totalWithdrawn":  bal.TotalWithdrawn,
	}
}

// ApplyChargeSuccessFromWebhook validates amount/currency then credits.
func (s *Service) ApplyChargeSuccessFromWebhook(ctx context.Context, reference string, amount int, currency string, metadata []byte, idemKey string) (string, string, error) {
	row, err := s.store.GetTransactionByPaystackRef(ctx, reference)
	if err != nil {
		return "", "", err
	}
	if row == nil || row.Status != store.TxPending || row.Type != store.TxDeposit {
		return "", "noop", nil
	}
	if currency != "" && currency != "GHS" {
		return "", "", apperr.New(400, "Unexpected currency from Paystack")
	}
	if amount != 0 && amount != row.AmountPesewas {
		return "", "", apperr.New(409, "Verified amount does not match pending deposit")
	}
	return s.store.ApplyDepositChargeSuccess(ctx, reference, uuid.NewString(), idemKey, metadata)
}
