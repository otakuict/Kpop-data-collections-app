package gallery

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTeraBoxAccountStatusChecksSavedSessionWithoutReturningSecrets(t *testing.T) {
	store := teraTestStore(t)
	ctx := context.Background()
	key := "account-status-test-key"
	for _, account := range []struct {
		id      int
		cookie  string
		jsToken string
		bds     string
	}{
		{1, "ndus=valid", "js-secret", "bds-secret"},
		{2, "ndus=rejected", "js-secret", ""},
		{3, "ndus=rename-only", "js-secret", ""},
	} {
		if err := store.saveTeraAccount(ctx, key, teraAccount{ID: account.id, Label: "Drive", Root: "/Albums"}, teraSession{Cookie: account.cookie, JSToken: account.jsToken, BDSToken: account.bds}); err != nil {
			t.Fatal(err)
		}
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/list" || r.URL.Query().Get("dir") != "/Albums" {
			t.Errorf("unexpected status request: %s", r.URL.String())
		}
		if r.Header.Get("Cookie") == "ndus=rejected" {
			_, _ = w.Write([]byte(`{"errno":-6}`))
			return
		}
		_, _ = w.Write([]byte(`{"errno":0,"list":[]}`))
	}))
	defer server.Close()
	service := teraService{store: store, key: key, provider: teraClient{baseURL: server.URL, client: server.Client()}, now: time.Now}
	valid := service.accountStatus(ctx, 1)
	if !valid.OK || !valid.RenameReady || !valid.WriteReady || valid.Message != "Folder listing works; jsToken is available for rename and copy" {
		t.Fatalf("valid=%+v", valid)
	}
	renameOnly := service.accountStatus(ctx, 3)
	if !renameOnly.OK || !renameOnly.RenameReady || !renameOnly.WriteReady {
		t.Fatalf("renameOnly=%+v", renameOnly)
	}
	rejected := service.accountStatus(ctx, 2)
	if rejected.OK || rejected.WriteReady || rejected.Message == "" {
		t.Fatalf("rejected=%+v", rejected)
	}
	missing := service.accountStatus(ctx, 4)
	if missing.OK || missing.Message != "Account is not connected" {
		t.Fatalf("missing=%+v", missing)
	}
	for _, result := range []teraAccountStatus{valid, renameOnly, rejected, missing} {
		if strings.Contains(result.Message, "ndus=") || strings.Contains(result.Message, "js-secret") || strings.Contains(result.Message, "bds-secret") {
			t.Fatal("credential echoed in status")
		}
	}
}
