package gallery

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTeraDriveClientUsesCorrectSessionsAndRequests(t *testing.T) {
	var renamed, renamedWithoutBDS, transferred, transferredWithoutBDS bool
	var sharedListAttempts int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/rest/2.0/xpan/file":
			if r.Header.Get("Cookie") != "ndus=source" || r.URL.Query().Get("opera") != "rename" || r.URL.Query().Get("bdstoken") != "source-bds" {
				t.Error("rename used wrong account or options")
			}
			_ = r.ParseForm()
			if !strings.Contains(r.Form.Get("filelist"), `"newname":"New"`) {
				t.Error("rename payload missing new name")
			}
			renamed = true
		case "/api/filemanager":
			if r.Header.Get("Cookie") != "ndus=read-only" || r.URL.Query().Get("opera") != "rename" || r.URL.Query().Get("jsToken") != "read-js" || r.URL.Query().Has("bdstoken") {
				t.Error("rename without bdstoken used wrong session or options")
			}
			_ = r.ParseForm()
			if !strings.Contains(r.Form.Get("filelist"), `"newname":"New"`) || r.Form.Get("async") != "0" {
				t.Error("rename without bdstoken has incorrect form")
			}
			renamedWithoutBDS = true
		case "/share/list":
			if r.Header.Get("Cookie") != "ndus=target" || r.URL.Query().Get("shorturl") != "abc" || r.URL.Query().Get("app_id") != "250528" || r.URL.Query().Get("root") != "1" {
				t.Error("share listing used wrong account or link")
			}
			sharedListAttempts++
			if sharedListAttempts == 1 {
				_, _ = w.Write([]byte(`{"errno":105}`))
				return
			}
			_, _ = w.Write([]byte(`{"errno":0,"share_id":41,"uk":42,"list":[{"fs_id":"43","server_filename":"New","isdir":"1"}]}`))
			return
		case "/share/transfer":
			if r.Header.Get("Cookie") != "ndus=target" || r.URL.Query().Get("shareid") != "41" || r.URL.Query().Get("from") != "42" || r.URL.Query().Get("jsToken") != "target-js" {
				t.Error("transfer used wrong account or options")
			}
			if r.URL.Query().Has("bdstoken") {
				if r.URL.Query().Get("bdstoken") != "target-bds" {
					t.Error("transfer has wrong bdstoken")
				}
				transferred = true
			} else {
				if r.URL.Query().Get("app_id") != "250528" || r.URL.Query().Get("async") != "1" {
					t.Error("transfer without bdstoken has incorrect query")
				}
				transferredWithoutBDS = true
			}
			_ = r.ParseForm()
			var ids []int64
			if json.Unmarshal([]byte(r.Form.Get("fsidlist")), &ids) != nil || len(ids) != 1 || ids[0] != 43 || r.Form.Get("path") != "/Target" {
				t.Error("transfer payload incorrect")
			}
		default:
			t.Errorf("unexpected endpoint %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"errno":0}`))
	}))
	defer server.Close()
	client := teraClient{baseURL: server.URL, client: server.Client()}
	source := teraSession{Cookie: "ndus=source", BDSToken: "source-bds", JSToken: "source-js"}
	target := teraSession{Cookie: "ndus=target", BDSToken: "target-bds", JSToken: "target-js"}
	if err := client.renameFolder(context.Background(), source, "/Source/Old", "New"); err != nil {
		t.Fatal(err)
	}
	if err := client.renameFolder(context.Background(), teraSession{Cookie: "ndus=read-only", JSToken: "read-js"}, "/Source/Old", "New"); err != nil {
		t.Fatal(err)
	}
	shareID, owner, fileID, err := client.sharedFolder(context.Background(), target, "https://terabox.com/s/1abc", "New")
	if err != nil {
		t.Fatal(err)
	}
	if err := client.transferFolder(context.Background(), target, shareID, owner, fileID, "/Target"); err != nil {
		t.Fatal(err)
	}
	target.BDSToken = ""
	if err := client.transferFolder(context.Background(), target, shareID, owner, fileID, "/Target"); err != nil {
		t.Fatal(err)
	}
	if !renamed || !renamedWithoutBDS || !transferred || !transferredWithoutBDS || sharedListAttempts != 2 {
		t.Fatal("missing rename or transfer request")
	}
}

func TestTeraDriveRejectsInvalidNamesAndShares(t *testing.T) {
	for _, name := range []string{"", ".", "..", "a/b", "a\\b", " spaced ", "x\n"} {
		if validTeraFolderName(name) {
			t.Errorf("accepted %q", name)
		}
	}
	client := teraClient{}
	if err := client.renameFolder(context.Background(), teraSession{Cookie: "ndus=read-only"}, "/Old", "New"); !errors.Is(err, errTeraWriteCredentials) {
		t.Fatalf("missing jsToken should be a write credentials error, got %v", err)
	}
	if err := client.transferFolder(context.Background(), teraSession{Cookie: "ndus=read-only"}, 1, 2, 3, "/"); !errors.Is(err, errTeraWriteCredentials) {
		t.Fatalf("missing jsToken should be a write credentials error, got %v", err)
	}
	if _, _, _, err := client.sharedFolder(context.Background(), teraSession{}, "https://example.com/not-a-share", "New"); err == nil {
		t.Fatal("accepted invalid share URL")
	}
}

func TestTeraDriveDeleteUsesAccountSessionAndChecksPartialErrors(t *testing.T) {
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/api/filemanager" || r.URL.Query().Get("opera") != "delete" || r.URL.Query().Get("jsToken") != "source-js" || r.Header.Get("Cookie") != "ndus=source" {
			t.Error("delete used wrong account or options")
		}
		_ = r.ParseForm()
		if r.Form.Get("filelist") != `["/Root/A","/Root/B"]` || r.Form.Get("async") != "0" {
			t.Error("delete payload incorrect")
		}
		if calls == 1 {
			_, _ = w.Write([]byte(`{"errno":0,"info":[{"errno":0},{"errno":2}]}`))
		} else {
			_, _ = w.Write([]byte(`{"errno":0,"info":[{"errno":0},{"errno":0}]}`))
		}
	}))
	defer server.Close()
	client := teraClient{baseURL: server.URL, client: server.Client()}
	paths := []string{"/Root/A", "/Root/B"}
	if err := client.deleteFolders(context.Background(), teraSession{Cookie: "ndus=source", JSToken: "source-js"}, paths); err == nil {
		t.Fatal("partial deletion was reported as success")
	}
	if err := client.deleteFolders(context.Background(), teraSession{Cookie: "ndus=source", JSToken: "source-js"}, paths); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatal("expected two delete requests")
	}
}

func TestTeraDriveReportsTransferFileLimit(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/share/transfer" {
			t.Errorf("unexpected endpoint %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"errno":17,"info":[{"errno":120,"path":"/Large folder"}],"quantity_limit":20}`))
	}))
	defer server.Close()
	client := teraClient{baseURL: server.URL, client: server.Client()}
	err := client.transferFolder(context.Background(), teraSession{Cookie: "ndus=target", JSToken: "target-js"}, 1, 2, 3, "/")
	var apiErr *teraAPIError
	if !errors.As(err, &apiErr) || apiErr.errno != 17 || apiErr.detail != 120 || apiErr.quantityLimit != 20 || !strings.Contains(err.Error(), "20 files per transfer") {
		t.Fatalf("expected actionable TeraBox transfer limit, got %v", err)
	}
}
