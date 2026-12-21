package positions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// This test follows one log file through its life. The position is saved once,
// at the beginning, and after each change we ask where to continue.
func TestResume(t *testing.T) {
	path := filepath.Join(t.TempDir(), "0.log")
	app := createLog(t, path)

	// The text is shorter than headSize on purpose: a new log always is.
	appendText(t, app, "one\ntwo\n")
	saved := savePosition(t, path, 8)
	checkStart(t, "nothing changed", saved, path, 8)

	appendText(t, app, "three\n")
	checkStart(t, "the file has grown", saved, path, 8)

	emptyLog(t, app)
	appendText(t, app, "new\n")
	checkStart(t, "emptied, now smaller", saved, path, 0)

	emptyLog(t, app)
	appendText(t, app, "other text, longer than before\n")
	checkStart(t, "emptied, now bigger", saved, path, 0)

	// The new file starts with the same text, so only the inode is different.
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	app = createLog(t, path)
	appendText(t, app, "one\ntwo\nthree\n")
	checkStart(t, "rotated", saved, path, 0)
}

// The first bytes are the same here, so only the size shows the change.
func TestResumeSameStartButShorter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "0.log")
	app := createLog(t, path)
	appendText(t, app, strings.Repeat("same line\n", 20))
	saved := savePosition(t, path, 200)

	emptyLog(t, app)
	appendText(t, app, strings.Repeat("same line\n", 10))
	checkStart(t, "same start, but shorter", saved, path, 0)
}

// createLog creates an empty log file. It is opened for appending, as
// containerd does, so that writing still works after the file was emptied.
func createLog(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func appendText(t *testing.T, f *os.File, text string) {
	t.Helper()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func emptyLog(t *testing.T, f *os.File) {
	t.Helper()
	if err := f.Truncate(0); err != nil {
		t.Fatal(err)
	}
}

// savePosition opens the file at path and describes it, like tailferry does
// before it stops.
func savePosition(t *testing.T, path string, offset int64) Position {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	p, err := At(f, offset)
	if err != nil {
		t.Fatalf("At returned an error: %v", err)
	}
	return p
}

// checkStart opens the file at path again, like tailferry does after a restart,
// and checks where it would continue.
func checkStart(t *testing.T, step string, saved Position, path string, want int64) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	got, err := saved.StartIn(f)
	if err != nil {
		t.Fatalf("%s: StartIn returned an error: %v", step, err)
	}
	if got != want {
		t.Errorf("%s: start at %d, want %d", step, got, want)
	}
}

// Matches follows the file, not its name: a renamed file still matches, and
// a new file with the same text doesn't.
func TestMatches(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "0.log")
	app := createLog(t, path)
	appendText(t, app, "one\n")
	saved := savePosition(t, path, 4)

	checkMatches(t, "nothing changed", saved, path, true)

	appendText(t, app, "two\n")
	checkMatches(t, "the file has grown", saved, path, true)

	rotated := filepath.Join(dir, "0.log.20261221-100000")
	if err := os.Rename(path, rotated); err != nil {
		t.Fatal(err)
	}
	checkMatches(t, "renamed by a rotation", saved, rotated, true)

	createLog(t, path)
	if err := os.WriteFile(path, []byte("one\ntwo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	checkMatches(t, "new file, same text", saved, path, false)

	emptyLog(t, app)
	appendText(t, app, "other\n")
	checkMatches(t, "emptied and written again", saved, rotated, false)

	checkMatches(t, "nothing saved", Position{}, path, false)
}

func checkMatches(t *testing.T, step string, saved Position, path string, want bool) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()

	got, err := saved.Matches(f)
	if err != nil {
		t.Fatalf("%s: Matches returned an error: %v", step, err)
	}
	if got != want {
		t.Errorf("%s: Matches = %v, want %v", step, got, want)
	}
}
