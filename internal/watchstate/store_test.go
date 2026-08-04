package watchstate

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestOpenCreatesPrivateDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "default.db")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("database mode = %04o, want 0600", got)
	}
	if info.IsDir() || !info.Mode().IsRegular() {
		t.Fatalf("database is not a regular file: %v", info.Mode())
	}
}

func TestBaselineAndSnapshotRoundTrip(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	initialized, err := store.Initialized(ctx)
	if err != nil {
		t.Fatalf("Initialized before baseline: %v", err)
	}
	if initialized {
		t.Fatal("new store is initialized")
	}

	channels := []ChannelState{{ChannelID: "C1", LatestTS: "1700000002.000002"}}
	threads := []ThreadState{{
		ChannelID:   "C1",
		RootTS:      "1700000001.000001",
		ReplyCount:  2,
		LatestReply: "1700000002.000002",
	}}
	if err := store.SaveSnapshot(ctx, channels, threads, true); err != nil {
		t.Fatalf("SaveSnapshot baseline: %v", err)
	}

	initialized, err = store.Initialized(ctx)
	if err != nil || !initialized {
		t.Fatalf("Initialized after baseline = %v, %v", initialized, err)
	}
	channel, ok, err := store.Channel(ctx, "C1")
	if err != nil || !ok || channel != channels[0] {
		t.Fatalf("Channel = %#v, %v, %v", channel, ok, err)
	}
	thread, ok, err := store.Thread(ctx, "C1", "1700000001.000001")
	if err != nil || !ok || thread != threads[0] {
		t.Fatalf("Thread = %#v, %v, %v", thread, ok, err)
	}

	channels[0].LatestTS = "1700000004.000004"
	threads[0].ReplyCount = 3
	threads[0].LatestReply = "1700000004.000004"
	if err := store.SaveSnapshot(ctx, channels, threads, false); err != nil {
		t.Fatalf("SaveSnapshot update: %v", err)
	}
	channel, _, _ = store.Channel(ctx, "C1")
	thread, _, _ = store.Thread(ctx, "C1", "1700000001.000001")
	if channel != channels[0] || thread != threads[0] {
		t.Fatalf("updated state = %#v / %#v", channel, thread)
	}
}

func TestDeliveredIsRecordedOnlyWhenMarkedAndCanBePruned(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t)

	delivered, err := store.Delivered(ctx, "C1", "1700000001.000001")
	if err != nil || delivered {
		t.Fatalf("Delivered before mark = %v, %v", delivered, err)
	}
	if err := store.MarkDelivered(ctx, "C1", "1700000001.000001"); err != nil {
		t.Fatalf("MarkDelivered: %v", err)
	}
	if err := store.MarkDelivered(ctx, "C1", "1700000001.000001"); err != nil {
		t.Fatalf("MarkDelivered idempotent: %v", err)
	}
	delivered, err = store.Delivered(ctx, "C1", "1700000001.000001")
	if err != nil || !delivered {
		t.Fatalf("Delivered after mark = %v, %v", delivered, err)
	}
	if err := store.MarkDelivered(ctx, "C1", "1700000003.000003"); err != nil {
		t.Fatalf("MarkDelivered newer: %v", err)
	}
	if err := store.PruneDelivered(ctx, "1700000002.000002"); err != nil {
		t.Fatalf("PruneDelivered: %v", err)
	}
	old, err := store.Delivered(ctx, "C1", "1700000001.000001")
	if err != nil || old {
		t.Fatalf("old delivered row remains = %v, %v", old, err)
	}
	newer, err := store.Delivered(ctx, "C1", "1700000003.000003")
	if err != nil || !newer {
		t.Fatalf("newer delivered row missing = %v, %v", newer, err)
	}
}

func TestOpenRejectsUnsafeExistingPath(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(string) error
	}{
		{name: "permissive", setup: func(path string) error { return os.WriteFile(path, nil, 0o644) }},
		{name: "directory", setup: func(path string) error { return os.Mkdir(path, 0o700) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "state")
			if err := tc.setup(path); err != nil {
				t.Fatalf("setup: %v", err)
			}
			if store, err := Open(path); err == nil {
				_ = store.Close()
				t.Fatal("Open succeeded for unsafe path")
			}
		})
	}
}

func openTestStore(t *testing.T) *Store {
	t.Helper()
	store, err := Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return store
}
