package gallery

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseGankMetadataUsesPostTitleAndGalleryNames(t *testing.T) {
	page := []byte(`<html><head><meta property="og:title" content="261213 SAKURA🚨LIMITED🚨 by IdolLove on Gank"></head></html>`)
	got, err := parseGankMetadata(page, Facets{Groups: []Facet{{Name: "LESSERAFIM"}}, Sources: []Facet{{Name: "idollove"}}})
	if err != nil {
		t.Fatal(err)
	}
	if got.SetDate != "2026-12-13" || got.Name != "261213 SAKURA idollove" || got.Group != "LESSERAFIM" || got.Source != "idollove" {
		t.Fatalf("unexpected metadata: %#v", got)
	}
}

func TestGankMetadataSupportsLimitedPostAndService(t *testing.T) {
	facets := Facets{Groups: []Facet{{Name: "IVE"}}, Sources: []Facet{{Name: "datacoffeeshop"}}}
	post := []byte(`<meta property="og:title" content="LIMITED 261213 IVE Wonyoung by DataCoffeeShop on Gank">`)
	service := []byte(`{"data":{"name":"261213 IVE Wonyoung"}}`)
	for _, test := range []struct {
		name  string
		parse func() (gankMetadata, error)
	}{
		{"post", func() (gankMetadata, error) { return parseGankMetadata(post, facets) }},
		{"service", func() (gankMetadata, error) {
			return parseGankServiceMetadata(service, "121721-datacoffeeshop-261213-ive-wonyoung", facets)
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := test.parse()
			if err != nil {
				t.Fatal(err)
			}
			if got.SetDate != "2026-12-13" || got.Name != "261213 Wonyoung datacoffeeshop" || got.Group != "IVE" || got.Source != "datacoffeeshop" {
				t.Fatalf("unexpected metadata: %#v", got)
			}
		})
	}
}

func TestParseGankServiceMetadataFromOldListing(t *testing.T) {
	data := []byte(`{"data":{"name":"261213 LE SSERAFIM CHAEWON 📸1,346 PICS 💎LIMITED💎 4 LEFT"}}`)
	got, err := parseGankServiceMetadata(data, "121848-nanadata477-261213-le-sserafim-chaewon-1-346-pics-limited-5-left", Facets{})
	if err != nil {
		t.Fatal(err)
	}
	if got.SetDate != "2026-12-13" || got.Group != "LE SSERAFIM" || got.Source != "nanadata477" {
		t.Fatalf("unexpected metadata: %#v", got)
	}
}

func TestGankMetadataFallsBackToOldServiceAPI(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "gallery.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	original := fetchClient
	defer func() { fetchClient = original }()
	var paths []string
	fetchClient = &http.Client{Transport: responseTransport(func(r *http.Request) (*http.Response, error) {
		paths = append(paths, r.URL.Path)
		status, body := http.StatusNotFound, `{}`
		if strings.HasSuffix(r.URL.Path, "/old") {
			status, body = http.StatusOK, `{"data":{"name":"261213 LE SSERAFIM CHAEWON"}}`
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Content-Type": []string{"application/json"}}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
	request := httptest.NewRequest(http.MethodPost, "/api/admin/gank-metadata", strings.NewReader(`{"url":"https://ganknow.com/services/121848-nanadata477-261213-le-sserafim-chaewon-1-346-pics-limited-5-left"}`))
	request.Header.Set("Authorization", "Bearer test-administrator-token-24chars")
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	Router(store, "test-administrator-token-24chars").ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status %d: %s", response.Code, response.Body.String())
	}
	var got gankMetadata
	if err := json.Unmarshal(response.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.SetDate != "2026-12-13" || got.Source != "nanadata477" || got.Group != "LE SSERAFIM" || len(paths) != 2 || !strings.HasSuffix(paths[1], "/old") {
		t.Fatalf("metadata=%#v paths=%#v", got, paths)
	}
}

func TestGankMetadataFindsArtistAndGroupWithoutFixedWordOrder(t *testing.T) {
	for _, title := range []string{"Wonyoung LIMITED IVE 261213", "IVE-261213-Wonyoung"} {
		got, err := metadataFromTitle(title, "DataCoffeeShop", Facets{})
		if err != nil {
			t.Fatal(err)
		}
		if got.Name != "261213 Wonyoung datacoffeeshop" || got.Group != "IVE" || got.SetDate != "2026-12-13" {
			t.Fatalf("title %q: unexpected metadata: %#v", title, got)
		}
	}
}

func TestGankMetadataUsesJevOnlyForUnresolvedArtist(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Questions map[string]struct {
				Criteria map[string]string `json:"criteria"`
			} `json:"questions"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		for key, description := range request.Questions["artist"].Criteria {
			if strings.Contains(description, "Artist: Jang Won-young; group: IVE") {
				json.NewEncoder(w).Encode(map[string]any{"answers": map[string]any{"artist": map[string]any{"type": "choice", "choice": key, "confidence": 0.96}}})
				return
			}
		}
		t.Error("IVE artist was not offered to Jev")
	}))
	defer server.Close()
	finder := exampleFinder{apiKey: "test", model: "jev-latest", aiURL: server.URL, client: server.Client()}
	got := completeGankMetadataWithJev(context.Background(), finder, gankMetadata{Name: "261213 Won-young datacoffeeshop", Source: "datacoffeeshop"}, Facets{Groups: []Facet{{Name: "IVE"}}})
	if got.Group != "IVE" || got.Name != "261213 Jang Won-young datacoffeeshop" {
		t.Fatalf("unexpected Jev result: %#v", got)
	}
}
