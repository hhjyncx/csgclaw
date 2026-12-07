package contract

import (
	"strings"
	"testing"
)

func TestSteerBufferJoinsAndAcknowledgesInOrder(t *testing.T) {
	buffer := NewSteerBuffer()
	if _, text := buffer.Latest(0); text != "" {
		t.Fatalf("empty buffer returned %q", text)
	}
	first := buffer.Push("first")
	second := buffer.Push("second")
	if first == 0 || second <= first {
		t.Fatalf("unexpected sequence %d then %d", first, second)
	}
	if _, text := buffer.Latest(0); !strings.Contains(text, "first") || !strings.Contains(text, "second") {
		t.Fatalf("combined text = %q", text)
	}
	through, text := buffer.Latest(first)
	if through != second || strings.Contains(text, "first") || text != "second" {
		t.Fatalf("incremental text = %q through %d", text, through)
	}
	buffer.Updates().Ack(second)
	if buffer.Acked() != second {
		t.Fatalf("acked = %d", buffer.Acked())
	}
	buffer.Updates().Ack(first)
	if buffer.Acked() != second {
		t.Fatalf("ack regressed to %d", buffer.Acked())
	}
}

func TestSteerBufferIgnoresEmptyText(t *testing.T) {
	buffer := NewSteerBuffer()
	if seq := buffer.Push("   "); seq != 0 {
		t.Fatalf("empty push assigned %d", seq)
	}
	if buffer.Acked() != 0 {
		t.Fatal("empty push changed the buffer")
	}
}
