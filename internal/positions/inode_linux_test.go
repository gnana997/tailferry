package positions

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// Like inode_linux.go, this file is only built on Linux, because of its name.
// syscall.Stat_t doesn't exist on Windows, so this test couldn't even be
// built there.

func TestAtReadsInode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "0.log")
	if err := os.WriteFile(path, []byte("one\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	want := info.Sys().(*syscall.Stat_t).Ino

	got := savePosition(t, path, 0)
	if got.Inode != want {
		t.Errorf("inode: got %d, want %d", got.Inode, want)
	}
	if got.Inode == 0 {
		t.Error("inode is 0, which StartIn reads as nothing saved")
	}
}
