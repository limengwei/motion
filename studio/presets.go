package motionpack

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Presets belong to the package revision and are loaded alongside its manifest.
func (m Manifest) Presets(dir string) (map[string]map[string]any, error) {
	result := map[string]map[string]any{}
	base := filepath.Join(dir, "presets")
	entries, err := os.ReadDir(base)
	if errors.Is(err, os.ErrNotExist) {
		return result, nil
	}
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		ext := filepath.Ext(entry.Name())
		if !strings.EqualFold(ext, ".json") {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ext)
		if name == "" || !entry.Type().IsRegular() {
			return nil, fmt.Errorf("无效预设文件 %s", entry.Name())
		}
		if _, exists := result[name]; exists {
			return nil, fmt.Errorf("预设名称重复：%s", name)
		}
		data, err := os.ReadFile(filepath.Join(base, entry.Name()))
		if err != nil {
			return nil, err
		}
		var values map[string]any
		if err = json.Unmarshal(data, &values); err != nil || values == nil {
			return nil, fmt.Errorf("预设 %s 应为 JSON 对象", name)
		}
		if _, err = Parameters(m, values); err != nil {
			return nil, fmt.Errorf("预设 %s：%w", name, err)
		}
		for key := range values {
			role, _ := m.Parameters[key].Extra["x-role"].(string)
			if role == "" {
				switch key {
				case "text", "title", "subtitle", "value", "image", "data":
					role = "content"
				}
			}
			if role == "content" {
				return nil, fmt.Errorf("风格预设 %s 包含内容字段 %s", name, key)
			}
		}
		result[name] = values
	}
	return result, nil
}

func (m Manifest) Values(dir, preset string, overrides map[string]any) (map[string]any, error) {
	if preset == "" {
		return Parameters(m, overrides)
	}
	presets, err := m.Presets(dir)
	if err != nil {
		return nil, err
	}
	base, ok := presets[preset]
	if !ok {
		return nil, fmt.Errorf("未知风格预设 %q", preset)
	}
	values := make(map[string]any, len(base)+len(overrides))
	for k, v := range base {
		values[k] = v
	}
	for k, v := range overrides {
		values[k] = v
	}
	return Parameters(m, values)
}
