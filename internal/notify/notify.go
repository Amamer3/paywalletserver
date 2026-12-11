package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"

	"paywallet/internal/config"
	"paywallet/internal/store"
)

type Notifier struct {
	cfg    *config.Config
	store  *store.Store
	client *http.Client
}

func New(cfg *config.Config, st *store.Store) *Notifier {
	return &Notifier{
		cfg:    cfg,
		store:  st,
		client: &http.Client{Timeout: 30 * time.Second},
	}
}

func (n *Notifier) NotifyUser(ctx context.Context, userID, subject string, detail any) {
	tail := ""
	if detail != nil {
		tail = fmt.Sprint(detail)
	}
	body := subject
	if tail != "" {
		body = subject + "\n" + tail
	}
	log.Printf("[notify] user=%s %s %s", userID, subject, tail)

	u, err := n.store.GetUserByID(ctx, userID)
	if err != nil || u == nil {
		return
	}

	if n.cfg.ResendAPIKey != "" && n.cfg.EmailFrom != "" {
		_ = n.sendResend(ctx, u.Email, subject, body)
	}
	if n.cfg.SasuSyncAPIKey != "" {
		_ = n.sendSMS(ctx, u.Phone, body)
	}
}

func (n *Notifier) AdminAlert(message string) {
	log.Printf("[admin-alert] %s", message)
	ctx := context.Background()
	if n.cfg.ResendAPIKey != "" && n.cfg.EmailFrom != "" && n.cfg.AdminEmail != "" {
		_ = n.sendResend(ctx, n.cfg.AdminEmail, "PayWallet admin alert", message)
	}
	if n.cfg.SasuSyncAPIKey != "" && n.cfg.AdminPhone != "" {
		_ = n.sendSMS(ctx, n.cfg.AdminPhone, "PayWallet: "+message)
	}
}

type resendPayload struct {
	From    string   `json:"from"`
	To      []string `json:"to"`
	Subject string   `json:"subject"`
	Text    string   `json:"text"`
}

