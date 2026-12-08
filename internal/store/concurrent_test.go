package store_test

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/KurobaneShin/akashi/internal/store"
)

func TestConcurrentOpensMigrateOnce(t *testing.T) {
	paths := map[string]string{
		"fresh": filepath.Join(t.TempDir(), "akashi.db"),
		"v1":    v1Database(t, "schema_v1_main.sql", ""),
	}
	for name, path := range paths {
		t.Run(name, func(t *testing.T) {
			const openers = 8
			errs := make([]error, openers)
			var wg sync.WaitGroup
			for i := range openers {
				wg.Go(func() {
					db, err := store.Open(t.Context(), path)
					if err == nil {
						err = db.Close()
					}
					errs[i] = err
				})
			}
			wg.Wait()
			for i, err := range errs {
				if err != nil {
					t.Errorf("opener %d: %v", i, err)
				}
			}
		})
	}
}
