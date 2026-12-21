// Package positions remembers where to continue reading each log file.
package positions

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// Position says where to continue reading a log file.
type Position struct {
	Inode  uint64 `json:"inode"`
	Head   []byte `json:"head"` // the first bytes of the file
	Offset int64  `json:"offset"`
}

// ErrInvalid means that the positions file exists, but can't be understood.
var ErrInvalid = errors.New("invalid positions file")

// Save writes all positions to the file at path, by log file path.
func Save(path string, all map[string]Position) error {

	allBytes, err := json.Marshal(all)
	if err != nil {
		return err
	}

	w, err := os.Create(path + ".tmp")
	if err != nil {
		return err
	}
	defer func() { _ = w.Close() }()

	if _, err := w.Write(allBytes); err != nil {
		return err
	}

	if err := w.Sync(); err != nil {
		return err
	}

	if err := w.Close(); err != nil {
		return err
	}

	if err := os.Rename(path+".tmp", path); err != nil {
		return err
	}

	return nil
}

// Load reads the positions back.
func Load(path string) (map[string]Position, error) {
	all := make(map[string]Position)
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return all, nil
	}
	if err != nil {
		return nil, err
	}

	if err = json.Unmarshal(data, &all); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}

	if all == nil {
		return make(map[string]Position), nil
	}

	return all, nil
}
