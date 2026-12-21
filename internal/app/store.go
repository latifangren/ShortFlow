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
	"time"
)

type Store struct{ Root string }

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
	p.UpdatedAt = time.Now()
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.Root, "projects", p.ID+".json.tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.Root, "projects", p.ID+".json"))
}

func (s *Store) LoadProject(id string) (*Project, error) {
	if strings.ContainsAny(id, `/\`) {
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
	ents, err := os.ReadDir(filepath.Join(s.Root, "projects"))
	if err != nil {
		return nil, err
	}
	var out []*Project
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".json") {
			if p, err := s.LoadProject(strings.TrimSuffix(e.Name(), ".json")); err == nil {
				out = append(out, p)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

// SaveAsset stores bytes by content hash; identical content is stored once.
func (s *Store) SaveAsset(data []byte, ext string) (string, error) {
	sum := sha256.Sum256(data)
	name := hex.EncodeToString(sum[:]) + ext
	path := filepath.Join(s.Root, "assets", name)
	if _, err := os.Stat(path); err == nil {
		return name, nil
	}
	return name, os.WriteFile(path, data, 0o644)
}

func (s *Store) AssetPath(name string) string {
	return filepath.Join(s.Root, "assets", filepath.Base(name))
}
