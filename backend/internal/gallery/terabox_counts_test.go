package gallery

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTeraCountFilesIncludesNestedFolders(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var list []map[string]any
		switch r.URL.Query().Get("dir") {
		case "/Album":
			list = []map[string]any{{"fs_id": 1, "server_filename": "one.jpg", "path": "/Album/one.jpg", "isdir": 0}, {"fs_id": 2, "server_filename": "Disc", "path": "/Album/Disc", "isdir": 1}}
		case "/Album/Disc":
			list = []map[string]any{{"fs_id": 3, "server_filename": "two.jpg", "path": "/Album/Disc/two.jpg", "isdir": 0}, {"fs_id": 4, "server_filename": "Empty", "path": "/Album/Disc/Empty", "isdir": 1}}
		case "/Album/Disc/Empty":
			list = []map[string]any{}
		default:
			t.Errorf("unexpected directory %q", r.URL.Query().Get("dir"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"errno": 0, "list": list, "has_more": false})
	}))
	defer server.Close()
	client := teraClient{baseURL: server.URL, client: server.Client()}
	count, err := client.countFiles(context.Background(), teraSession{Cookie: "ndus=test"}, "/Album")
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("file count = %d, want 2", count)
	}
}