func (n *Notifier) sendResend(ctx context.Context, to, subject, text string) error {
	body, err := json.Marshal(resendPayload{
		From:    n.cfg.EmailFrom,
		To:      []string{to},
		Subject: subject,
		Text:    text,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+n.cfg.ResendAPIKey)
	req.Header.Set("Content-Type", "application/json")

	res, err := n.client.Do(req)
	if err != nil {
		log.Printf("[notify] resend request failed: %v", err)
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
		log.Printf("[notify] resend HTTP %d: %s", res.StatusCode, string(raw))
		return fmt.Errorf("resend HTTP %d", res.StatusCode)
	}
	return nil
}

type sasuSyncPayload struct {
	Sender     string   `json:"sender"`
	Recipients []string `json:"recipients"`
	Message    string   `json:"message"`
}

func (n *Notifier) sendSMS(ctx context.Context, phone, message string) error {
	recipient := normalizeGHPhone(phone)
	if recipient == "" {
		log.Printf("[notify] sms skipped: invalid phone %q", phone)
		return fmt.Errorf("invalid phone")
	}
	if len(message) > 650 {
		message = message[:650]
	}
	sender := n.cfg.SasuSyncSender
	if sender == "" {
		sender = "PayWallet"
	}
	path := "/api/v1/send"
	if n.cfg.SasuSyncSandbox {
		path = "/smssandbox/v1/send"
	}
	body, err := json.Marshal(sasuSyncPayload{
		Sender:     sender,
		Recipients: []string{recipient},
		Message:    message,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://sms.sasusync.com"+path, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("X-API-Key", n.cfg.SasuSyncAPIKey)
	req.Header.Set("Content-Type", "application/json")

	res, err := n.client.Do(req)
	if err != nil {
		log.Printf("[notify] sasusync request failed: %v", err)
		return err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	if res.StatusCode >= 300 {
		log.Printf("[notify] sasusync HTTP %d: %s", res.StatusCode, string(raw))
		return fmt.Errorf("sasusync HTTP %d", res.StatusCode)
	}
	log.Printf("[notify] sasusync ok to=%s: %s", recipient, string(raw))
	return nil
}

var nonDigit = regexp.MustCompile(`\D+`)

// NormalizeGHPhone returns digits suitable for SasuSync (233…).
func NormalizeGHPhone(phone string) string {
	d := nonDigit.ReplaceAllString(strings.TrimSpace(phone), "")
	switch {
	case strings.HasPrefix(d, "233") && len(d) == 12:
		return d
	case strings.HasPrefix(d, "0") && len(d) == 10:
		return "233" + d[1:]
	case len(d) == 9:
		return "233" + d
	default:
		return ""
	}
}

func normalizeGHPhone(phone string) string { return NormalizeGHPhone(phone) }

type otpGeneratePayload struct {
	Number   string `json:"number"`
	SenderID string `json:"sender_id"`
	Message  string `json:"message"`
	Medium   string `json:"medium"`
	OTPType  string `json:"otp_type"`
	Expiry   int    `json:"expiry"`
	Length   int    `json:"length"`
}

// GenerateOTP sends a phone OTP via SasuSync and returns otp_id.
func (n *Notifier) GenerateOTP(ctx context.Context, phone string) (otpID string, err error) {
	if n.cfg.SasuSyncAPIKey == "" {
		return "", fmt.Errorf("SMS provider not configured")
	}
	number := NormalizeGHPhone(phone)
	if number == "" {
		return "", fmt.Errorf("invalid phone")
	}
	sender := n.cfg.SasuSyncSender
	if sender == "" {
		sender = "PayWallet"
	}
	body, err := json.Marshal(otpGeneratePayload{
		Number:   number,
		SenderID: sender,
		Message:  "PayWallet code: %otp_code%. Expires in 5 min. Do not share. We will never call you for this code.",
		Medium:   "sms",
		OTPType:  "numeric",
		Expiry:   5,
		Length:   6,
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://sms.sasusync.com/otp/generate", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("X-API-Key", n.cfg.SasuSyncAPIKey)
	req.Header.Set("Content-Type", "application/json")
	res, err := n.client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	if res.StatusCode >= 300 {
		log.Printf("[notify] otp generate HTTP %d: %s", res.StatusCode, string(raw))
		if res.StatusCode == 429 {
			return "", fmt.Errorf("429 pending code already sent")
		}
		return "", fmt.Errorf("could not send verification code")
	}
	var out struct {
		Success bool            `json:"success"`
		OTPID   json.RawMessage `json:"otp_id"`
		Message string          `json:"message"`
		Detail  string          `json:"detail"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	id := strings.Trim(string(out.OTPID), `"`)
	if id == "" || id == "null" {
		return "", fmt.Errorf("otp provider returned no id")
	}
	return id, nil
}

// VerifyOTP checks a code with SasuSync (by otp_id).
func (n *Notifier) VerifyOTP(ctx context.Context, otpID, code string) (verified bool, reason string, err error) {
	if n.cfg.SasuSyncAPIKey == "" {
		return false, "", fmt.Errorf("SMS provider not configured")
	}
	payload := map[string]any{"code": strings.TrimSpace(code)}
	// otp_id may be numeric — try int first for JSON number form.
	var asInt int
	if _, scanErr := fmt.Sscanf(otpID, "%d", &asInt); scanErr == nil && fmt.Sprintf("%d", asInt) == otpID {
		payload["otp_id"] = asInt
	} else {
		payload["otp_id"] = otpID
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return false, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://sms.sasusync.com/otp/verify", bytes.NewReader(body))
	if err != nil {
		return false, "", err
	}
	req.Header.Set("X-API-Key", n.cfg.SasuSyncAPIKey)
	req.Header.Set("Content-Type", "application/json")
	res, err := n.client.Do(req)
	if err != nil {
		return false, "", err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	if res.StatusCode >= 300 {
		log.Printf("[notify] otp verify HTTP %d: %s", res.StatusCode, string(raw))
		return false, "", fmt.Errorf("could not verify code")
	}
	var out struct {
		Verified bool   `json:"verified"`
		Reason   string `json:"reason"`
		Message  string `json:"message"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return false, "", err
	}
	return out.Verified, out.Reason, nil
}
