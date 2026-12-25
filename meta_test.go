package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateTemplateMeta(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.db.Close() })
	registerPolicyPack(t, s, "data.timing", "D19", nil)
	before, _ := s.installed("data.timing")
	beforeRev := before.state.Active

	// 校验拒绝项。
	for _, tc := range []struct {
		name, description, category string
		tags                        []string
		want                        string
	}{
		{" ", "描述", "数据", []string{"标签"}, "名称"},
		{"名称", " ", "数据", []string{"标签"}, "描述"},
		{"名称", "描述", "其他", []string{"标签"}, "分类"},
		{"名称", "描述", "数据", nil, "标签"},
		{"名称", "描述", "数据", []string{"a", "a"}, "标签"},
	} {
		if err = s.UpdateTemplateMeta("data.timing", tc.name, tc.description, tc.category, tc.tags); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: %v", tc.want, err)
		}
	}
	if err = s.UpdateTemplateMeta("data.counter", "n", "d", "数据", []string{"t"}); err == nil || !strings.Contains(err.Error(), "内置样例") {
		t.Fatalf("builtin: %v", err)
	}
	if err = s.UpdateTemplateMeta("no.such", "n", "d", "数据", []string{"t"}); err == nil || !strings.Contains(err.Error(), "未知动效") {
		t.Fatalf("unknown: %v", err)
	}

	// 合法编辑：发布新版本并写回库内 motion.json。
	if err = s.UpdateTemplateMeta("data.timing", "新名称", "新描述", "数据", []string{"销量", "增长"}); err != nil {
		t.Fatal(err)
	}
	after, _ := s.installed("data.timing")
	if after.source != packSourceRegistered || after.manifest.Name != "新名称" || after.manifest.Description != "新描述" {
		t.Fatalf("manifest: %+v", after.manifest)
	}
	if after.state.Active == beforeRev || len(after.manifest.Tags) != 2 {
		t.Fatalf("revision or tags: %q %v", after.state.Active, after.manifest.Tags)
	}
	data, err := s.Manifest("data.timing")
	if err != nil {
		t.Fatal(err)
	}
	if data["name"] != "新名称" || data["category"] != "数据" {
		t.Fatalf("manifest output: %v", data["name"])
	}
	// 原版本目录保留为历史。
	if _, err = os.ReadFile(filepath.Join(s.root, "versions", beforeRev, "data.timing", "motion.json")); err != nil {
		t.Fatalf("old version dir: %v", err)
	}
	// 无变化的重复提交保持原版本。
	if err = s.UpdateTemplateMeta("data.timing", "新名称", "新描述", "数据", []string{"销量", "增长"}); err != nil {
		t.Fatal(err)
	}
	unchanged, _ := s.installed("data.timing")
	if unchanged.state.Active != after.state.Active {
		t.Fatalf("unchanged edit created new revision: %q", unchanged.state.Active)
	}
}
