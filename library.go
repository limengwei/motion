package main

import (
	"bytes"
	"context"
	"crypto/sha256"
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
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/google/uuid"
	_ "modernc.org/sqlite"
	pack "motion/studio"
)

//go:embed studio/frame.html studio/motion.js studio/templates.json studio/AUTHORING.md studio/motion.schema.json studio/examples/data.counter/motion.json
var source embed.FS

type Template struct {
	Previews    map[string]StillPaths `json:"previews,omitempty"`
	Transparent bool                  `json:"transparent"`
	Loop        bool                  `json:"loop"`
	Revision    string                `json:"revision,omitempty"`
	Tags        []string              `json:"tags,omitempty"`
	CatalogID   string                `json:"catalogId,omitempty"`
	Cut         *CutSpec              `json:"cut,omitempty"`
	// Favorite 标记用户收藏；按模板 ID 稳定标识，不随包版本变化。
	Favorite bool `json:"favorite"`
	// Phases 是时间相位（入场、停留、退场占原生时长的比例），供 hold 策略与分段调整使用。
	Phases *[3]float64 `json:"phases,omitempty"`
	// DurationPolicy 声明素材包支持的时长策略与范围；内置模板缺省支持全部策略，不填。
	DurationPolicy *pack.DurationPolicySpec `json:"durationPolicy,omitempty"`
	ID             string                   `json:"id"`
	Name           string                   `json:"name"`
	Category       string                   `json:"category"`
	Description    string                   `json:"description"`
	Duration       float64                  `json:"duration"`
	Color          string                   `json:"color"`
	Text           string                   `json:"text"`
	Subtitle       string                   `json:"subtitle,omitempty"`
	Value          float64                  `json:"value,omitempty"`
	Image          string                   `json:"image,omitempty"`

	// NativeDuration 是模板声明的默认时长，供时长策略换算原生节奏。
	NativeDuration float64 `json:"-"`
}

// 转场以总时长的比例声明完全遮挡区间与推荐切点，实际帧数按任务时长和帧率换算。
type CutSpec struct {
	At   float64 `json:"at"`
	From float64 `json:"from"`
	To   float64 `json:"to"`
}

type RenderOptions struct {
	revision string
	ID       string `json:"id"`
	RenderDefaults
}
type RenderDefaults struct {
	Preset         *string         `json:"preset,omitempty"`
	Params         map[string]any  `json:"params,omitempty"`
	OutputDir      string          `json:"outputDir,omitempty"`
	Orientation    string          `json:"orientation,omitempty"`
	Resolution     string          `json:"resolution,omitempty"`
	Format         string          `json:"format,omitempty"`
	FPS            int             `json:"fps,omitempty"`
	Duration       float64         `json:"duration,omitempty"`
	DurationPolicy string          `json:"durationPolicy,omitempty"`
	Segments       *TimingSegments `json:"segments,omitempty"`
	Text           *string         `json:"text,omitempty"`
	Color          string          `json:"color,omitempty"`
	Value          *float64        `json:"value,omitempty"`
	Subtitle       *string         `json:"subtitle,omitempty"`
	Image          *string         `json:"image,omitempty"`
}

// TimingSegments 显式指定入场、停留和退场时长，三段之和须等于总时长。
type TimingSegments struct {
	Enter float64 `json:"enter"`
	Hold  float64 `json:"hold"`
	Exit  float64 `json:"exit"`
}
type Task struct {
	ID     string   `json:"id"`
	State  string   `json:"state"`
	Output string   `json:"output"`
	Detail string   `json:"detail"`
	Cut    *TaskCut `json:"cut,omitempty"`
}
type Studio struct {
	stillWake       chan struct{}
	stillSlot       chan struct{}
	builtinRevision string
	packMu          sync.RWMutex
	previewMu       sync.Mutex
	packs           map[string]installedPack
	queueMu         sync.Mutex
	active          map[string]context.CancelFunc
	concurrency     int
	db              *sql.DB
	root            string
	items           []Template
	wake            chan struct{}
	Endpoint        string
}

