package roomtask

import (
	"errors"
	"testing"

	"csgclaw/internal/taskcore"
)

func holdFixture(t *testing.T) (*taskcore.Store, *taskcore.Service, *Service, *Roster) {
	t.Helper()
	store, err := taskcore.NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	core := taskcore.NewService(taskcore.WithStore(store))
	r := &Roster{RoomID: "room-a", ManagerID: "manager", WorkerIDs: []string{"dev"}}
	s := NewService(core, func(room string) (Roster, bool) { return *r, room == r.RoomID }, func(Projection) error { return nil })
	return store, core, s, r
}

// runningChild creates a parent with one dispatched, claimed child.
func runningChild(t *testing.T, s *Service) taskcore.Task {
	t.Helper()
	root, err := s.Create("room-a", "source-1", "admin", "Build and test", "")
	if err != nil {
		t.Fatal(err)
	}
	plan := []PlanItem{{IDRef: "dev", Title: "Build page", AssignedTo: "dev"}}
	if err := s.Plan("room-a", root.ID, "", plan, true); err != nil {
		t.Fatal(err)
	}
	child := childFor(t, s, "dev")
	if err := s.Dispatch("room-a", child.ID, ""); err != nil {
		t.Fatal(err)
	}
	dispatched, _ := s.Get("room-a", child.ID)
	claimed, err := s.UpdateExecution("room-a", child.ID, "dev", taskcore.StatusInProgress, "", "", dispatched.Attempt)
	if err != nil {
		t.Fatal(err)
	}
	return claimed
}

// restart opens a fresh taskcore and roomtask service over the same store.
func restart(t *testing.T, store *taskcore.Store, policy string) (*taskcore.Service, *Service) {
	t.Helper()
	core := taskcore.NewService(taskcore.WithStore(store))
	r := &Roster{RoomID: "room-a", ManagerID: "manager", WorkerIDs: []string{"dev"}}
	s := NewService(core, func(room string) (Roster, bool) { return *r, room == r.RoomID }, func(Projection) error { return nil })
	s.SetResumeAfterRestart(policy)
	return core, s
}

func TestRestartAskBlocksAutomaticRecovery(t *testing.T) {
	store, _, s, _ := holdFixture(t)
	child := runningChild(t, s)

	core2, svc2 := restart(t, store, ResumeAfterRestartAsk)
	rooms, err := svc2.RecoverState()
	if err != nil {
		t.Fatal(err)
	}
	if len(rooms) != 1 || rooms[0] != "room-a" {
		t.Fatalf("unexpected recovery rooms: %v", rooms)
	}
	recovered, ok := svc2.Get("room-a", child.ID)
	if !ok || !recovered.RecoveryRequired || recovered.Status != taskcore.StatusBlocked {
		t.Fatalf("child was not parked for a human decision: %+v", recovered)
	}
	if recovered.RecoveryReason != RecoveryReasonRestart || recovered.InterruptedAt == nil {
		t.Fatalf("missing recovery reason: %+v", recovered)
	}
	if feedbackCount(core2, recovered.ParentID) != 0 {
		t.Fatal("ask policy must not wake the manager before a human resumes")
	}
	if !hasAttention(core2, recovered.ParentID) {
		t.Fatal("ask policy should leave a non-waking attention notice")
	}
}

func TestHoldBlocksRecoveryUntilResumed(t *testing.T) {
	store, _, s, _ := holdFixture(t)
	child := runningChild(t, s)
	root, _ := s.Get("room-a", child.ParentID)
	if err := s.HoldRoom("room-a", HoldReasonPaused, "alice"); err != nil {
		t.Fatal(err)
	}

	core2, svc2 := restart(t, store, ResumeAfterRestartAsk)
	if _, err := svc2.RecoverState(); err != nil {
		t.Fatal(err)
	}
	recovered, _ := svc2.Get("room-a", child.ID)
	if !recovered.RecoveryRequired || recovered.RecoveryReason != RecoveryReasonManual {
		t.Fatalf("stopped task should stay manual: %+v", recovered)
	}
	if err := svc2.ResolveRecovery("room-a", child.ID, recovered.Attempt, "checked"); !errors.Is(err, ErrRoomHeld) {
		t.Fatalf("recover must be blocked by the hold, got %v", err)
	}
	if err := svc2.Dispatch("room-a", recovered.ID, ""); !errors.Is(err, ErrRoomHeld) {
		t.Fatalf("dispatch must be blocked by the hold, got %v", err)
	}
	if err := svc2.ResumeRoom("room-a", "alice"); err != nil {
		t.Fatal(err)
	}
	if _, held := svc2.HoldInfo("room-a"); held {
		t.Fatal("resume should clear the hold")
	}
	if err := svc2.ResolveRecovery("room-a", child.ID, recovered.Attempt, "checked"); err != nil {
		t.Fatalf("resolved recovery should now succeed: %v", err)
	}
	if feedbackCount(core2, root.ID) == 0 {
		t.Fatal("resume should tell the manager it may continue")
	}
}

func TestAutoPolicyKeepsLegacyFeedback(t *testing.T) {
	store, _, s, _ := holdFixture(t)
	child := runningChild(t, s)
	root, _ := s.Get("room-a", child.ParentID)

	core2, svc2 := restart(t, store, ResumeAfterRestartAuto)
	if _, err := svc2.RecoverState(); err != nil {
		t.Fatal(err)
	}
	if feedbackCount(core2, root.ID) == 0 {
		t.Fatal("auto policy must keep notifying the manager")
	}
}

func TestHumanStopRecordsHold(t *testing.T) {
	_, _, s, _ := holdFixture(t)
	root, err := s.Create("room-a", "source-1", "admin", "Build", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RequestStop("room-a", root.ID, "alice"); err != nil {
		t.Fatal(err)
	}
	hold, ok := s.HoldInfo("room-a")
	if !ok || hold.Reason != HoldReasonStopped || hold.ActorID != "alice" || !hold.Covers(root.ID) {
		t.Fatalf("human stop was not recorded: %+v", hold)
	}
}

func TestAgentStopDoesNotCreateHold(t *testing.T) {
	_, _, s, _ := holdFixture(t)
	root, err := s.Create("room-a", "source-1", "admin", "Build", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.RequestStop("room-a", root.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, held := s.HoldInfo("room-a"); held {
		t.Fatal("an agent-initiated stop must not hold the room")
	}
}

func hasAttention(core *taskcore.Service, rootID string) bool {
	for _, e := range core.Events(rootID) {
		if e.Type == EventAttention {
			return true
		}
	}
	return false
}
