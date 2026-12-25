// Command motionpack validates and stages an offline HyperFrames project.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	pack "motion/studio"
	"os"
)

func stage(dir, orientation, resolution, preset, params string, duration float64) (string, error) {
	m, err := pack.Load(dir)
	if err != nil {
		return "", err
	}
	if _, err := m.Presets(dir); err != nil {
		return "", err
	}
	var values map[string]any
	if params != "" {
		raw, err := os.ReadFile(params)
		if err != nil {
			return "", err
		}
		if err = json.Unmarshal(raw, &values); err != nil {
			return "", err
		}
		if values == nil {
			return "", errors.New("参数文件应为 JSON 对象")
		}
	}
	gsap, err := os.ReadFile("frontend/node_modules/gsap/dist/gsap.min.js")
	if err != nil {
		return "", err
	}
	return pack.Stage(dir, m, orientation, resolution, preset, values, duration, "", gsap)
}
func main() {
	orientation := flag.String("orientation", "landscape", "landscape 或 portrait")
	resolution := flag.String("resolution", "1080p", "1080p 或 4k")
	params := flag.String("params", "", "参数覆盖 JSON 文件")
	preset := flag.String("preset", "", "素材包内的风格预设名称")
	duration := flag.Float64("duration", 0, "时长（秒），默认取模板值")
	flag.Parse()
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "用法：go run ./cmd/motionpack [选项] <素材包目录>")
		os.Exit(2)
	}
	out, err := stage(flag.Arg(0), *orientation, *resolution, *preset, *params, *duration)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(out)
}