func openStudio(ctx context.Context, root string) (*Studio, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(root, 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", filepath.Join(root, "studio.db"))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Studio{db: db, root: root, wake: make(chan struct{}, 1), active: make(map[string]context.CancelFunc)}
	s.stillWake = make(chan struct{}, 1)
	s.stillSlot = make(chan struct{}, 1)
	s.builtinRevision = builtinPreviewRevision()
	raw, err := source.ReadFile("studio/templates.json")
	if err == nil {
		err = json.Unmarshal(raw, &s.items)
		for i := range s.items {
			s.items[i].Transparent = true
			s.items[i].CatalogID = builtinSlots[s.items[i].ID]
		}
	}
	if err == nil {
		_, err = db.Exec("CREATE TABLE IF NOT EXISTS tasks(id TEXT PRIMARY KEY,state TEXT NOT NULL,input TEXT NOT NULL,output TEXT NOT NULL DEFAULT '',detail TEXT NOT NULL DEFAULT '',attempts INTEGER NOT NULL DEFAULT 0); CREATE TABLE IF NOT EXISTS batch_items(batch_id TEXT NOT NULL, position INTEGER NOT NULL, task_id TEXT NOT NULL UNIQUE, PRIMARY KEY(batch_id,position)); CREATE TABLE IF NOT EXISTS preview_cache(key TEXT PRIMARY KEY, task_id TEXT NOT NULL, path TEXT NOT NULL)")
	}
	if err == nil {
		_, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS task_history (
			task_id TEXT PRIMARY KEY, origin TEXT NOT NULL,
			created_at TEXT NOT NULL DEFAULT '', fingerprint TEXT NOT NULL DEFAULT ''
		);
		CREATE TABLE IF NOT EXISTS workspaces (
			id TEXT PRIMARY KEY, directory TEXT NOT NULL UNIQUE, options TEXT NOT NULL
		);
		CREATE TABLE IF NOT EXISTS favorites (
			template_id TEXT PRIMARY KEY, added_at TEXT NOT NULL
		)`)
	}
	if err != nil {
		db.Close()
		return nil, err
	}

	if err := s.loadQueueSettings(ctx); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.loadAppSettings(ctx); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.loadPacks(); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := s.rescan(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}
func (s *Studio) Search(query string) []Template {
	out := []Template{}
	q := strings.ToLower(strings.TrimSpace(query))
	favorites := s.favoriteIDs()
	s.packMu.RLock()
	all := append([]Template{}, s.items...)
	for _, p := range s.packs {
		all = append(all, asTemplate(p.manifest, p.state.Active))
	}
	s.packMu.RUnlock()
	imported := all[len(s.items):]
	sort.Slice(imported, func(i, j int) bool { return imported[i].ID < imported[j].ID })
	for _, item := range all {
		item.Favorite = favorites[item.ID]
		if strings.Contains(strings.ToLower(item.Name+" "+item.ID+" "+item.Category+" "+item.Description+" "+item.CatalogID+" "+strings.Join(item.Tags, " ")), q) {
			item.Previews = s.defaultStills(item)
			out = append(out, item)
		}
	}
	return out
}

// favoriteIDs 读取收藏集合；收藏按模板 ID 稳定标识，包版本切换不影响。
func (s *Studio) favoriteIDs() map[string]bool {
	rows, err := s.db.Query("SELECT template_id FROM favorites")
	if err != nil {
		return map[string]bool{}
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			out[id] = true
		}
	}
	return out
}

// ToggleFavorite 收藏或取消收藏模板；模板不存在时返回错误。
func (s *Studio) ToggleFavorite(id string) error {
	s.packMu.RLock()
	known := false
	for _, item := range s.items {
		if item.ID == id {
			known = true
			break
		}
	}
	if !known {
		_, known = s.packs[id]
	}
	s.packMu.RUnlock()
	if !known {
		return errors.New("未知动效")
	}
	res, err := s.db.Exec("DELETE FROM favorites WHERE template_id=?", id)
	if err != nil {
		return err
	}
	if deleted, _ := res.RowsAffected(); deleted > 0 {
		return nil
	}
	_, err = s.db.Exec("INSERT INTO favorites(template_id, added_at) VALUES(?, datetime('now'))", id)
	return err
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
		installed, ok := s.installed(o.ID)
		if !ok {
			return t, errors.New("未知动效")
		}
		m := installed.manifest
		if o.revision == "" {
			o.revision = installed.state.Active
		}
		packDir, err := s.packDirFor(o.ID, o.revision)
		if err != nil {
			return t, err
		}
		if o.revision != installed.state.Active {
			if m, err = pack.Load(packDir); err != nil {
				return t, err
			}
		}
		t = asTemplate(m, o.revision)
		values, err := m.Values(packDir, o.presetName(), packValues(*o))
		if err != nil {
			return t, err
		}
		for name, value := range values {
			path, ok := value.(string)
			if !ok || !filepath.IsAbs(path) || !isImagePath(path) {
				continue
			}
			if info, statErr := os.Stat(path); statErr != nil || !info.Mode().IsRegular() {
				return t, fmt.Errorf("参数 %s 的图片路径不可用：%s", name, path)
			}
		}
	} else if o.presetName() != "" {
		return t, errors.New("内置样例没有此风格预设")
	} else if len(o.Params) > 0 {
		return t, errors.New("内置样例使用顶层参数；params 适用于 v1 素材包")
	}
	if o.Orientation == "" {
		o.Orientation = "landscape"
	}
	if o.Resolution == "" {
		o.Resolution = "1080p"
	}
	if err := o.resolveEncoding(); err != nil {
		return t, err
	}
	if o.Duration == 0 {
		o.Duration = t.Duration
	}
	if !(o.Orientation == "portrait" || o.Orientation == "landscape") || !(o.Resolution == "1080p" || o.Resolution == "4k") || o.Duration <= 0 || o.Duration > 600 || math.IsNaN(o.Duration) {
		return t, errors.New("无效画幅、分辨率或时长")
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
	if o.Image != nil {
		if err := checkInputImage(*o.Image); err != nil {
			return t, err
		}
		t.Image = *o.Image
	}
	if err := validateTiming(t, o); err != nil {
		return t, err
	}
	t.NativeDuration = t.Duration
	t.Duration = o.Duration
	return t, nil
}

func validateTiming(t Template, o *RenderOptions) error {
	if o.DurationPolicy != "" || o.Segments != nil {
		allowed, phases, durationRange := []string{"scale", "fixed", "loop", "hold"}, t.Phases, (*[2]float64)(nil)
		if o.revision != "" {
			spec := t.DurationPolicy
			if spec == nil || len(spec.Allowed) == 0 {
				return errors.New("素材包暂不支持时长策略")
			}
			allowed, phases, durationRange = spec.Allowed, spec.Phases, spec.Range
			if o.DurationPolicy == "" {
				o.DurationPolicy = spec.Default
			}
		}
		if o.DurationPolicy == "" {
			o.DurationPolicy = "hold"
		}
		if !slices.Contains(allowed, o.DurationPolicy) {
			return fmt.Errorf("durationPolicy 应为 %s 之一", strings.Join(allowed, "、"))
		}
		if durationRange != nil && (o.Duration < durationRange[0] || o.Duration > durationRange[1]) {
			return fmt.Errorf("duration 应在 [%g,%g] 秒内", durationRange[0], durationRange[1])
		}
		if o.Segments != nil && o.DurationPolicy != "hold" {
			return errors.New("segments 仅适用于 hold 策略")
		}
		if o.DurationPolicy == "hold" {
			if phases == nil {
				return errors.New("该模板不支持 hold 策略")
			}
			if o.Segments != nil {
				s := *o.Segments
				if s.Enter < 0 || s.Hold < 0 || s.Exit < 0 || math.Abs(s.Enter+s.Hold+s.Exit-o.Duration) > 1e-9 {
					return errors.New("segments 三段之和应等于总时长且各项非负")
				}
			}
		}
	}
	return nil
}

var imageExtensions = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".webp": true}

func isImagePath(path string) bool {
	return imageExtensions[strings.ToLower(filepath.Ext(path))]
}

func checkInputImage(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("image 需要本机绝对路径")
	}
	if !isImagePath(path) {
		return errors.New("图片需为 PNG、JPEG 或 WebP")
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("图片文件不可用：%s", path)
	}
	return nil
}

// copyInputImage 把外部图片复制进渲染目录，返回可在 HTML 中引用的相对路径。
func copyInputImage(dir, path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(path))
	name := fmt.Sprintf("%x%s", sum[:8], strings.ToLower(filepath.Ext(path)))
	if err := os.MkdirAll(filepath.Join(dir, "inputs"), 0700); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, "inputs", name), data, 0600); err != nil {
		return "", err
	}
	return "inputs/" + name, nil
}

// 打包渲染目录中的 __PARAMS__ 引用外部绝对路径时，把图片复制进来并改写为相对路径，保持快照自包含。
func embedInputImages(dir string, values map[string]any) error {
	var raw []byte
	for _, value := range values {
		path, ok := value.(string)
		if !ok || !filepath.IsAbs(path) || !isImagePath(path) {
			continue
		}
		if raw == nil {
			data, err := os.ReadFile(filepath.Join(dir, "index.html"))
			if err != nil {
				return err
			}
			raw = data
		}
		name, err := copyInputImage(dir, path)
		if err != nil {
			return fmt.Errorf("复制输入图片 %s：%w", path, err)
		}
		old, _ := json.Marshal(path)
		replacement, _ := json.Marshal(name)
		raw = bytes.ReplaceAll(raw, old, replacement)
	}
	if raw != nil {
		return os.WriteFile(filepath.Join(dir, "index.html"), raw, 0600)
	}
	return nil
}

// timingScript 在页面注入时长策略配置与适配器（内置样例与 v1 素材包通用）：
// scale 等比（默认）、fixed 固定原生节奏、loop 循环填充、hold 调整停留或按分段重排节奏。
func timingScript(native float64, phases *[3]float64, o RenderOptions) string {
	policy := o.DurationPolicy
	if policy == "" || policy == "scale" {
		if o.Segments == nil {
			return ""
		}
		policy = "hold"
	}
	cfg := struct {
		Policy   string          `json:"policy"`
		Duration float64         `json:"duration"`
		Native   float64         `json:"native"`
		Phases   *[3]float64     `json:"phases,omitempty"`
		Segments *TimingSegments `json:"segments,omitempty"`
	}{Policy: policy, Duration: o.Duration, Native: native}
	if policy == "hold" {
		cfg.Phases = phases
		cfg.Segments = o.Segments
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return ""
	}
	return `<script>window.__MOTION_TIMING__=` + string(data) + `;</script>` + builtinTimingAdapter
}

const builtinTimingAdapter = `<script>(function(){
var c=window.__MOTION_TIMING__;if(!c)return;
var tl=window.__timelines&&window.__timelines.motion;if(!tl)return;
if(c.policy==='fixed'||c.policy==='loop'){
// The renderer seeks the root by absolute seconds, ignoring its playback rate.
// Map each export time back to the original animation, including canvas callbacks.
tl.pause(0).repeat(0);
var clock={
  get seconds(){return 0},
  set seconds(t){
    var local=c.policy==='loop'?t%c.native:Math.min(t,c.native);
    tl.time(local*c.duration/c.native,false);
  }
};
window.__timelines.motion=gsap.timeline({paused:true}).to(clock,{
  seconds:c.duration,duration:c.duration,ease:'none'
});
return;
}
var p=c.phases;if(!p)return;
var e=c.segments?c.segments.enter:c.native*p[0];
var x=c.segments?c.segments.exit:c.native*p[2];
if(c.duration-e-x<0)return;
var pe=p[0],px=1-p[2],a=e/c.duration,b=1-x/c.duration;
var tw=tl.getChildren(false,true,true)[0];
if(!tw)return;
tw.vars.ease=function(t){
if(t<a)return pe*(a?t/a:0);
if(t>=b)return px+(1-px)*((t-b)/(1-b||1));
return pe+(px-pe)*((t-a)/((b-a)||1));
};
tw.invalidate();
})();</script>`

func (s *Studio) ExportSource(o RenderOptions) (string, error) {
	w, err := s.createWorkspace(o)
	return w.Directory, err
}

func (s *Studio) stageSource(o *RenderOptions) (string, error) {
	t, err := s.resolve(o)
	if err != nil {
		return "", err
	}
	if o.revision != "" {
		parent := filepath.Join(s.root, "workspace")
		if err = os.MkdirAll(parent, 0700); err != nil {
			return "", err
		}
		src, err := s.packDirFor(o.ID, o.revision)
		if err != nil {
			return "", err
		}
		m, err := pack.Load(src)
		if err != nil {
			return "", err
		}
		gsap, err := gsapAsset()
		if err != nil {
			return "", err
		}
		dir, err := pack.Stage(src, m, o.Orientation, o.Resolution, o.presetName(), packValues(*o), o.Duration, parent, gsap)
		if err != nil {
			return "", err
		}
		var phases *[3]float64
		if m.DurationPolicy != nil {
			phases = m.DurationPolicy.Phases
		}
		if script := timingScript(m.Duration, phases, *o); script != "" {
			entry := filepath.Join(dir, "index.html")
			raw, readErr := os.ReadFile(entry)
			if readErr != nil {
				os.RemoveAll(dir)
				return "", readErr
			}
			if updated := strings.Replace(string(raw), "</body>", script+"</body>", 1); updated == string(raw) {
				os.RemoveAll(dir)
				return "", errors.New("素材包入口缺少 </body>，无法注入时长策略")
			} else if err = os.WriteFile(entry, []byte(updated), 0600); err != nil {
				os.RemoveAll(dir)
				return "", err
			}
		}
		if err := embedInputImages(dir, packValues(*o)); err != nil {
			os.RemoveAll(dir)
			return "", err
		}
		return dir, nil
	}
	dir := filepath.Join(s.root, "workspace", uuid.NewString())
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	complete := false
	defer func() {
		if !complete {
			os.RemoveAll(dir)
		}
	}()
	width, height := 1920, 1080
	if o.Orientation == "portrait" {
		width, height = height, width
	}
	if o.Resolution == "4k" {
		width *= 2
		height *= 2
	}
	raw, _ := source.ReadFile("studio/frame.html")
	if t.Image != "" {
		name, err := copyInputImage(dir, t.Image)
		if err != nil {
			return "", err
		}
		t.Image = name
	}
	// phases 与 durationPolicy 是编排元数据，不属于渲染参数，注入页面时剔除。
	t2 := t
	t2.Phases = nil
	t2.DurationPolicy = nil
	params, err := json.Marshal(t2)
	if err != nil {
		return "", err
	}
	html := strings.NewReplacer("__W__", fmt.Sprint(width), "__H__", fmt.Sprint(height), "__D__", fmt.Sprint(t.Duration), "__PARAMS__", string(params)).Replace(string(raw))
	if script := timingScript(t.NativeDuration, t.Phases, *o); script != "" {
		html = strings.Replace(html, "</body>", script+"</body>", 1)
	}
	js, _ := source.ReadFile("studio/motion.js")
	gsap, err := gsapAsset()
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
	complete = true
	return dir, nil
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
	// CLI 可用时用 doctor 的版本详情补充展示；doctor 不可用不影响基础探测。
	if out["HyperFrames"] != "" {
		if ready, details, err := doctorReport(); err == nil {
			out["Doctor"] = fmt.Sprintf("renderReady=%v", ready)
			for key, name := range map[string]string{"node": "Node.js", "ffmpeg": "FFmpeg", "ffprobe": "FFprobe"} {
				if detail := details[name]; detail != "" {
					out[key] = detail
				}
			}
		}
	}
	return out
}

// ProbeRender 提交一段 1 秒内置样例试渲染，用于在设置页验证依赖与队列健康（origin=probe）。
func (s *Studio) ProbeRender() (Task, error) {
	return s.submit(RenderOptions{ID: "data.counter", RenderDefaults: RenderDefaults{Duration: 1, Format: "mp4"}}, "probe")
}
func (s *Studio) render(ctx context.Context, id string, input queuedRender) (string, error) {
	o := input.RenderOptions
	o.revision = input.Revision
	var dir string
	var err error
	if input.WorkspaceID != "" {
		dir, err = s.stageSnapshot(id)
	} else {
		dir, err = s.stageSource(&o)
	}
	if err != nil {
		return "", err
	}
	outdir := filepath.Dir(s.outputPath(id, o))
	if err = os.MkdirAll(outdir, 0700); err != nil {
		return "", err
	}
	out := filepath.Join(outdir, "."+id+"-"+uuid.NewString()+".partial."+o.Format)
	args := []string{"render", dir, "--output", out, "--format", o.Format, "--fps", fmt.Sprint(o.FPS), "--workers", "1"}
	cmd := hyperframesCommand(ctx, args...)
	log, err := os.Create(filepath.Join(dir, "render.log"))
	if err != nil {
		return "", err
	}
	defer log.Close()
	cmd.Stdout = log
	cmd.Stderr = log
	if err = cmd.Run(); err != nil {
		os.Remove(out)
		return "", fmt.Errorf("%w · %s", err, log.Name())
	}
	return out, nil
}
func hyperframesCommand(ctx context.Context, args ...string) *exec.Cmd {
	binary := cli()
	if strings.HasSuffix(strings.ToLower(binary), ".mjs") {
		args = append([]string{binary}, args...)
		binary = "node"
	}
	cmd := exec.CommandContext(ctx, binary, args...)
	if runtime.GOOS == "windows" {
		// The CLI spawns Chromium and FFmpeg. Stop the render's whole process tree.
		cmd.Cancel = func() error {
			kill := filepath.Join(os.Getenv("SystemRoot"), "System32", "taskkill.exe")
			if err := exec.Command(kill, "/PID", fmt.Sprint(cmd.Process.Pid), "/T", "/F").Run(); err != nil {
				return cmd.Process.Kill()
			}
			return nil
		}
	}
	cmd.Env = append(os.Environ(), "HYPERFRAMES_NO_TELEMETRY=1", "HYPERFRAMES_BROWSER_PATH="+browser())
	return cmd
}
func gsapAsset() ([]byte, error) {
	return assets.ReadFile("frontend/dist/motion/data.counter/landscape/gsap.min.js")
}
func asTemplate(m pack.Manifest, revision string) Template {
	t := Template{Transparent: m.Transparent, Loop: m.Loop, ID: m.ID, Name: m.Name, Category: m.Category, Duration: m.Duration, Description: m.Description, Tags: m.Tags, CatalogID: m.CatalogID, Revision: revision, DurationPolicy: m.DurationPolicy}
	if m.Cut != nil {
		t.Cut = &CutSpec{At: m.Cut.At, From: m.Cut.From, To: m.Cut.To}
	}
	return t
}
func packValues(o RenderOptions) map[string]any {
	values := map[string]any{}
	if o.Text != nil {
		values["text"] = *o.Text
	}
	if o.Color != "" {
		values["color"] = o.Color
	}
	if o.Value != nil {
		values["value"] = *o.Value
	}
	if o.Subtitle != nil {
		values["subtitle"] = *o.Subtitle
	}
	for k, v := range o.Params {
		values[k] = v
	}
	return values
}

func (o RenderOptions) presetName() string {
	if o.Preset == nil {
		return ""
	}
	return *o.Preset
}

type SearchResult struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Category    string  `json:"category"`
	CatalogID   string  `json:"catalogId,omitempty"`
	Description string  `json:"description"`
	Duration    float64 `json:"duration"`
	Transparent bool    `json:"transparent"`
	Loop        bool    `json:"loop"`
	CoverPath   string  `json:"coverPath,omitempty"`
	SheetPath   string  `json:"sheetPath,omitempty"`
	Favorite    bool    `json:"favorite"`
	// DurationPolicy 声明 v1 素材包支持的时长策略；为空表示该素材不支持策略请求。
	DurationPolicy *pack.DurationPolicySpec `json:"durationPolicy,omitempty"`
}

func (s *Studio) searchMCP(in SearchInput) []SearchResult {
	// semantic 为语义检索预留：当前退化为与 query 合并后的多词 AND 关键词匹配。
	var semanticWords []string
	pool := s.Search(in.Query)
	if in.Semantic != "" {
		semanticWords = strings.Fields(strings.ToLower(in.Query + " " + in.Semantic))
		pool = s.Search("")
	}
	results := []SearchResult{}
	for _, t := range pool {
		if semanticWords != nil {
			haystack := strings.ToLower(t.Name + " " + t.ID + " " + t.Category + " " + t.Description + " " + t.CatalogID + " " + strings.Join(t.Tags, " "))
			matched := true
			for _, word := range semanticWords {
				if !strings.Contains(haystack, word) {
					matched = false
					break
				}
			}
			if !matched {
				continue
			}
		}
		if in.Category != "" && t.Category != in.Category || in.Transparent != nil && *in.Transparent != t.Transparent || in.Favorite != nil && *in.Favorite != t.Favorite {
			continue
		}
		if in.Tag != "" {
			matched := false
			for _, tag := range t.Tags {
				if strings.EqualFold(in.Tag, tag) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
		}
		p := t.Previews[in.Orientation]
		results = append(results, SearchResult{ID: t.ID, Name: t.Name, Category: t.Category, CatalogID: t.CatalogID, Description: t.Description, Duration: t.Duration, Transparent: t.Transparent, Loop: t.Loop, CoverPath: p.Cover, SheetPath: p.Sheet, Favorite: t.Favorite, DurationPolicy: t.DurationPolicy})
	}
	return results
}
func authoringSpec() (map[string]any, error) {
	guide, err := source.ReadFile("studio/AUTHORING.md")
	if err != nil {
		return nil, err
	}
	out := map[string]any{"guide": string(guide)}
	for key, path := range map[string]string{"schema": "studio/motion.schema.json", "example": "studio/examples/data.counter/motion.json"} {
		data, err := source.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var obj map[string]any
		if err = json.Unmarshal(data, &obj); err != nil {
			return nil, err
		}
		out[key] = obj
	}
	return out, nil
}
