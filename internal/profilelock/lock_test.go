package profilelock

import (
	"path/filepath"
	"testing"
)

func TestLockRejectsSecondHolder(t *testing.T) {
	dir := t.TempDir()
	first, err := Acquire(filepath.Join(dir, "default.lock"))
	if err != nil {
		t.Fatalf("first Acquire failed: %v", err)
	}
	defer first.Close()

	second, err := Acquire(filepath.Join(dir, "default.lock"))
	if err == nil {
		second.Close()
		t.Fatal("second Acquire succeeded")
	}
	if !IsAlreadyRunning(err) {
		t.Fatalf("error = %v, want already running", err)
	}
}

func TestLockCanBeAcquiredAfterClose(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "default.lock")
	first, err := Acquire(path)
	if err != nil {
		t.Fatalf("first Acquire failed: %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	second, err := Acquire(path)
	if err != nil {
		t.Fatalf("second Acquire failed: %v", err)
	}
	_ = second.Close()
}
