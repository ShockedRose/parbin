package cache

import (
	"context"
	"testing"
	"time"
)

func TestMemorySetGet(t *testing.T) {
	ctx := context.Background()
	memory := NewMemory()

	if err := memory.Set(ctx, "events:upcoming", []byte("payload"), time.Minute); err != nil {
		t.Fatalf("set: %v", err)
	}

	value, found, err := memory.Get(ctx, "events:upcoming")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if !found {
		t.Fatal("expected cache hit")
	}
	if string(value) != "payload" {
		t.Fatalf("unexpected value %q", value)
	}
}

func TestMemoryGetMiss(t *testing.T) {
	ctx := context.Background()
	memory := NewMemory()

	value, found, err := memory.Get(ctx, "missing")
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if found || value != nil {
		t.Fatalf("expected a miss, got found=%v value=%q", found, value)
	}
}

func TestMemoryExpiresEntries(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, time.December, 12, 10, 0, 0, 0, time.UTC)
	memory := NewMemory()
	memory.now = func() time.Time { return now }

	if err := memory.Set(ctx, "events:upcoming", []byte("payload"), time.Hour); err != nil {
		t.Fatalf("set: %v", err)
	}

	now = now.Add(59 * time.Minute)
	if _, found, err := memory.Get(ctx, "events:upcoming"); err != nil || !found {
		t.Fatalf("expected hit before expiry, found=%v err=%v", found, err)
	}

	now = now.Add(time.Minute)
	if _, found, err := memory.Get(ctx, "events:upcoming"); err != nil || found {
		t.Fatalf("expected miss at expiry, found=%v err=%v", found, err)
	}
}

func TestMemoryDelete(t *testing.T) {
	ctx := context.Background()
	memory := NewMemory()

	if err := memory.Set(ctx, "events:upcoming", []byte("upcoming"), 0); err != nil {
		t.Fatalf("set upcoming: %v", err)
	}
	if err := memory.Set(ctx, "events:past", []byte("past"), 0); err != nil {
		t.Fatalf("set past: %v", err)
	}

	if err := memory.Delete(ctx, "events:upcoming"); err != nil {
		t.Fatalf("delete: %v", err)
	}

	if _, found, _ := memory.Get(ctx, "events:upcoming"); found {
		t.Fatal("expected deleted key to miss")
	}
	if _, found, _ := memory.Get(ctx, "events:past"); !found {
		t.Fatal("expected other key to remain")
	}
}

func TestMemoryDeletePrefix(t *testing.T) {
	ctx := context.Background()
	memory := NewMemory()

	for _, key := range []string{"events:upcoming", "events:event:1", "tags"} {
		if err := memory.Set(ctx, key, []byte(key), 0); err != nil {
			t.Fatalf("set %s: %v", key, err)
		}
	}

	if err := memory.DeletePrefix(ctx, "events:"); err != nil {
		t.Fatalf("delete prefix: %v", err)
	}

	for _, key := range []string{"events:upcoming", "events:event:1"} {
		if _, found, _ := memory.Get(ctx, key); found {
			t.Fatalf("expected %s to be removed", key)
		}
	}
	if _, found, _ := memory.Get(ctx, "tags"); !found {
		t.Fatal("expected unrelated key to remain")
	}
}

func TestMemoryReturnsCopies(t *testing.T) {
	ctx := context.Background()
	memory := NewMemory()

	value := []byte("payload")
	if err := memory.Set(ctx, "key", value, 0); err != nil {
		t.Fatalf("set: %v", err)
	}
	value[0] = 'X'

	got, found, err := memory.Get(ctx, "key")
	if err != nil || !found {
		t.Fatalf("get: found=%v err=%v", found, err)
	}
	if string(got) != "payload" {
		t.Fatalf("set mutated cached value: %q", got)
	}

	got[0] = 'X'
	again, _, _ := memory.Get(ctx, "key")
	if string(again) != "payload" {
		t.Fatalf("get exposed cached value: %q", again)
	}
}
