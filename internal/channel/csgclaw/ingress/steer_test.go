package ingress

import (
	"context"
	"strings"
	"testing"

	"csgclaw/internal/agentengine"
	"csgclaw/internal/agentengine/contract"
	"csgclaw/internal/channel"
)

func steerWorker(t *testing.T) (*Worker, activeEvent) {
	t.Helper()
	w := testBufferedWorker()
	w.active = make(map[agentengine.ConversationKey]map[string]activeEvent)
	item, accepted, err := w.acceptAndEnqueue(channel.Event{RoomID: "r", MessageID: "start", Text: "start the task", Sender: &channel.ActorRef{ID: "human-1", DisplayName: "Alice"}})
	if err != nil || !accepted {
		t.Fatalf("start: accepted=%t err=%v", accepted, err)
	}
	w.beginProcessing(item.dedupeKey)
	turn := activeEvent{cancel: func() {}, steer: &steerState{buffer: contract.NewSteerBuffer()}}
	if !w.setActive(item, turn) {
		t.Fatal("could not register the running turn")
	}
	<-w.queue // the running turn is no longer queued
	return w, turn
}

func TestSteerDeliversFollowUpIntoTheRunningTurn(t *testing.T) {
	w, turn := steerWorker(t)
	followUp := channel.Event{RoomID: "r", MessageID: "follow-up", Text: "also include the budget table", Sender: &channel.ActorRef{ID: "human-1", DisplayName: "Alice"}}
	if !w.steerActive(followUp) {
		t.Fatal("follow-up was not steered")
	}
	if len(w.queue) != 0 {
		t.Fatalf("steered message started a second turn: queue=%d", len(w.queue))
	}
	through, text := turn.steer.buffer.Latest(0)
	if through == 0 || !strings.Contains(text, "budget table") || !strings.Contains(text, "Alice") {
		t.Fatalf("buffered text = %q", text)
	}
	turn.steer.buffer.Updates().Ack(through)
	w.requeueSteered(turn)
	if len(w.queue) != 0 {
		t.Fatal("acknowledged follow-up was requeued")
	}
}

func TestUnacknowledgedFollowUpBecomesItsOwnTurn(t *testing.T) {
	w, turn := steerWorker(t)
	followUp := channel.Event{RoomID: "r", MessageID: "follow-up", Text: "also include the budget table", Sender: &channel.ActorRef{ID: "human-1"}}
	if !w.steerActive(followUp) {
		t.Fatal("follow-up was not steered")
	}
	w.requeueSteered(turn)
	if len(w.queue) != 1 {
		t.Fatalf("queue=%d, want the fallback turn", len(w.queue))
	}
	if queued := <-w.queue; queued.event.MessageID != "follow-up" {
		t.Fatalf("requeued %q", queued.event.MessageID)
	}
}

func TestSteerSkipsBotsAttachmentsTasksAndOtherConversations(t *testing.T) {
	w, _ := steerWorker(t)
	cases := []channel.Event{
		{RoomID: "r", MessageID: "bot", Text: "worker update", Sender: &channel.ActorRef{ID: "worker-1", Role: "worker", IsBot: true}},
		{RoomID: "r", MessageID: "file", Text: "see attached", Sender: &channel.ActorRef{ID: "human-1"}, Attachments: []channel.MessageAttachment{{ID: "a"}}},
		{RoomID: "r", MessageID: "task", Text: "task instruction", Sender: &channel.ActorRef{ID: "human-1"}, TaskID: "task-1"},
		{RoomID: "other", MessageID: "elsewhere", Text: "another room", Sender: &channel.ActorRef{ID: "human-1"}},
		{RoomID: "r", MessageID: "notice", Text: "notice", Sender: &channel.ActorRef{ID: "human-1"}, NotificationOnly: true},
	}
	for _, event := range cases {
		if w.steerActive(event) {
			t.Fatalf("event %q was steered", event.MessageID)
		}
	}
	if len(w.queue) != 0 {
		t.Fatalf("skipped events leaked into the queue: %d", len(w.queue))
	}
}

func TestSteerAttachesToTheTurnContext(t *testing.T) {
	w, turn := steerWorker(t)
	ctx := contract.WithSteerBuffer(context.Background(), turn.steer.buffer)
	if got := contract.SteerBufferFromContext(ctx); got != turn.steer.buffer {
		t.Fatal("steer buffer not attached")
	}
	if w.binding.AgentID == "" {
		t.Fatal("worker binding missing")
	}
}
