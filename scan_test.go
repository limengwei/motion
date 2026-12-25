package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// scanStagePack 在扫描根目录下准备一个合法素材包副本，返回其目录。
func scanStagePack(t *testing.T, root, id, catalogID, name string) string {
	t.Helper()
	dir := filepath.Join(root, id)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(dir, os.DirFS("studio/examples/data.counter")); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "motion.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err = json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	doc["id"] = id
	doc["catalogId"] = catalogID
	if name != "" {
		doc["name"] = name
	}
	out, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "motion.json"), out, 0600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestScanRootIndexesAndReloads(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.db.Close() })
	root := t.TempDir()
	scanStagePack(t, root, "data.timing", "D19", "")
	scanStagePack(t, root, "data.plain", "D20", "")
	// 坏包：目录名合法但缺 motion.json。
	if err = os.Mkdir(filepath.Join(root, "data.broken"), 0700); err != nil {
		t.Fatal(err)
	}
	// 目录名与 ID 不一致。
	scanStagePack(t, root, "mismatch", "D21", "")

	report, err := s.SetScanRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Added) != 2 || report.Indexed != 2 {
		t.Fatalf("report: %+v", report)
	}
	if p, ok := s.installed("data.timing"); !ok || p.source != packSourceScanned || p.dir != filepath.Join(root, "data.timing") {
		t.Fatalf("scanned pack: %+v", p)
	}
	if len(report.Skipped) != 2 {
		t.Fatalf("skipped: %v", report.Skipped)
	}
	if _, err = s.resolve(&RenderOptions{ID: "data.timing", RenderDefaults: RenderDefaults{Duration: 3}}); err != nil {
		t.Fatal(err)
	}

	// 指纹变化触发更新并重载 manifest。
	scanStagePack(t, root, "data.timing", "D19", "改名后的滚动")
	report, err = s.SetScanRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Updated) != 1 || report.Updated[0] != "data.timing" {
		t.Fatalf("update report: %+v", report)
	}
	if p, _ := s.installed("data.timing"); p.manifest.Name != "改名后的滚动" {
		t.Fatalf("manifest not reloaded: %s", p.manifest.Name)
	}
	found := false
	for _, item := range s.Search("改名后的滚动") {
		if item.ID == "data.timing" {
			found = item.Revision != ""
		}
	}
	if !found {
		t.Fatal("scanned pack not searchable")
	}

	// 移除目录后索引消失。
	if err = os.RemoveAll(filepath.Join(root, "data.plain")); err != nil {
		t.Fatal(err)
	}
	report, err = s.SetScanRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Removed) != 1 || report.Removed[0] != "data.plain" {
		t.Fatalf("remove report: %+v", report)
	}
	if _, ok := s.installed("data.plain"); ok {
		t.Fatal("removed pack still installed")
	}

	// 历史版本不可请求（渲染与预览统一走 packDirFor）。
	p, _ := s.installed("data.timing")
	if _, err = s.packDirFor("data.timing", "deadbeef"); err == nil || err.Error() != "索引素材仅支持当前版本" {
		t.Fatalf("historical revision: %v", err)
	}
	_ = p

	// 清除扫描根目录后全部索引素材消失。
	if _, err = s.SetScanRoot(""); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.installed("data.timing"); ok {
		t.Fatal("scan root cleared but pack remains")
	}
	if got := s.GetScanRoot(); got != "" {
		t.Fatalf("scan root: %q", got)
	}
}

func TestScanRootDefersToRegisteredPacks(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.db.Close() })
	root := t.TempDir()
	outside := scanStagePack(t, root, "data.timing", "D19", "")

	// 先注册再扫描同 ID：扫描版跳过。
	if _, err = s.RegisterPack(outside); err != nil {
		t.Fatal(err)
	}
	report, err := s.SetScanRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Skipped) != 1 {
		t.Fatalf("skipped: %v", report.Skipped)
	}
	if p, _ := s.installed("data.timing"); p.source != packSourceRegistered {
		t.Fatalf("registered pack replaced: %+v", p)
	}
	if _, err = s.SetScanRoot(""); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.installed("data.timing"); p.source != packSourceRegistered {
		t.Fatal("clearing scan root dropped the registered pack")
	}
}

func TestRegisterOverridesScannedPack(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.db.Close() })
	root := t.TempDir()
	scanStagePack(t, root, "data.timing", "D19", "扫描版")
	if _, err = s.SetScanRoot(root); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.installed("data.timing"); p.source != packSourceScanned {
		t.Fatal("scan registration failed")
	}
	outside := scanStagePack(t, t.TempDir(), "data.timing", "D19", "注册版")
	if _, err = s.RegisterPack(outside); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.installed("data.timing"); p.source != packSourceRegistered || p.manifest.Name != "注册版" {
		t.Fatalf("register did not override scan: %+v", p)
	}
	// 注册接管后重扫：同 ID 跳过并清理扫描登记。
	if _, err = s.SetScanRoot(root); err != nil {
		t.Fatal(err)
	}
	var remaining int
	_ = s.db.QueryRow("SELECT COUNT(*) FROM scanned_packs").Scan(&remaining)
	if remaining != 0 {
		t.Fatalf("scanned_packs not cleaned: %d", remaining)
	}
}
