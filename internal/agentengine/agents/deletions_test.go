package agents

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"csgclaw/internal/config"
	"csgclaw/internal/sandbox"
)

func TestDeletionJournalPersistsRecords(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "agents.json")

	journal := openDeletionJournal(statePath)
	if err := journal.load(); err != nil {
		t.Fatalf("load() error = %v", err)
	}
	now := time.Now().UTC()
	if err := journal.put(deletionRecord{AgentID: "agent-a", ActorID: "human", RequestedAt: now}); err != nil {
		t.Fatalf("put(agent-a) error = %v", err)
	}
	if err := journal.put(deletionRecord{AgentID: "agent-b", RequestedAt: now.Add(time.Second)}); err != nil {
		t.Fatalf("put(agent-b) error = %v", err)
	}

	reloaded := openDeletionJournal(statePath)
	if err := reloaded.load(); err != nil {
		t.Fatalf("reload() error = %v", err)
	}
	records := reloaded.list()
	if len(records) != 2 || records[0].AgentID != "agent-a" || records[1].AgentID != "agent-b" {
		t.Fatalf("list() = %+v, want agent-a then agent-b", records)
	}

	if err := reloaded.remove("agent-a"); err != nil {
		t.Fatalf("remove(agent-a) error = %v", err)
	}
	again := openDeletionJournal(statePath)
	if err := again.load(); err != nil {
		t.Fatalf("reload after remove error = %v", err)
	}
	if records := again.list(); len(records) != 1 || records[0].AgentID != "agent-b" {
		t.Fatalf("list() after remove = %+v, want only agent-b", records)
	}

	if err := again.remove("agent-b"); err != nil {
		t.Fatalf("remove(agent-b) error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, deletionJournalFile)); !os.IsNotExist(err) {
		t.Fatalf("journal file stat error = %v, want not exist", err)
	}
}

func TestDeleteRecordClearsDeletionRecord(t *testing.T) {
	SetTestHooks(func(_ *Controller, _ string) (sandbox.Runtime, error) { return &fakeRuntime{}, nil }, nil)
	defer ResetTestHooks()

	dir := t.TempDir()
	statePath := filepath.Join(dir, "agents.json")
	svc, err := NewController(config.ModelConfig{}, config.ServerConfig{}, "manager-image:test", statePath)
	if err != nil {
		t.Fatalf("NewController() error = %v", err)
	}
	svc.agents["u-alice"] = Agent{ID: "u-alice", Name: "alice", Role: RoleWorker, Status: "running", RuntimeKind: RuntimeKindCodex}
	if err := svc.saveLocked(); err != nil {
		t.Fatalf("saveLocked() error = %v", err)
	}
	if err := svc.BeginDeletion(context.Background(), "u-alice", "human"); err != nil {
		t.Fatalf("BeginDeletion() error = %v", err)
	}
	if err := svc.DeleteRecord(context.Background(), "u-alice"); err != nil {
		t.Fatalf("DeleteRecord() error = %v", err)
	}
	if pending := svc.PendingDeletions(); len(pending) != 0 {
		t.Fatalf("PendingDeletions() = %v, want none", pending)
	}
	if _, err := os.Stat(filepath.Join(dir, deletionJournalFile)); !os.IsNotExist(err) {
		t.Fatalf("journal file stat error = %v, want not exist", err)
	}
}

func TestControllerReconcilesInterruptedDeletion(t *testing.T) {
	SetTestHooks(func(_ *Controller, _ string) (sandbox.Runtime, error) { return &fakeRuntime{}, nil }, nil)
	defer ResetTestHooks()

	dir := t.TempDir()
	statePath := filepath.Join(dir, "agents.json")
	svc, err := NewController(config.ModelConfig{}, config.ServerConfig{}, "manager-image:test", statePath)
	if err != nil {
		t.Fatalf("NewController() error = %v", err)
	}
	svc.agents["u-alice"] = Agent{ID: "u-alice", Name: "alice", Role: RoleWorker, Status: "running", RuntimeKind: RuntimeKindCodex}
	if err := svc.saveLocked(); err != nil {
		t.Fatalf("saveLocked() error = %v", err)
	}
	if err := svc.BeginDeletion(context.Background(), "u-alice", "human"); err != nil {
		t.Fatalf("BeginDeletion() error = %v", err)
	}

	restarted, err := NewController(config.ModelConfig{}, config.ServerConfig{}, "manager-image:test", statePath)
	if err != nil {
		t.Fatalf("restart NewController() error = %v", err)
	}
	if _, ok := restarted.Agent("u-alice"); ok {
		t.Fatal("Agent() ok = true after restart, want deletion to finish")
	}
	if pending := restarted.PendingDeletions(); len(pending) != 0 {
		t.Fatalf("PendingDeletions() = %v, want none after reconcile", pending)
	}
	if _, err := os.Stat(filepath.Join(dir, deletionJournalFile)); !os.IsNotExist(err) {
		t.Fatalf("journal file stat error = %v, want not exist", err)
	}
}

