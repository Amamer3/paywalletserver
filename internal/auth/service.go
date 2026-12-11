package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
	"github.com/skip2/go-qrcode"
	"golang.org/x/crypto/bcrypt"

	"paywallet/internal/apperr"
	"paywallet/internal/config"
	"paywallet/internal/notify"
	"paywallet/internal/store"
)

const (
	bcryptRounds = 12
	maxTOTPFails = 5
	lockMinutes  = 15
)

type Service struct {
	cfg    *config.Config
	store  *store.Store
	notify *notify.Notifier
}

func NewService(cfg *config.Config, st *store.Store, n *notify.Notifier) *Service {
	return &Service{cfg: cfg, store: st, notify: n}
}

func (s *Service) SendPhoneOTP(ctx context.Context, phone string) (otpID string, err error) {
	taken, err := s.store.PhoneTaken(ctx, phone)
	if err != nil {
		return "", err
	}
	if taken {
		return "", apperr.New(409, "Phone number already registered")
	}
	if s.notify == nil || s.cfg.SasuSyncAPIKey == "" {
		return "", apperr.New(503, "Phone verification is unavailable")
	}
	otpID, err = s.notify.GenerateOTP(ctx, phone)
	if err != nil {
		msg := err.Error()
		if strings.Contains(msg, "429") || strings.Contains(strings.ToLower(msg), "pending") {
			return "", apperr.New(429, "A code was already sent. Wait a moment or use the existing code.")
		}
		return "", apperr.New(502, "Could not send verification code")
	}
	return otpID, nil
}

func (s *Service) Register(ctx context.Context, email, phone, fullName, password, otpID, code string) (string, error) {
	if strings.TrimSpace(otpID) == "" || strings.TrimSpace(code) == "" {
		return "", apperr.New(400, "Phone verification code is required")
	}
	if s.notify == nil || s.cfg.SasuSyncAPIKey == "" {
		return "", apperr.New(503, "Phone verification is unavailable")
	}
	ok, reason, err := s.notify.VerifyOTP(ctx, otpID, code)
	if err != nil {
		return "", apperr.New(502, "Could not verify phone code")
	}
	if !ok {
		switch reason {
		case "expired":
			return "", apperr.New(400, "That code expired. Request a new one.")
		case "wrong_code":
			return "", apperr.New(400, "Incorrect verification code")
		case "no_pending_code":
			return "", apperr.New(400, "No pending code. Request a new one.")
		case "already_verified":
			// allow continue
		default:
			return "", apperr.New(400, "Phone verification failed")
		}
	}

	takenPhone, err := s.store.PhoneTaken(ctx, phone)
	if err != nil {
		return "", err
	}
	if takenPhone {
		return "", apperr.New(409, "Phone number already registered")
	}
	takenEmail, err := s.store.EmailTaken(ctx, email)
	if err != nil {
		return "", err
	}
	if takenEmail {
		return "", apperr.New(409, "Email already registered")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptRounds)
	if err != nil {
		return "", err
	}
	role := store.RoleUser
	if s.cfg.AdminEmail != "" && strings.EqualFold(email, s.cfg.AdminEmail) {
		role = store.RoleAdmin
	}
	id := uuid.NewString()
	err = s.store.CreateUserWithWallet(ctx, store.User{
		ID:           id,
		Email:        strings.ToLower(email),
		Phone:        phone,
		FullName:     fullName,
		PasswordHash: string(hash),
		Role:         role,
	}, uuid.NewString())
	if err != nil {
		if store.IsUniqueViolation(err) {
			return "", apperr.New(409, "Email or phone already registered")
		}
		return "", err
	}
	return id, nil
}

