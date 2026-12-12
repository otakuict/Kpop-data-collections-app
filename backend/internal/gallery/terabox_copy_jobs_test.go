package gallery

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTeraCopyScansNestedFoldersAndTransfersTwenty(t *testing.T) {
	var transferIDs []int64
	created := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/list":
			var items []map[string]any
			switch r.URL.Query().Get("dir") {
			case "/Root/Album":
				items = append(items, map[string]any{"fs_id": 1, "server_filename": "Disc 1", "path": "/Root/Album/Disc 1", "isdir": 1})
				for i := 0; i < 21; i++ {
					items = append(items, map[string]any{"fs_id": i + 10, "server_filename": fmt.Sprintf("%02d.jpg", i), "path": fmt.Sprintf("/Root/Album/%02d.jpg", i), "isdir": 0})
				}
			case "/Root/Album/Disc 1":
				items = []map[string]any{{"fs_id": 99, "server_filename": "inside.jpg", "path": "/Root/Album/Disc 1/inside.jpg", "isdir": 0}}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"errno": 0, "list": items, "has_more": false})
		case "/share/transfer":
			if err := r.ParseForm(); err != nil {
				t.Error(err)
			}
			if r.Form.Get("path") != "/Destination" {
				t.Errorf("destination = %q", r.Form.Get("path"))
			}
			if err := json.Unmarshal([]byte(r.Form.Get("fsidlist")), &transferIDs); err != nil {
				t.Error(err)
			}
			_, _ = w.Write([]byte(`{"errno":0}`))
		case "/api/create":
			if r.URL.RawQuery != "a=commit" {
				t.Errorf("create query = %q", r.URL.RawQuery)
			}
			if err := r.ParseForm(); err != nil {
				t.Error(err)
			}
			if r.Form.Get("path") != "/Destination/New" || r.Form.Get("isdir") != "1" || r.Form.Get("block_list") != "[]" {
				t.Errorf("create form = %v", r.Form)
			}
			created = true
			_, _ = w.Write([]byte(`{"errno":0}`))
		default:
			t.Errorf("unexpected API path %s", r.URL.Path)
			http.Error(w, "unexpected", 404)
		}
	}))
	defer server.Close()
	client := teraClient{baseURL: server.URL, client: server.Client()}
	items, err := (&teraService{provider: client}).scanCopyFolder(context.Background(), teraSession{Cookie: "ndus=test"}, "/Root/Album")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 23 {
		t.Fatalf("unexpected manifest: %d items", len(items))
	}
	foundDir := false
	for _, item := range items {
		if item.Path == "Disc 1" && item.Dir {
			foundDir = true
		}
	}
	if !foundDir {
		t.Fatal("nested directory missing from manifest")
	}
	if items[len(items)-1].Path != "Disc 1/inside.jpg" {
		t.Fatalf("nested path missing: %+v", items[len(items)-1])
	}
	ids := make([]int64, 20)
	for i := range ids {
		ids[i] = int64(i + 10)
	}
	if err = client.transferFiles(context.Background(), teraSession{Cookie: "ndus=test", JSToken: "token"}, 1, 2, ids, "/Destination"); err != nil {
		t.Fatal(err)
	}
	if len(transferIDs) != 20 {
		t.Fatalf("transferred %d IDs", len(transferIDs))
	}
	if err = client.createDir(context.Background(), teraSession{Cookie: "ndus=test", JSToken: "possibly-stale"}, "/Destination/New"); err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("create request was not sent")
	}
	if err = client.transferFiles(context.Background(), teraSession{JSToken: "token"}, 1, 2, append(ids, 30), "/Destination"); err == nil || !strings.Contains(err.Error(), "20") {
		t.Fatalf("expected 20-file guard, got %v", err)
	}
}

func TestTeraListMarksTemporaryServerFailureForReadRetry(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts <= 2 {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte(`{"errno":0,"list":[],"has_more":false}`))
	}))
	defer server.Close()
	client := teraClient{baseURL: server.URL, client: server.Client()}
	_, err := client.list(context.Background(), teraSession{Cookie: "ndus=test", JSToken: "secret-token"}, "/Album", 1)
	if !errors.Is(err, errTeraTransient) || strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("unexpected retry error: %v", err)
	}
	entries, complete, err := client.listRoot(context.Background(), teraSession{Cookie: "ndus=test"}, "/Album", 1)
	if err != nil || !complete || len(entries) != 0 || attempts != 3 {
		t.Fatalf("read retry failed: entries=%v complete=%v err=%v attempts=%d", entries, complete, err, attempts)
	}
}

func TestTeraShareRefreshesExpiredJSToken(t *testing.T) {
	shareCalls, mainCalls := 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/main":
			mainCalls++
			_, _ = w.Write([]byte(`<script>var templateData = {"jsToken":"fn%28%22fresh-token%22%29"};</script>`))
		case "/share/list":
			shareCalls++
			if r.URL.Query().Get("jsToken") == "stale-token" {
				_, _ = w.Write([]byte(`{"errno":4000020}`))
				return
			}
			if r.URL.Query().Get("jsToken") != "fresh-token" {
				t.Errorf("unexpected token in share request")
			}
			_, _ = w.Write([]byte(`{"errno":0,"share_id":41,"uk":42,"list":[{"fs_id":43,"isdir":1,"server_filename":"Album"}]}`))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	client := teraClient{baseURL: server.URL, client: server.Client()}
	session := teraSession{Cookie: "ndus=test", JSToken: "stale-token"}
	shareID, owner, folderID, err := client.sharedFolderWithRefresh(context.Background(), &session, "https://www.terabox.com/s/1abc", "Album")
	if err != nil {
		t.Fatal(err)
	}
	if shareID != 41 || owner != 42 || folderID != 43 || shareCalls != 2 || mainCalls != 1 || session.JSToken != "fresh-token" {
		t.Fatalf("refresh failed: share=%d owner=%d folder=%d shareCalls=%d mainCalls=%d token=%q", shareID, owner, folderID, shareCalls, mainCalls, session.JSToken)
	}
}
