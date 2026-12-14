package config

import (
	"os"
	"testing"
)

func tempConfig(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("SKILLGEN_TOKEN", "")
	return dir
}

func TestSaveAndLoadTokenFile(t *testing.T) {
	tempConfig(t)
	if err := SaveToken("sekret"); err != nil {
		t.Fatal(err)
	}
	path, err := TokenPath()
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("token file mode = %o, want 600", info.Mode().Perm())
	}
	token, source, err := LoadToken("")
	if err != nil || token != "sekret" || source != SourceFile {
		t.Errorf("LoadToken = %q %q %v", token, source, err)
	}
}

func TestLoadTokenPrecedence(t *testing.T) {
	tempConfig(t)
	if err := SaveToken("file-token"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SKILLGEN_TOKEN", "env-token")
	token, source, _ := LoadToken("")
	if token != "env-token" || source != SourceEnv {
		t.Errorf("env should beat file: %q %q", token, source)
	}
	token, source, _ = LoadToken("flag-token")
	if token != "flag-token" || source != SourceFlag {
		t.Errorf("flag should beat env: %q %q", token, source)
	}
}

func TestLoadTokenMissing(t *testing.T) {
	tempConfig(t)
	token, source, err := LoadToken("")
	if err != nil || token != "" || source != "" {
		t.Errorf("LoadToken = %q %q %v", token, source, err)
	}
}

func TestSaveTokenRejectsEmpty(t *testing.T) {
	tempConfig(t)
	if err := SaveToken("  "); err == nil {
		t.Error("want error for empty token")
	}
}

func TestDeleteToken(t *testing.T) {
	tempConfig(t)
	if err := DeleteToken(); err != nil {
		t.Fatal(err)
	}
	if err := SaveToken("x"); err != nil {
		t.Fatal(err)
	}
	if err := DeleteToken(); err != nil {
		t.Fatal(err)
	}
	path, _ := TokenPath()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Error("token file should be gone")
	}
}

func TestBaseResolution(t *testing.T) {
	t.Setenv("REGISTRY_BASE_URL", "")
	t.Setenv("DELIVERY_BASE_URL", "")
	if got := RegistryBase(""); got != DefaultBaseURL {
		t.Errorf("RegistryBase = %q", got)
	}
	t.Setenv("REGISTRY_BASE_URL", "https://reg.example/")
	if got := RegistryBase(""); got != "https://reg.example" {
		t.Errorf("RegistryBase = %q", got)
	}
	if got := RegistryBase("https://flag.example/"); got != "https://flag.example" {
		t.Errorf("RegistryBase = %q", got)
	}
	if got := DeliveryBase(""); got != "https://reg.example" {
		t.Errorf("DeliveryBase should fall back to registry: %q", got)
	}
	t.Setenv("DELIVERY_BASE_URL", "https://cdn.example")
	if got := DeliveryBase(""); got != "https://cdn.example" {
		t.Errorf("DeliveryBase = %q", got)
	}
}
