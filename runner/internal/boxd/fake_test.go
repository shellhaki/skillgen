package boxd

import (
	"context"
	"testing"
	"time"
)

func TestFakeLifecycle(t *testing.T) {
	f, err := NewFake()
	if err != nil {
		t.Fatal(err)
	}
	defer f.Cleanup()
	ctx := context.Background()
	sb, err := f.Create(ctx, "m1", map[string]string{"job": "j1"})
	if err != nil {
		t.Fatal(err)
	}
	if err := f.WriteFile(ctx, sb, "/home/boxd/job/a.txt", []byte("hello"), ""); err != nil {
		t.Fatal(err)
	}
	got, err := f.ReadFile(ctx, sb, "/home/boxd/job/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "hello" {
		t.Fatalf("read = %q", got)
	}
	if _, err := f.Exec(ctx, sb, "mkdir -p /home/boxd/job/sub", nil, time.Second); err != nil {
		t.Fatal(err)
	}
	if !f.Exists("m1") {
		t.Fatal("machine should exist before destroy")
	}
	if err := f.Destroy(ctx, sb); err != nil {
		t.Fatal(err)
	}
	if f.Exists("m1") {
		t.Fatal("machine should be gone after destroy")
	}
	if f.Destroyed["m1"] != 1 {
		t.Fatalf("destroy count = %d", f.Destroyed["m1"])
	}
}

func TestFakeForcedFailure(t *testing.T) {
	f, err := NewFake()
	if err != nil {
		t.Fatal(err)
	}
	defer f.Cleanup()
	f.FailOn = "boom"
	ctx := context.Background()
	sb, err := f.Create(ctx, "m1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Exec(ctx, sb, "run boom now", nil, time.Second); err == nil {
		t.Fatal("expected forced exec failure")
	}
}
