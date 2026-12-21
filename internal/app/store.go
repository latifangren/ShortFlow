package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type Store struct {
	Root string
	mu   sync.RWMutex
}

func NewStore(root string) (*Store, error) {
	for _, d := range []string{"projects", "assets", "out"} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			return nil, err
		}
	}
	return &Store{Root: root}, nil
}

func Hash(parts ...string) string {
	h := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(h[:])
}

func (s *Store) SaveProject(p *Project) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if strings.ContainsAny(p.ID, `/\`) || p.ID == "" {
		return fmt.Errorf("id tidak valid")
	}
	p.UpdatedAt = time.Now()
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Join(s.Root, "projects")
	f, err := os.CreateTemp(dir, p.ID+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, filepath.Join(dir, p.ID+".json")); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func (s *Store) LoadProject(id string) (*Project, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.loadProjectLocked(id)
}

func (s *Store) loadProjectLocked(id string) (*Project, error) {
	if strings.ContainsAny(id, `/\`) || id == "" {
		return nil, fmt.Errorf("id tidak valid")
	}
	b, err := os.ReadFile(filepath.Join(s.Root, "projects", id+".json"))
	if err != nil {
		return nil, err
	}
	var p Project
	return &p, json.Unmarshal(b, &p)
}

func (s *Store) ListProjects() ([]*Project, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ents, err := os.ReadDir(filepath.Join(s.Root, "projects"))
	if err != nil {
		return nil, err
	}
	var out []*Project
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".json") {
			if p, err := s.loadProjectLocked(strings.TrimSuffix(e.Name(), ".json")); err == nil {
				out = append(out, p)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

// SaveAsset stores bytes by content hash; identical content is stored once.
func (s *Store) SaveAsset(data []byte, ext string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sum := sha256.Sum256(data)
	name := hex.EncodeToString(sum[:]) + ext
	dir := filepath.Join(s.Root, "assets")
	path := filepath.Join(dir, name)
	if _, err := os.Stat(path); err == nil {
		return name, nil
	}
	f, err := os.CreateTemp(dir, name+".*.tmp")
	if err != nil {
		return "", err
	}
	tmp := f.Name()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return "", err
	}
	return name, nil
}

func (s *Store) AssetPath(name string) string {
	return filepath.Join(s.Root, "assets", filepath.Base(name))
}
