package execution

import (
	"context"
	"strings"
	"testing"

	"csgclaw/internal/agentengine"
	"csgclaw/internal/agentengine/contract"
	"csgclaw/internal/channel"
)

func TestAdapterForwardsSteerBufferToTheRuntime(t *testing.T) {
	engine := &fakeEngine{}
	var got contract.TurnInputUpdates
	engine.run = func(ctx context.Context, _ agentengine.TurnRequest, _ agentengine.EventSink) agentengine.TurnResult {
		got = contract.TurnInputUpdatesFromContext(ctx)
		return agentengine.TurnResult{Status: agentengine.TurnSucceeded, Output: "answer"}
	}
	adapter, err := New(engine, &fakeRenderer{}, WithTurnIDGenerator(func() (agentengine.TurnID, error) {
		return "turn-steer", nil
	}))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	buffer := contract.NewSteerBuffer()
	buffer.Push("also include the budget table")
	ctx := contract.WithSteerBuffer(context.Background(), buffer)
	if _, err := adapter.Run(ctx, channel.Binding{ID: "binding:manager", ParticipantID: "manager", AgentID: "u-manager"}, channel.Event{
		Channel:   string(channel.ChannelCSGClaw),
		MessageID: "message-1",
		RoomID:    "room-1",
		Text:      "please inspect this",
	}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got.Ready == nil || got.Latest == nil {
		t.Fatalf("runtime received no mid-turn input channel: %+v", got)
	}
	if _, text := got.Latest(0); !strings.Contains(text, "budget table") {
		t.Fatalf("runtime text = %q", text)
	}
}

func TestAdapterLeavesContextAloneWithoutASteerBuffer(t *testing.T) {
	engine := &fakeEngine{}
	var got contract.TurnInputUpdates
	engine.run = func(ctx context.Context, _ agentengine.TurnRequest, _ agentengine.EventSink) agentengine.TurnResult {
		got = contract.TurnInputUpdatesFromContext(ctx)
		return agentengine.TurnResult{Status: agentengine.TurnSucceeded, Output: "answer"}
	}
	adapter, err := New(engine, &fakeRenderer{}, WithTurnIDGenerator(func() (agentengine.TurnID, error) {
		return "turn-plain", nil
	}))
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	if _, err := adapter.Run(context.Background(), channel.Binding{ID: "binding:manager", ParticipantID: "manager", AgentID: "u-manager"}, channel.Event{
		Channel:   string(channel.ChannelCSGClaw),
		MessageID: "message-2",
		RoomID:    "room-1",
		Text:      "hello",
	}); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if got.Ready != nil {
		t.Fatalf("unexpected mid-turn channel: %+v", got)
	}
}
