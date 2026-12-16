package editor

import "cmp"
import "os"
import "path/filepath"

type Store interface {
	ReadFile(path string) ([]byte, error)
	WriteFile(path string, data []byte) error
}
type OSStore struct{}

func (OSStore) ReadFile(path string) ([]byte, error) { return os.ReadFile(path) }
func (OSStore) WriteFile(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".litecat-*.tmp")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if err = cmp.Or(err, tmp.Close()); err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		os.Remove(tmp.Name())
	}
	return err
}

type MemoryStore struct{ Files map[string][]byte }

func NewMemoryStore() *MemoryStore { return &MemoryStore{Files: map[string][]byte{}} }
func (m *MemoryStore) ReadFile(path string) ([]byte, error) {
	if data, ok := m.Files[path]; ok {
		return append([]byte(nil), data...), nil
	}
	return nil, os.ErrNotExist
}
func (m *MemoryStore) WriteFile(path string, data []byte) error {
	if m.Files == nil {
		m.Files = map[string][]byte{}
	}
	m.Files[path] = append([]byte(nil), data...)
	return nil
}
