package taskcore

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testTime() time.Time { return time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC) }

func TestHoldsPersistAcrossServiceRestart(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	first := NewService(WithStore(store))
	if err := first.SetHold(AssignmentTypeRoom, "room-a", Hold{Reason: "paused", ActorID: "alice", At: testTime()}); err != nil {
		t.Fatal(err)
	}
	if err := first.SetHold(AssignmentTypeRoom, "room-b", Hold{Reason: "stopped", TaskIDs: []string{"task-1", "task-1", ""}}); err != nil {
		t.Fatal(err)
	}

	second := NewService(WithStore(store))
	hold, ok := second.Hold(AssignmentTypeRoom, "room-a")
	if !ok || hold.Reason != "paused" || hold.ActorID != "alice" {
		t.Fatalf("room hold was not reloaded: %+v ok=%v", hold, ok)
	}
	taskScoped, ok := second.Hold(AssignmentTypeRoom, "room-b")
	if !ok || len(taskScoped.TaskIDs) != 1 || taskScoped.TaskIDs[0] != "task-1" {
		t.Fatalf("task-scoped hold was not normalized: %+v", taskScoped)
	}
	if _, covered := second.HeldTask(AssignmentTypeRoom, "room-b", "task-2"); covered {
		t.Fatal("task-scoped hold must not cover another task")
	}
	if _, covered := second.HeldTask(AssignmentTypeRoom, "room-a", "task-2"); !covered {
		t.Fatal("room-wide hold must cover every task")
	}

	if _, stillHeld, err := second.ReleaseHold(AssignmentTypeRoom, "room-b", "task-1"); err != nil || stillHeld {
		t.Fatalf("release left a hold behind: stillHeld=%v err=%v", stillHeld, err)
	}
	if err := second.SetHold(AssignmentTypeRoom, "room-a", Hold{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, holdsFileName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("empty hold set should remove the file, stat err=%v", err)
	}
}

func TestHoldsSurviveCorruptFileError(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, holdsFileName), []byte(`{"schema_version": 9}`), 0o600); err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.LoadHolds(); err == nil {
		t.Fatal("a newer holds schema must be rejected rather than silently dropped")
	}
}
