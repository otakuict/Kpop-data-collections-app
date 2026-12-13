package gallery

import (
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
