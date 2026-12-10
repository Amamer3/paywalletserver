package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	NodeEnv string
	Port    int

	DatabaseURL string

	JWTAccessSecret  string
	JWTPreAuthSecret string
	JWTAccessExpires time.Duration
	JWTRefreshExpires time.Duration
	JWTPreAuthExpires time.Duration

	PaystackSecretKey    string
	PaystackPublicKey    string
	PaystackWebhookSecret string

	TOTPEncryptionKey []byte

	AdminEmail           string
	BootstrapAdminSecret string
	CORSOrigins          []string

	ResendAPIKey string
	EmailFrom    string

	SasuSyncAPIKey  string
	SasuSyncSender  string
	SasuSyncSandbox bool
	AdminPhone      string
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	if os.Getenv("NODE_ENV") == "test" {
		setDefault("DATABASE_URL", "postgresql://user:pass@localhost:5432/paywallet_test")
		setDefault("JWT_ACCESS_SECRET", "test_access_secret_minimum_32_chars__")
		setDefault("JWT_PRE_AUTH_SECRET", "test_pre_auth_secret_minimum_32_chars")
		setDefault("PAYSTACK_SECRET_KEY", "sk_test_placeholder_min_length_xx")
		setDefault("PAYSTACK_PUBLIC_KEY", "pk_test_placeholder_min_length_xx")
		setDefault("PAYSTACK_WEBHOOK_SECRET", "webhook_placeholder_minimum_length_ok")
		setDefault("TOTP_ENCRYPTION_KEY", "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef")
	}

	cfg := &Config{
		NodeEnv:               getenv("NODE_ENV", "development"),
		Port:                  getenvInt("PORT", 5000),
		DatabaseURL:           resolveDatabaseURL(),
		JWTAccessSecret:       os.Getenv("JWT_ACCESS_SECRET"),
		JWTPreAuthSecret:      os.Getenv("JWT_PRE_AUTH_SECRET"),
		PaystackSecretKey:     os.Getenv("PAYSTACK_SECRET_KEY"),
		PaystackPublicKey:     os.Getenv("PAYSTACK_PUBLIC_KEY"),
		PaystackWebhookSecret: os.Getenv("PAYSTACK_WEBHOOK_SECRET"),
		AdminEmail:            os.Getenv("ADMIN_EMAIL"),
		BootstrapAdminSecret:  os.Getenv("BOOTSTRAP_ADMIN_SECRET"),
		ResendAPIKey:          os.Getenv("RESEND_API_KEY"),
		EmailFrom:             os.Getenv("EMAIL_FROM"),
		SasuSyncAPIKey:        os.Getenv("SASUSYNC_API_KEY"),
		SasuSyncSender:        getenv("SASUSYNC_SENDER", "PayWallet"),
		SasuSyncSandbox:       getenvBool("SASUSYNC_SANDBOX", false),
		AdminPhone:            os.Getenv("ADMIN_PHONE"),
	}

	var err error
	cfg.JWTAccessExpires, err = parseDuration(getenv("JWT_ACCESS_EXPIRES", "15m"))
	if err != nil {
		return nil, fmt.Errorf("JWT_ACCESS_EXPIRES: %w", err)
	}
	cfg.JWTRefreshExpires, err = parseDuration(getenv("JWT_REFRESH_EXPIRES", "7d"))
	if err != nil {
		cfg.JWTRefreshExpires = 7 * 24 * time.Hour
	}
	cfg.JWTPreAuthExpires, err = parseDuration(getenv("JWT_PRE_AUTH_EXPIRES", "5m"))
	if err != nil {
		return nil, fmt.Errorf("JWT_PRE_AUTH_EXPIRES: %w", err)
	}

	if cfg.DatabaseURL == "" {
		return nil, fmt.Errorf("DATABASE_URL or POSTGRES_HOST is required")
	}
	if len(cfg.JWTAccessSecret) < 32 {
		return nil, fmt.Errorf("JWT_ACCESS_SECRET must be at least 32 characters")
	}
	if len(cfg.JWTPreAuthSecret) < 32 {
		return nil, fmt.Errorf("JWT_PRE_AUTH_SECRET must be at least 32 characters")
	}
	if cfg.PaystackSecretKey == "" || cfg.PaystackPublicKey == "" || cfg.PaystackWebhookSecret == "" {
		return nil, fmt.Errorf("PAYSTACK_* keys are required")
	}

	totpHex := os.Getenv("TOTP_ENCRYPTION_KEY")
	if len(totpHex) != 64 {
		return nil, fmt.Errorf("TOTP_ENCRYPTION_KEY must be 64 hex chars")
	}
	key := make([]byte, 32)
	for i := 0; i < 32; i++ {
		var b byte
		_, err := fmt.Sscanf(totpHex[i*2:i*2+2], "%02x", &b)
		if err != nil {
			return nil, fmt.Errorf("TOTP_ENCRYPTION_KEY invalid hex")
		}
		key[i] = b
	}
	cfg.TOTPEncryptionKey = key

	if cfg.BootstrapAdminSecret != "" && len(cfg.BootstrapAdminSecret) < 32 {
		return nil, fmt.Errorf("BOOTSTRAP_ADMIN_SECRET must be at least 32 characters when set")
	}

	if raw := strings.TrimSpace(os.Getenv("CORS_ORIGINS")); raw != "" {
		for _, p := range strings.Split(raw, ",") {
			if o := strings.TrimSpace(p); o != "" {
				cfg.CORSOrigins = append(cfg.CORSOrigins, o)
			}
		}
	} else if cfg.NodeEnv == "development" {
		cfg.CORSOrigins = []string{
			"http://localhost:8080",
			"http://127.0.0.1:8080",
			"http://localhost:5173",
			"http://localhost:3000",
		}
	}

	return cfg, nil
}

func (c *Config) IsDev() bool  { return c.NodeEnv == "development" }
func (c *Config) IsTest() bool { return c.NodeEnv == "test" }

// resolveDatabaseURL prefers POSTGRES_HOST (Docker) and URL-encodes credentials.
// Falls back to DATABASE_URL for host-local debugging.
func resolveDatabaseURL() string {
	host := strings.TrimSpace(os.Getenv("POSTGRES_HOST"))
	if host == "" {
		return strings.TrimSpace(os.Getenv("DATABASE_URL"))
	}
	user := getenv("POSTGRES_USER", "paywallet")
	pass := os.Getenv("POSTGRES_PASSWORD")
	db := getenv("POSTGRES_DB", "paywallet")
	port := getenv("POSTGRES_PORT", "5432")
	u := &url.URL{
		Scheme: "postgres",
		User:   url.UserPassword(user, pass),
		Host:   net.JoinHostPort(host, port),
		Path:   "/" + db,
	}
	return u.String()
}

func setDefault(k, v string) {
	if os.Getenv(k) == "" {
		_ = os.Setenv(k, v)
	}
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func getenvInt(k string, def int) int {
	v := os.Getenv(k)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

func getenvBool(k string, def bool) bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv(k)))
	if v == "" {
		return def
	}
	switch v {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return def
	}
}

func parseDuration(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if d, err := time.ParseDuration(s); err == nil {
		return d, nil
	}
	// Support Nd like 7d
	if len(s) >= 2 && (s[len(s)-1] == 'd' || s[len(s)-1] == 'D') {
		n, err := strconv.Atoi(s[:len(s)-1])
		if err != nil {
			return 0, err
		}
		return time.Duration(n) * 24 * time.Hour, nil
	}
	return 0, fmt.Errorf("invalid duration %q", s)
}
