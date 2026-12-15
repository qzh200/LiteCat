package editor

import (
	"os"
	"path/filepath"
)

// Store abstracts file reads and writes so the editor can be tested without
// touching disk.
type Store interface {
	ReadFile(path string) ([]byte, error)
	WriteFile(path string, data []byte) error
}

// OSStore reads and writes the real filesystem atomically through a sibling
// temporary file.
type OSStore struct{}

func (OSStore) ReadFile(path string) ([]byte, error) { return os.ReadFile(path) }

func (OSStore) WriteFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".litecat-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// MemoryStore is an in-memory Store for tests and previews.
type MemoryStore struct {
	Files map[string][]byte
}

func NewMemoryStore() *MemoryStore { return &MemoryStore{Files: map[string][]byte{}} }

func (m *MemoryStore) ReadFile(path string) ([]byte, error) {
	data, ok := m.Files[path]
	if !ok {
		return nil, os.ErrNotExist
	}
	return append([]byte(nil), data...), nil
}

func (m *MemoryStore) WriteFile(path string, data []byte) error {
	if m.Files == nil {
		m.Files = map[string][]byte{}
	}
	m.Files[path] = append([]byte(nil), data...)
	return nil
}