func (s *Service) BootstrapAdmin(ctx context.Context, secret, email, phone, fullName, password string) (string, error) {
	if s.cfg.BootstrapAdminSecret == "" {
		return "", apperr.New(503, "Bootstrap admin is disabled")
	}
	if secret != s.cfg.BootstrapAdminSecret {
		return "", apperr.New(403, "Invalid bootstrap secret")
	}
	n, err := s.store.CountAdmins(ctx)
	if err != nil {
		return "", err
	}
	if n > 0 {
		return "", apperr.New(409, "An administrator already exists")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcryptRounds)
	if err != nil {
		return "", err
	}
	id := uuid.NewString()
	err = s.store.CreateUserWithWallet(ctx, store.User{
		ID:           id,
		Email:        strings.ToLower(email),
		Phone:        phone,
		FullName:     fullName,
		PasswordHash: string(hash),
		Role:         store.RoleAdmin,
	}, uuid.NewString())
	if err != nil {
		if store.IsUniqueViolation(err) {
			return "", apperr.New(409, "Email or phone already registered")
		}
		return "", err
	}
	return id, nil
}

type LoginResult struct {
	Requires2FA  bool   `json:"requires2FA"`
	PreAuthToken string `json:"preAuthToken,omitempty"`
	AccessToken  string `json:"accessToken,omitempty"`
	RefreshToken string `json:"refreshToken,omitempty"`
}

func (s *Service) Login(ctx context.Context, email, password string) (*LoginResult, error) {
	u, err := s.store.GetUserByEmail(ctx, strings.ToLower(email))
	if err != nil {
		return nil, err
	}
	if u == nil || !u.IsActive {
		return nil, apperr.New(401, "Invalid credentials")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)); err != nil {
		return nil, apperr.New(401, "Invalid credentials")
	}
	if u.TwoFAEnabled && u.TwoFAVerified {
		tok, err := SignPreAuthToken(s.cfg.JWTPreAuthSecret, s.cfg.JWTPreAuthExpires, u.ID)
		if err != nil {
			return nil, err
		}
		return &LoginResult{Requires2FA: true, PreAuthToken: tok}, nil
	}
	access, refresh, err := s.issueSession(ctx, u)
	if err != nil {
		return nil, err
	}
	return &LoginResult{Requires2FA: false, AccessToken: access, RefreshToken: refresh}, nil
}

func (s *Service) Verify2FALogin(ctx context.Context, preAuthToken, code string) (access, refresh string, err error) {
	claims, err := VerifyPreAuthToken(s.cfg.JWTPreAuthSecret, preAuthToken)
	if err != nil {
		return "", "", apperr.New(401, "Invalid or expired pre-auth token")
	}
	u, err := s.store.GetUserByID(ctx, claims.Subject)
	if err != nil {
		return "", "", err
	}
	if u == nil || !u.IsActive || u.TwoFASecret == nil || !u.TwoFAEnabled {
		return "", "", apperr.New(401, "Two-factor authentication not configured")
	}
	if u.TotpLockedUntil != nil && u.TotpLockedUntil.After(time.Now()) {
		return "", "", apperr.New(429, "Too many attempts. Try again later.")
	}
	plain, err := DecryptSecret(s.cfg.TOTPEncryptionKey, *u.TwoFASecret)
	if err != nil {
		return "", "", err
	}
	ok, err := validateTOTP(code, plain)
	if err != nil {
		return "", "", err
	}
	if !ok {
		fails := u.TotpFailedAttempts + 1
		var locked *time.Time
		storeFails := fails
		if fails >= maxTOTPFails {
			t := time.Now().Add(lockMinutes * time.Minute)
			locked = &t
			storeFails = 0
		}
		_ = s.store.UpdateTOTPFail(ctx, u.ID, storeFails, locked)
		if locked != nil {
			return "", "", apperr.New(429, "Too many failed attempts. Locked for 15 minutes.")
		}
		return "", "", apperr.New(401, "Invalid authenticator code")
	}
	_ = s.store.ClearTOTPFail(ctx, u.ID)
	return s.issueSession(ctx, u)
}

func (s *Service) Refresh(ctx context.Context, refreshToken string) (access, refresh string, err error) {
	rt, u, err := s.store.FindRefreshToken(ctx, refreshToken)
	if err != nil {
		return "", "", err
	}
	if rt == nil || rt.ExpiresAt.Before(time.Now()) || u == nil || !u.IsActive {
		return "", "", apperr.New(401, "Invalid refresh token")
	}
	newTok, err := randomRefreshToken()
	if err != nil {
		return "", "", err
	}
	expires := time.Now().Add(s.cfg.JWTRefreshExpires)
	if err := s.store.RotateRefreshToken(ctx, rt.ID, uuid.NewString(), u.ID, newTok, expires); err != nil {
		return "", "", err
	}
	access, err = SignAccessToken(s.cfg.JWTAccessSecret, s.cfg.JWTAccessExpires, u.ID, u.Role)
	if err != nil {
		return "", "", err
	}
	return access, newTok, nil
}

