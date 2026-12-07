package roomtask

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"csgclaw/internal/taskcore"
)

// ErrRoomHeld reports that a persisted human hold blocks room scheduling.
var ErrRoomHeld = errors.New("room tasks are held by a human")

// Restart recovery policies. "auto" keeps the historical behavior (wake the
// manager automatically); "ask" and "never" require a human to resume first.
const (
	ResumeAfterRestartAuto  = "auto"
	ResumeAfterRestartAsk   = "ask"
	ResumeAfterRestartNever = "never"
)

func normalizeResumePolicy(policy string) string {
	switch v := strings.ToLower(strings.TrimSpace(policy)); v {
	case ResumeAfterRestartAuto, ResumeAfterRestartAsk, ResumeAfterRestartNever:
		return v
	default:
		return ResumeAfterRestartAsk
	}
}

// HoldReasonPaused marks a hold created by pausing the room.
const HoldReasonPaused = "paused"

// HoldReasonStopped marks a hold created by stopping a room task.
const HoldReasonStopped = "stopped"

// Recovery reasons recorded on interrupted tasks.
const (
	RecoveryReasonRestart = "restart_interrupted"
	RecoveryReasonManual  = "manual"
)

func (s *Service) SetResumeAfterRestart(policy string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resumePolicy = normalizeResumePolicy(policy)
}

func (s *Service) resumeAfterRestart() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.resumePolicy
}

// HoldInfo reports the hold recorded for a room.
func (s *Service) HoldInfo(room string) (taskcore.Hold, bool) {
	return s.core.Hold(taskcore.AssignmentTypeRoom, room)
}

// heldRoom reports whether any task in the room is held.
func (s *Service) heldRoom(room string) (taskcore.Hold, bool) {
	return s.core.Hold(taskcore.AssignmentTypeRoom, room)
}

// heldTask reports whether a task (or its parent) is covered by a hold.
func (s *Service) heldTask(room, id string) (taskcore.Hold, bool) {
	if hold, ok := s.core.HeldTask(taskcore.AssignmentTypeRoom, room, id); ok {
		return hold, true
	}
	if t, ok := s.Get(room, id); ok && t.ParentID != "" {
		if hold, ok := s.core.HeldTask(taskcore.AssignmentTypeRoom, room, t.ParentID); ok {
			return hold, true
		}
	}
	return taskcore.Hold{}, false
}

// HoldRoom records a room-wide hold. reason is HoldReasonPaused for the user's
// "pause everything" action.
func (s *Service) HoldRoom(room, reason, actorID string) error {
	hold := taskcore.Hold{Reason: reason, ActorID: actorID, At: time.Now().UTC()}
	if err := s.core.SetHold(taskcore.AssignmentTypeRoom, room, hold); err != nil {
		return err
	}
	return s.recordAttention(room, "", "A human held the room ("+reason+"); tasks will not be scheduled until resumed.")
}

// HoldTask records a hold covering one task and, by inheritance, its children.
func (s *Service) HoldTask(room, id, reason, actorID string) error {
	hold, _ := s.core.Hold(taskcore.AssignmentTypeRoom, room)
	if hold.Reason == "" {
		hold = taskcore.Hold{Reason: reason, ActorID: actorID, At: time.Now().UTC()}
	}
	if len(hold.TaskIDs) > 0 {
		hold.TaskIDs = append(hold.TaskIDs, id)
	}
	if err := s.core.SetHold(taskcore.AssignmentTypeRoom, room, hold); err != nil {
		return err
	}
	return s.recordAttention(room, id, "A human held this task ("+reason+"); it will not be scheduled until resumed.")
}

// ResumeTask clears a hold covering one task and tells the manager it may
// continue. Tasks that were interrupted by a restart stay RecoveryRequired so
// only ResolveRecovery (an explicit manager decision) moves them forward.
func (s *Service) ResumeTask(room, id, actorID string) (taskcore.Task, error) {
	t, ok := s.Get(room, id)
	if !ok {
		return taskcore.Task{}, fmt.Errorf("room task not found")
	}
	if _, _, err := s.core.ReleaseHold(taskcore.AssignmentTypeRoom, room, id); err != nil {
		return t, err
	}
	who := strings.TrimSpace(actorID)
	if who == "" {
		who = "a human"
	}
	err := s.change(room, id, func(r Roster, a *taskcore.Snapshot, _ func() (string, error)) error {
		feedback(a, r, &a.Root, who+" resumed room task "+id+"; continue or re-dispatch it.")
		return nil
	})
	if err != nil {
		return t, err
	}
	t, _ = s.Get(room, id)
	return t, nil
}

// ResumeRoom clears a room-wide hold and notifies the manager once.
func (s *Service) ResumeRoom(room, actorID string) error {
	if _, _, err := s.core.ReleaseHold(taskcore.AssignmentTypeRoom, room, ""); err != nil {
		return err
	}
	who := strings.TrimSpace(actorID)
	if who == "" {
		who = "a human"
	}
	for _, root := range s.List(room) {
		if root.ParentID != "" || Terminal(root.Status) {
			continue
		}
		if err := s.change(room, root.ID, func(r Roster, a *taskcore.Snapshot, _ func() (string, error)) error {
			feedback(a, r, &a.Root, who+" resumed the room; inspect pending tasks and continue.")
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}

// heldError turns a hold into a stable, human-readable scheduling error.
func heldError(hold taskcore.Hold) error {
	scope := "the whole room"
	if len(hold.TaskIDs) > 0 {
		scope = "task " + strings.Join(hold.TaskIDs, ",")
	}
	if strings.TrimSpace(hold.ActorID) != "" {
		return fmt.Errorf("%w: %s is held (%s by %s); resume it before scheduling again", ErrRoomHeld, scope, hold.Reason, hold.ActorID)
	}
	return fmt.Errorf("%w: %s is held (%s); resume it before scheduling again", ErrRoomHeld, scope, hold.Reason)
}

// attention appends a non-waking room notice. TargetID is empty so projection
// renders it as an informational message instead of a manager wake-up.
func attention(a *taskcore.Snapshot, t *taskcore.Task, summary string) {
	a.Events = append(a.Events, taskcore.TaskEvent{Type: EventAttention, TaskID: t.ID, ActorID: "system", Summary: summary, Attempt: t.Attempt, CreatedAt: time.Now().UTC()})
}

// recordAttention persists an attention notice for a room task, if the task
// exists. It never wakes the manager.
func (s *Service) recordAttention(room, id, summary string) error {
	rootID := id
	if rootID == "" {
		for _, t := range s.List(room) {
			if t.ParentID == "" && !Terminal(t.Status) {
				rootID = t.ID
				break
			}
		}
	}
	if rootID == "" {
		return nil
	}
	return s.change(room, rootID, func(_ Roster, a *taskcore.Snapshot, _ func() (string, error)) error {
		t := &a.Root
		if id != "" {
			t = child(a, id)
			if t == nil {
				return nil
			}
		}
		attention(a, t, summary)
		return nil
	})
}
