package taskcore

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// holdsFileName is the durable home of room holds, kept separate from
// per-root task records so that a hold survives even when a room has no
// persisted tasks yet (for example a room paused before its first goal).
const holdsFileName = "holds.json"

const holdsSchemaVersion = 1

// holdRecord is the on-disk envelope for holds. The schema version guards
// against reading a newer on-disk shape after a downgrade.
type holdRecord struct {
	SchemaVersion int             `json:"schema_version"`
	Holds         map[string]Hold `json:"holds,omitempty"`
}

func holdKey(assignmentType, assignmentID string) string {
	return assignmentType + ":" + assignmentID
}

// LoadHolds reads the persisted holds. A missing file or an empty file is
// treated as "no holds" so older stores keep loading unchanged.
func (s *Store) LoadHolds() (map[string]Hold, error) {
	path := filepath.Join(s.root, holdsFileName)
	var record holdRecord
	err := readJSONFile(path, &record)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]Hold{}, nil
	}
	if err != nil {
		return nil, err
	}
	if record.SchemaVersion > holdsSchemaVersion {
		return nil, fmt.Errorf("taskcore: unsupported holds schema version %d", record.SchemaVersion)
	}
	holds := make(map[string]Hold, len(record.Holds))
	for key, hold := range record.Holds {
		holds[key] = hold
	}
	return holds, nil
}

// SaveHolds atomically rewrites the hold file. An empty set removes the file
// so a fully resumed installation leaves no residue behind.
func (s *Store) SaveHolds(holds map[string]Hold) error {
	s.holdsMu.Lock()
	defer s.holdsMu.Unlock()
	path := filepath.Join(s.root, holdsFileName)
	if len(holds) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	return writeJSONFileAtomic(path, holdRecord{SchemaVersion: holdsSchemaVersion, Holds: holds})
}

// Hold returns the hold recorded for an assignment, if any.
func (s *Service) Hold(assignmentType, assignmentID string) (Hold, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	hold, ok := s.holds[holdKey(assignmentType, assignmentID)]
	if ok {
		hold.TaskIDs = append([]string(nil), hold.TaskIDs...)
	}
	return hold, ok
}

// SetHold records (or with an empty Reason, clears) a hold and persists it.
func (s *Service) SetHold(assignmentType, assignmentID string, hold Hold) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := holdKey(assignmentType, assignmentID)
	if hold.Reason == "" {
		delete(s.holds, key)
	} else {
		hold.TaskIDs = dedupeTaskIDs(hold.TaskIDs)
		if hold.At.IsZero() {
			hold.At = s.now()
		}
		s.holds[key] = hold
	}
	return s.persistHoldsLocked()
}

// ReleaseHold removes a hold, either for one task (taskID non-empty and the
// hold is task-scoped) or for the whole assignment. It returns the hold that
// remains in force, if any.
func (s *Service) ReleaseHold(assignmentType, assignmentID, taskID string) (Hold, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	key := holdKey(assignmentType, assignmentID)
	hold, ok := s.holds[key]
	if !ok {
		return Hold{}, false, nil
	}
	switch {
	case taskID == "" || len(hold.TaskIDs) == 0:
		delete(s.holds, key)
		hold = Hold{}
	default:
		remaining := make([]string, 0, len(hold.TaskIDs))
		for _, id := range hold.TaskIDs {
			if id != taskID {
				remaining = append(remaining, id)
			}
		}
		if len(remaining) == 0 {
			delete(s.holds, key)
			hold = Hold{}
		} else {
			hold.TaskIDs = remaining
			s.holds[key] = hold
		}
	}
	if err := s.persistHoldsLocked(); err != nil {
		return Hold{}, false, err
	}
	return hold, hold.Reason != "", nil
}

// HeldTask reports the hold covering a specific task.
func (s *Service) HeldTask(assignmentType, assignmentID, taskID string) (Hold, bool) {
	hold, ok := s.Hold(assignmentType, assignmentID)
	if !ok || !hold.Covers(taskID) {
		return Hold{}, false
	}
	return hold, true
}

func (s *Service) persistHoldsLocked() error {
	if s.store == nil {
		return nil
	}
	return s.store.SaveHolds(s.holds)
}

func dedupeTaskIDs(ids []string) []string {
	if len(ids) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(ids))
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
