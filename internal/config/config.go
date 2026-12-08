package config

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/BurntSushi/toml"
)

type Mode string

const (
	Shadow Mode = "shadow"
	Serve  Mode = "serve"
)

type Config struct {
	Mode Mode `toml:"mode"`
	MCP  MCP  `toml:"mcp"`
}

type MCP struct {
	Local         []string `toml:"local"`
	NoFileContent []string `toml:"no_file_content"`
}

var (
	errUnknownKeys = errors.New("unknown config keys")
	errUnknownMode = errors.New(`mode must be "shadow" or "serve"`)
)

func Load(path string) (Config, error) {
	cfg := Config{Mode: Shadow}
	meta, err := toml.DecodeFile(path, &cfg)
	if errors.Is(err, os.ErrNotExist) {
		return Config{Mode: Shadow}, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read config %s: %w", path, err)
	}
	if err := validate(meta, cfg); err != nil {
		return Config{}, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

func validate(meta toml.MetaData, cfg Config) error {
	if undecoded := meta.Undecoded(); len(undecoded) > 0 {
		keys := make([]string, len(undecoded))
		for i, key := range undecoded {
			keys[i] = key.String()
		}
		return fmt.Errorf("%w: %s", errUnknownKeys, strings.Join(keys, ", "))
	}
	if cfg.Mode != Shadow && cfg.Mode != Serve {
		return fmt.Errorf("%w: %q", errUnknownMode, cfg.Mode)
	}
	return nil
}
