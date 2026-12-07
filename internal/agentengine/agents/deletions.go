package agents

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// deletionJournalFile records Agent deletions that were started but not
// confirmed. A record is written before any destructive step and removed only
// after the Agent record has been persisted away, so a crash between the two
// can never resurrect an Agent or leave a record whose resources are gone.
const deletionJournalFile = "agent-deletions.json"

// deletionRecord is one pending deletion.
type deletionRecord struct {
	AgentID     string    `json:"agent_id"`
	ActorID     string    `json:"actor_id,omitempty"`
	RequestedAt time.Time `json:"requested_at"`
}

type deletionJournal struct {
	mu      sync.Mutex
	path    string
	records map[string]deletionRecord
}

func openDeletionJournal(statePath string) *deletionJournal {
	journal := &deletionJournal{records: make(map[string]deletionRecord)}
	statePath = filepath.Clean(statePath)
	if statePath == "" || statePath == "." {
		return journal
	}
	journal.path = filepath.Join(filepath.Dir(statePath), deletionJournalFile)
	return journal
}

func (j *deletionJournal) load() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.records = make(map[string]deletionRecord)
	if j.path == "" {
		return nil
	}
	data, err := os.ReadFile(j.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read Agent deletion journal: %w", err)
	}
	if len(data) == 0 {
		return nil
	}
	var file deletionJournalFileContent
	if err := json.Unmarshal(data, &file); err != nil {
		return fmt.Errorf("decode Agent deletion journal: %w", err)
	}
	for _, record := range file.Deletions {
		if id := record.AgentID; id != "" {
			j.records[id] = record
		}
	}
	return nil
}

type deletionJournalFileContent struct {
	Version   int              `json:"version"`
	Deletions []deletionRecord `json:"deletions"`
}

func (j *deletionJournal) put(record deletionRecord) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.records == nil {
		j.records = make(map[string]deletionRecord)
	}
	j.records[record.AgentID] = record
	return j.saveLocked()
}

func (j *deletionJournal) remove(agentID string) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if _, ok := j.records[agentID]; !ok {
		return nil
	}
	delete(j.records, agentID)
	return j.saveLocked()
}

func (j *deletionJournal) list() []deletionRecord {
	j.mu.Lock()
	defer j.mu.Unlock()
	out := make([]deletionRecord, 0, len(j.records))
	for _, record := range j.records {
		out = append(out, record)
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].RequestedAt.Equal(out[b].RequestedAt) {
			return out[a].AgentID < out[b].AgentID
		}
		return out[a].RequestedAt.Before(out[b].RequestedAt)
	})
	return out
}

func (j *deletionJournal) saveLocked() error {
	if j.path == "" {
		return nil
	}
	if len(j.records) == 0 {
		if err := os.Remove(j.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("remove Agent deletion journal: %w", err)
		}
		return nil
	}
	file := deletionJournalFileContent{Version: 1, Deletions: j.listLocked()}
	data, err := json.MarshalIndent(file, "", "  ")
	if err != nil {
		return fmt.Errorf("encode Agent deletion journal: %w", err)
	}
	if err := writeFileAtomic(j.path, append(data, '\n'), 0o600); err != nil {
		return fmt.Errorf("write Agent deletion journal: %w", err)
	}
	return nil
}

func (j *deletionJournal) listLocked() []deletionRecord {
	out := make([]deletionRecord, 0, len(j.records))
	for _, record := range j.records {
		out = append(out, record)
	}
	sort.Slice(out, func(a, b int) bool {
		if out[a].RequestedAt.Equal(out[b].RequestedAt) {
			return out[a].AgentID < out[b].AgentID
		}
		return out[a].RequestedAt.Before(out[b].RequestedAt)
	})
	return out
}

// writeFileAtomic replaces path with data so readers never observe a partial
// file. Windows cannot rename over a file another process holds open, so the
// temporary file is written next to the target and renamed into place.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create state dir: %w", err)
	}
	file, err := os.CreateTemp(dir, ".state-*")
	if err != nil {
		return fmt.Errorf("create temp state file: %w", err)
	}
	tempPath := file.Name()
	cleanup := func() {
		file.Close()
		os.Remove(tempPath)
	}
	if err := file.Chmod(perm); err != nil {
		cleanup()
		return fmt.Errorf("set temp state permissions: %w", err)
	}
	if _, err := file.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write temp state file: %w", err)
	}
	if err := file.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync temp state file: %w", err)
	}
	if err := file.Close(); err != nil {
		os.Remove(tempPath)
		return fmt.Errorf("close temp state file: %w", err)
	}
	if err := os.Rename(tempPath, path); err != nil {
		os.Remove(tempPath)
		return fmt.Errorf("replace state file: %w", err)
	}
	return nil
}
