package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestPackSubmissionAndReview(t *testing.T) {
	root := t.TempDir()
	s, err := openStudio(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	id := "data.test-counter"
	src := filepath.Join(t.TempDir(), id)
	if err = os.CopyFS(src, os.DirFS("studio/examples/data.counter")); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(src, "motion.json")
	data, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	raw := strings.NewReplacer("data.counter", id, "D01", "D20").Replace(string(data))
	if err = os.WriteFile(manifest, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	first, err := s.RegisterPack(src)
	if err != nil || first.Status != "registered" {
		t.Fatalf("%+v %v", first, err)
	}
	var wg sync.WaitGroup
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := s.RegisterPack(src)
			if err != nil || r.Status != "already_registered" || r.Revision != first.Revision {
				t.Errorf("duplicate %+v %v", r, err)
			}
		}()
	}
	wg.Wait()
	if len(s.searchMCP(SearchInput{Category: "数据", Tag: "增长"})) != 1 {
		t.Fatal("tag filtering")
	}
	o := RenderOptions{ID: id, RenderDefaults: RenderDefaults{Params: map[string]any{"value": float64(99)}}}
	if _, err = s.resolve(&o); err != nil {
		t.Fatal(err)
	}
	invalid := RenderOptions{ID: id, RenderDefaults: RenderDefaults{Params: map[string]any{"junk": 1}}}
	if _, err = s.resolve(&invalid); err == nil {
		t.Fatal("unknown params accepted")
	}
	queued, err := json.Marshal(queuedRender{RenderOptions: o, Revision: o.revision})
	if err != nil {
		t.Fatal(err)
	}
	changed := strings.Replace(raw, "数字滚动", "测试新名称", 1)
	if err = os.WriteFile(manifest, []byte(changed), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RegisterPack(src); err == nil {
		t.Fatal("direct overwrite")
	}
	pending, err := s.importPack(src, true)
	if err != nil || pending.Status != "pending_review" {
		t.Fatalf("%+v %v", pending, err)
	}
	if err = s.ReviewUpdate(id, first.Revision, true); err == nil {
		t.Fatal("approved stale review")
	}
	if err = s.ReviewUpdate(id, pending.Revision, false); err != nil {
		t.Fatal(err)
	}
	if len(s.Search("测试新名称")) != 0 || len(s.PendingUpdates()) != 0 {
		t.Fatal("rejected update became visible")
	}
	pending, err = s.importPack(src, true)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.RemoveAll(src); err != nil {
		t.Fatal(err)
	}
	reopened, err := openStudio(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.db.Close()
	if len(reopened.PendingUpdates()) != 1 {
		t.Fatal("lost pending review")
	}
	if err = reopened.ReviewUpdate(id, pending.Revision, true); err != nil {
		t.Fatal(err)
	}
	if len(reopened.Search("测试新名称")) != 1 {
		t.Fatal("approved update missing")
	}
	var saved queuedRender
	if err = json.Unmarshal(queued, &saved); err != nil {
		t.Fatal(err)
	}
	saved.RenderOptions.revision = saved.Revision
	old, err := reopened.resolve(&saved.RenderOptions)
	if err != nil || old.Name != "数字滚动" {
		t.Fatalf("queued version changed %+v %v", old, err)
	}
	work, err := reopened.ExportSource(saved.RenderOptions)
	if err != nil {
		t.Fatal(err)
	}
	html, err := os.ReadFile(filepath.Join(work, "index.html"))
	if err != nil || !strings.Contains(string(html), `"value":99`) {
		t.Fatalf("workspace not self-contained: %v", err)
	}
	req := httptest.NewRequest("GET", "/preview/"+id+"/"+pending.Revision+"/portrait/index.html?poster=1", nil)
	w := httptest.NewRecorder()
	reopened.previewPack(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `data-width="1080"`) {
		t.Fatal("preview unavailable")
	}
}
