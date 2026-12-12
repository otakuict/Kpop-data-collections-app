package gallery

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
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

func TestTeraCountFilesPaginatesBeyondTenThousandFiles(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page, err := strconv.Atoi(r.URL.Query().Get("page"))
		if err != nil || r.URL.Query().Get("dir") != "/Large" || page < 1 || page > 104 {
			t.Errorf("unexpected request %s", r.URL.String())
			return
		}
		limit := 100
		if page == 104 {
			limit = 42
		}
		list := make([]teraFile, 0, limit)
		for i := 0; i < limit; i++ {
			id := int64((page-1)*100 + i + 1)
			name := strconv.FormatInt(id, 10) + ".jpg"
			list = append(list, teraFile{ID: id, Name: name, Path: "/Large/" + name})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"errno": 0, "has_more": page < 104, "list": list})
	}))
	defer server.Close()
	client := teraClient{baseURL: server.URL, client: server.Client()}
	count, err := client.countFiles(context.Background(), teraSession{Cookie: "ndus=test"}, "/Large")
	if err != nil || count != 10342 {
		t.Fatalf("file count = %d, err = %v; want 10342", count, err)
	}
}
