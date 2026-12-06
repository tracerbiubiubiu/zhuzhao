package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
	"github.com/stretchr/testify/require"
)

func TestCORSOriginsConfig(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)
	path := filepath.Join(t.TempDir(), "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte("cors:\n  allow_origins: [https://ui.example]\n"), 0600))
	cfg, err := Load(path)
	require.NoError(t, err)
	require.Equal(t, []string{"https://ui.example"}, cfg.CORS.AllowOrigins)
	t.Setenv("APP_CORS_ALLOW_ORIGINS", "https://a.example, https://b.example")
	cfg, err = Load(path)
	require.NoError(t, err)
	require.Equal(t, []string{"https://a.example", "https://b.example"}, cfg.CORS.AllowOrigins)
	t.Setenv("APP_CORS_ALLOW_ORIGINS", "")
	cfg, err = Load(path)
	require.NoError(t, err)
	require.Empty(t, cfg.CORS.AllowOrigins)
	for _, origin := range []string{"*", "https://*.example", "null", "https://ui.example/path"} {
		cfg.CORS.AllowOrigins = []string{origin}
		require.ErrorContains(t, cfg.Validate(), "cors.allow_origins")
	}
}
