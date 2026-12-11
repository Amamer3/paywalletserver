package httpapi

import (
	"net/http"
	"regexp"
	"strings"

	"paywallet/internal/auth"
	"paywallet/internal/httpapi/middleware"
)

type AuthHandlers struct {
	Auth *auth.Service
}

var (
	ghPhoneRE = regexp.MustCompile(`^(\+233|0)[0-9]{9}$`)
	totpRE    = regexp.MustCompile(`^[0-9]{6}$`)
)

func validPassword(p string) bool {
	if len(p) < 8 {
		return false
	}
	hasUpper, hasDigit, hasSpecial := false, false, false
	for _, r := range p {
		switch {
		case r >= 'A' && r <= 'Z':
			hasUpper = true
		case r >= '0' && r <= '9':
			hasDigit = true
		case (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') && (r < '0' || r > '9'):
			hasSpecial = true
		}
	}
	return hasUpper && hasDigit && hasSpecial
}

func (h *AuthHandlers) SendPhoneOTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Phone string `json:"phone"`
	}
	if err := DecodeJSON(r, &body); err != nil || !ghPhoneRE.MatchString(strings.ReplaceAll(body.Phone, " ", "")) {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Enter a valid Ghana phone number"})
		return
	}
	phone := strings.ReplaceAll(body.Phone, " ", "")
	otpID, err := h.Auth.SendPhoneOTP(r.Context(), phone)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{
		"otpId":             otpID,
		"expiresInMinutes":  5,
		"message":           "Verification code sent by SMS",
	})
}

func (h *AuthHandlers) Register(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Phone    string `json:"phone"`
		FullName string `json:"fullName"`
		Password string `json:"password"`
		OTPID    string `json:"otpId"`
		Code     string `json:"code"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Validation failed"})
		return
	}
	phone := strings.ReplaceAll(body.Phone, " ", "")
	if !strings.Contains(body.Email, "@") || !ghPhoneRE.MatchString(phone) || len(body.FullName) < 2 || !validPassword(body.Password) {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Validation failed"})
		return
	}
	if !totpRE.MatchString(strings.TrimSpace(body.Code)) {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Enter the 6-digit SMS code"})
		return
	}
	id, err := h.Auth.Register(r.Context(), body.Email, phone, body.FullName, body.Password, body.OTPID, body.Code)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]string{
		"userId":  id,
		"message": "Registered successfully. You can enable two-factor authentication anytime in Settings.",
	})
}

func (h *AuthHandlers) BootstrapAdmin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Secret   string `json:"secret"`
		Email    string `json:"email"`
		Phone    string `json:"phone"`
		FullName string `json:"fullName"`
		Password string `json:"password"`
	}
	if err := DecodeJSON(r, &body); err != nil || !validPassword(body.Password) || !ghPhoneRE.MatchString(body.Phone) {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Validation failed"})
		return
	}
	id, err := h.Auth.BootstrapAdmin(r.Context(), body.Secret, body.Email, body.Phone, body.FullName, body.Password)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, map[string]string{
		"userId":  id,
		"message": "Administrator created. Set up two-factor authentication before production use.",
	})
}

func (h *AuthHandlers) Login(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := DecodeJSON(r, &body); err != nil {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Validation failed"})
		return
	}
	res, err := h.Auth.Login(r.Context(), body.Email, body.Password)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *AuthHandlers) Verify2FA(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PreAuthToken string `json:"preAuthToken"`
		TOTP         string `json:"totp"`
	}
	if err := DecodeJSON(r, &body); err != nil || !totpRE.MatchString(body.TOTP) {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Validation failed"})
		return
	}
	access, refresh, err := h.Auth.Verify2FALogin(r.Context(), body.PreAuthToken, body.TOTP)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"accessToken": access, "refreshToken": refresh})
}

func (h *AuthHandlers) Refresh(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RefreshToken string `json:"refreshToken"`
	}
	if err := DecodeJSON(r, &body); err != nil || body.RefreshToken == "" {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Validation failed"})
		return
	}
	access, refresh, err := h.Auth.Refresh(r.Context(), body.RefreshToken)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"accessToken": access, "refreshToken": refresh})
}

func (h *AuthHandlers) Logout(w http.ResponseWriter, r *http.Request) {
	var body struct {
		RefreshToken string `json:"refreshToken"`
	}
	if err := DecodeJSON(r, &body); err != nil || body.RefreshToken == "" {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Validation failed"})
		return
	}
	if err := h.Auth.Logout(r.Context(), body.RefreshToken); err != nil {
		WriteError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandlers) Setup2FA(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFromContext(r.Context())
	url, qr, err := h.Auth.Setup2FA(r.Context(), u.ID)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"otpauthUrl": url, "qrDataUrl": qr})
}

func (h *AuthHandlers) Confirm2FA(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFromContext(r.Context())
	var body struct {
		TOTP string `json:"totp"`
	}
	if err := DecodeJSON(r, &body); err != nil || !totpRE.MatchString(body.TOTP) {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Validation failed"})
		return
	}
	if err := h.Auth.Confirm2FA(r.Context(), u.ID, body.TOTP); err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"message": "Two-factor authentication enabled"})
}

func (h *AuthHandlers) Disable2FA(w http.ResponseWriter, r *http.Request) {
	u := middleware.UserFromContext(r.Context())
	var body struct {
		TOTP string `json:"totp"`
	}
	if err := DecodeJSON(r, &body); err != nil || !totpRE.MatchString(body.TOTP) {
		WriteJSON(w, http.StatusBadRequest, map[string]string{"error": "Validation failed"})
		return
	}
	if err := h.Auth.Disable2FA(r.Context(), u.ID, body.TOTP); err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"message": "Two-factor authentication disabled"})
}
