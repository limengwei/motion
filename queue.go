package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

type queuedRender struct {
	RenderOptions
	Revision    string   `json:"_revision,omitempty"`
	WorkspaceID string   `json:"_workspaceId,omitempty"`
	Cut         *TaskCut `json:"_cut,omitempty"`
	Transparent bool     `json:"_transparent,omitempty"`
}

// TaskCut 按任务时长与帧率换算转场的推荐切点和连续完全遮挡的帧区间（含首尾帧，第 0 帧起算）。
type TaskCut struct {
	AtFrame   int     `json:"atFrame"`
	AtSecond  float64 `json:"atSecond"`
	FromFrame int     `json:"fromFrame"`
	ToFrame   int     `json:"toFrame"`
	Covered   bool    `json:"covered"`
}

func computeTaskCut(c CutSpec, duration float64, fps int) TaskCut {
	total := duration * float64(fps)
	from := int(math.Ceil(c.From * total))
	to := int(math.Floor(c.To * total))
	at := int(math.Round(c.At * total))
	if from <= to {
		if at < from {
			at = from
		} else if at > to {
			at = to
		}
	}
	return TaskCut{AtFrame: at, AtSecond: float64(at) / float64(fps), FromFrame: from, ToFrame: to, Covered: from <= to}
}
type pendingTask struct {
	id    string
	input []byte
}
type BatchInput struct {
	Defaults RenderDefaults  `json:"defaults,omitempty"`
	Tasks    []RenderOptions `json:"tasks"`
}
type Batch struct {
	ID     string         `json:"id"`
	Tasks  []Task         `json:"tasks"`
	Counts map[string]int `json:"counts"`
}

