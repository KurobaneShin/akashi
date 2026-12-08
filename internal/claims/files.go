package claims

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/KurobaneShin/akashi/internal/capture"
)

var errTooLarge = errors.New("file over the hash cap")

func readCapped(path string) ([]byte, error) {
	f, err := os.Open(path) //nolint:gosec // re-reading a file the agent read is how a claim is verified
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	content, err := io.ReadAll(io.LimitReader(f, capture.MaxHashBytes+1))
	if err := errors.Join(err, f.Close()); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	if len(content) > capture.MaxHashBytes {
		return nil, fmt.Errorf("%s: %w", path, errTooLarge)
	}
	return content, nil
}

func hashLines(content []byte, start, end int) ([]byte, bool) {
	lines := bytes.SplitAfter(content, []byte("\n"))
	if len(lines) > 0 && len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	if start < 1 || end < start || end > len(lines) {
		return nil, false
	}
	sum := sha256.Sum256(bytes.Join(lines[start-1:end], nil))
	return sum[:], true
}
