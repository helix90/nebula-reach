package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"nebulareach/internal/game"
)

// entry guards one game with its own lock.
type entry struct {
	mu      sync.Mutex
	g       *game.Game
	deleted bool // set under mu once the game is deleted, so it is never saved again
}

// Store keeps all games in memory and persists each as a JSON file.
type Store struct {
	dir   string
	mu    sync.RWMutex
	games map[string]*entry
}

func NewStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	s := &Store{dir: dir, games: map[string]*entry{}}
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			log.Printf("skip %s: %v", f, err)
			continue
		}
		var g game.Game
		if err := json.Unmarshal(b, &g); err != nil {
			log.Printf("skip %s: %v", f, err)
			continue
		}
		e := &entry{g: &g}
		if g.Migrate() {
			if err := s.Save(e); err != nil {
				log.Printf("save migrated %s: %v", f, err)
			} else {
				log.Printf("migrated %s", g.ID)
			}
		}
		s.games[g.ID] = e
	}
	log.Printf("loaded %d games from %s", len(s.games), dir)
	return s, nil
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func (s *Store) Create(g *game.Game) *entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := &entry{g: g}
	s.games[g.ID] = e
	return e
}

func (s *Store) Get(id string) *entry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.games[id]
}

func (s *Store) All() []*entry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*entry, 0, len(s.games))
	for _, e := range s.games {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].g.CreatedAt.After(out[j].g.CreatedAt) })
	return out
}

// Caller must hold the entry's mu, if it has the entry.
func (s *Store) Delete(id string) error {
	s.mu.Lock()
	if e := s.games[id]; e != nil {
		e.deleted = true
	}
	delete(s.games, id)
	s.mu.Unlock()
	return os.Remove(s.path(id))
}

func (s *Store) path(id string) string {
	return filepath.Join(s.dir, id+".json")
}

// Save writes a game atomically. Caller must hold e.mu.
func (s *Store) Save(e *entry) error {
	if e.deleted {
		return nil
	}
	if strings.ContainsAny(e.g.ID, "/\\.") {
		return fmt.Errorf("bad id")
	}
	b, err := json.Marshal(e.g)
	if err != nil {
		return err
	}
	tmp := s.path(e.g.ID) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path(e.g.ID))
}
