package cmd //nolint:testpackage // tests need access to unexported init helpers

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
)

// writeConfig writes a minimal slowmo config.yaml with the given api_url into a
// fresh temp dir and returns its path.
func writeConfig(t *testing.T, apiURL string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte("api_url: "+apiURL+"\n"), 0o600); err != nil {
		t.Fatalf("writing config: %v", err)
	}

	return path
}

// closeApp registers cleanup that tears down the app's gRPC connection.
func closeApp(t *testing.T, app *App) {
	t.Helper()

	t.Cleanup(func() {
		if err := app.Client.CloseConn(); err != nil {
			t.Errorf("CloseConn() error = %v", err)
		}
	})
}

func TestInitAppUsesConfigFromEnvVar(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	cfgPath := writeConfig(t, "https://env.example")
	t.Setenv("SLOWMO_CONFIG", cfgPath)

	app, err := initApp(context.Background(), "", false)
	if err != nil {
		t.Fatalf("initApp() error = %v", err)
	}

	closeApp(t, app)

	if got := viper.GetString("api_url"); got != "https://env.example" {
		t.Errorf("api_url = %q, want %q", got, "https://env.example")
	}

	if got := viper.ConfigFileUsed(); got != cfgPath {
		t.Errorf("ConfigFileUsed() = %q, want %q", got, cfgPath)
	}
}

func TestInitAppFlagBeatsConfigEnvVar(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	envPath := writeConfig(t, "https://env.example")
	flagPath := writeConfig(t, "https://flag.example")
	t.Setenv("SLOWMO_CONFIG", envPath)

	app, err := initApp(context.Background(), flagPath, false)
	if err != nil {
		t.Fatalf("initApp() error = %v", err)
	}

	closeApp(t, app)

	if got := viper.GetString("api_url"); got != "https://flag.example" {
		t.Errorf("api_url = %q, want %q", got, "https://flag.example")
	}

	if got := viper.ConfigFileUsed(); got != flagPath {
		t.Errorf("ConfigFileUsed() = %q, want %q", got, flagPath)
	}
}

func TestInitAppEnvOverrideWithExplicitConfig(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	cfgPath := writeConfig(t, "https://fromfile.example")
	t.Setenv("SLOWMO_CONFIG", cfgPath)
	t.Setenv("SLOWMO_API_URL", "https://fromenv.example")

	app, err := initApp(context.Background(), "", false)
	if err != nil {
		t.Fatalf("initApp() error = %v", err)
	}

	closeApp(t, app)

	if got := viper.GetString("api_url"); got != "https://fromenv.example" {
		t.Errorf("api_url = %q, want %q (env should override explicit config file)", got, "https://fromenv.example")
	}
}

func TestInitAppUsesDefaultCLIConfig(t *testing.T) {
	viper.Reset()
	t.Cleanup(viper.Reset)

	configHome := t.TempDir()
	stateHome := t.TempDir()
	dataHome := t.TempDir()

	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Setenv("XDG_STATE_HOME", stateHome)
	t.Setenv("XDG_DATA_HOME", dataHome)

	app, err := initApp(context.Background(), "", false)
	if err != nil {
		t.Fatalf("initApp() error = %v", err)
	}

	t.Cleanup(func() {
		if errClose := app.Client.CloseConn(); errClose != nil {
			t.Errorf("CloseConn() error = %v", errClose)
		}
	})

	if got := viper.GetString("api_url"); got != "https://slowmo.sh" {
		t.Errorf("api_url default = %q, want %q", got, "https://slowmo.sh")
	}

	if got := viper.GetInt("api_port"); got != 8443 {
		t.Errorf("api_port default = %d, want %d", got, 8443)
	}

	if got := viper.GetString("http_base_url"); got != "https://slowmonster.com" {
		t.Errorf("http_base_url default = %q, want %q", got, "https://slowmonster.com")
	}

	wantSyncDir := filepath.Join(dataHome, "slowmo", "tickets")
	if got := viper.GetString("sync_dir"); got != wantSyncDir {
		t.Errorf("sync_dir default = %q, want %q", got, wantSyncDir)
	}

	wantTokenFile := filepath.Join(stateHome, "slowmo", "token")
	if got := app.Client.GetTokenFile(); got != wantTokenFile {
		t.Errorf("api_tokenfile default = %q, want %q", got, wantTokenFile)
	}
}