func TestControllerReconcileDropsUnknownAgent(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "agents.json")
	svc, err := NewController(config.ModelConfig{}, config.ServerConfig{}, "manager-image:test", statePath)
	if err != nil {
		t.Fatalf("NewController() error = %v", err)
	}
	svc.agents["u-keep"] = Agent{ID: "u-keep", Name: "keep", Role: RoleWorker, Status: "running", RuntimeKind: RuntimeKindCodex}
	if err := svc.saveLocked(); err != nil {
		t.Fatalf("saveLocked() error = %v", err)
	}
	if err := svc.BeginDeletion(context.Background(), "agent-gone", "human"); err != nil {
		t.Fatalf("BeginDeletion() error = %v", err)
	}

	restarted, err := NewController(config.ModelConfig{}, config.ServerConfig{}, "manager-image:test", statePath)
	if err != nil {
		t.Fatalf("restart NewController() error = %v", err)
	}
	if _, ok := restarted.Agent("u-keep"); !ok {
		t.Fatal("Agent(u-keep) ok = false, want kept")
	}
	if pending := restarted.PendingDeletions(); len(pending) != 0 {
		t.Fatalf("PendingDeletions() = %v, want none", pending)
	}
}

func TestDeleteRecordRestoresAgentWhenStateWriteFails(t *testing.T) {
	SetTestHooks(func(_ *Controller, _ string) (sandbox.Runtime, error) { return &fakeRuntime{}, nil }, nil)
	defer ResetTestHooks()

	dir := t.TempDir()
	blocked := filepath.Join(dir, "blocked")
	if err := os.WriteFile(blocked, []byte("not a directory"), 0o600); err != nil {
		t.Fatalf("WriteFile(blocked) error = %v", err)
	}
	svc, err := NewController(config.ModelConfig{}, config.ServerConfig{}, "manager-image:test", filepath.Join(dir, "state.json"))
	if err != nil {
		t.Fatalf("NewController() error = %v", err)
	}
	svc.state = filepath.Join(blocked, "agents.json")
	svc.agents["u-alice"] = Agent{ID: "u-alice", Name: "alice", Role: RoleWorker, Status: "running", RuntimeKind: RuntimeKindCodex}

	if err := svc.DeleteRecord(context.Background(), "u-alice"); err == nil {
		t.Fatal("DeleteRecord() error = nil, want persistence failure")
	}
	if _, ok := svc.Agent("u-alice"); !ok {
		t.Fatal("Agent() ok = false after failed delete, want record restored")
	}
}

func TestDeletionOutcomeKeepsIntentWhenHomeRemains(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "agents.json")
	svc, err := NewController(config.ModelConfig{}, config.ServerConfig{}, "manager-image:test", statePath)
	if err != nil {
		t.Fatalf("NewController() error = %v", err)
	}
	if err := svc.BeginDeletion(context.Background(), "u-alice", "human"); err != nil {
		t.Fatalf("BeginDeletion() error = %v", err)
	}
	home, err := svc.agentHomeDir("u-alice")
	if err != nil {
		t.Fatalf("agentHomeDir() error = %v", err)
	}
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatalf("create leftover home: %v", err)
	}
	svc.recordDeletionOutcome(context.Background(), "u-alice", home)
	if pending := svc.PendingDeletions(); len(pending) != 1 || pending[0] != "u-alice" {
		t.Fatalf("PendingDeletions() = %v, want u-alice kept for retry", pending)
	}

	if err := os.RemoveAll(home); err != nil {
		t.Fatalf("remove home: %v", err)
	}
	svc.recordDeletionOutcome(context.Background(), "u-alice", home)
	if pending := svc.PendingDeletions(); len(pending) != 0 {
		t.Fatalf("PendingDeletions() = %v, want cleared once home is gone", pending)
	}
}
