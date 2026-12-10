package transfer

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/google/uuid"

	"paywallet/internal/apperr"
	"paywallet/internal/money"
	"paywallet/internal/notify"
	"paywallet/internal/paystack"
	"paywallet/internal/store"
)

type Service struct {
	store    *store.Store
	paystack *paystack.Client
	notify   *notify.Notifier
}

func NewService(st *store.Store, ps *paystack.Client, n *notify.Notifier) *Service {
	return &Service{store: st, paystack: ps, notify: n}
}

func momoBankCode(n store.MomoNetwork) string {
	switch n {
	case store.MomoTelecel:
		return "VOD"
	case store.MomoAirtelTigo:
		return "ATL"
	default:
		return "MTN"
	}
}

func (s *Service) Initiate(ctx context.Context, userID, amountGHS, momoNumber string, network store.MomoNetwork) (map[string]any, error) {
	amountPesewas, err := money.ToPesewas(amountGHS)
	if err != nil || !money.IsValidAmountPesewas(amountPesewas) {
		return nil, apperr.New(400, "Amount must be between GHS 1.00 and GHS 10,000.00")
	}
	u, err := s.store.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	w, err := s.store.GetWalletByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u == nil || w == nil {
		return nil, apperr.New(404, "Wallet not found")
	}
	if w.BalancePesewas < amountPesewas {
		return nil, apperr.New(400, "Insufficient wallet balance")
	}

	ref := fmt.Sprintf("TRF_%s_%d", userID, time.Now().UnixMilli())
	transferID := uuid.NewString()
	txID := uuid.NewString()
	desc := fmt.Sprintf("MoMo transfer to %s", momoNumber)

	err = s.store.InitiateTransferDebit(ctx, store.Transfer{
		ID:                  transferID,
		UserID:              userID,
		AmountPesewas:       amountPesewas,
		MomoNumber:          momoNumber,
		MomoNetwork:         network,
		PaystackTransferRef: &ref,
	}, store.Transaction{
		ID:                txID,
		UserID:            userID,
		AmountPesewas:     amountPesewas,
		PaystackReference: &ref,
		Description:       &desc,
	})
	if err != nil {
		if store.IsInsufficient(err) {
			return nil, apperr.New(400, "Insufficient wallet balance")
		}
		return nil, err
	}

	var recipientEnv paystack.Envelope[struct {
		RecipientCode string `json:"recipient_code"`
	}]
	err = s.paystack.Post(ctx, "/transferrecipient", map[string]any{
		"type":           "mobile_money",
		"name":           u.FullName,
		"account_number": momoNumber,
		"bank_code":      momoBankCode(network),
		"currency":       "GHS",
	}, &recipientEnv)
	if err != nil || !recipientEnv.Status || recipientEnv.Data.RecipientCode == "" {
		msg := "Recipient creation failed"
		if err != nil {
			msg = err.Error()
		} else if recipientEnv.Message != "" {
			msg = recipientEnv.Message
		}
		_ = s.store.FailTransferRefund(ctx, transferID, userID, txID, amountPesewas, msg)
		return nil, apperr.New(502, msg)
	}

	var transferEnv paystack.Envelope[struct {
		TransferCode string `json:"transfer_code"`
		Reference    string `json:"reference"`
	}]
	err = s.paystack.Post(ctx, "/transfer", map[string]any{
		"source":    "balance",
		"amount":    amountPesewas,
		"recipient": recipientEnv.Data.RecipientCode,
		"reference": ref,
		"reason":    "PayWallet MoMo withdrawal",
	}, &transferEnv)
	if err != nil || !transferEnv.Status || transferEnv.Data.TransferCode == "" {
		msg := "Transfer initiation failed"
		if err != nil {
			msg = err.Error()
		} else if transferEnv.Message != "" {
			msg = transferEnv.Message
		}
		_ = s.store.FailTransferRefund(ctx, transferID, userID, txID, amountPesewas, msg)
		return nil, apperr.New(502, msg)
	}

	if err := s.store.MarkTransferPending(ctx, transferID, recipientEnv.Data.RecipientCode, transferEnv.Data.TransferCode); err != nil {
		return nil, err
	}
	return map[string]any{"transferId": transferID, "status": store.TransferPending}, nil
}

