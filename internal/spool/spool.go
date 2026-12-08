package spool

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const (
	FileSuffix = ".json"
	tmpDirName = "tmp"
)

type Envelope struct {
	Agent        string          `json:"agent"`
	CapturedAtNs int64           `json:"captured_at_ns"`
	Payload      json.RawMessage `json:"payload"`
}

func Append(dir, agent string, payload []byte, now time.Time) error {
	tmpDir := filepath.Join(dir, tmpDirName)
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return fmt.Errorf("create spool: %w", err)
	}
	name, err := fileName(now)
	if err != nil {
		return err
	}
	tmpPath := filepath.Join(tmpDir, name)
	if err := os.WriteFile(tmpPath, encode(agent, now, payload), 0o600); err != nil {
		return fmt.Errorf("write spool event: %w", err)
	}
	if err := os.Rename(tmpPath, filepath.Join(dir, name)); err != nil {
		return fmt.Errorf("publish spool event: %w", err)
	}
	return nil
}

func encode(agent string, now time.Time, payload []byte) []byte {
	buf := make([]byte, 0, len(payload)+96)
	buf = append(buf, `{"agent":`...)
	buf = strconv.AppendQuote(buf, agent)
	buf = append(buf, `,"captured_at_ns":`...)
	buf = strconv.AppendInt(buf, now.UnixNano(), 10)
	buf = append(buf, `,"payload":`...)
	buf = append(buf, payload...)
	return append(buf, "}\n"...)
}

func fileName(now time.Time) (string, error) {
	var suffix [4]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return "", fmt.Errorf("spool name: %w", err)
	}
	return fmt.Sprintf("%019d-%d-%s%s", now.UnixNano(), os.Getpid(), hex.EncodeToString(suffix[:]), FileSuffix), nil
}
