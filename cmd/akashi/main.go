package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/KurobaneShin/akashi/internal/capture"
	"github.com/KurobaneShin/akashi/internal/config"
	"github.com/KurobaneShin/akashi/internal/filelock"
	"github.com/KurobaneShin/akashi/internal/ingest"
	"github.com/KurobaneShin/akashi/internal/spool"
	"github.com/KurobaneShin/akashi/internal/store"
)

const usage = `usage:
  akashi hook claude|codex   PreToolUse, PostToolUse: append the event on stdin to the spool
                             Stop: start akashi ingest in the background
  akashi ingest              move spooled events into the database and record the read set

AKASHI_HOME sets the data directory (default ~/.akashi); config is $AKASHI_HOME/config.toml`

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
	capturedAt := time.Now()
	payload, err := io.ReadAll(os.Stdin)
	if err != nil {
		return fmt.Errorf("read stdin: %w", err)
	}
	hook := capture.Decode(payload)
	if hook.HookEventName == "Stop" {
		return startBackgroundIngest(home)
	}
	return spoolEvent(filepath.Join(home, "spool"), spool.Envelope{Agent: args[0], CapturedAtNs: capturedAt.UnixNano(), Payload: payload}, hook)
}

func spoolEvent(spoolDir string, env spool.Envelope, hook capture.Hook) error {
	files, filesErr := hook.Files(spoolDir)
	if filesErr != nil {
		filesErr = fmt.Errorf("hash reads: %w", filesErr)
	}
	env.Files = files
	if err := spool.Append(spoolDir, env); err != nil {
		return errors.Join(fmt.Errorf("spool: %w", err), filesErr)
	}
	return filesErr
}

func startBackgroundIngest(home string) error {
	self, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate akashi: %w", err)
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", home, err)
	}
	logFile, err := os.OpenFile(filepath.Join(home, "ingest.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600) //nolint:gosec // path is AKASHI_HOME plus a fixed name
	if err != nil {
		return fmt.Errorf("open ingest log: %w", err)
	}
	cmd := exec.CommandContext(context.Background(), self, "ingest") //nolint:gosec // self is this binary's own path
	cmd.Stdout, cmd.Stderr = logFile, logFile
	cmd.SysProcAttr = detached()
	err = cmd.Start()
	if err == nil {
		err = cmd.Process.Release()
	}
	if err := errors.Join(err, logFile.Close()); err != nil {
		return fmt.Errorf("start background ingest: %w", err)
	}
	return nil
}

func runIngest() error {
	home, err := akashiHome()
	if err != nil {
		return err
	}
	cfg, err := config.Load(filepath.Join(home, "config.toml"))
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return fmt.Errorf("create %s: %w", home, err)
	}
	lock, err := filelock.TryLock(filepath.Join(home, "ingest.lock"))
	if errors.Is(err, filelock.ErrLocked) {
		fmt.Println("another akashi ingest is running; skipped")
		return nil
	}
	if err != nil {
		return fmt.Errorf("lock: %w", err)
	}
	return errors.Join(ingestLocked(home, cfg), lock.Unlock())
}

func ingestLocked(home string, cfg config.Config) error {
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(home, "akashi.db"))
	if err != nil {
		return fmt.Errorf("store: %w", err)
	}
	stats, err := ingest.Run(ctx, db, filepath.Join(home, "spool"), ingest.Options{LocalMCPServers: cfg.MCP.Local})
	fmt.Printf("ingested %d event(s), rejected %d (%d without tool_use_id)\n",
		stats.Ingested, stats.Rejected, stats.MissingToolUseID)
	if err != nil {
		err = fmt.Errorf("ingest: %w", err)
	}
	return errors.Join(err, db.Close())
}
