package config_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/KurobaneShin/akashi/internal/config"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.toml")
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestMissingConfigMeansEveryMCPServerIsExternal(t *testing.T) {
	cfg, err := config.Load(filepath.Join(t.TempDir(), "config.toml"))
	if err != nil || len(cfg.MCP.Local) != 0 {
		t.Fatalf("missing config: %+v, %v; want empty allowlist", cfg, err)
	}
}

func TestLoadReadsMCPServerClasses(t *testing.T) {
	cfg, err := config.Load(writeConfig(t, "[mcp]\nlocal = [\"qmd\", \"ai-memory\"]\nno_file_content = [\"hiraishin\"]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cfg.MCP.Local, []string{"qmd", "ai-memory"}) || !slices.Equal(cfg.MCP.NoFileContent, []string{"hiraishin"}) {
		t.Fatalf("local MCP servers %v, no file content %v", cfg.MCP.Local, cfg.MCP.NoFileContent)
	}
}

func TestLoadRejectsWhatItCannotUnderstand(t *testing.T) {
	for name, body := range map[string]string{
		"misspelled key": "[mcp]\nlocals = [\"qmd\"]\n",
		"not toml":       "[mcp\n",
		"wrong type":     "[mcp]\nlocal = \"qmd\"\n",
		"unknown mode":   "mode = \"live\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			if cfg, err := config.Load(writeConfig(t, body)); err == nil {
				t.Fatalf("loaded %+v, want an error", cfg)
			}
		})
	}
}

func TestModeIsShadowUnlessSetToServe(t *testing.T) {
	for body, want := range map[string]config.Mode{
		"":                    config.Shadow,
		"mode = \"shadow\"\n": config.Shadow,
		"mode = \"serve\"\n":  config.Serve,
	} {
		cfg, err := config.Load(writeConfig(t, body))
		if err != nil || cfg.Mode != want {
			t.Fatalf("config %q: mode %q, err %v; want %q", body, cfg.Mode, err, want)
		}
	}
	if cfg, err := config.Load(filepath.Join(t.TempDir(), "config.toml")); err != nil || cfg.Mode != config.Shadow {
		t.Fatalf("missing config: mode %q, err %v; want shadow", cfg.Mode, err)
	}
}
