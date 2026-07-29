package srvconfig_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/viper"

	"git.sr.ht/~mr_mattr/slowmonster/internal/srvconfig"
)

// Tests set HOME/XDG_CONFIG_HOME via t.Setenv and move the working directory
// via t.Chdir so no real config files leak into the search paths; that also
// means they cannot run in parallel.

func writeConfig(t *testing.T, dir, name, content string) string {
	t.Helper()

	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("creating config dir: %v", err)
	}

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("writing config file: %v", err)
	}

	return path
}

func TestConfigHomeUsesXDGConfigHome(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "/custom/config")

	got, err := srvconfig.ConfigHome(context.Background())
	if err != nil {
		t.Fatalf("ConfigHome: %v", err)
	}

	if got != "/custom/config" {
		t.Errorf("ConfigHome = %q, want %q", got, "/custom/config")
	}
}

func TestConfigHomeFallsBackToHomeConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")

	got, err := srvconfig.ConfigHome(context.Background())
	if err != nil {
		t.Fatalf("ConfigHome: %v", err)
	}

	want := filepath.Join(home, ".config")
	if got != want {
		t.Errorf("ConfigHome = %q, want %q", got, want)
	}
}

func TestLoadReadsXDGConfigFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Chdir(t.TempDir())
	writeConfig(t, filepath.Join(home, ".config", "slowmonster"), "config.yaml", "db_user: xdg-user\n")

	v := viper.New()
	if err := srvconfig.Load(context.Background(), v, ""); err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got := v.GetString("db_user"); got != "xdg-user" {
		t.Errorf("db_user = %q, want %q", got, "xdg-user")
	}
}

func TestLoadRespectsXDGConfigHomeEnv(t *testing.T) {
	configHome := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", configHome)
	t.Chdir(t.TempDir())
	writeConfig(t, filepath.Join(configHome, "slowmonster"), "config.yaml", "db_user: env-user\n")

	v := viper.New()
	if err := srvconfig.Load(context.Background(), v, ""); err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got := v.GetString("db_user"); got != "env-user" {
		t.Errorf("db_user = %q, want %q", got, "env-user")
	}
}

func TestLoadFallsBackToLegacyHomeDotfile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Chdir(t.TempDir())
	writeConfig(t, home, ".slowmosrv.yaml", "db_user: legacy-user\n")

	v := viper.New()
	if err := srvconfig.Load(context.Background(), v, ""); err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got := v.GetString("db_user"); got != "legacy-user" {
		t.Errorf("db_user = %q, want %q", got, "legacy-user")
	}
}

func TestLoadFallsBackToLegacyCwdDotfile(t *testing.T) {
	cwd := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Chdir(cwd)
	writeConfig(t, cwd, ".slowmosrv.yaml", "db_user: cwd-user\n")

	v := viper.New()
	if err := srvconfig.Load(context.Background(), v, ""); err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got := v.GetString("db_user"); got != "cwd-user" {
		t.Errorf("db_user = %q, want %q", got, "cwd-user")
	}
}

func TestLoadPrefersXDGOverLegacy(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Chdir(t.TempDir())
	writeConfig(t, filepath.Join(home, ".config", "slowmonster"), "config.yaml", "db_user: xdg-user\n")
	writeConfig(t, home, ".slowmosrv.yaml", "db_user: legacy-user\n")

	v := viper.New()
	if err := srvconfig.Load(context.Background(), v, ""); err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got := v.GetString("db_user"); got != "xdg-user" {
		t.Errorf("db_user = %q, want %q (XDG file should win over legacy dotfile)", got, "xdg-user")
	}
}

func TestLoadExplicitFileWins(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Chdir(t.TempDir())
	writeConfig(t, filepath.Join(home, ".config", "slowmonster"), "config.yaml", "db_user: xdg-user\n")
	explicit := writeConfig(t, t.TempDir(), "explicit.yaml", "db_user: explicit-user\n")

	v := viper.New()
	if err := srvconfig.Load(context.Background(), v, explicit); err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got := v.GetString("db_user"); got != "explicit-user" {
		t.Errorf("db_user = %q, want %q", got, "explicit-user")
	}
}

func TestLoadExplicitFileMissingIsFatal(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Chdir(t.TempDir())

	v := viper.New()

	if err := srvconfig.Load(context.Background(), v, "/nonexistent/config.yaml"); err == nil {
		t.Fatal("Load with missing explicit file: want error, got nil")
	}
}

func TestLoadNoConfigAnywhereIsNotAnError(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Chdir(t.TempDir())

	v := viper.New()
	if err := srvconfig.Load(context.Background(), v, ""); err != nil {
		t.Fatalf("Load with no config files: want nil error (env-only operation), got %v", err)
	}
}

func TestLoadMalformedXDGConfigIsFatal(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Chdir(t.TempDir())
	writeConfig(t, filepath.Join(home, ".config", "slowmonster"), "config.yaml", "{not: valid: yaml\n")

	v := viper.New()
	if err := srvconfig.Load(context.Background(), v, ""); err == nil {
		t.Fatal("Load with malformed XDG config: want error, got nil")
	}
}
