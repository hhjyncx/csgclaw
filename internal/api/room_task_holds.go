package api

import (
	"csgclaw/internal/roomtask"
	"csgclaw/internal/taskcore"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

// roomHoldResponse is the payload returned by the hold endpoints.
type roomHoldResponse struct {
	RoomID string         `json:"room_id"`
	Hold   *taskcore.Hold `json:"hold"`
}

// requireHumanRoomCaller limits hold/resume to humans. Agents always identify
// themselves through X-CSGClaw-Caller-Agent, so a manager cannot release its own
// human hold.
func (h *Handler) requireHumanRoomCaller(w http.ResponseWriter, r *http.Request) bool {
	if !h.requireRoomTasks(w, r) {
		return false
	}
	if caller := strings.TrimSpace(r.Header.Get("X-CSGClaw-Caller-Agent")); caller != "" {
		http.Error(w, "only a human can hold or resume room tasks", http.StatusForbidden)
		return false
	}
	return true
}

func requireHoldReason(w http.ResponseWriter, reason string) (string, bool) {
	switch reason {
	case "", roomtask.HoldReasonPaused, roomtask.HoldReasonStopped:
		if reason == "" {
			return roomtask.HoldReasonPaused, true
		}
		return reason, true
	default:
		http.Error(w, "reason must be paused or stopped", http.StatusBadRequest)
		return "", false
	}
}

func holdActor(actorID string) string {
	if actorID = strings.TrimSpace(actorID); actorID != "" {
		return actorID
	}
	return "human"
}

// writeRoomHeld answers with the documented 409 room_paused envelope.
func writeRoomHeld(w http.ResponseWriter, hold taskcore.Hold) {
	msg := "room tasks are held (" + hold.Reason + ")"
	if !hold.At.IsZero() {
		msg += " since " + hold.At.UTC().Format(time.RFC3339)
	}
	msg += "; resume the room before continuing"
	writeCodedAPIError(w, http.StatusConflict, "room_paused", msg)
}

func roomTaskHeldError(w http.ResponseWriter, err error) bool {
	var maybe *roomtask.DeliveryError
	if errors.As(err, &maybe) {
		return false
	}
	if errors.Is(err, roomtask.ErrRoomHeld) {
		writeCodedAPIError(w, http.StatusConflict, "room_paused", err.Error())
		return true
	}
	return false
}

func (h *Handler) handleGetRoomTasksHold(w http.ResponseWriter, r *http.Request) {
	if !h.requireRoomTasks(w, r) {
		return
	}
	room := pathValue(r, "id")
	han := roomHoldResponse{RoomID: room}
	if hold, ok := h.roomTaskSvc.HoldInfo(room); ok {
		han.Hold = &hold
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, han)
}

func (h *Handler) handleHoldRoomTasks(w http.ResponseWriter, r *http.Request) {
	if !h.requireHumanRoomCaller(w, r) {
		return
	}
	var req struct {
		Reason  string `json:"reason"`
		ActorID string `json:"acted_by"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	reason, ok := requireHoldReason(w, strings.TrimSpace(req.Reason))
	if !ok {
		return
	}
	room := pathValue(r, "id")
	if err := h.roomTaskSvc.HoldRoom(room, reason, holdActor(req.ActorID)); err != nil {
		roomTaskError(w, err)
		return
	}
	han := roomHoldResponse{RoomID: room}
	if hold, ok := h.roomTaskSvc.HoldInfo(room); ok {
		han.Hold = &hold
	}
	writeJSON(w, http.StatusOK, han)
}

func (h *Handler) handleHoldRoomTask(w http.ResponseWriter, r *http.Request) {
	if !h.requireHumanRoomCaller(w, r) {
		return
	}
	var req struct {
		Reason  string `json:"reason"`
		ActorID string `json:"acted_by"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	reason, ok := requireHoldReason(w, strings.TrimSpace(req.Reason))
	if !ok {
		return
	}
	room, id := pathValue(r, "id"), pathValue(r, "task_id")
	if _, found := h.roomTaskSvc.Get(room, id); !found {
		http.NotFound(w, r)
		return
	}
	if err := h.roomTaskSvc.HoldTask(room, id, reason, holdActor(req.ActorID)); err != nil {
		roomTaskError(w, err)
		return
	}
	hold, _ := h.roomTaskSvc.HoldInfo(room)
	writeJSON(w, http.StatusOK, roomHoldResponse{RoomID: room, Hold: &hold})
}

func (h *Handler) handleResumeRoomTasks(w http.ResponseWriter, r *http.Request) {
	if !h.requireHumanRoomCaller(w, r) {
		return
	}
	var req struct {
		ActorID string `json:"acted_by"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	room := pathValue(r, "id")
	if err := h.roomTaskSvc.ResumeRoom(room, holdActor(req.ActorID)); err != nil {
		roomTaskError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, roomHoldResponse{RoomID: room})
}

func (h *Handler) handleResumeRoomTask(w http.ResponseWriter, r *http.Request) {
	if !h.requireHumanRoomCaller(w, r) {
		return
	}
	var req struct {
		ActorID string `json:"acted_by"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	room, id := pathValue(r, "id"), pathValue(r, "task_id")
	task, err := h.roomTaskSvc.ResumeTask(room, id, holdActor(req.ActorID))
	if err != nil {
		if roomTaskHeldError(w, err) {
			return
		}
		roomTaskError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, h.apiRoomTask(task))
}

// holdNoticeSeconds documents the freshness contract for the hold endpoint: the
// UI polls it alongside the task list and renders a resume banner when set.
const holdNoticeSeconds = int(5 * time.Second)
