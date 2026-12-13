package gallery

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
