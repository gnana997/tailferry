package tail

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRotated(t *testing.T) {
	path := filepath.Join(t.TempDir(), "0.log")
	w, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()

	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	got, err := rotated(f, path)
	if err != nil {
		t.Errorf("rotated returned an error: %v", err)
	}
	if got {
		t.Errorf("rotated: got %v, want %v", got, false)
	}

	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatalf("Test file rename failed")
	}

	got, err = rotated(f, path)
	if err != nil {
		t.Errorf("rotated returned an error: %v", err)
	}
	if got {
		t.Errorf("rotated: got %v, want %v", got, false)
	}

	w, err = os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()

	got, err = rotated(f, path)
	if err != nil {
		t.Errorf("it should not have thrown error")
	}
	if !got {
		t.Errorf("rotated: got %v, want %v", got, true)
	}
}
