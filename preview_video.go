package main

import (
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/google/uuid"
)

type VideoPreviewInput struct {
	ID          string         `json:"id"`
	Orientation string         `json:"orientation,omitempty"`
	Preset      string         `json:"preset,omitempty"`
	Params      map[string]any `json:"params,omitempty"`
	Text        *string        `json:"text,omitempty"`
	Subtitle    *string        `json:"subtitle,omitempty"`
	Color       string         `json:"color,omitempty"`
	Value       *float64       `json:"value,omitempty"`
}

func (p VideoPreviewInput) options() RenderOptions {
	return RenderOptions{ID: p.ID, RenderDefaults: RenderDefaults{Orientation: p.Orientation, Preset: &p.Preset, Params: p.Params, Text: p.Text, Subtitle: p.Subtitle, Color: p.Color, Value: p.Value}}
}

func (s *Studio) videoPreviewDir(id, revision, orientation string) string {
	if revision == "" {
		revision = s.builtinRevision
	}
	return filepath.Join(s.root, "cache", "previews-v1", id, revision, orientation)
}

// Same input returns the cached file; an in-flight task is shared instead of re-rendered.
func (s *Studio) SubmitVideoPreview(p VideoPreviewInput) (Task, error) {
	o := p.options()
	o.Format = "mp4"
	t, err := s.resolve(&o)
	if err != nil {
		return Task{}, err
	}
	revision := o.revision
	if revision == "" {
		revision = s.builtinRevision
	}
	values := packValues(o)
	variant, err := previewVariant(p.Preset, values)
	if err != nil {
		return Task{}, err
	}
	key := strings.Join([]string{o.ID, revision, o.Orientation, variant}, "/")
	s.previewMu.Lock()
	defer s.previewMu.Unlock()
	var taskID, path string
	if err := s.db.QueryRow("SELECT task_id,path FROM preview_cache WHERE key=?", key).Scan(&taskID, &path); err == nil {
		if info, statErr := os.Stat(path); statErr == nil && info.Mode().IsRegular() && info.Size() > 0 {
			return Task{ID: taskID, State: "completed", Output: path}, nil
		}
		if t, err := s.Status(taskID); err == nil && (t.State == "queued" || t.State == "running") {
			return t, nil
		}
	}
	if err := s.ready(); err != nil {
		return Task{}, err
	}
	dir := s.videoPreviewDir(o.ID, revision, o.Orientation)
	o.OutputDir = dir
	id := uuid.NewString()
	var cut *TaskCut
	if t.Cut != nil {
		c := computeTaskCut(*t.Cut, o.Duration, o.FPS)
		cut = &c
	}
	input, err := json.Marshal(queuedRender{RenderOptions: o, Revision: o.revision, Cut: cut, Transparent: t.Transparent})
	if err != nil {
		return Task{}, err
	}
	if _, err := s.db.Exec("INSERT INTO preview_cache(key,task_id,path) VALUES(?,?,?) ON CONFLICT(key) DO UPDATE SET task_id=excluded.task_id,path=excluded.path", key, id, filepath.Join(dir, id+".mp4")); err != nil {
		return Task{}, err
	}
	b, err := s.queuePrepared([]pendingTask{{id: id, input: input}}, false, "preview")
	if err != nil {
		return Task{}, err
	}
	evictPreviewVideos(filepath.Join(s.root, "cache", "previews-v1"), previewVideoBudget)
	return b.Tasks[0], nil
}

const previewVideoBudget = 512 << 20

// Eviction only ever removes regular .mp4 files under the preview cache directory.
func evictPreviewVideos(dir string, budget int64) {
	type entry struct {
		path string
		mod  int64
		size int64
	}
	var entries []entry
	var total int64
	filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".mp4") {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		entries = append(entries, entry{path, info.ModTime().UnixNano(), info.Size()})
		total += info.Size()
		return nil
	})
	if total <= budget {
		return
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].mod < entries[j].mod })
	for _, e := range entries {
		if total <= budget*3/4 {
			break
		}
		if err := os.Remove(e.path); err != nil {
			log.Printf("清理预览视频 %s：%v", e.path, err)
			continue
		}
		total -= e.size
	}
}
