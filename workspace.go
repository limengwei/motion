package main

import (
	"archive/zip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
)

type SourceWorkspace struct {
	WorkspaceID string `json:"workspaceId"`
	Directory   string `json:"directory"`
}

type WorkspaceRenderInput struct {
	WorkspaceID string `json:"workspaceId"`
	Format      string `json:"format,omitempty"`
	FPS         int    `json:"fps,omitempty"`
	OutputDir   string `json:"outputDir,omitempty"`
}

func (o *RenderOptions) resolveEncoding() error {
	if o.Format == "" {
		o.Format = "webm"
	}
	if o.FPS == 0 {
		o.FPS = 30
	}
	if o.Format != "webm" && o.Format != "mov" && o.Format != "mp4" {
		return errors.New("format 必须为 webm、mov 或 mp4")
	}
	if o.FPS < 1 || o.FPS > 240 {
		return errors.New("fps 应在 1 到 240 之间")
	}
	return nil
}

func (s *Studio) createWorkspace(o RenderOptions) (SourceWorkspace, error) {
	dir, err := s.stageSource(&o)
	if err != nil {
		return SourceWorkspace{}, err
	}
	w := SourceWorkspace{WorkspaceID: uuid.NewString(), Directory: dir}
	raw, err := json.Marshal(queuedRender{RenderOptions: o, Revision: o.revision})
	if err == nil {
		_, err = s.db.Exec("INSERT INTO workspaces(id,directory,options) VALUES(?,?,?)", w.WorkspaceID, filepath.Base(dir), string(raw))
	}
	if err != nil {
		os.RemoveAll(dir)
		return SourceWorkspace{}, err
	}
	return w, nil
}

func (s *Studio) submitWorkspace(p WorkspaceRenderInput) (Task, error) {
	var name, raw string
	err := s.db.QueryRow("SELECT directory,options FROM workspaces WHERE id=?", p.WorkspaceID).Scan(&name, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return Task{}, errors.New("未知工作副本，请使用 get_motion_source 返回的 workspaceId")
	}
	if err != nil {
		return Task{}, err
	}
	var job queuedRender
	if err = json.Unmarshal([]byte(raw), &job); err != nil {
		return Task{}, err
	}
	job.WorkspaceID = p.WorkspaceID
	if p.Format != "" {
		job.Format = p.Format
	}
	if p.FPS != 0 {
		job.FPS = p.FPS
	}
	if p.OutputDir != "" {
		job.OutputDir = p.OutputDir
	}
	if err = job.resolveEncoding(); err != nil {
		return Task{}, err
	}
	if job.OutputDir != "" {
		if err = checkOutputDirectory(job.OutputDir); err != nil {
			return Task{}, err
		}
	}
	if err = s.ready(); err != nil {
		return Task{}, err
	}
	payload, err := json.Marshal(job)
	if err != nil {
		return Task{}, err
	}
	id := uuid.NewString()
	if err = s.snapshotWorkspace(name, id); err != nil {
		return Task{}, fmt.Errorf("保存工作副本快照失败：%w", err)
	}
	result, err := s.queuePrepared([]pendingTask{{id: id, input: payload}}, false, "mcp")
	if err != nil {
		s.removeSnapshot(id)
		return Task{}, err
	}
	return result.Tasks[0], nil
}

func (s *Studio) snapshotPath(id string) string {
	return filepath.Join(s.root, "task-sources", id+".zip")
}

// An archive is private to one task and becomes visible to workers only at queue commit.
func (s *Studio) snapshotWorkspace(name, id string) error {
	if !filepath.IsLocal(name) || filepath.Base(name) != name || name == "." {
		return errors.New("无效的工作副本目录")
	}
	parent, err := os.OpenRoot(filepath.Join(s.root, "workspace"))
	if err != nil {
		return err
	}
	defer parent.Close()
	info, err := parent.Lstat(name)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("工作副本路径必须是本地目录")
	}
	src, err := parent.OpenRoot(name)
	if err != nil {
		return err
	}
	defer src.Close()
	entry, err := src.Lstat("index.html")
	if err != nil {
		return err
	}
	if !entry.Mode().IsRegular() || entry.Size() == 0 {
		return errors.New("工作副本需要非空 index.html")
	}
	path := s.snapshotPath(id)
	if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	w := zip.NewWriter(file)
	err = errors.Join(w.AddFS(src.FS()), w.Close(), file.Sync(), file.Close())
	if err != nil {
		s.removeSnapshot(id)
	}
	return err
}

func (s *Studio) stageSnapshot(id string) (string, error) {
	input, err := zip.OpenReader(s.snapshotPath(id))
	if err != nil {
		return "", fmt.Errorf("读取任务快照失败：%w", err)
	}
	defer input.Close()
	parent := filepath.Join(s.root, "workspace")
	if err = os.MkdirAll(parent, 0700); err != nil {
		return "", err
	}
	dir, err := os.MkdirTemp(parent, "render-"+id+"-")
	if err != nil {
		return "", err
	}
	if err = os.CopyFS(dir, input); err != nil {
		os.RemoveAll(dir)
		return "", err
	}
	return dir, nil
}

func (s *Studio) removeSnapshot(id string) {
	parsed, err := uuid.Parse(id)
	if err != nil || parsed.String() != id {
		return
	}
	if err = os.Remove(s.snapshotPath(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		log.Printf("清理任务 %s 的源码快照：%v", id, err)
	}
}

// Called before accepting requests. Reclaim files left by an interrupted enqueue or deletion.
func (s *Studio) cleanOrphanSnapshots(ctx context.Context) error {
	dir := filepath.Join(s.root, "task-sources")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.HasSuffix(entry.Name(), ".zip") {
			continue
		}
		id := strings.TrimSuffix(entry.Name(), ".zip")
		var exists bool
		if err := s.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM tasks WHERE id=?)", id).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			s.removeSnapshot(id)
		}
	}
	return nil
}
