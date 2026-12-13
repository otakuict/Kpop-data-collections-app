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
