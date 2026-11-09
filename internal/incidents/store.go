// Package incidents persists local reports independently of the UI.
package incidents

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/TrabalhoClimaLP/RepoClima/internal/domain"
)

type Store struct {
	mu    sync.Mutex
	path  string
	items []domain.Incident
}

type document struct {
	Version int               `json:"version"`
	Items   []domain.Incident `json:"items"`
}

func Open(path string) (*Store, error) {
	s := &Store{path: path}
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("abrir ocorrências: %w", err)
	}
	defer file.Close()
	const limit = 2 << 20
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, fmt.Errorf("arquivo de ocorrências excede 2 MB")
	}
	var doc document
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("arquivo de ocorrências inválido (preservado): %w", err)
	}
	if doc.Version != 1 && doc.Version != 2 {
		return nil, fmt.Errorf("versão desconhecida do arquivo de ocorrências: %d", doc.Version)
	}
	// Version 1 could contain simulated reports. Exclude those while retaining
	// the original file; the next successful write upgrades it to version 2.
	if doc.Version == 1 {
		var legacy struct {
			Items []struct {
				domain.Incident
				Demo bool `json:"demo"`
			} `json:"items"`
		}
		if err := json.Unmarshal(data, &legacy); err != nil {
			return nil, err
		}
		doc.Items = nil
		for _, item := range legacy.Items {
			if !item.Demo {
				doc.Items = append(doc.Items, item.Incident)
			}
		}
	}
	for _, item := range doc.Items {
		if !item.Kind.Valid() || item.Position.Validate() != nil || item.ID == "" || item.CreatedAt.IsZero() || !item.ExpiresAt.After(item.CreatedAt) || utf8.RuneCountInString(item.Description) > 240 {
			return nil, fmt.Errorf("registro inválido no arquivo de ocorrências (preservado)")
		}
	}
	s.items = doc.Items
	return s, nil
}

func (s *Store) List(now time.Time) []domain.Incident {
	s.mu.Lock()
	defer s.mu.Unlock()
	var result []domain.Incident
	for _, item := range s.items {
		if item.ExpiresAt.After(now) {
			result = append(result, item)
		}
	}
	return result
}

func (s *Store) Add(kind domain.IncidentKind, position domain.Coordinate, description string, now time.Time) (domain.Incident, error) {
	if !kind.Valid() {
		return domain.Incident{}, fmt.Errorf("tipo de ocorrência inválido")
	}
	if err := position.Validate(); err != nil {
		return domain.Incident{}, err
	}
	description = strings.TrimSpace(description)
	if utf8.RuneCountInString(description) > 240 {
		return domain.Incident{}, fmt.Errorf("use no máximo 240 caracteres na descrição")
	}
	if now.IsZero() {
		return domain.Incident{}, fmt.Errorf("horário da ocorrência inválido")
	}
	id := make([]byte, 12)
	if _, err := rand.Read(id); err != nil {
		return domain.Incident{}, err
	}
	item := domain.Incident{ID: hex.EncodeToString(id), Kind: kind, Position: position, Description: description, CreatedAt: now.UTC(), ExpiresAt: now.UTC().Add(2 * time.Hour)}
	s.mu.Lock()
	defer s.mu.Unlock()
	// Expired entries are pruned on writes, keeping the local file small.
	items := make([]domain.Incident, 0, len(s.items)+1)
	for _, existing := range s.items {
		if existing.ExpiresAt.After(now) {
			items = append(items, existing)
		}
	}
	items = append(items, item)
	data, err := json.MarshalIndent(document{Version: 2, Items: items}, "", "  ")
	if err != nil {
		return domain.Incident{}, err
	}
	if len(data) > 2<<20 {
		return domain.Incident{}, fmt.Errorf("limite de ocorrências locais atingido")
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0700); err != nil {
		return domain.Incident{}, fmt.Errorf("criar pasta de dados: %w", err)
	}
	temp, err := os.CreateTemp(filepath.Dir(s.path), ".incidents-*.json")
	if err != nil {
		return domain.Incident{}, err
	}
	defer os.Remove(temp.Name())
	if _, err = temp.Write(data); err == nil {
		err = temp.Sync()
	}
	closeErr := temp.Close()
	if err != nil {
		return domain.Incident{}, fmt.Errorf("gravar ocorrências: %w", err)
	}
	if closeErr != nil {
		return domain.Incident{}, closeErr
	}
	if err := os.Rename(temp.Name(), s.path); err != nil {
		return domain.Incident{}, fmt.Errorf("salvar ocorrências: %w", err)
	}
	s.items = items
	return item, nil
}
