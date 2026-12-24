// Command motionpack validates an authoring package and stages a local HyperFrames project.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
)

type manifest struct {
	ID, CatalogID, Category string
	Duration                float64
	Cut                     *struct{ At, From, To float64 }
	Parameters              map[string]*jsonschema.Schema
}

func readJSON(path string, dest any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, dest); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

func loadManifest(dir string) (manifest, error) {
	var m manifest
	var schema jsonschema.Schema
	if err := readJSON("studio/motion.schema.json", &schema); err != nil {
		return m, err
	}
	rules, err := schema.Resolve(nil)
	if err != nil {
		return m, err
	}
	data, err := os.ReadFile(filepath.Join(dir, "motion.json"))
	if err != nil {
		return m, err
	}
	var raw any
	if err := json.Unmarshal(data, &raw); err != nil {
		return m, err
	}
	if err := rules.Validate(raw); err != nil {
		return m, fmt.Errorf("motion.json: %w", err)
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return m, err
	}
	categories := map[string][2]string{
		"文字": {"T", "text"}, "数据": {"D", "data"}, "标注": {"A", "annotation"}, "转场": {"TR", "transition"},
		"背景": {"BG", "background"}, "UI": {"U", "ui"}, "包装": {"P", "packaging"}, "图形": {"G", "shape"},
	}
	category := categories[m.Category]
	if strings.TrimRight(m.CatalogID, "0123456789") != category[0] || strings.Split(m.ID, ".")[0] != category[1] || filepath.Base(filepath.Clean(dir)) != m.ID {
		return m, errors.New("请核对目录名、模板 ID、分类和认领编号")
	}
	if m.Cut != nil && (m.Cut.From > m.Cut.At || m.Cut.At > m.Cut.To) {
		return m, errors.New("推荐切点必须位于安全区间内")
	}
	return m, nil
}

func parameters(m manifest, overrides string) (map[string]any, error) {
	result := map[string]any{}
	var values map[string]any
	if overrides != "" {
		if err := readJSON(overrides, &values); err != nil {
			return nil, err
		}
		if values == nil {
			return nil, errors.New("参数文件应为 JSON 对象")
		}
	}
	for name := range values {
		if _, ok := m.Parameters[name]; !ok {
			return nil, fmt.Errorf("未知参数 %s", name)
		}
	}
	for name, definition := range m.Parameters {
		resolved, err := definition.Resolve(&jsonschema.ResolveOptions{ValidateDefaults: true})
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		value, ok := values[name]
		if !ok {
			if err := json.Unmarshal(definition.Default, &value); err != nil {
				return nil, fmt.Errorf("%s.default: %w", name, err)
			}
		}
		if err := resolved.Validate(value); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		result[name] = value
	}
	return result, nil
}

func stage(dir, orientation, resolution, overrides string, duration float64) (string, error) {
	m, err := loadManifest(dir)
	if err != nil {
		return "", err
	}
	params, err := parameters(m, overrides)
	if err != nil {
		return "", err
	}
	if duration == 0 {
		duration = m.Duration
	}
	if math.IsNaN(duration) || duration <= 0 || duration > 600 {
		return "", errors.New("duration 应在 (0,600] 秒内")
	}
	params["duration"] = duration
	w, h := 1920, 1080
	switch orientation {
	case "landscape":
	case "portrait":
		w, h = h, w
	default:
		return "", errors.New("画幅应为 landscape 或 portrait")
	}
	switch resolution {
	case "1080p":
	case "4k":
		w *= 2
		h *= 2
	default:
		return "", errors.New("分辨率应为 1080p 或 4k")
	}

	entry, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		return "", err
	}
	special, err := os.ReadFile(filepath.Join(dir, orientation+".html"))
	if err == nil {
		entry = special
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	for _, token := range []string{"__W__", "__H__", "__D__", "__PARAMS__"} {
		if !strings.Contains(string(entry), token) {
			return "", fmt.Errorf("%s 入口缺少 %s", orientation, token)
		}
	}
	values, err := json.Marshal(params)
	if err != nil {
		return "", err
	}
	html := strings.NewReplacer("__W__", fmt.Sprint(w), "__H__", fmt.Sprint(h), "__D__", fmt.Sprint(duration), "__PARAMS__", string(values)).Replace(string(entry))
	out, err := os.MkdirTemp("", m.ID+"-")
	if err != nil {
		return "", err
	}
	complete := false
	defer func() {
		if !complete {
			os.RemoveAll(out)
		}
	}()
	if err := os.WriteFile(filepath.Join(out, "index.html"), []byte(html), 0600); err != nil {
		return "", err
	}
	for name, src := range map[string]string{"motion.js": filepath.Join(dir, "motion.js"), "gsap.min.js": "frontend/node_modules/gsap/dist/gsap.min.js"} {
		data, err := os.ReadFile(src)
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(out, name), data, 0600); err != nil {
			return "", err
		}
	}
	assets := filepath.Join(dir, "assets")
	if _, err := os.Lstat(assets); err == nil {
		if err := filepath.WalkDir(assets, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && !d.Type().IsRegular() {
				return fmt.Errorf("资源必须为本地普通文件 %s", path)
			}
			return nil
		}); err != nil {
			return "", err
		}
		if err := os.CopyFS(filepath.Join(out, "assets"), os.DirFS(assets)); err != nil {
			return "", err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	complete = true
	return out, nil
}

func main() {
	orientation := flag.String("orientation", "landscape", "landscape 或 portrait")
	resolution := flag.String("resolution", "1080p", "1080p 或 4k")
	params := flag.String("params", "", "参数覆盖 JSON 文件")
	duration := flag.Float64("duration", 0, "时长（秒），默认取模板值")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "用法：go run ./cmd/motionpack [选项] <素材包目录>")
		os.Exit(2)
	}
	out, err := stage(flag.Arg(0), *orientation, *resolution, *params, *duration)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(out)
}
