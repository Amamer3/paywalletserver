package httpapi

import (
	"crypto/hmac"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"paywallet/internal/admin"
	"paywallet/internal/config"
	"paywallet/internal/deposit"
	"paywallet/internal/httpapi/middleware"
	"paywallet/internal/notify"
	"paywallet/internal/store"
	"paywallet/internal/transfer"
	"paywallet/internal/wallet"
)

type WalletHandlers struct{ Wallet *wallet.Service }

func (h *WalletHandlers) Balance(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFromContext(r.Context())
	bal, err := h.Wallet.GetBalance(r.Context(), u.ID)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, bal)
}

func (h *WalletHandlers) Transactions(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFromContext(r.Context())
	page, pageSize := pageParams(r, 1, 50, 200)
	res, err := h.Wallet.ListTransactions(r.Context(), u.ID, page, pageSize)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

type DepositHandlers struct{ Deposit *deposit.Service }

func (h *DepositHandlers) Initiate(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFromContext(r.Context())
	var body struct {
		AmountGHS string `json:"amountGHS"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Validation failed"})
		return
	}
	res, err := h.Deposit.Initiate(r.Context(), u.ID, body.AmountGHS)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *DepositHandlers) Verify(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFromContext(r.Context())
	var body struct {
		Reference string `json:"reference"`
	}
	if err := DecodeJSON(r, &body); err != nil || body.Reference == "" {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Validation failed"})
		return
	}
	res, err := h.Deposit.Verify(r.Context(), u.ID, body.Reference)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

type TransferHandlers struct{ Transfer *transfer.Service }

func (h *TransferHandlers) Initiate(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFromContext(r.Context())
	var body struct {
		AmountGHS   string `json:"amountGHS"`
		MomoNumber  string `json:"momoNumber"`
		MomoNetwork string `json:"momoNetwork"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Validation failed"})
		return
	}
	net := store.MomoNetwork(body.MomoNetwork)
	switch net {
	case store.MomoMTN, store.MomoTelecel, store.MomoAirtelTigo:
	default:
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Validation failed"})
		return
	}
	res, err := h.Transfer.Initiate(r.Context(), u.ID, body.AmountGHS, body.MomoNumber, net)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *TransferHandlers) History(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFromContext(r.Context())
	page, pageSize := pageParams(r, 1, 50, 200)
	res, err := h.Transfer.List(r.Context(), u.ID, page, pageSize)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *TransferHandlers) Get(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFromContext(r.Context())
	id := chi.URLParam(r, "id")
	tr, err := h.Transfer.Get(r.Context(), u.ID, id)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, tr)
}

type WebhookHandlers struct {
	Cfg      *config.Config
	Deposit  *deposit.Service
	Transfer *transfer.Service
	Notify   *notify.Notifier
}

func (h *WebhookHandlers) Paystack(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(r.Body)
	if err != nil {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON"})
		return
	}
	sig := r.Header.Get("x-paystack-signature")
	mac := hmac.New(sha512.New, []byte(h.Cfg.PaystackWebhookSecret))
	mac.Write(raw)
	if !hmac.Equal([]byte(sig), []byte(hex.EncodeToString(mac.Sum(nil)))) {
		WriteJSON(w, http.StatusUnauthorized, map[string]string{"error": "Invalid webhook signature"})
		return
	}

	var event struct {
		Event string `json:"event"`
		Data  struct {
			Reference       string `json:"reference"`
			TransferCode    string `json:"transfer_code"`
			GatewayResponse string `json:"gateway_response"`
			Amount          int    `json:"amount"`
			Currency        string `json:"currency"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &event); err != nil {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON"})
		return
	}

	idemKey := event.Event + ":"
	if event.Data.Reference != "" {
		idemKey += event.Data.Reference
	} else if event.Data.TransferCode != "" {
		idemKey += event.Data.TransferCode
	} else {
		idemKey += string(raw)
	}

	switch event.Event {
	case "charge.success":
		if event.Data.Reference == "" {
			w.WriteHeader(http.StatusOK)
			return
		}
		meta, _ := json.Marshal(event.Data)
		userID, status, err := h.Deposit.ApplyChargeSuccessFromWebhook(r.Context(), event.Data.Reference, event.Data.Amount, event.Data.Currency, meta, idemKey)
		if err != nil {
			WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Webhook processing failed"})
			return
		}
		if status == "credited" {
			h.Notify.NotifyUser(r.Context(), userID, "Deposit successful", event.Data.Amount)
		}
	case "transfer.success":
		if event.Data.Reference == "" {
			w.WriteHeader(http.StatusOK)
			return
		}
		if err := h.Transfer.HandleWebhookSuccess(r.Context(), event.Data.Reference, idemKey); err != nil {
			WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Webhook processing failed"})
			return
		}
	case "transfer.failed", "transfer.reversed":
		if event.Data.Reference == "" {
			w.WriteHeader(http.StatusOK)
			return
		}
		if err := h.Transfer.HandleWebhookFailure(r.Context(), event.Event, event.Data.Reference, event.Data.GatewayResponse, idemKey); err != nil {
			WriteJSON(w, http.StatusInternalServerError, map[string]string{"error": "Webhook processing failed"})
			return
		}
	}
	w.WriteHeader(http.StatusOK)
}

type AdminHandlers struct{ Admin *admin.Service }

func (h *AdminHandlers) Dashboard(w http.ResponseWriter, r *http.Request) {
	res, err := h.Admin.Dashboard(r.Context())
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *AdminHandlers) Users(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pageParams(r, 1, 50, 200)
	res, err := h.Admin.ListUsers(r.Context(), page, pageSize)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *AdminHandlers) Reconciliation(w http.ResponseWriter, r *http.Request) {
	page, pageSize := pageParams(r, 1, 30, 100)
	res, err := h.Admin.ListReconciliation(r.Context(), page, pageSize)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *AdminHandlers) RunReconciliation(w http.ResponseWriter, r *http.Request) {
	if err := h.Admin.RunReconciliation(r.Context()); err != nil {
		WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *AdminHandlers) PendingTransfers(w http.ResponseWriter, r *http.Request) {
	items, err := h.Admin.ListPendingTransfers(r.Context())
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *AdminHandlers) ResolveTransfer(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.Admin.ResolveTransfer(r.Context(), id); err != nil {
		WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *AdminHandlers) SuspendUser(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.Admin.SuspendUser(r.Context(), id); err != nil {
		WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func pageParams(r *http.Request, defPage, defSize, maxSize int) (int, int) {
	page := defPage
	pageSize := defSize
	if v := r.URL.Query().Get("page"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			page = n
		}
	}
	if v := r.URL.Query().Get("pageSize"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			pageSize = n
		}
	}
	if pageSize > maxSize {
		pageSize = maxSize
	}
	return page, pageSize
}
