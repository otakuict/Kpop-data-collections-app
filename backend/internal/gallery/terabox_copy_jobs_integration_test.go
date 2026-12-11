package gallery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestTeraCopyDoesNotResubmitUnverifiedTransfer(t *testing.T) {
	store := teraTestStore(t)
	var transfers atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/list":
			_, _ = w.Write([]byte(`{"errno":0,"list":[],"has_more":false}`))
		case "/share/transfer":
			transfers.Add(1)
			_, _ = w.Write([]byte(`{"errno":0}`))
		default:
			t.Errorf("unexpected API path %s", r.URL.Path)
		}
	}))
	defer server.Close()
	service := &teraService{store: store, provider: teraClient{baseURL: server.URL, client: server.Client()}}
	_, err := store.db.Exec(`INSERT INTO terabox_copy_jobs(id,source_account,target_account,source_file_id,source_path,source_name,target_root,temp_name,status,updated_at) VALUES('test-job',1,2,3,'/Album','Album','/','TeraBox-copy-test','running','now')`)
	if err != nil {
		t.Fatal(err)
	}
	j, err := service.getCopyJob(context.Background(), "test-job")
	if err != nil {
		t.Fatal(err)
	}
	j.Items = []teraCopyItem{{Path: "photo.jpg", ID: 4}}
	j.Total = 1
	if err = service.saveCopyJob(context.Background(), j); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	_ = service.copyBatch(ctx, &j, &mu, teraSession{Cookie: "ndus=test", JSToken: "token"}, 1, 2, "/TeraBox-copy-test", []int{0})
	if transfers.Load() != 1 {
		t.Fatalf("first pass sent %d transfers", transfers.Load())
	}
	j, err = service.getCopyJob(context.Background(), "test-job")
	if err != nil {
		t.Fatal(err)
	}
	if err = service.copyBatch(context.Background(), &j, &mu, teraSession{Cookie: "ndus=test", JSToken: "token"}, 1, 2, "/TeraBox-copy-test", []int{0}); err == nil {
		t.Fatal("expected pending verification")
	}
	if transfers.Load() != 1 {
		t.Fatalf("ambiguous transfer was sent %d times", transfers.Load())
	}
}
