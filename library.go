package main

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
)

//go:embed studio/frame.html studio/motion.js studio/templates.json
var source embed.FS

type Template struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Category    string  `json:"category"`
	Description string  `json:"description"`
	Duration    float64 `json:"duration"`
	Color       string  `json:"color"`
	Text        string  `json:"text"`
	Subtitle    string  `json:"subtitle,omitempty"`
	Value       float64 `json:"value,omitempty"`
}
type RenderOptions struct {
	ID          string   `json:"id"`
	Orientation string   `json:"orientation,omitempty"`
	Resolution  string   `json:"resolution,omitempty"`
	Format      string   `json:"format,omitempty"`
	FPS         int      `json:"fps,omitempty"`
	Duration    float64  `json:"duration,omitempty"`
	Text        *string  `json:"text,omitempty"`
	Color       string   `json:"color,omitempty"`
	Value       *float64 `json:"value,omitempty"`
	Subtitle    *string  `json:"subtitle,omitempty"`
}
type Task struct {
	ID     string `json:"id"`
	State  string `json:"state"`
	Output string `json:"output"`
	Detail string `json:"detail"`
}
type Studio struct {
	db       *sql.DB
	root     string
	items    []Template
	wake     chan struct{}
	Endpoint string
}

func openStudio(ctx context.Context, root string) (*Studio, error) {
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", filepath.Join(root, "studio.db"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Studio{db: db, root: root, wake: make(chan struct{}, 1)}
	raw, err := source.ReadFile("studio/templates.json")
	if err == nil {
		err = json.Unmarshal(raw, &s.items)
	}
	if err == nil {
		_, err = db.Exec("CREATE TABLE IF NOT EXISTS tasks(id TEXT PRIMARY KEY,state TEXT NOT NULL,input TEXT NOT NULL,output TEXT NOT NULL DEFAULT '',detail TEXT NOT NULL DEFAULT '',attempts INTEGER NOT NULL DEFAULT 0); UPDATE tasks SET state=CASE WHEN attempts<3 THEN 'queued' ELSE 'failed' END WHERE state='running'")
	}
	if err != nil {
		db.Close()
		return nil, err
	}

	return s, nil
}
func (s *Studio) Search(query string) []Template {
	out := []Template{}
	q := strings.ToLower(strings.TrimSpace(query))
	for _, item := range s.items {
		if strings.Contains(strings.ToLower(item.Name+" "+item.ID+" "+item.Category+" "+item.Description), q) {
			out = append(out, item)
		}
	}
	return out
}

var hexColor = regexp.MustCompile("^#[a-fA-F0-9]{6}$")

