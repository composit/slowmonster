package cmd //nolint:testpackage // tests need access to unexported init helpers

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"
)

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

	if got := viper.GetInt("api_port"); got != 443 {
		t.Errorf("api_port default = %d, want %d", got, 443)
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
