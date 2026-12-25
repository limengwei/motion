package motionpack

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/google/jsonschema-go/jsonschema"
)

//go:embed motion.schema.json
var schemaData []byte

type Manifest struct {
	Name, Description       string
	Tags                    []string
	Transparent, Loop       bool
	ID, CatalogID, Category string
	Duration                float64
	Cut                     *struct{ At, From, To float64 }
	DurationPolicy          *DurationPolicySpec
	Parameters              map[string]*jsonschema.Schema
}

// DurationPolicySpec 声明素材包支持的时长策略：default 缺省为 scale，
// allowed 为可用策略集合，range 限定可请求的时长范围，phases 供 hold 策略按比例重排节奏。
type DurationPolicySpec struct {
	Default string      `json:"default,omitempty"`
	Allowed []string    `json:"allowed"`
	Range   *[2]float64 `json:"range,omitempty"`
	Phases  *[3]float64 `json:"phases,omitempty"`
}

var durationPolicyNames = []string{"scale", "fixed", "loop", "hold"}

func (p *DurationPolicySpec) normalize() error {
	if len(p.Allowed) == 0 {
		return errors.New("durationPolicy.allowed 不能为空")
	}
	for _, name := range p.Allowed {
		if !slices.Contains(durationPolicyNames, name) {
			return fmt.Errorf("durationPolicy 策略应为 scale、fixed、loop 或 hold：%s", name)
		}
	}
	if p.Default != "" && !slices.Contains(p.Allowed, p.Default) {
		return errors.New("durationPolicy.default 必须在 allowed 列表内")
	}
	if slices.Contains(p.Allowed, "hold") && p.Phases == nil {
		return errors.New("声明 hold 策略时必须提供 phases 时间相位")
	}
	if p.Phases != nil {
		sum := 0.0
		for _, v := range p.Phases {
			if v < 0 || v > 1 {
				return errors.New("phases 各项应在 [0,1] 内")
			}
			sum += v
		}
		if math.Abs(sum-1) > 1e-9 {
			return errors.New("phases 三项之和应为 1")
		}
	}
	if p.Range != nil && !(p.Range[0] > 0 && p.Range[1] > p.Range[0]) {
		return errors.New("range 应满足 0 < 最小时长 < 最大时长")
	}
	return nil
}

func Load(dir string) (Manifest, error) {
	var m Manifest
	var schema jsonschema.Schema
	if err := json.Unmarshal(schemaData, &schema); err != nil {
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
		"商品": {"B2P", "product"}, "服装": {"B2F", "fashion"}, "知识": {"B2K", "knowledge"},
	}
	category := categories[m.Category]
	if strings.TrimRight(m.CatalogID, "0123456789") != category[0] || strings.Split(m.ID, ".")[0] != category[1] || filepath.Base(filepath.Clean(dir)) != m.ID {
		return m, errors.New("请核对目录名、模板 ID、分类和认领编号")
	}
	if m.Cut != nil && (m.Cut.From > m.Cut.At || m.Cut.At > m.Cut.To) {
		return m, errors.New("推荐切点必须位于安全区间内")
	}
	if m.DurationPolicy != nil {
		if err := m.DurationPolicy.normalize(); err != nil {
			return m, err
		}
	}
	return m, nil
}

func Parameters(m Manifest, values map[string]any) (map[string]any, error) {
	result := map[string]any{}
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

func HTML(dir string, m Manifest, orientation, resolution, preset string, overrides map[string]any, duration float64) (string, error) {
	params, err := m.Values(dir, preset, overrides)
	if err != nil {
		return "", err
	}
	if duration == 0 {
		duration = m.Duration
	}
	if math.IsNaN(duration) || duration <= 0 || duration > 600 {
		return "", errors.New("duration 应在 (0,600] 秒内")
	}
	if m.DurationPolicy != nil && m.DurationPolicy.Range != nil {
		if duration < m.DurationPolicy.Range[0] || duration > m.DurationPolicy.Range[1] {
			return "", fmt.Errorf("duration 应在 [%g,%g] 秒内", m.DurationPolicy.Range[0], m.DurationPolicy.Range[1])
		}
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
	return html, nil
}

func Stage(dir string, m Manifest, orientation, resolution, preset string, overrides map[string]any, duration float64, parent string, gsap []byte) (string, error) {
	html, err := HTML(dir, m, orientation, resolution, preset, overrides, duration)
	if err != nil {
		return "", err
	}
	out, err := os.MkdirTemp(parent, m.ID+"-")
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
	js, err := os.ReadFile(filepath.Join(dir, "motion.js"))
	if err != nil {
		return "", err
	}
	for name, data := range map[string][]byte{"motion.js": js, "gsap.min.js": gsap} {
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