func (s *Service) List(ctx context.Context, userID string, page, pageSize int) (map[string]any, error) {
	items, total, err := s.store.ListTransfers(ctx, userID, page, pageSize)
	if err != nil {
		return nil, err
	}
	return map[string]any{"items": items, "total": total, "page": page, "pageSize": pageSize}, nil
}

func (s *Service) Get(ctx context.Context, userID, id string) (*store.Transfer, error) {
	t, err := s.store.GetTransferByUserAndID(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, apperr.New(404, "Transfer not found")
	}
	return t, nil
}

type transferStatusEnv struct {
	Status bool `json:"status"`
	Data   *struct {
		Status string `json:"status"`
	} `json:"data"`
}

// FinalizeFromPaystack syncs a PENDING transfer; errors if transferCode missing when required.
func (s *Service) FinalizeFromPaystack(ctx context.Context, tr store.Transfer, requireCode bool) error {
	if tr.TransferCode == nil || *tr.TransferCode == "" {
		if requireCode {
			return apperr.New(400, "Transfer has no Paystack transfer code yet")
		}
		if tr.Status == store.TransferInitiated {
			s.notify.AdminAlert(fmt.Sprintf("Transfer %s stuck in INITIATED (no transferCode)", tr.ID))
		}
		return nil
	}

	var env transferStatusEnv
	path := "/transfer/" + url.PathEscape(*tr.TransferCode)
	if err := s.paystack.Get(ctx, path, &env); err != nil {
		return err
	}
	raw := ""
	if env.Data != nil {
		raw = env.Data.Status
	}
	switch raw {
	case "", "pending":
		if time.Since(tr.CreatedAt) > 30*time.Minute {
			s.notify.AdminAlert(fmt.Sprintf("Transfer %s stuck for 30+ minutes", tr.ID))
		}
		return nil
	case "success":
		return s.store.MarkTransferSuccess(ctx, tr.ID, tr.TransactionID, "", "")
	case "failed":
		return s.store.RefundFailedTransfer(ctx, tr, store.TransferFailed, store.TxFailed, "Resolved from Paystack status", "", "")
	case "reversed":
		return s.store.RefundFailedTransfer(ctx, tr, store.TransferReversed, store.TxReversed, "Resolved from Paystack status", "", "")
	default:
		return nil
	}
}

func (s *Service) HandleWebhookSuccess(ctx context.Context, reference, idemKey string) error {
	tr, err := s.store.GetTransferByPaystackRef(ctx, reference)
	if err != nil || tr == nil || tr.Status != store.TransferPending {
		return err
	}
	if err := s.store.MarkTransferSuccess(ctx, tr.ID, tr.TransactionID, idemKey, uuid.NewString()); err != nil {
		return err
	}
	s.notify.NotifyUser(ctx, tr.UserID, "MoMo transfer successful", nil)
	return nil
}

func (s *Service) HandleWebhookFailure(ctx context.Context, event, reference, reason, idemKey string) error {
	tr, err := s.store.GetTransferByPaystackRef(ctx, reference)
	if err != nil || tr == nil || tr.Status != store.TransferPending {
		return err
	}
	failedStatus := store.TransferFailed
	txStatus := store.TxFailed
	if event == "transfer.reversed" {
		failedStatus = store.TransferReversed
		txStatus = store.TxReversed
	}
	if reason == "" {
		reason = "Transfer failed"
	}
	if err := s.store.RefundFailedTransfer(ctx, *tr, failedStatus, txStatus, reason, idemKey, uuid.NewString()); err != nil {
		return err
	}
	s.notify.NotifyUser(ctx, tr.UserID, "Transfer failed — funds returned to wallet", nil)
	return nil
}
