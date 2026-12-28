package config

import (
	"crypto/sha256"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

type AdminAccount struct {
	Username string
	Password string
}

type OIDCConfig struct {
	Issuer        string
	ClientID      string
	ClientSecret  string
	RedirectURI   string
	AllowedEmails map[string]struct{}
}

func (o OIDCConfig) Enabled() bool {
	return o.Issuer != "" && o.ClientID != "" && o.ClientSecret != ""
}

func (o OIDCConfig) EnvAllowedEmails() []string {
	out := make([]string, 0, len(o.AllowedEmails))
	for e := range o.AllowedEmails {
		out = append(out, e)
	}
	sort.Strings(out)
	return out
}

type Config struct {
	ListenAddr            string
	DatabaseURL           string
	AppDatabaseURL        string
	DashboardToken        string
	AdminAccounts         []AdminAccount
	SessionSecret         []byte
	SessionSecretExplicit bool
	SessionTTL            time.Duration
	AdminEmails           map[string]struct{}
	AppEnv                string
	DemoMode              bool
	ReadOnlySession       bool
	LogLevel              string
	LogFormat             string
	OIDC                  OIDCConfig
	MulticaAPIURL         string
}

func (c Config) AuthEnabled() bool {
	return c.DashboardToken != "" || len(c.AdminAccounts) > 0 || c.OIDC.Enabled()
}

func (c Config) Production() bool {
	return c.AppEnv == "production" || c.AppEnv == "prod"
}

func Load() (Config, error) {
	cfg := Config{
		ListenAddr:      envOr("LISTEN_ADDR", ":8091"),
		DatabaseURL:     firstNonEmpty(os.Getenv("MULTICA_READ_DATABASE_URL"), os.Getenv("DATABASE_URL")),
		AppDatabaseURL:  firstNonEmpty(os.Getenv("CONTROL_DATABASE_URL"), os.Getenv("APP_DATABASE_URL")),
		DashboardToken:  firstNonEmpty(os.Getenv("API_TOKEN"), os.Getenv("DASHBOARD_TOKEN")),
		AdminAccounts:   parseAdminAccounts(os.Getenv("ADMIN_ACCOUNTS")),
		AdminEmails:     parseEmailSet(os.Getenv("DASHBOARD_ADMIN_EMAILS")),
		AppEnv:          strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV"))),
		SessionTTL:      parseSessionTTL(os.Getenv("SESSION_TTL_HOURS")),
		DemoMode:        truthy(os.Getenv("DEMO_MODE")),
		ReadOnlySession: !falsy(os.Getenv("DB_READONLY_SESSION")),
		LogLevel:        strings.ToLower(envOr("LOG_LEVEL", "info")),
		LogFormat:       parseLogFormat(os.Getenv("LOG_FORMAT")),
		OIDC: OIDCConfig{
			Issuer:        strings.TrimSpace(os.Getenv("OIDC_ISSUER")),
			ClientID:      strings.TrimSpace(os.Getenv("OIDC_CLIENT_ID")),
			ClientSecret:  strings.TrimSpace(os.Getenv("OIDC_CLIENT_SECRET")),
			RedirectURI:   strings.TrimSpace(os.Getenv("OIDC_REDIRECT_URI")),
			AllowedEmails: parseEmailSet(os.Getenv("OIDC_ALLOWED_EMAILS")),
		},
		MulticaAPIURL: strings.TrimSpace(os.Getenv("MULTICA_API_URL")),
	}
	if !strings.Contains(cfg.ListenAddr, ":") {
		cfg.ListenAddr = ":" + cfg.ListenAddr
	}
	if !cfg.DemoMode && cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("MULTICA_READ_DATABASE_URL 未设置；本地预览可设 DEMO_MODE=1")
	}
	if !cfg.DemoMode && cfg.AppDatabaseURL == "" {
		return Config{}, fmt.Errorf("CONTROL_DATABASE_URL 未设置：控制面自有库必须与 Multica 库分开")
	}
	if cfg.Production() && cfg.DemoMode {
		return Config{}, fmt.Errorf("APP_ENV=production 不允许 DEMO_MODE=1")
	}
	rawSecret := strings.TrimSpace(os.Getenv("SESSION_SECRET"))
	cfg.SessionSecretExplicit = rawSecret != ""
	if cfg.Production() {
		if !cfg.AuthEnabled() {
			return Config{}, fmt.Errorf("APP_ENV=production 时必须配置登录方式（ADMIN_ACCOUNTS、API_TOKEN 或 OIDC）")
		}
		if len(rawSecret) < minSessionSecretLen || rawSecret == "CHANGE_ME" {
			return Config{}, fmt.Errorf("APP_ENV=production 必须设置 SESSION_SECRET（至少 %d 字符的高熵随机串，例如 openssl rand -base64 48）", minSessionSecretLen)
		}
		for _, account := range cfg.AdminAccounts {
			if strings.EqualFold(strings.TrimSpace(account.Password), "CHANGE_ME") {
				return Config{}, fmt.Errorf("APP_ENV=production 不允许 ADMIN_ACCOUNTS 使用占位密码 CHANGE_ME；请设置真实密码，或改用 OIDC / API_TOKEN")
			}
		}
	}
	cfg.SessionSecret = deriveSessionSecret(rawSecret, cfg.DashboardToken, cfg.AdminAccounts)
	return cfg, nil
}

func parseAdminAccounts(raw string) []AdminAccount {
	var out []AdminAccount
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		user, pass, ok := strings.Cut(part, ":")
		user = strings.TrimSpace(user)
		pass = strings.TrimSpace(pass)
		if !ok || user == "" || pass == "" || strings.Contains(user, "|") {
			continue
		}
		out = append(out, AdminAccount{Username: user, Password: pass})
	}
	return out
}

func parseEmailSet(raw string) map[string]struct{} {
	out := map[string]struct{}{}
	for _, part := range strings.Split(raw, ",") {
		e := strings.ToLower(strings.TrimSpace(part))
		if e != "" {
			out[e] = struct{}{}
		}
	}
	return out
}

const minSessionSecretLen = 32
const defaultSessionTTL = 12 * time.Hour

func deriveSessionSecret(raw, token string, accounts []AdminAccount) []byte {
	if raw != "" {
		return []byte(raw)
	}
	h := sha256.New()
	h.Write([]byte("multica-control-plane-session-secret.v1"))
	h.Write([]byte(token))
	for _, a := range accounts {
		h.Write([]byte(a.Username))
		h.Write([]byte(a.Password))
	}
	return h.Sum(nil)
}

func parseSessionTTL(raw string) time.Duration {
	hours, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || hours <= 0 {
		return defaultSessionTTL
	}
	if hours > 24*7 {
		hours = 24 * 7
	}
	return time.Duration(hours) * time.Hour
}

func parseLogFormat(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), "json") {
		return "json"
	}
	return "text"
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func truthy(v string) bool {
	v = strings.TrimSpace(strings.ToLower(v))
	if v == "" {
		return false
	}
	if b, err := strconv.ParseBool(v); err == nil {
		return b
	}
	return v == "1" || v == "yes" || v == "on"
}

func falsy(v string) bool {
	v = strings.TrimSpace(strings.ToLower(v))
	if v == "" {
		return false
	}
	if b, err := strconv.ParseBool(v); err == nil {
		return !b
	}
	return v == "0" || v == "no" || v == "off"
}
