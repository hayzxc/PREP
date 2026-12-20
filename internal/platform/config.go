package platform

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	// Windows and minimal containers ship without an IANA time zone database.
	_ "time/tzdata"
)

type Config struct {
	DatabaseURL string
	AppOrigin   string
	ListenAddr  string
	TrustProxy  bool
	S3Endpoint  string
	S3Bucket    string
	S3AccessKey string
	S3SecretKey string
	ClamAVAddr  string
	MaxUploadMB int64
	Office      *time.Location
}

const (
	defaultListenAddr  = "127.0.0.1:8080"
	defaultMaxUploadMB = 100
	defaultTimezone    = "Asia/Jakarta"
)

func LoadConfig(getenv func(string) string) (Config, error) {
	cfg := Config{
		DatabaseURL: strings.TrimSpace(getenv("DATABASE_URL")),
		ListenAddr:  strings.TrimSpace(getenv("LISTEN_ADDR")),
		S3Endpoint:  strings.TrimSpace(getenv("S3_ENDPOINT")),
		S3Bucket:    strings.TrimSpace(getenv("S3_BUCKET")),
		S3AccessKey: getenv("S3_ACCESS_KEY"),
		S3SecretKey: getenv("S3_SECRET_KEY"),
		ClamAVAddr:  strings.TrimSpace(getenv("CLAMAV_ADDR")),
		MaxUploadMB: defaultMaxUploadMB,
	}
	if cfg.DatabaseURL == "" {
		return Config{}, errors.New("config: DATABASE_URL is required")
	}
	if cfg.ListenAddr == "" {
		cfg.ListenAddr = defaultListenAddr
	}
	if raw := strings.TrimSpace(getenv("APP_ORIGIN")); raw != "" {
		origin, err := NormalizeOrigin(raw)
		if err != nil {
			return Config{}, fmt.Errorf("config: APP_ORIGIN: %w", err)
		}
		cfg.AppOrigin = origin
	}
	if raw := strings.TrimSpace(getenv("TRUST_PROXY")); raw != "" {
		v, err := strconv.ParseBool(raw)
		if err != nil {
			return Config{}, fmt.Errorf("config: TRUST_PROXY: %w", err)
		}
		cfg.TrustProxy = v
	}
	if raw := strings.TrimSpace(getenv("MAX_UPLOAD_MB")); raw != "" {
		v, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			return Config{}, fmt.Errorf("config: MAX_UPLOAD_MB: %w", err)
		}
		if v <= 0 {
			return Config{}, errors.New("config: MAX_UPLOAD_MB must be positive")
		}
		cfg.MaxUploadMB = v
	}
	timezone := strings.TrimSpace(getenv("OFFICE_TIMEZONE"))
	if timezone == "" {
		timezone = defaultTimezone
	}
	office, err := time.LoadLocation(timezone)
	if err != nil {
		return Config{}, fmt.Errorf("config: OFFICE_TIMEZONE: %w", err)
	}
	cfg.Office = office
	return cfg, nil
}

func (c Config) ValidateServe() error {
	required := []struct{ name, value string }{
		{"APP_ORIGIN", c.AppOrigin},
		{"S3_ENDPOINT", c.S3Endpoint},
		{"S3_BUCKET", c.S3Bucket},
		{"S3_ACCESS_KEY", c.S3AccessKey},
		{"S3_SECRET_KEY", c.S3SecretKey},
		{"CLAMAV_ADDR", c.ClamAVAddr},
	}
	for _, r := range required {
		if r.value == "" {
			return fmt.Errorf("config: %s is required", r.name)
		}
	}
	return nil
}

func NormalizeOrigin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("parse origin: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("origin scheme must be http or https")
	}
	if u.Host == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("origin must be scheme://host[:port]")
	}
	return strings.ToLower(u.Scheme + "://" + u.Host), nil
}

func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
