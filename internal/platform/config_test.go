package platform_test

import (
	"testing"

	"inventaris-kantor.local/internal/platform"
)

func env(values map[string]string) func(string) string {
	return func(k string) string { return values[k] }
}

func TestLoadConfig_Defaults(t *testing.T) {
	cfg, err := platform.LoadConfig(env(map[string]string{"DATABASE_URL": "postgres://db"}))
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.MaxUploadMB != 100 || cfg.ListenAddr != "127.0.0.1:8080" || cfg.TrustProxy || cfg.Office.String() != "Asia/Jakarta" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if err := cfg.ValidateServe(); err == nil {
		t.Fatal("ValidateServe without APP_ORIGIN succeeded")
	}
}

func TestLoadConfig_ReadsEnvironment(t *testing.T) {
	cfg, err := platform.LoadConfig(env(map[string]string{
		"DATABASE_URL":  "postgres://db",
		"APP_ORIGIN":    "HTTPS://Chat.Example.com/",
		"MAX_UPLOAD_MB": "250",
		"TRUST_PROXY":   "true",
		"S3_ENDPOINT":   "http://s3",
		"S3_BUCKET":     "b",
		"S3_ACCESS_KEY": "ak",
		"S3_SECRET_KEY": "sk",
		"CLAMAV_ADDR":   "clamav:3310",
	}))
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.AppOrigin != "https://chat.example.com" {
		t.Fatalf("AppOrigin = %q", cfg.AppOrigin)
	}
	if cfg.MaxUploadMB != 250 || !cfg.TrustProxy || cfg.S3Endpoint != "http://s3" || cfg.S3Bucket != "b" || cfg.ClamAVAddr != "clamav:3310" {
		t.Fatalf("unexpected config: %+v", cfg)
	}
	if err := cfg.ValidateServe(); err != nil {
		t.Fatalf("ValidateServe: %v", err)
	}
}

func TestValidateServe_RequiresStorageAndScanner(t *testing.T) {
	full := map[string]string{
		"DATABASE_URL":  "postgres://db",
		"APP_ORIGIN":    "https://chat.example.com",
		"S3_ENDPOINT":   "http://s3",
		"S3_BUCKET":     "b",
		"S3_ACCESS_KEY": "ak",
		"S3_SECRET_KEY": "sk",
		"CLAMAV_ADDR":   "clamav:3310",
	}
	for _, missing := range []string{"APP_ORIGIN", "S3_ENDPOINT", "S3_BUCKET", "S3_ACCESS_KEY", "S3_SECRET_KEY", "CLAMAV_ADDR"} {
		t.Run(missing, func(t *testing.T) {
			values := map[string]string{}
			for k, v := range full {
				if k != missing {
					values[k] = v
				}
			}
			cfg, err := platform.LoadConfig(env(values))
			if err != nil {
				t.Fatalf("LoadConfig: %v", err)
			}
			if err := cfg.ValidateServe(); err == nil {
				t.Fatalf("ValidateServe without %s succeeded", missing)
			}
		})
	}
}

func TestLoadConfig_Rejected(t *testing.T) {
	cases := map[string]map[string]string{
		"missing database url": {},
		"bad upload limit":     {"DATABASE_URL": "postgres://db", "MAX_UPLOAD_MB": "abc"},
		"zero upload limit":    {"DATABASE_URL": "postgres://db", "MAX_UPLOAD_MB": "0"},
		"origin with path":     {"DATABASE_URL": "postgres://db", "APP_ORIGIN": "https://a.test/app"},
		"origin bad scheme":    {"DATABASE_URL": "postgres://db", "APP_ORIGIN": "ftp://a.test"},
		"bad trust proxy":      {"DATABASE_URL": "postgres://db", "TRUST_PROXY": "maybe"},
	}
	for name, values := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := platform.LoadConfig(env(values)); err == nil {
				t.Fatal("LoadConfig succeeded")
			}
		})
	}
}

func TestLoadConfig_OfficeTimezone(t *testing.T) {
	cfg, err := platform.LoadConfig(env(map[string]string{"DATABASE_URL": "postgres://db", "OFFICE_TIMEZONE": "Asia/Makassar"}))
	if err != nil || cfg.Office.String() != "Asia/Makassar" {
		t.Fatalf("office = %v, err = %v", cfg.Office, err)
	}
	if _, err := platform.LoadConfig(env(map[string]string{"DATABASE_URL": "postgres://db", "OFFICE_TIMEZONE": "Asia/Entah"})); err == nil {
		t.Fatal("unknown time zone accepted")
	}
}
