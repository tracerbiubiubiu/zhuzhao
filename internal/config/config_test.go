package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

// TestDatabaseConfig_DSN B1-3：密码含 URI 保留字符时 DSN 仍可被正确解析
func TestDatabaseConfig_DSN(t *testing.T) {
	tests := []struct {
		name          string
		password      string
		wantContained string // DSN 中应包含的转义后密码片段
	}{
		{"plain", "simple123", "simple123"},
		{"at_sign", "p@ss", "p%40ss"},
		{"colon_slash", "p:ss/w?rd#x", "p%3Ass%2Fw%3Frd%23x"},
		{"percent", "100%pass", "100%25pass"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := DatabaseConfig{
				Host: "localhost", Port: 5432,
				User: "zhuzhao", Password: tt.password,
				DBName: "zhuzhao_db", SSLMode: "disable",
			}
			dsn := c.DSN()
			if !strings.Contains(dsn, tt.wantContained) {
				t.Fatalf("DSN() = %q, want contained %q", dsn, tt.wantContained)
			}
			// 密码原文的保留字符不应裸露在 @host 之前（避免解析歧义）
			if tt.password != tt.wantContained && strings.Contains(dsn, tt.password+"@") {
				t.Fatalf("DSN() = %q leaks unescaped password", dsn)
			}
			// 结构骨架：scheme://user:pass@host:port/db?sslmode=...
			for _, part := range []string{"postgres://", "zhuzhao:", "@localhost:5432/zhuzhao_db?sslmode=disable"} {
				if !strings.Contains(dsn, part) {
					t.Fatalf("DSN() = %q, missing %q", dsn, part)
				}
			}
		})
	}
}

func TestLoadPromotionDeploymentID(t *testing.T) {
	const fileID = "541f8a9c-293c-4ffb-b8bf-fc027fa2e4c5"
	const overrideID = "93458299-16dc-4479-89ea-870638ed1b70"

	for _, tt := range []struct {
		name, yaml, value, want string
		setEnv                  bool
	}{
		{name: "missing", yaml: "{}", want: ""},
		{name: "file", yaml: "{promotion_deployment_id: " + fileID + "}", want: fileID},
		{name: "invalid file type", yaml: "{promotion_deployment_id: [invalid]}", want: ""},
		{name: "environment overrides file", yaml: "{promotion_deployment_id: " + fileID + "}",
			setEnv: true, value: overrideID, want: overrideID},
		{name: "explicit empty override", yaml: "{promotion_deployment_id: " + fileID + "}",
			setEnv: true, want: ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			viper.Reset()
			t.Cleanup(viper.Reset)
			t.Setenv("APP_TICKETS_PROMOTION_DEPLOYMENT_ID", "")
			t.Setenv("APP_TICKET_PROMOTION_DEPLOYMENT_ID", tt.value)
			if !tt.setEnv {
				require.NoError(t, os.Unsetenv("APP_TICKET_PROMOTION_DEPLOYMENT_ID"))
			}
			path := filepath.Join(t.TempDir(), "config.yaml")
			require.NoError(t, os.WriteFile(path, []byte("tickets: "+tt.yaml+"\n"), 0600))
			cfg, err := Load(path)
			require.NoError(t, err)
			require.Equal(t, tt.want, cfg.Tickets.PromotionDeploymentID)
		})
	}
}

func TestLoadIntelUpstreamEnvWithoutYAMLKeys(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	t.Setenv("APP_INTEL_UPSTREAM_API_KEY", "synthetic-api-key")
	t.Setenv("APP_INTEL_UPSTREAM_TIMEOUT", "7s")
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("{}\n"), 0600))
	cfg, err := Load(path)
	require.NoError(t, err)
	require.Equal(t, "synthetic-api-key", cfg.Intel.Upstream.APIKey)
	require.Equal(t, "7s", cfg.Intel.Upstream.Timeout)
}
