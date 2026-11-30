package gallery

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"testing"
)

func imageIDs(images []Image) []ImageID {
	ids := make([]ImageID, len(images))
	for i, image := range images {
		ids[i] = image.ID
	}
	return ids
}

func TestImageDeleteAndOrderAppearInGalleryAndPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "image-order.sqlite")
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	set, err := store.Save(ctx, 0, SetDraft{Title: "Ordered", Group: "aespa"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := store.Save(ctx, 0, SetDraft{Title: "Other", Group: "IVE"})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []SetID{set.ID, other.ID} {
		if err := store.AddImages(ctx, id, []Raster{{Bytes: []byte("one"), MIME: "image/jpeg"}, {Bytes: []byte("two"), MIME: "image/jpeg"}, {Bytes: []byte("three"), MIME: "image/jpeg"}}); err != nil {
			t.Fatal(err)
		}
	}
	set, err = store.Get(ctx, set.ID)
	if err != nil {
		t.Fatal(err)
	}
	initial := imageIDs(set.Images)
	ordered := []ImageID{initial[2], initial[0], initial[1]}
	if err := store.ReorderImages(ctx, set.ID, []ImageID{initial[0], initial[0], initial[1]}); err != ErrInvalidImageOrder {
		t.Fatalf("duplicate accepted: %v", err)
	}
	other, err = store.Get(ctx, other.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.ReorderImages(ctx, set.ID, []ImageID{initial[0], initial[1], other.Images[0].ID}); err != ErrInvalidImageOrder {
		t.Fatalf("foreign image accepted: %v", err)
	}
	if err := store.DeleteImage(ctx, set.ID, other.Images[0].ID); err != sql.ErrNoRows {
		t.Fatalf("foreign image deleted: %v", err)
	}
	if err := store.ReorderImages(ctx, set.ID, ordered); err != nil {
		t.Fatal(err)
	}
	page, err := store.List(ctx, Filter{Page: 1, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range page.Items {
		if item.ID == set.ID && !reflect.DeepEqual(imageIDs(item.Images), ordered) {
			t.Fatalf("gallery order = %v", imageIDs(item.Images))
		}
	}
	if err := store.DeleteImage(ctx, set.ID, initial[0]); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.ImageBytes(ctx, initial[0]); err != sql.ErrNoRows {
		t.Fatalf("deleted bytes remain: %v", err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	set, err = store.Get(ctx, set.ID)
	if err != nil {
		t.Fatal(err)
	}
	if want := []ImageID{initial[2], initial[1]}; !reflect.DeepEqual(imageIDs(set.Images), want) {
		t.Fatalf("persisted order = %v, want %v", imageIDs(set.Images), want)
	}
	if err := store.DeleteImage(ctx, set.ID, initial[2]); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteImage(ctx, set.ID, initial[1]); err != nil {
		t.Fatal(err)
	}
	set, err = store.Get(ctx, set.ID)
	if err != nil || len(set.Images) != 0 || set.ImageState != "pending" {
		t.Fatalf("empty set = %#v, %v", set, err)
	}
}

func TestImageManagementRoutesRequireAuth(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "routes.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	set, err := store.Save(ctx, 0, SetDraft{Title: "Routes", Group: "aespa"})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.AddImages(ctx, set.ID, []Raster{{Bytes: []byte("one"), MIME: "image/jpeg"}, {Bytes: []byte("two"), MIME: "image/jpeg"}}); err != nil {
		t.Fatal(err)
	}
	set, err = store.Get(ctx, set.ID)
	if err != nil {
		t.Fatal(err)
	}
	router := Router(store, "test-operator-token-at-least-24-chars")
	base := fmt.Sprintf("/api/admin/sets/%d/images", set.ID)
	call := func(method, path, body string, auth bool) int {
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		if auth {
			req.Header.Set("Authorization", "Bearer test-operator-token-at-least-24-chars")
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w.Code
	}
	if code := call("PUT", fmt.Sprintf("/api/admin/sets/%d/image-order", set.ID), fmt.Sprintf(`{"imageIds":[%d,%d]}`, set.Images[1].ID, set.Images[0].ID), false); code != 401 {
		t.Fatalf("unauthorized reorder: %d", code)
	}
	if code := call("PUT", fmt.Sprintf("/api/admin/sets/%d/image-order", set.ID), fmt.Sprintf(`{"imageIds":[%d,%d]}`, set.Images[1].ID, set.Images[0].ID), true); code != 200 {
		t.Fatalf("reorder: %d", code)
	}
	if code := call("DELETE", fmt.Sprintf("%s/%d", base, set.Images[0].ID), "", false); code != 401 {
		t.Fatalf("unauthorized delete: %d", code)
	}
	if code := call("DELETE", fmt.Sprintf("%s/%d", base, set.Images[0].ID), "", true); code != 200 {
		t.Fatalf("delete: %d", code)
	}
	if code := call("PUT", fmt.Sprintf("/api/admin/sets/%d/image-order", set.ID), `{"imageIds":[999]}`, true); code != 400 {
		t.Fatalf("invalid reorder: %d", code)
	}
}

func TestImageOrderMigrationKeepsLegacyInsertionOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy-images.sqlite")
	legacy, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	_, err = legacy.Exec(`CREATE TABLE images (id INTEGER PRIMARY KEY, set_id INTEGER NOT NULL, mime TEXT NOT NULL, bytes BLOB NOT NULL, hash TEXT NOT NULL, source_url TEXT NOT NULL DEFAULT '', UNIQUE(set_id,hash))`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = legacy.Exec(`INSERT INTO images(id,set_id,mime,bytes,hash) VALUES (7,1,'image/jpeg',X'01','aaaaaaaaaaaa'),(2,1,'image/jpeg',X'02','bbbbbbbbbbbb')`)
	if err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	ctx := context.Background()
	set, err := store.Save(ctx, 0, SetDraft{Title: "Legacy", Group: "aespa"})
	if err != nil {
		t.Fatal(err)
	}
	set, err = store.Get(ctx, set.ID)
	if err != nil || len(set.Images) != 2 || set.Images[0].ID != 2 || set.Images[1].ID != 7 {
		t.Fatalf("legacy order = %#v, %v", set.Images, err)
	}
	if err := store.AddImage(ctx, set.ID, Raster{Bytes: []byte("third"), MIME: "image/jpeg"}); err != nil {
		t.Fatal(err)
	}
	set, err = store.Get(ctx, set.ID)
	if err != nil || len(set.Images) != 3 || set.Images[2].ID <= 7 {
		t.Fatalf("new image did not append: %#v, %v", set.Images, err)
	}
}
