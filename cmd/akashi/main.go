package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/KurobaneShin/akashi/internal/ingest"
	"github.com/KurobaneShin/akashi/internal/spool"
	"github.com/KurobaneShin/akashi/internal/store"
)

const usage = `usage:
  akashi hook claude|codex   append the hook event on stdin to the spool (PreToolUse, PostToolUse)
  akashi ingest              move spooled events into the database and hash the read set

AKASHI_HOME sets the data directory (default ~/.akashi)`

const exitUsage = 2

var errHookAgent = errors.New("expected: akashi hook claude|codex")

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, usage)
		return exitUsage
	}
	switch args[0] {
	case "hook":
		if err := runHook(args[1:]); err != nil {
			fmt.Fprintln(os.Stderr, "akashi hook:", err)
		}
		return 0
	case "ingest":
		if err := runIngest(); err != nil {
			fmt.Fprintln(os.Stderr, "akashi ingest:", err)
			return 1
		}
		return 0
	default:
		fmt.Fprintln(os.Stderr, usage)
		return exitUsage
	}
}

func akashiHome() (string, error) {
	if home := os.Getenv("AKASHI_HOME"); home != "" {
		return home, nil
	}
	userHome, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("locate home: %w", err)
	}
	return filepath.Join(userHome, ".akashi"), nil
}

func runHook(args []string) error {
	if len(args) != 1 || (args[0] != "claude" && args[0] != "codex") {
		return errHookAgent
	}
	home, err := akashiHome()
	if err != nil {
		return err
	}
	payload, err := io.ReadAll(os.Stdin)
	if err != nil {
		return fmt.Errorf("read stdin: %w", err)
	}
	if err := spool.Append(filepath.Join(home, "spool"), args[0], payload, time.Now()); err != nil {
		return fmt.Errorf("spool: %w", err)
	}
	return nil
}

func runIngest() error {
	home, err := akashiHome()
	if err != nil {
		return err
	}
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(home, "akashi.db"))
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	stats, err := ingest.Run(ctx, db, filepath.Join(home, "spool"))
	fmt.Printf("ingested %d event(s), rejected %d\n", stats.Ingested, stats.Rejected)
	if err != nil {
		err = fmt.Errorf("ingest: %w", err)
	}
	return errors.Join(err, db.Close())
}