func (s *Studio) resolve(o *RenderOptions) (Template, error) {
	var t Template
	for _, item := range s.items {
		if item.ID == o.ID {
			t = item
			break
		}
	}
	if t.ID == "" {
		return t, errors.New("未知动效")
	}
	if o.Orientation == "" {
		o.Orientation = "landscape"
	}
	if o.Resolution == "" {
		o.Resolution = "1080p"
	}
	if o.Format == "" {
		o.Format = "webm"
	}
	if o.FPS == 0 {
		o.FPS = 30
	}
	if o.Duration == 0 {
		o.Duration = t.Duration
	}
	if !(o.Orientation == "portrait" || o.Orientation == "landscape") || !(o.Resolution == "1080p" || o.Resolution == "4k") || !(o.Format == "mp4" || o.Format == "webm" || o.Format == "mov") || o.FPS < 1 || o.FPS > 240 || o.Duration <= 0 || o.Duration > 600 || math.IsNaN(o.Duration) {
		return t, errors.New("无效画幅、分辨率、格式、帧率或时长")
	}
	if o.Color != "" {
		if !hexColor.MatchString(o.Color) {
			return t, errors.New("颜色应为六位 HEX")
		}
		t.Color = o.Color
	}
	if o.Text != nil {
		t.Text = *o.Text
	}
	if o.Subtitle != nil {
		t.Subtitle = *o.Subtitle
	}
	if o.Value != nil {
		t.Value = *o.Value
	}
	t.Duration = o.Duration
	return t, nil
}
func (s *Studio) ExportSource(o RenderOptions) (string, error) {
	t, err := s.resolve(&o)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(s.root, "workspace", uuid.NewString())
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	width, height := 1920, 1080
	if o.Orientation == "portrait" {
		width, height = height, width
	}
	if o.Resolution == "4k" {
		width *= 2
		height *= 2
	}
	raw, _ := source.ReadFile("studio/frame.html")
	params, err := json.Marshal(t)
	if err != nil {
		return "", err
	}
	html := strings.NewReplacer("__W__", fmt.Sprint(width), "__H__", fmt.Sprint(height), "__D__", fmt.Sprint(t.Duration), "__PARAMS__", string(params)).Replace(string(raw))
	js, _ := source.ReadFile("studio/motion.js")
	gsap, err := assets.ReadFile("frontend/dist/motion/data.counter/landscape/gsap.min.js")
	if err != nil {
		return "", err
	}
	for name, data := range map[string][]byte{"index.html": []byte(html), "motion.js": js, "gsap.min.js": gsap} {
		if err = os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			return "", err
		}
	}
	fontFS, err := fs.Sub(assets, "frontend/dist/motion/fonts")
	if err != nil {
		return "", err
	}
	if err = os.CopyFS(filepath.Join(dir, "fonts"), fontFS); err != nil {
		return "", err
	}
	return dir, nil
}
func cli() string {
	if p := os.Getenv("MOTION_HYPERFRAMES_CLI"); p != "" {
		return p
	}
	p, _ := exec.LookPath("hyperframes")
	return p
}
func browser() string {
	if p := os.Getenv("HYPERFRAMES_BROWSER_PATH"); p != "" {
		return p
	}
	if runtime.GOOS == "windows" {
		p := filepath.Join(os.Getenv("ProgramFiles"), "Google", "Chrome", "Application", "chrome.exe")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	return ""
}
func (s *Studio) Environment() map[string]string {
	out := map[string]string{"HyperFrames": cli(), "Chromium": browser(), "MCP": s.Endpoint}
	for _, n := range []string{"node", "ffmpeg", "ffprobe"} {
		out[n], _ = exec.LookPath(n)
	}
	return out
}
func (s *Studio) Submit(o RenderOptions) (Task, error) {
	if _, err := s.resolve(&o); err != nil {
		return Task{}, err
	}
	for _, n := range []string{"node", "ffmpeg", "ffprobe", "HyperFrames", "Chromium"} {
		if s.Environment()[n] == "" {
			return Task{}, fmt.Errorf("缺少 %s，请检查运行环境", n)
		}
	}
	id := uuid.NewString()
	p, err := json.Marshal(o)
	if err != nil {
		return Task{}, err
	}
	_, err = s.db.Exec("INSERT INTO tasks(id,state,input) VALUES(?,'queued',?)", id, string(p))
	if err != nil {
		return Task{}, err
	}
	select {
	case s.wake <- struct{}{}:
	default:
	}
	return Task{ID: id, State: "queued"}, nil
}
func (s *Studio) Status(id string) (Task, error) {
	var t Task
	err := s.db.QueryRow("SELECT id,state,output,detail FROM tasks WHERE id=?", id).Scan(&t.ID, &t.State, &t.Output, &t.Detail)
	return t, err
}
func (s *Studio) worker(ctx context.Context) {
	for ctx.Err() == nil {
		var id, raw string
		var attempts int
		err := s.db.QueryRowContext(ctx, "SELECT id,input,attempts FROM tasks WHERE state='queued' ORDER BY rowid LIMIT 1").Scan(&id, &raw, &attempts)
		if err != nil {
			select {
			case <-ctx.Done():
				return
			case <-s.wake:
			case <-time.After(2 * time.Second):
			}
			continue
		}
		if _, err = s.db.ExecContext(ctx, "UPDATE tasks SET state='running',attempts=attempts+1 WHERE id=?", id); err != nil {
			continue
		}
		var o RenderOptions
		err = json.Unmarshal([]byte(raw), &o)
		var out string
		if err == nil {
			out, err = s.render(ctx, id, o)
		}
		if ctx.Err() != nil {
			return
		}
		state, msg := "completed", ""
		if err != nil {
			state = "failed"
			msg = err.Error()
			if attempts < 2 {
				state = "queued"
			}
		}
		s.db.Exec("UPDATE tasks SET state=?,output=?,detail=? WHERE id=?", state, out, msg, id)
	}
}
func (s *Studio) render(ctx context.Context, id string, o RenderOptions) (string, error) {
	dir, err := s.ExportSource(o)
	if err != nil {
		return "", err
	}
	outdir := filepath.Join(s.root, "output")
	if err = os.MkdirAll(outdir, 0700); err != nil {
		return "", err
	}
	out := filepath.Join(outdir, id+"."+o.Format)
	binary := cli()
	args := []string{"render", dir, "--output", out, "--format", o.Format, "--fps", fmt.Sprint(o.FPS), "--workers", "1"}
	if strings.HasSuffix(strings.ToLower(binary), ".mjs") {
		args = append([]string{binary}, args...)
		binary = "node"
	} else if runtime.GOOS == "windows" && strings.HasSuffix(strings.ToLower(binary), ".cmd") {
		entry := filepath.Join(filepath.Dir(binary), "node_modules", "hyperframes", "bin", "hyperframes.mjs")
		if _, e := os.Stat(entry); e != nil {
			return "", errors.New("请将 MOTION_HYPERFRAMES_CLI 指向 hyperframes.mjs")
		}
		args = append([]string{entry}, args...)
		binary = "node"
	}
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Env = append(os.Environ(), "HYPERFRAMES_NO_TELEMETRY=1", "HYPERFRAMES_BROWSER_PATH="+browser())
	log, err := os.Create(filepath.Join(dir, "render.log"))
	if err != nil {
		return "", err
	}
	defer log.Close()
	cmd.Stdout = log
	cmd.Stderr = log
	if err = cmd.Run(); err != nil {
		return "", fmt.Errorf("%w · %s", err, log.Name())
	}
	return out, nil
}
