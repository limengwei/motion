// motionaccept 批量验收 CLI：启动 headless Motion 服务，遍历全部模板 × 两画幅
// 提交渲染并用 ffprobe 校验输出尺寸与时长，输出汇总表。退出码非零表示存在失败项。
//
// 用法：motionaccept -root <数据目录> [-bin motion.exe] [-resolution 1080p|4k] [-fps 30] [-timeout 30m]
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const mcpEndpoint = "http://127.0.0.1:19428/mcp"

type mcpClient struct {
	session string
	http    *http.Client
}

func (c *mcpClient) post(body map[string]any) (string, error) {
	raw, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequest(http.MethodPost, mcpEndpoint, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if c.session != "" {
		req.Header.Set("Mcp-Session-Id", c.session)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if c.session == "" {
		c.session = resp.Header.Get("Mcp-Session-Id")
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	text := string(data)
	if strings.TrimSpace(text) == "" {
		return "", nil
	}
	if strings.HasPrefix(text, "{") {
		return text, nil
	}
	for _, line := range strings.Split(text, "\n") {
		if after, ok := strings.CutPrefix(line, "data:"); ok {
			return strings.TrimSpace(after), nil
		}
	}
	return "", fmt.Errorf("unexpected MCP response: %.200s", text)
}

func (c *mcpClient) call(method string, params map[string]any) (map[string]any, error) {
	body := map[string]any{"jsonrpc": "2.0", "id": time.Now().UnixNano() % 1e6, "method": method}
	if params != nil {
		body["params"] = params
	}
	raw, err := c.post(body)
	if err != nil || raw == "" {
		return nil, err
	}
	var envelope struct {
		Result map[string]any `json:"result"`
		Error  *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err = json.Unmarshal([]byte(raw), &envelope); err != nil {
		return nil, err
	}
	if envelope.Error != nil {
		return nil, errors.New(envelope.Error.Message)
	}
	return envelope.Result, nil
}

// tool 调用 MCP 工具并解析首个 text 内容。
func (c *mcpClient) tool(name string, args map[string]any) (json.RawMessage, error) {
	result, err := c.call("tools/call", map[string]any{"name": name, "arguments": args})
	if err != nil {
		return nil, err
	}
	content, _ := result["content"].([]any)
	for _, item := range content {
		if entry, ok := item.(map[string]any); ok && entry["type"] == "text" {
			return json.RawMessage(entry["text"].(string)), nil
		}
	}
	return nil, fmt.Errorf("tool %s returned no text: %v", name, result)
}

type candidate struct {
	ID       string  `json:"id"`
	Duration float64 `json:"duration"`
}

type renderTask struct {
	ID     string `json:"id"`
	State  string `json:"state"`
	Output string `json:"output"`
	Detail string `json:"detail"`
}

func main() {
	root := flag.String("root", "", "Motion 应用数据目录（必填）")
	bin := flag.String("bin", "", "Motion 可执行文件路径；缺省在 PATH 与 bin/ 目录查找 motion.exe")
	resolution := flag.String("resolution", "1080p", "1080p 或 4k")
	fps := flag.Int("fps", 30, "渲染帧率")
	timeout := flag.Duration("timeout", 30*time.Minute, "单个任务的最长等待时间")
	flag.Parse()
	if *root == "" {
		fmt.Fprintln(os.Stderr, "用法：motionaccept -root <数据目录> [-bin motion.exe] [-resolution 1080p|4k] [-fps 30]")
		os.Exit(2)
	}
	motionBin := *bin
	if motionBin == "" {
		motionBin = findMotion()
	}
	if motionBin == "" {
		fmt.Fprintln(os.Stderr, "未找到 motion.exe，请用 -bin 指定路径")
		os.Exit(2)
	}

	server := exec.Command(motionBin, "-headless", "-data", *root)
	server.Stdout = os.Stderr
	server.Stderr = os.Stderr
	if err := server.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "启动服务失败：%v\n", err)
		os.Exit(2)
	}
	defer server.Process.Kill()

	client := &mcpClient{http: &http.Client{Timeout: 120 * time.Second}}
	if err := awaitReady(client); err != nil {
		fmt.Fprintf(os.Stderr, "服务未就绪：%v\n", err)
		os.Exit(2)
	}
	if _, err := client.call("initialize", map[string]any{
		"protocolVersion": "2024-11-05", "capabilities": map[string]any{},
		"clientInfo": map[string]any{"name": "motionaccept", "version": "1"},
	}); err != nil {
		fmt.Fprintf(os.Stderr, "MCP 初始化失败：%v\n", err)
		os.Exit(2)
	}
	_, _ = client.post(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})

	raw, err := client.tool("search_motion", map[string]any{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "搜索失败：%v\n", err)
		os.Exit(2)
	}
	var found struct {
		Items []candidate `json:"items"`
	}
	if err = json.Unmarshal(raw, &found); err != nil {
		fmt.Fprintf(os.Stderr, "解析搜索结果失败：%v\n", err)
		os.Exit(2)
	}
	sort.Slice(found.Items, func(i, j int) bool { return found.Items[i].ID < found.Items[j].ID })

	type outcome struct {
		id, orientation, state, note string
	}
	results := make([]outcome, 0, len(found.Items)*2)
	for _, item := range found.Items {
		for _, orientation := range []string{"landscape", "portrait"} {
			state, note := verify(client, item, orientation, *resolution, *fps, *timeout)
			results = append(results, outcome{item.ID, orientation, state, note})
			fmt.Printf("%-28s %-9s %-9s %s\n", item.ID, orientation, state, note)
		}
	}
	pass, fail := 0, 0
	for _, r := range results {
		if r.state == "done" {
			pass++
		} else {
			fail++
		}
	}
	fmt.Printf("\n合计 %d 项：通过 %d，失败 %d（%s）\n", len(results), pass, fail, *resolution)
	if fail > 0 {
		os.Exit(1)
	}
}

// verify 渲染一个模板×画幅并校验尺寸与时长。
func verify(client *mcpClient, item candidate, orientation, resolution string, fps int, timeout time.Duration) (state, note string) {
	raw, err := client.tool("render_motion", map[string]any{
		"id": item.ID, "orientation": orientation, "resolution": resolution,
		"format": "mp4", "fps": fps,
	})
	if err != nil {
		return "error", err.Error()
	}
	var task renderTask
	if err = json.Unmarshal(raw, &task); err != nil {
		return "error", "解析任务失败：" + err.Error()
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if raw, err = client.tool("get_render_task", map[string]any{"id": task.ID}); err == nil {
			task = renderTask{}
			if json.Unmarshal(raw, &task) == nil && (task.State == "done" || task.State == "failed" || task.State == "cancelled") {
				break
			}
		}
		time.Sleep(2 * time.Second)
	}
	if task.State != "done" {
		return task.State, firstLine(task.Detail)
	}
	width, height, duration, err := probe(task.Output)
	if err != nil {
		return "error", "ffprobe 失败：" + err.Error()
	}
	wantW, wantH := 1920, 1080
	if orientation == "portrait" {
		wantW, wantH = 1080, 1920
	}
	if resolution == "4k" {
		wantW *= 2
		wantH *= 2
	}
	if width != wantW || height != wantH {
		return "error", fmt.Sprintf("尺寸 %dx%d 应为 %dx%d", width, height, wantW, wantH)
	}
	if diff := duration - item.Duration; diff < -0.2 || diff > 0.2 {
		return "error", fmt.Sprintf("时长 %.2fs 应约 %.2fs", duration, item.Duration)
	}
	return "done", fmt.Sprintf("%dx%d %.2fs", width, height, duration)
}

func probe(path string) (width, height int, duration float64, err error) {
	out, err := exec.Command("ffprobe", "-v", "error", "-show_entries", "stream=width,height:format=duration", "-of", "json", path).Output()
	if err != nil {
		return 0, 0, 0, err
	}
	var info struct {
		Streams []struct {
			Width  int `json:"width"`
			Height int `json:"height"`
		} `json:"streams"`
		Format struct {
			Duration string `json:"duration"`
		} `json:"format"`
	}
	if err = json.Unmarshal(out, &info); err != nil {
		return 0, 0, 0, err
	}
	if len(info.Streams) == 0 {
		return 0, 0, 0, errors.New("无视频流")
	}
	duration, err = parseSeconds(info.Format.Duration)
	if err != nil {
		return 0, 0, 0, err
	}
	return info.Streams[0].Width, info.Streams[0].Height, duration, nil
}

func parseSeconds(text string) (float64, error) {
	var value float64
	if _, err := fmt.Sscanf(strings.TrimSpace(text), "%f", &value); err != nil {
		return 0, fmt.Errorf("解析时长 %q: %w", text, err)
	}
	return value, nil
}

func awaitReady(client *mcpClient) error {
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := client.call("tools/list", nil); err == nil {
			return nil
		}
		time.Sleep(500 * time.Millisecond)
	}
	return errors.New("30 秒内服务未响应（请确认 19428 端口未被其他 Motion 实例占用）")
}

func findMotion() string {
	if p, err := exec.LookPath("motion.exe"); err == nil {
		return p
	}
	for _, candidate := range []string{"bin/motion.exe", "bin/motion-candidate.exe", "motion.exe"} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			if abs, err := filepath.Abs(candidate); err == nil {
				return abs
			}
		}
	}
	return ""
}

func firstLine(text string) string {
	text = strings.TrimSpace(text)
	if idx := strings.IndexByte(text, '\n'); idx >= 0 {
		text = text[:idx]
	}
	return text
}
