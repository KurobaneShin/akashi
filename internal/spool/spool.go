package spool

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

const (
	FileSuffix = ".json"
	tmpDirName = "tmp"

	startCwdDirName = "bash-cwd"
)

type Envelope struct {
	Agent        string          `json:"agent"`
	CapturedAtNs int64           `json:"captured_at_ns"`
	Files        []File          `json:"files,omitempty"`
	Payload      json.RawMessage `json:"payload"`
}

type File struct {
	Path    string `json:"path"`
	Dir     bool   `json:"dir,omitempty"`
	SHA256  []byte `json:"sha256,omitempty"`
	MtimeNs int64  `json:"mtime_ns,omitempty"`
}

func Append(dir string, env Envelope) error {
	tmpDir := filepath.Join(dir, tmpDirName)
	if err := os.MkdirAll(tmpDir, 0o700); err != nil {
		return fmt.Errorf("create spool: %w", err)
	}
	name, err := fileName(env.CapturedAtNs)
	if err != nil {
		return err
	}
	tmpPath := filepath.Join(tmpDir, name)
	encoded, err := encode(env)
	if err != nil {
		return err
	}
	if err := os.WriteFile(tmpPath, encoded, 0o600); err != nil {
		return fmt.Errorf("write spool event: %w", err)
	}
	if err := os.Rename(tmpPath, filepath.Join(dir, name)); err != nil {
		return fmt.Errorf("publish spool event: %w", err)
	}
	return nil
}

func encode(env Envelope) ([]byte, error) {
	buf := make([]byte, 0, len(env.Payload)+96)
	buf = append(buf, `{"agent":`...)
	buf = strconv.AppendQuote(buf, env.Agent)
	buf = append(buf, `,"captured_at_ns":`...)
	buf = strconv.AppendInt(buf, env.CapturedAtNs, 10)
	if len(env.Files) > 0 {
		files, err := json.Marshal(env.Files)
		if err != nil {
			return nil, fmt.Errorf("encode files: %w", err)
		}
		buf = append(buf, `,"files":`...)
		buf = append(buf, files...)
	}
	buf = append(buf, `,"payload":`...)
	buf = append(buf, env.Payload...)
	return append(buf, "}\n"...), nil
}

func fileName(capturedAtNs int64) (string, error) {
	var suffix [4]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return "", fmt.Errorf("spool name: %w", err)
	}
	return fmt.Sprintf("%019d-%d-%s%s", capturedAtNs, os.Getpid(), hex.EncodeToString(suffix[:]), FileSuffix), nil
}

func startCwdPath(dir, sessionID, toolUseID string) string {
	key := sha256.Sum256([]byte(sessionID + "\x00" + toolUseID))
	return filepath.Join(dir, startCwdDirName, hex.EncodeToString(key[:]))
}

func SaveStartCwd(dir, sessionID, toolUseID, cwd string) error {
	path := startCwdPath(dir, sessionID, toolUseID)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create start cwd dir: %w", err)
	}
	if err := os.WriteFile(path, []byte(cwd), 0o600); err != nil {
		return fmt.Errorf("save start cwd: %w", err)
	}
	return nil
}

func TakeStartCwd(dir, sessionID, toolUseID string) (string, bool) {
	path := startCwdPath(dir, sessionID, toolUseID)
	cwd, err := os.ReadFile(path) //nolint:gosec // path is the spool dir plus a hex digest
	if err != nil || os.Remove(path) != nil {
		return "", false
	}
	return string(cwd), true
}
