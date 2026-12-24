package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

const randomTestSecret = "0123456789abcdef0123456789abcdef0123456789abcdef"

func TestLoadRejectsPublishedJWTSecretsInReleaseMode(t *testing.T) {
	tests := []struct {
		name    string
		mode    string
		secret  string
		wantErr bool
	}{
		{name: "release mode rejects the built-in default", mode: "release", wantErr: true},
		{name: "release mode rejects the example value", mode: "release", secret: exampleJWTSecret, wantErr: true},
		{name: "release mode accepts a private secret", mode: "release", secret: randomTestSecret},
		{name: "debug mode accepts the built-in default", mode: "debug"},
		{name: "test mode accepts the example value", mode: "test", secret: exampleJWTSecret},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			t.Setenv("SERVER_MODE", tt.mode)
			if tt.secret != "" {
				t.Setenv("AUTH_JWT_SECRET", tt.secret)
			} else {
				unsetEnv(t, "AUTH_JWT_SECRET")
			}

			_, err := Load("")

			if tt.wantErr {
				require.ErrorContains(t, err, "AUTH_JWT_SECRET")
				return
			}
			require.NoError(t, err)
		})
	}
}

func TestLoadRejectsExampleConfigFileInReleaseMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	content := "server:\n  mode: release\nauth:\n  jwt:\n    secret: " + exampleJWTSecret + "\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	unsetEnv(t, "SERVER_MODE")
	unsetEnv(t, "AUTH_JWT_SECRET")

	_, err := Load(path)

	require.ErrorContains(t, err, "AUTH_JWT_SECRET")
}

func TestLoadReadsSecretsFromEnvironmentWithoutConfigFile(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("SERVER_MODE", "release")
	t.Setenv("AUTH_JWT_SECRET", randomTestSecret)
	t.Setenv("DATABASE_PASSWORD", "from-environment")

	cfg, err := Load("")

	require.NoError(t, err)
	require.Equal(t, randomTestSecret, cfg.Auth.JWT.Secret)
	require.Equal(t, "from-environment", cfg.Database.Password)
}

func TestLoadUnmarshalsCORSUploadDirAndLogFromYAMLAndEnv(t *testing.T) {
	t.Run("yaml config", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "config.yaml")
		content := `
server:
  mode: test
  upload_dir: /var/tmp/custom-uploads
  cors:
    enabled: true
    allow_origins:
      - "https://cmdb.example.com"
      - "http://localhost:5173"
    allow_methods:
      - "GET"
      - "POST"
    allow_headers:
      - "Authorization"
      - "Content-Type"
    expose_headers:
      - "X-Request-ID"
    allow_credentials: true
    max_age: 3600
log:
  level: debug
  format: text
  max_size: 250
  max_backups: 5
  max_age: 14
`
		require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
		unsetEnv(t, "SERVER_MODE")
		unsetEnv(t, "SERVER_UPLOAD_DIR")
		unsetEnv(t, "SERVER_CORS_ALLOW_ORIGINS")
		unsetEnv(t, "SERVER_CORS_ALLOW_CREDENTIALS")

		cfg, err := Load(path)
		require.NoError(t, err)
		require.Equal(t, "/var/tmp/custom-uploads", cfg.Server.UploadDir)
		require.True(t, cfg.Server.CORS.Enabled)
		require.Equal(t, []string{"https://cmdb.example.com", "http://localhost:5173"}, cfg.Server.CORS.AllowOrigins)
		require.Equal(t, []string{"GET", "POST"}, cfg.Server.CORS.AllowMethods)
		require.Equal(t, []string{"Authorization", "Content-Type"}, cfg.Server.CORS.AllowHeaders)
		require.Equal(t, []string{"X-Request-ID"}, cfg.Server.CORS.ExposeHeaders)
		require.True(t, cfg.Server.CORS.AllowCredentials)
		require.Equal(t, 3600, cfg.Server.CORS.MaxAge)
		require.Equal(t, 250, cfg.Log.MaxSize)
		require.Equal(t, 5, cfg.Log.MaxBackups)
		require.Equal(t, 14, cfg.Log.MaxAge)
	})

	t.Run("environment overrides", func(t *testing.T) {
		t.Chdir(t.TempDir())
		t.Setenv("SERVER_MODE", "test")
		t.Setenv("SERVER_UPLOAD_DIR", "/tmp/env-uploads")
		t.Setenv("SERVER_CORS_ALLOW_ORIGINS", "https://a.example.com,https://b.example.com")
		t.Setenv("SERVER_CORS_ALLOW_CREDENTIALS", "true")

		cfg, err := Load("")
		require.NoError(t, err)
		require.Equal(t, "/tmp/env-uploads", cfg.Server.UploadDir)
		require.Equal(t, []string{"https://a.example.com", "https://b.example.com"}, cfg.Server.CORS.AllowOrigins)
		require.True(t, cfg.Server.CORS.AllowCredentials)
	})
}

// unsetEnv removes key for the duration of the test, restoring it afterwards.
func unsetEnv(t *testing.T, key string) {
	t.Helper()
	t.Setenv(key, "")
	require.NoError(t, os.Unsetenv(key))
}
