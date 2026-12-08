package filelock_test

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/KurobaneShin/akashi/internal/filelock"
)

func TestSecondHolderIsRefusedUntilTheFirstUnlocks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ingest.lock")
	first, err := filelock.TryLock(path)
	if err != nil {
		t.Fatal(err)
	}
	if second, err := filelock.TryLock(path); !errors.Is(err, filelock.ErrLocked) {
		t.Fatalf("second TryLock: %v, %v; want ErrLocked", second, err)
	}
	if err := first.Unlock(); err != nil {
		t.Fatal(err)
	}
	third, err := filelock.TryLock(path)
	if err != nil {
		t.Fatalf("after unlock: %v", err)
	}
	if err := third.Unlock(); err != nil {
		t.Fatal(err)
	}
}
