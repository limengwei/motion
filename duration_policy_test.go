package main

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func stageBuiltin(t *testing.T, o RenderOptions) string {
	t.Helper()
	s, err := openStudio(context.Background(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.db.Close() })
	dir, err := s.stageSource(&o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	data, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestDurationPolicyValidation(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	id := "data.timing"
	dir := filepath.Join(t.TempDir(), id)
	if err = os.CopyFS(dir, os.DirFS("studio/examples/data.counter")); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join(dir, "motion.json")
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	raw = []byte(strings.NewReplacer("data.counter", id, "D01", "D19").Replace(string(raw)))
	if err = os.WriteFile(manifest, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RegisterPack(dir); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		o    RenderOptions
		want string
	}{
		{"bad policy", RenderOptions{ID: "data.counter", RenderDefaults: RenderDefaults{DurationPolicy: "fast"}}, "durationPolicy"},
		{"segments on scale", RenderOptions{ID: "data.counter", RenderDefaults: RenderDefaults{DurationPolicy: "scale", Segments: &TimingSegments{Enter: 1, Hold: 1, Exit: 1}, Duration: 3}}, "segments"},
		{"segments sum mismatch", RenderOptions{ID: "data.counter", RenderDefaults: RenderDefaults{Duration: 3, Segments: &TimingSegments{Enter: 1, Hold: 1, Exit: 2}}}, "三段之和"},
		{"negative segment", RenderOptions{ID: "data.counter", RenderDefaults: RenderDefaults{Duration: 3, Segments: &TimingSegments{Enter: -1, Hold: 3, Exit: 1}}}, "非负"},
		{"policy on pack", RenderOptions{ID: id, RenderDefaults: RenderDefaults{DurationPolicy: "hold"}}, "素材包"},
		{"segments on pack", RenderOptions{ID: id, RenderDefaults: RenderDefaults{Segments: &TimingSegments{Enter: 1, Hold: 1, Exit: 1}}}, "素材包"},
	}
	for _, tc := range cases {
		if _, err := s.resolve(&tc.o); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: %v", tc.name, err)
		}
	}
	hold := RenderOptions{ID: "transition.shutters", RenderDefaults: RenderDefaults{Duration: 4.5, DurationPolicy: "hold"}}
	if _, err := s.resolve(&hold); err != nil {
		t.Fatal(err)
	}
	// 未传总时长时按模板默认时长校验三段之和。
	segments := RenderOptions{ID: "transition.shutters", RenderDefaults: RenderDefaults{Segments: &TimingSegments{Enter: 0.5, Hold: 0.5, Exit: 0.5}}}
	if _, err := s.resolve(&segments); err != nil {
		t.Fatalf("default duration segments: %v", err)
	}
}

func TestBuiltinTimingScript(t *testing.T) {
	page := stageBuiltin(t, RenderOptions{ID: "data.counter", RenderDefaults: RenderDefaults{Duration: 6, DurationPolicy: "fixed"}})
	if !strings.Contains(page, `"policy":"fixed"`) || !strings.Contains(page, `"native":3`) || !strings.Contains(page, `"duration":6`) || !strings.Contains(page, "getChildren(false,true,true)") {
		t.Fatal("fixed timing config missing")
	}
	if strings.Contains(page, `"phases"`) {
		t.Fatal("fixed policy must not carry phases")
	}

	hold := stageBuiltin(t, RenderOptions{ID: "transition.shutters", RenderDefaults: RenderDefaults{Duration: 4.5, DurationPolicy: "hold"}})
	if !strings.Contains(hold, `"policy":"hold"`) || !strings.Contains(hold, `"phases":[0.43,0.14,0.43]`) || !strings.Contains(hold, `"native":1.5`) {
		t.Fatal("hold timing config missing")
	}

	segments := &TimingSegments{Enter: 0.5, Hold: 3, Exit: 1}
	explicit := stageBuiltin(t, RenderOptions{ID: "transition.shutters", RenderDefaults: RenderDefaults{Duration: 4.5, Segments: segments}})
	if !strings.Contains(explicit, `"policy":"hold"`) || !strings.Contains(explicit, `"segments":{"enter":0.5,"hold":3,"exit":1}`) {
		t.Fatal("segment timing config missing")
	}

	loop := stageBuiltin(t, RenderOptions{ID: "data.counter", RenderDefaults: RenderDefaults{Duration: 9, DurationPolicy: "loop"}})
	if !strings.Contains(loop, `"policy":"loop"`) {
		t.Fatal("loop timing config missing")
	}

	plain := stageBuiltin(t, RenderOptions{ID: "data.counter"})
	if strings.Contains(plain, "__MOTION_TIMING__") {
		t.Fatal("default render must not inject timing")
	}
}

func TestDurationPolicyReachesWorkspaceAndBlocksPack(t *testing.T) {
	ctx := context.Background()
	s, err := openStudio(ctx, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	mockRenderEnvironment(t)
	job, err := s.Submit(RenderOptions{ID: "transition.shutters", RenderDefaults: RenderDefaults{Duration: 4.5, DurationPolicy: "hold", Format: "mp4"}})
	if err != nil {
		t.Fatal(err)
	}
	// 非默认策略下转场不再附带切点，避免误导。
	if job.Cut != nil {
		t.Fatalf("cut on hold policy: %+v", job.Cut)
	}
	claimed, _, err := s.claim(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(claimed.raw, `"durationPolicy":"hold"`) {
		t.Fatalf("policy not stored: %s", claimed.raw)
	}

	// 批次公共参数继承策略。
	defaults := RenderDefaults{DurationPolicy: "loop", Duration: 9}
	merged := inherit(RenderOptions{ID: "data.counter"}, defaults)
	if merged.DurationPolicy != "loop" {
		t.Fatalf("policy inheritance: %+v", merged)
	}
}

func TestSeekExportTimeline(t *testing.T) {
	if _, err := exec.LookPath("node"); err != nil {
		t.Skip("Node is needed to run the GSAP timeline")
	}
	if _, err := os.Stat("frontend/node_modules/gsap"); err != nil {
		t.Skip("install frontend dependencies for GSAP")
	}
	for _, policy := range []string{"scale", "loop", "fixed", "hold"} {
		t.Run(policy, func(t *testing.T) {
			script := timingScript(3, &[3]float64{.25, .5, .25}, RenderOptions{RenderDefaults: RenderDefaults{Duration: 6, DurationPolicy: policy}})
			script = strings.NewReplacer("<script>", "", "</script>", "").Replace(script)
			cmd := exec.Command("node", "-e", `
const {gsap}=require('./frontend/node_modules/gsap')
const obj={progress:0}
let drawn=0
const tl=gsap.timeline({paused:true}).to(obj,{progress:1,duration:6,ease:'none',onUpdate(){drawn=obj.progress}})
global.window={__timelines:{motion:tl}}
`+script+`
const expected={
  scale:[0,1/6,.5,2/3,1,1/3],
  loop:[0,1/3,0,1/3,0,2/3],
  fixed:[0,1/3,1,1,1,2/3],
  hold:[0,.25+.25/9,.5,.5+1/9,1,.25+1.25/9]
}[process.argv[1]]
const timeline=window.__timelines.motion
for(const [i,seconds] of [0,1,3,4,6,2].entries()){
  timeline.time(seconds,false)
  if(Math.abs(drawn-expected[i])>1e-5)throw Error(seconds+'s: '+drawn+' != '+expected[i])
}
gsap.ticker.sleep()`, policy)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
		})
	}
}
