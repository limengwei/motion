package main

import (
	"context"
	"testing"
)

func TestFavorites(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()

	if err = s.ToggleFavorite("no.such"); err == nil {
		t.Fatal("accepted unknown template")
	}
	if err = s.ToggleFavorite("data.counter"); err != nil {
		t.Fatal(err)
	}
	favoriteSeen := false
	for _, item := range s.Search("") {
		if item.ID == "data.counter" {
			favoriteSeen = item.Favorite
		}
	}
	if !favoriteSeen {
		t.Fatal("builtin favorite not reflected in Search")
	}
	yes, no := true, false
	results := s.searchMCP(SearchInput{Orientation: "landscape", Favorite: &yes})
	if len(results) != 1 || results[0].ID != "data.counter" || !results[0].Favorite {
		t.Fatalf("favorite filter: %+v", results)
	}
	if results = s.searchMCP(SearchInput{Orientation: "landscape", Favorite: &no}); len(results) != 2 {
		t.Fatalf("unfavorite filter returned %d", len(results))
	}
	if err = s.ToggleFavorite("data.counter"); err != nil {
		t.Fatal(err)
	}
	for _, item := range s.Search("") {
		if item.ID == "data.counter" && item.Favorite {
			t.Fatal("favorite not cleared")
		}
	}

	// v1 包按模板 ID 收藏，与版本无关。
	registerPolicyPack(t, s, "data.timing", "D19", nil)
	if err = s.ToggleFavorite("data.timing"); err != nil {
		t.Fatal(err)
	}
	results = s.searchMCP(SearchInput{Orientation: "landscape", Favorite: &yes})
	if len(results) != 1 || results[0].ID != "data.timing" {
		t.Fatalf("pack favorite: %+v", results)
	}
	if err = s.ToggleFavorite("data.timing"); err != nil {
		t.Fatal(err)
	}
	if results = s.searchMCP(SearchInput{Orientation: "landscape", Favorite: &yes}); len(results) != 0 {
		t.Fatalf("pack favorite not cleared: %+v", results)
	}
}
