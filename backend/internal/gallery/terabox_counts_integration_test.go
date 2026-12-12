package gallery

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestTeraRecountPublishesCachedFolderCounts(t *testing.T) {
	store := teraTestStore(t)
	ctx := context.Background()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var entries []map[string]any
		switch r.URL.Query().Get("dir") {
		case "/":
			entries = []map[string]any{{"fs_id": 1, "server_filename": "Album", "path": "/Album", "isdir": 1}}
		case "/Album":
			entries = []map[string]any{{"fs_id": 2, "server_filename": "a.jpg", "path": "/Album/a.jpg", "isdir": 0}, {"fs_id": 3, "server_filename": "b.jpg", "path": "/Album/b.jpg", "isdir": 0}}
		default:
			t.Errorf("unexpected directory %q", r.URL.Query().Get("dir"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"errno": 0, "list": entries, "has_more": false})
	}))
	defer server.Close()
	const key = "test-tera-key"
	if err := store.saveTeraAccount(ctx, key, teraAccount{ID: 1, Label: "Test", Root: "/"}, teraSession{Cookie: "ndus=test"}); err != nil {
		t.Fatal(err)
	}
	service := &teraService{store: store, key: key, provider: teraClient{baseURL: server.URL, client: server.Client()}, now: time.Now}
	before, err := service.names(ctx, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Entries) != 1 || before.Entries[0].FileCount != nil {
		t.Fatalf("expected an uncached folder, got %+v", before.Entries)
	}
	if _, err = service.startFolderRecount(ctx, 1); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		status, statusErr := service.folderScanStatus(ctx, 1)
		if statusErr != nil {
			t.Fatal(statusErr)
		}
		if status.Status == "completed" {
			break
		}
		if status.Status == "failed" {
			t.Fatal(status.Error)
		}
		if time.Now().After(deadline) {
			t.Fatal("re-count did not complete")
		}
		time.Sleep(20 * time.Millisecond)
	}
	after, err := service.names(ctx, 1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Entries) != 1 || after.Entries[0].FileCount == nil || *after.Entries[0].FileCount != 2 {
		t.Fatalf("cached count not published: %+v", after.Entries)
	}
}
