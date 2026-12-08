package store

import (
	"runtime"
	"testing"
)

func TestDSNEscapesThePathAsAFileURI(t *testing.T) {
	path, want := "/srv/a#b/p%41/q?x/sp ace/akashi.db", "file:///srv/a%23b/p%2541/q%3Fx/sp%20ace/akashi.db?"+connParams
	if runtime.GOOS == "windows" {
		path, want = `C:\Users\a#b\p%41\sp ace\akashi.db`, "file:///C:/Users/a%23b/p%2541/sp%20ace/akashi.db?"+connParams
	}
	got, err := dsn(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("dsn(%q) = %q, want %q", path, got, want)
	}
}
