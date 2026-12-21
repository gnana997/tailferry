package positions

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSaveAndLoad(t *testing.T) {
	path := filepath.Join(t.TempDir(), "positions.json")
	position := Position{
		Inode:  101,
		Head:   []byte("test"),
		Offset: 42,
	}
	want := map[string]Position{
		"test1": position,
	}

	if err := Save(path, want); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	got, err := Load(path)
	if err != nil {
		t.Errorf("Load failed: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Load: got %v, want %v", got, want)
	}
}

func TestLoadFirstStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "positions.json")
	want := make(map[string]Position)

	got, err := Load(path)
	if err != nil {
		t.Errorf("Load failed: %v", err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Load: got %v, want %v", got, want)
	}
}

func TestLoadInvalid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "positions.json")

	if err := os.WriteFile(path, []byte("{\"a\":"), 0o600); err != nil {
		t.Fatalf("Creating log file failed")
	}

	_, err := Load(path)
	if !errors.Is(err, ErrInvalid) {
		t.Errorf("Load failed: %v", err)
	}
}

func TestLoadPermissionError(t *testing.T) {
	_, err := Load(t.TempDir())
	if err == nil {
		t.Errorf("Load failed: %v", err)
	}
}

func TestLoadNullFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "positions.json")

	if err := os.WriteFile(path, []byte("null"), 0o600); err != nil {
		t.Fatalf("Creating positions file failed %v", err)
	}

	all, err := Load(path)
	if err != nil {
		t.Errorf("Load failed: %v", err)
	}

	if all == nil {
		t.Fatalf("Load returned a nil map; adding to it would panic")
	}
}