func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	return s.store.DeleteRefreshToken(ctx, refreshToken)
}

func (s *Service) Setup2FA(ctx context.Context, userID string) (otpauthURL, qrDataURL string, err error) {
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      "PayWallet",
		AccountName: fmt.Sprintf("PayWallet (%s)", userID[:8]),
	})
	if err != nil {
		return "", "", err
	}
	enc, err := EncryptSecret(s.cfg.TOTPEncryptionKey, key.Secret())
	if err != nil {
		return "", "", err
	}
	if err := s.store.UpdateTOTPSetup(ctx, userID, enc); err != nil {
		return "", "", err
	}
	otpauthURL = key.URL()
	png, err := qrcode.Encode(otpauthURL, qrcode.Medium, 256)
	if err != nil {
		return "", "", err
	}
	qrDataURL = "data:image/png;base64," + encodeBase64(png)
	return otpauthURL, qrDataURL, nil
}

func (s *Service) Confirm2FA(ctx context.Context, userID, code string) error {
	u, err := s.store.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if u == nil || u.TwoFASecret == nil {
		return apperr.New(400, "Run setup-2fa first")
	}
	plain, err := DecryptSecret(s.cfg.TOTPEncryptionKey, *u.TwoFASecret)
	if err != nil {
		return err
	}
	ok, err := validateTOTP(code, plain)
	if err != nil {
		return err
	}
	if !ok {
		return apperr.New(401, "Invalid authenticator code")
	}
	return s.store.ConfirmTOTP(ctx, userID)
}

func (s *Service) Disable2FA(ctx context.Context, userID, code string) error {
	u, err := s.store.GetUserByID(ctx, userID)
	if err != nil {
		return err
	}
	if u == nil || u.TwoFASecret == nil || !u.TwoFAEnabled {
		return apperr.New(400, "Two-factor authentication is not enabled")
	}
	plain, err := DecryptSecret(s.cfg.TOTPEncryptionKey, *u.TwoFASecret)
	if err != nil {
		return err
	} 
	ok, err := validateTOTP(code, plain)
	if err != nil {
		return err
	}
	if !ok {
		return apperr.New(401, "Invalid authenticator code")
	}
	return s.store.DisableTOTP(ctx, userID)
}

func validateTOTP(code, secret string) (bool, error) {
	return totp.ValidateCustom(code, secret, time.Now(), totp.ValidateOpts{
		Period: 30,
		Skew:   1,
		Digits: otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})
}

func (s *Service) Require2FAUser(ctx context.Context, userID string) (*store.User, error) {
	u, err := s.store.GetUserByID(ctx, userID)
	if err != nil {
		return nil, err
	}
	if u == nil || !u.IsActive || !u.TwoFAEnabled || !u.TwoFAVerified {
		return nil, apperr.New(403, "Two-factor authentication required")
	}
	return u, nil
}

func (s *Service) issueSession(ctx context.Context, u *store.User) (access, refresh string, err error) {
	refresh, err = randomRefreshToken()
	if err != nil {
		return "", "", err
	}
	expires := time.Now().Add(s.cfg.JWTRefreshExpires)
	if err := s.store.CreateRefreshToken(ctx, uuid.NewString(), u.ID, refresh, expires); err != nil {
		return "", "", err
	}
	access, err = SignAccessToken(s.cfg.JWTAccessSecret, s.cfg.JWTAccessExpires, u.ID, u.Role)
	if err != nil {
		return "", "", err
	}
	return access, refresh, nil
}

func randomRefreshToken() (string, error) {
	b := make([]byte, 48)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func encodeBase64(b []byte) string {
	return base64.StdEncoding.EncodeToString(b)
}
