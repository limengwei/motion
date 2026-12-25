package main

import (
	"context"
	"testing"
)

func TestSemanticSearchFallback(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	// semantic 单独使用时等价关键词匹配。
	if got := s.searchMCP(SearchInput{Orientation: "landscape", Semantic: "数字"}); len(got) != 1 || got[0].ID != "data.counter" {
		t.Fatalf("semantic-only search: %+v", got)
	}
	// 与 query 合并。
	if got := s.searchMCP(SearchInput{Orientation: "landscape", Query: "数字", Semantic: "增长"}); len(got) != 1 || got[0].ID != "data.counter" {
		t.Fatalf("merged search: %+v", got)
	}
	if got := s.searchMCP(SearchInput{Orientation: "landscape", Semantic: "不存在的词"}); len(got) != 0 {
		t.Fatalf("no match: %+v", got)
	}
}