func inherit(task RenderOptions, defaults RenderDefaults) RenderOptions {
	if task.Preset == nil {
		task.Preset = defaults.Preset
	}
	if len(defaults.Params) > 0 {
		merged := map[string]any{}
		for k, v := range defaults.Params {
			merged[k] = v
		}
		if task.Text != nil {
			delete(merged, "text")
		}
		if task.Subtitle != nil {
			delete(merged, "subtitle")
		}
		if task.Value != nil {
			delete(merged, "value")
		}
		if task.Color != "" {
			delete(merged, "color")
		}
		for k, v := range task.Params {
			merged[k] = v
		}
		task.Params = merged
	}
	if task.Orientation == "" {
		task.Orientation = defaults.Orientation
	}
	if task.Resolution == "" {
		task.Resolution = defaults.Resolution
	}
	if task.Format == "" {
		task.Format = defaults.Format
	}
	if task.FPS == 0 {
		task.FPS = defaults.FPS
	}
	if task.Duration == 0 {
		task.Duration = defaults.Duration
	}
	if task.DurationPolicy == "" {
		task.DurationPolicy = defaults.DurationPolicy
	}
	if task.Segments == nil {
		task.Segments = defaults.Segments
	}
	if task.Color == "" {
		task.Color = defaults.Color
	}
	if task.Text == nil {
		task.Text = defaults.Text
	}
	if task.Value == nil {
		task.Value = defaults.Value
	}
	if task.Subtitle == nil {
		task.Subtitle = defaults.Subtitle
	}
	if task.Image == nil {
		task.Image = defaults.Image
	}
	if task.OutputDir == "" {
		task.OutputDir = defaults.OutputDir
	}
	return task
}
func (s *Studio) ready() error {
	// 直接探测基础依赖；Environment 中的 doctor 增强仅供展示，不作为入队判据。
	if cli() == "" {
		return errors.New("未找到 HyperFrames CLI。请运行 npm install --global hyperframes@0.10.69，或设置 MOTION_HYPERFRAMES_CLI 后重启 Motion")
	}
	if browser() == "" {
		return errors.New("缺少 Chromium，请检查运行环境")
	}
	for _, n := range []string{"node", "ffmpeg", "ffprobe"} {
		if p, _ := exec.LookPath(n); p == "" {
			return fmt.Errorf("缺少 %s，请检查运行环境", n)
		}
	}
	return nil
}
func (s *Studio) Submit(o RenderOptions) (Task, error) {
	return s.submit(o, "desktop")
}
func (s *Studio) submit(o RenderOptions, origin string) (Task, error) {
	b, err := s.enqueue(BatchInput{Tasks: []RenderOptions{o}}, false, origin)
	if err != nil {
		return Task{}, err
	}
	return b.Tasks[0], nil
}
func (s *Studio) SubmitBatch(input BatchInput) (Batch, error) {
	return s.enqueue(input, true, "desktop")
}
func (s *Studio) enqueue(input BatchInput, group bool, origin string) (Batch, error) {
	if len(input.Tasks) == 0 {
		return Batch{}, errors.New("tasks 至少需要一项")
	}
	jobs := make([]pendingTask, len(input.Tasks))
	var reasons []string
	for i, item := range input.Tasks {
		o := inherit(item, input.Defaults)
		t, err := s.resolve(&o)
		if err == nil && o.OutputDir != "" {
			err = checkOutputDirectory(o.OutputDir)
		}
		if err == nil {
			jobs[i].id = uuid.NewString()
			var cut *TaskCut
			// 非等比策略改变了进度与时间的映射，切点换算不再可靠。
			if t.Cut != nil && o.Segments == nil && (o.DurationPolicy == "" || o.DurationPolicy == "scale") {
				c := computeTaskCut(*t.Cut, o.Duration, o.FPS)
				cut = &c
			}
			jobs[i].input, err = json.Marshal(queuedRender{RenderOptions: o, Revision: o.revision, Cut: cut, Transparent: t.Transparent})
		}
		if err != nil {
			reasons = append(reasons, fmt.Sprintf("tasks[%d] (%s): %v", i, item.ID, err))
		}
	}
	if len(reasons) > 0 {
		return Batch{}, errors.New(strings.Join(reasons, "\n"))
	}
	if err := s.ready(); err != nil {
		return Batch{}, err
	}
	return s.queuePrepared(jobs, group, origin)
}
func (s *Studio) queuePrepared(jobs []pendingTask, group bool, origin string) (Batch, error) {
	b := Batch{Counts: map[string]int{"queued": len(jobs)}}
	if group {
		b.ID = uuid.NewString()
	}
	tx, err := s.db.Begin()
	if err != nil {
		return Batch{}, err
	}
	defer tx.Rollback()
	for i, job := range jobs {
		task := Task{ID: job.id, State: "queued"}
		attachTaskCut(&task, string(job.input))
		if _, err = tx.Exec("INSERT INTO tasks(id,state,input) VALUES(?,'queued',?)", task.ID, string(job.input)); err != nil {
			return Batch{}, err
		}
		if _, err = tx.Exec("INSERT INTO task_history(task_id,origin,created_at) VALUES(?,?,?)", task.ID, origin, time.Now().UTC().Format(time.RFC3339Nano)); err != nil {
			return Batch{}, err
		}
		if group {
			if _, err = tx.Exec("INSERT INTO batch_items(batch_id,position,task_id) VALUES(?,?,?)", b.ID, i, task.ID); err != nil {
				return Batch{}, err
			}
		}
		b.Tasks = append(b.Tasks, task)
	}
	if err = tx.Commit(); err != nil {
		return Batch{}, err
	}
	s.notify()
	return b, nil
}
func checkOutputDirectory(dir string) error {
	if !filepath.IsAbs(dir) {
		return errors.New("outputDir 需要绝对路径")
	}
	f, err := os.CreateTemp(dir, ".motion-check-*")
	if err != nil {
		return fmt.Errorf("outputDir: %w", err)
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Remove(f.Name())
}
func (s *Studio) notify() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
func (s *Studio) BatchStatus(id string) (Batch, error) {
	rows, err := s.db.Query("SELECT id,state,output,detail,input FROM tasks JOIN batch_items ON id=task_id WHERE batch_id=? ORDER BY position", id)
	if err != nil {
		return Batch{}, err
	}
	defer rows.Close()
	b := Batch{ID: id, Counts: map[string]int{}}
	for rows.Next() {
		var t Task
		var raw string
		if err = rows.Scan(&t.ID, &t.State, &t.Output, &t.Detail, &raw); err != nil {
			return Batch{}, err
		}
		attachTaskCut(&t, raw)
		b.Tasks = append(b.Tasks, t)
		b.Counts[t.State]++
	}
	if err = rows.Err(); err != nil {
		return Batch{}, err
	}
	if len(b.Tasks) == 0 {
		return Batch{}, errors.New("批次不存在")
	}
	return b, nil
}
func (s *Studio) Status(id string) (Task, error) {
	var t Task
	var raw string
	err := s.db.QueryRow("SELECT id,state,output,detail,input FROM tasks WHERE id=?", id).Scan(&t.ID, &t.State, &t.Output, &t.Detail, &raw)
	if err == nil {
		attachTaskCut(&t, raw)
	}
	return t, err
}

func attachTaskCut(t *Task, raw string) {
	var input queuedRender
	if json.Unmarshal([]byte(raw), &input) == nil {
		t.Cut = input.Cut
	}
}
func (s *Studio) cancelTasks(where string, id string) error {
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	rows, err := s.db.Query("UPDATE tasks SET state='cancelled' WHERE state IN ('queued','running') AND "+where+" RETURNING id", id)
	if err != nil {
		return err
	}
	defer rows.Close()
	var stopping []context.CancelFunc
	for rows.Next() {
		var taskID string
		if err := rows.Scan(&taskID); err != nil {
			return err
		}
		if cancel := s.active[taskID]; cancel != nil {
			stopping = append(stopping, cancel)
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, cancel := range stopping {
		cancel()
	}
	return nil
}
func (s *Studio) CancelBatch(id string) (Batch, error) {
	if err := s.cancelTasks("id IN (SELECT task_id FROM batch_items WHERE batch_id=?)", id); err != nil {
		return Batch{}, err
	}
	return s.BatchStatus(id)
}
func (s *Studio) CancelTask(id string) (Task, error) {
	if err := s.cancelTasks("id=?", id); err != nil {
		return Task{}, err
	}
	return s.Status(id)
}
func (s *Studio) RetryTask(id string) (Task, error) {
	res, err := s.db.Exec("UPDATE tasks SET state='queued',attempts=0,detail='' WHERE id=? AND state='failed'", id)
	if err != nil {
		return Task{}, err
	}
	count, err := res.RowsAffected()
	if err != nil {
		return Task{}, err
	}
	if count != 1 {
		return Task{}, errors.New("仅可重试已失败的任务")
	}
	s.notify()
	return Task{ID: id, State: "queued"}, nil
}

type claimedTask struct {
	id, raw string
	attempt int
}

const maxRenderAttempts = 3

func (s *Studio) recoverQueue(ctx context.Context) error {
	// Only the process holding the local service port may reclaim interrupted work.
	if err := s.cleanOrphanSnapshots(ctx); err != nil {
		return err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,output,COALESCE(fingerprint,'') FROM tasks
		LEFT JOIN task_history ON task_id=id WHERE state='publishing'`)
	if err != nil {
		return err
	}
	type publication struct{ id, path, fingerprint string }
	var published []publication
	for rows.Next() {
		var item publication
		if err := rows.Scan(&item.id, &item.path, &item.fingerprint); err != nil {
			rows.Close()
			return err
		}
		published = append(published, item)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, item := range published {
		fp, err := fileFingerprint(item.path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err == nil && fp == item.fingerprint {
			if _, err := s.db.ExecContext(ctx, "UPDATE tasks SET state='completed',detail='' WHERE id=?", item.id); err != nil {
				return err
			}
		} else if _, err := s.db.ExecContext(ctx, "UPDATE tasks SET state='failed',output='',detail='无法确认成品身份，请检查输出目录' WHERE id=?", item.id); err != nil {
			return err
		}
	}
	_, err = s.db.ExecContext(ctx, "UPDATE tasks SET state=CASE WHEN attempts < ? THEN 'queued' ELSE 'failed' END,output='',detail='上次渲染中断' WHERE state IN ('running','publishing')", maxRenderAttempts)
	return err
}

func (s *Studio) claim(ctx context.Context) (claimedTask, context.Context, error) {
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	var t claimedTask
	if len(s.active) >= s.concurrency {
		return t, nil, sql.ErrNoRows
	}
	err := s.db.QueryRowContext(ctx, "UPDATE tasks SET state='running', attempts=attempts+1 WHERE id=(SELECT id FROM tasks WHERE state='queued' ORDER BY rowid LIMIT 1) RETURNING id,input,attempts").Scan(&t.id, &t.raw, &t.attempt)
	if err != nil {
		return t, nil, err
	}
	taskCtx, cancel := context.WithCancel(ctx)
	s.active[t.id] = cancel
	return t, taskCtx, nil
}
func (s *Studio) outputPath(id string, o RenderOptions) string {
	dir := o.OutputDir
	if dir == "" {
		dir = filepath.Join(s.root, "output")
	}
	return filepath.Join(dir, id+"."+o.Format)
}
func (s *Studio) finish(ctx context.Context, t claimedTask, options RenderOptions, staged string, renderErr error) error {
	s.queueMu.Lock()
	defer s.queueMu.Unlock()
	if cancel := s.active[t.id]; cancel != nil {
		cancel()
		delete(s.active, t.id)
	}
	defer s.notify()
	if staged != "" {
		defer os.Remove(staged)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	current, err := s.Status(t.id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil || current.State != "running" {
		return err
	}
	output := ""
	detail := ""
	state := "completed"
	if renderErr == nil {
		output = s.outputPath(t.id, options)
		if _, statErr := os.Lstat(output); errors.Is(statErr, os.ErrNotExist) {
			renderErr = s.preparePublication(t.id, staged, output)
			if renderErr == nil {
				renderErr = os.Rename(staged, output)
			}
		} else if statErr != nil {
			renderErr = statErr
		} else {
			renderErr = fmt.Errorf("输出文件已存在 %s", output)
		}
	}
	if renderErr != nil {
		output = ""
		detail = renderErr.Error()
		state = "failed"
		if t.attempt < maxRenderAttempts {
			state = "queued"
		}
	}
	_, err = s.db.Exec("UPDATE tasks SET state=?,output=?,detail=? WHERE id=?", state, output, detail, t.id)
	return err
}
func (s *Studio) worker(ctx context.Context) {
	var renders sync.WaitGroup
	defer renders.Wait()
	for ctx.Err() == nil {
		t, taskCtx, err := s.claim(ctx)
		if err == nil {
			renders.Go(func() { s.runClaimed(ctx, taskCtx, t) })
			continue
		}
		var retry <-chan time.Time
		if !errors.Is(err, sql.ErrNoRows) && ctx.Err() == nil {
			fmt.Fprintln(os.Stderr, "Motion queue:", err)
			retry = time.After(2 * time.Second)
		}
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		case <-retry:
		}
	}
}

func (s *Studio) runClaimed(ctx, taskCtx context.Context, t claimedTask) {
	var input queuedRender
	var staged string
	err := json.Unmarshal([]byte(t.raw), &input)
	if err == nil {
		staged, err = s.render(taskCtx, t.id, input)
	}
	if err = s.finish(ctx, t, input.RenderOptions, staged, err); err != nil && ctx.Err() == nil {
		fmt.Fprintln(os.Stderr, "Motion queue:", err)
	} else if err == nil && input.Transparent && input.Format == "webm" {
		s.warnFlattenedWebm(ctx, t.id, input.Duration/2)
	}
}

// 部分 Windows ffmpeg/libvpx-vp9 构建只写 ALPHA_MODE 标签而不输出 alpha 数据，
// 透明素材的 WebM 会被拍平为不透明；抽样检测并在任务详情中提示。
func (s *Studio) warnFlattenedWebm(ctx context.Context, id string, at float64) {
	task, err := s.Status(id)
	if err != nil || task.State != "completed" || task.Output == "" || task.Detail != "" {
		return
	}
	if !videoAlphaAllOpaque(task.Output, at) {
		return
	}
	_, _ = s.db.ExecContext(ctx, "UPDATE tasks SET detail=? WHERE id=? AND state='completed'",
		"本机 ffmpeg 的 VP9 编码未输出透明通道，WebM 透明已被拍平为不透明；建议改用 MOV（ProRes 4444）导出。", id)
}

func videoAlphaAllOpaque(video string, at float64) bool {
	frame, err := os.CreateTemp(filepath.Dir(video), ".alpha-*.png")
	if err != nil {
		return false
	}
	name := frame.Name()
	frame.Close()
	defer os.Remove(name)
	cmd := exec.Command("ffmpeg", "-v", "error", "-y", "-ss", fmt.Sprintf("%.3f", at), "-i", video, "-frames:v", "1", "-vf", "scale=8:8", "-pix_fmt", "rgba", name)
	if err := cmd.Run(); err != nil {
		return false
	}
	return pngAlphaAllOpaque(name)
}

func pngAlphaAllOpaque(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	img, err := png.Decode(file)
	if err != nil {
		return false
	}
	bounds := img.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if _, _, _, a := img.At(x, y).RGBA(); a < 65535 {
				return false
			}
		}
	}
	return true
}
