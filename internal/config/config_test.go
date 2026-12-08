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

func TestLoadReadsLocalMCPServers(t *testing.T) {
	cfg, err := config.Load(writeConfig(t, "[mcp]\nlocal = [\"qmd\", \"ai-memory\"]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(cfg.MCP.Local, []string{"qmd", "ai-memory"}) {
		t.Fatalf("local MCP servers %v", cfg.MCP.Local)
	}
}

func TestLoadRejectsWhatItCannotUnderstand(t *testing.T) {
	for name, body := range map[string]string{
		"misspelled key": "[mcp]\nlocals = [\"qmd\"]\n",
		"not toml":       "[mcp\n",
		"wrong type":     "[mcp]\nlocal = \"qmd\"\n",
	} {
		t.Run(name, func(t *testing.T) {
			if cfg, err := config.Load(writeConfig(t, body)); err == nil {
				t.Fatalf("loaded %+v, want an error", cfg)
			}
		})
	}
}
