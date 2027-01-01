package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"runtime/metrics"
	"runtime/pprof"
	"time"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/manager"
	_ "github.com/narasux/jutland/pkg/mission/object/initialize"
	"github.com/narasux/jutland/pkg/mission/sim"
	"github.com/narasux/jutland/pkg/mission/state"
)

const usageText = `jutland-profile：渲染帧性能诊断（需要图形会话）

它按真实加载流程等待地图预热，分别统计 Update、Draw 和每帧 CPU，
可在一轮中逐档模拟滚轮缩放，并输出 CPU pprof 供 go tool pprof 分析。
每个阶段还会输出 GC 周期/GC CPU 时间，以及地图预热生成张数、耗时、队列峰值和爆发拍数，
并记录最慢 Update 的对应数据，用于区分 GC、预热和其他 Update 工作。
默认不抢焦点；只有用 --focus 时才采用前台帧节奏（ActualFPS/帧间隔）口径。
默认沿用主程序的 GC 50%；--gc-percent=-1 可关闭 GC，用于区分 GC 与预热等局部尖峰。
--fog 打开战争迷雾，--ai-control 把玩家侧交给 AI 托管，用于复现带迷雾的性能场景。

示例：
  go run ./cmd/jutland-profile --mission TestAll --updates 300 \
    --cpuprofile reports/performance/testall.cpu.pb.gz --out reports/performance/testall.json

  go run ./cmd/jutland-profile --mission PearlHarbor1941 --mode cycle --hold 30 \
    --cpuprofile reports/performance/zoom-cycle.cpu.pb.gz --out reports/performance/zoom-cycle.json
`

type timedUpdate struct {
	phase        int
	duration     time.Duration
	gcCycles     uint64
	gcCPU        time.Duration
	prewarm      time.Duration
	prewarmTiles int
	prewarmQueue int
	prewarmBurst bool
}

type slowUpdateReport struct {
	Tick         int     `json:"tick"`
	DurationMS   float64 `json:"durationMs"`
	GCs          uint64  `json:"gcs"`
	GCCPUMS      float64 `json:"gcCpuMs"`
	PrewarmMS    float64 `json:"prewarmMs"`
	PrewarmTiles int     `json:"prewarmTiles"`
	PrewarmQueue int     `json:"prewarmQueue"`
	PrewarmBurst bool    `json:"prewarmBurst"`
}

type drawSample struct {
	phase       int
	updateCost  time.Duration
	drawCost    time.Duration
	interval    time.Duration
	hasInterval bool
}

type profileGame struct {
	m             *manager.MissionManager
	width, height int
	mode          string
	startZoom     int
	plan          []int
	warmup        int
	hold          int
	targetUpdates int
	loading       bool
	simTicks      int
	recording     bool
	currentPhase  int
	updates       []timedUpdate
	draws         []drawSample
	pendingUpdate time.Duration
	prevDrawStart time.Time
	endedEarly    bool
	profileFile   *os.File
	profileOn     bool
	gcPercent     int
	gcSamples     []metrics.Sample
	lastGCCycles  uint64
	lastGCCPU     time.Duration
	gcReady       bool
}

// readGC 读取进程级累计 GC 周期数和 GC CPU 时间，供阶段统计做差。
func (g *profileGame) readGC() (uint64, time.Duration) {
	if g.gcSamples == nil {
		g.gcSamples = []metrics.Sample{
			{Name: "/gc/cycles/total:gc-cycles"},
			{Name: "/cpu/classes/gc/total:cpu-seconds"},
		}
	}
	metrics.Read(g.gcSamples)
	return g.gcSamples[0].Value.Uint64(),
		time.Duration(g.gcSamples[1].Value.Float64() * float64(time.Second))
}

// Update 先等待地图加载预热，再推进任务并采集每拍 Update 耗时。
func (g *profileGame) Update() error {
	if g.loading {
		if g.m.WarmupMapBlocks() {
			g.loading = false
		}
		return nil
	}
	if g.simTicks >= g.warmup+g.targetUpdates {
		return ebiten.Termination
	}

	recording := g.simTicks >= g.warmup
	if recording && !g.recording {
		g.recording = true
		if g.profileFile != nil && !g.profileOn {
			if err := pprof.StartCPUProfile(g.profileFile); err != nil {
				return fmt.Errorf("start CPU profile: %w", err)
			}
			g.profileOn = true
		}
		g.lastGCCycles, g.lastGCCPU = g.readGC()
		g.gcReady = true
	}

	// 测量从 pprof 启动完成之后开始，避免把 StartCPUProfile 的初始化时间算进第一拍。
	start := time.Now()

	phase := 0
	if g.mode == "cycle" {
		n := g.simTicks - g.warmup
		if n >= 0 {
			phase = n / g.hold
			if n > 0 && n%g.hold == 0 {
				next := g.plan[phase]
				cur := state.NormalizeZoom(g.m.State().UI.GameOpts.Zoom)
				switch {
				case next > cur:
					g.m.State().StepZoomAtScreenPoint(1, g.width/2, g.height/2)
				case next < cur:
					g.m.State().StepZoomAtScreenPoint(-1, g.width/2, g.height/2)
				}
			}
		}
	}
	g.currentPhase = phase

	status, err := g.m.Update()
	elapsed := time.Since(start)
	if err != nil {
		return err
	}
	if recording {
		rec := timedUpdate{phase: phase, duration: elapsed}
		if g.gcReady {
			cycles, cpu := g.readGC()
			rec.gcCycles = cycles - g.lastGCCycles
			rec.gcCPU = cpu - g.lastGCCPU
			g.lastGCCycles, g.lastGCCPU = cycles, cpu
		}
		prewarm := g.m.LastPrewarmProfile()
		if prewarm.Ran {
			rec.prewarm = prewarm.Duration
			rec.prewarmTiles = prewarm.Processed
			rec.prewarmQueue = prewarm.QueueLen
			rec.prewarmBurst = prewarm.Burst
		}
		g.updates = append(g.updates, rec)
		g.pendingUpdate += elapsed
	}
	if status != state.MissionRunning {
		g.endedEarly = true
		return ebiten.Termination
	}
	g.simTicks++
	return nil
}

// Draw 记录每个呈现帧的 Draw 耗时以及两次 Draw 之间累积的 Update 成本。
func (g *profileGame) Draw(screen *ebiten.Image) {
	if g.loading || !g.recording {
		return
	}
	start := time.Now()
	g.m.Draw(screen)
	elapsed := time.Since(start)

	rec := drawSample{phase: g.currentPhase, updateCost: g.pendingUpdate, drawCost: elapsed}
	if !g.prevDrawStart.IsZero() {
		rec.interval = start.Sub(g.prevDrawStart)
		rec.hasInterval = true
	}
	g.prevDrawStart = start
	g.draws = append(g.draws, rec)
	g.pendingUpdate = 0
}

func (g *profileGame) Layout(_, _ int) (int, int) { return g.width, g.height }

type phaseReport struct {
	Phase           int               `json:"phase"`
	Zoom            int               `json:"zoom"`
	Updates         sim.DurationStats `json:"updates"`
	Draws           sim.DurationStats `json:"draws"`
	FrameCPU        sim.DurationStats `json:"frameCpu"`
	GCs             uint64            `json:"gcCycles"`
	GCCPUMS         float64           `json:"gcCpuMs"`
	PrewarmMS       float64           `json:"prewarmMs"`
	PrewarmTiles    int               `json:"prewarmTiles"`
	PrewarmQueueMax int               `json:"prewarmQueueMax"`
	PrewarmBursts   int               `json:"prewarmBursts"`
	Slowest         *slowUpdateReport `json:"slowestUpdate,omitempty"`
}

type profileReport struct {
	Mission          string            `json:"mission"`
	Mode             string            `json:"mode"`
	Width            int               `json:"width"`
	Height           int               `json:"height"`
	Fog              bool              `json:"fog"`
	AIControl        bool              `json:"aiControl"`
	FocusRequested   bool              `json:"focusRequested"`
	GCPercent        int               `json:"gcPercent"`
	StartZoom        int               `json:"startZoom"`
	Warmup           int               `json:"warmup"`
	Hold             int               `json:"hold,omitempty"`
	Schedule         []int             `json:"schedule"`
	RecordedUpdates  int               `json:"recordedUpdates"`
	RecordedDraws    int               `json:"recordedDraws"`
	BudgetMS         float64           `json:"budgetMs"`
	OverBudgetFrames int               `json:"overBudgetFrames"`
	Update           sim.DurationStats `json:"update"`
	Draw             sim.DurationStats `json:"draw"`
	FrameCPU         sim.DurationStats `json:"frameCpu"`
	FrameInterval    sim.DurationStats `json:"frameInterval"`
	ActualFPS        float64           `json:"actualFps"`
	ActualTPS        float64           `json:"actualTps"`
	EndedEarly       bool              `json:"endedEarly"`
	CPUProfile       string            `json:"cpuProfile,omitempty"`
	Git              sim.GitInfo       `json:"git"`
	Phases           []phaseReport     `json:"phases"`
	Warnings         []string          `json:"warnings,omitempty"`
}

func buildReport(g *profileGame, budgetMS float64) profileReport {
	var updateDurations, drawDurations, frameCPUs, intervals []time.Duration
	for _, u := range g.updates {
		updateDurations = append(updateDurations, u.duration)
	}
	overBudget := 0
	for _, d := range g.draws {
		drawDurations = append(drawDurations, d.drawCost)
		frameCPU := d.updateCost + d.drawCost
		frameCPUs = append(frameCPUs, frameCPU)
		if frameCPU > time.Duration(budgetMS*float64(time.Millisecond)) {
			overBudget++
		}
		if d.hasInterval {
			intervals = append(intervals, d.interval)
		}
	}

	report := profileReport{
		Mission: g.m.State().Core.MissionMD.Name, Mode: g.mode,
		Fog: g.m.State().Core.FogOfWar, AIControl: g.m.State().Core.PlayerAIControl,
		Width: g.width, Height: g.height, GCPercent: g.gcPercent, StartZoom: g.startZoom,
		Warmup: g.warmup, Hold: holdForReport(g), Schedule: append([]int(nil), g.plan...),
		RecordedUpdates: len(g.updates), RecordedDraws: len(g.draws),
		BudgetMS: budgetMS, OverBudgetFrames: overBudget,
		Update: sim.BuildDurationStats(updateDurations), Draw: sim.BuildDurationStats(drawDurations),
		FrameCPU: sim.BuildDurationStats(frameCPUs), FrameInterval: sim.BuildDurationStats(intervals),
		ActualFPS: ebiten.ActualFPS(), ActualTPS: ebiten.ActualTPS(),
		EndedEarly: g.endedEarly, Git: sim.CollectGitInfo(""),
	}
	for phase, zoom := range g.plan {
		var phaseUpdates, phaseDraws, phaseFrameCPU []time.Duration
		var gcCycles uint64
		var gcCPU, prewarmTotal time.Duration
		prewarmTiles, prewarmQueueMax, prewarmBursts := 0, 0, 0
		slowestIdx := -1
		for i, u := range g.updates {
			if u.phase != phase {
				continue
			}
			phaseUpdates = append(phaseUpdates, u.duration)
			gcCycles += u.gcCycles
			gcCPU += u.gcCPU
			prewarmTotal += u.prewarm
			prewarmTiles += u.prewarmTiles
			prewarmQueueMax = max(prewarmQueueMax, u.prewarmQueue)
			if u.prewarmBurst {
				prewarmBursts++
			}
			if slowestIdx < 0 || u.duration > g.updates[slowestIdx].duration {
				slowestIdx = i
			}
		}
		for _, d := range g.draws {
			if d.phase == phase {
				phaseDraws = append(phaseDraws, d.drawCost)
				phaseFrameCPU = append(phaseFrameCPU, d.updateCost+d.drawCost)
			}
		}
		phaseOut := phaseReport{
			Phase: phase, Zoom: zoom, Updates: sim.BuildDurationStats(phaseUpdates),
			Draws: sim.BuildDurationStats(phaseDraws), FrameCPU: sim.BuildDurationStats(phaseFrameCPU),
			GCs: gcCycles, GCCPUMS: durationMS(gcCPU), PrewarmMS: durationMS(prewarmTotal),
			PrewarmTiles: prewarmTiles, PrewarmQueueMax: prewarmQueueMax, PrewarmBursts: prewarmBursts,
		}
		if slowestIdx >= 0 {
			u := g.updates[slowestIdx]
			phaseOut.Slowest = &slowUpdateReport{
				Tick: g.warmup + slowestIdx, DurationMS: durationMS(u.duration),
				GCs: u.gcCycles, GCCPUMS: durationMS(u.gcCPU), PrewarmMS: durationMS(u.prewarm),
				PrewarmTiles: u.prewarmTiles, PrewarmQueue: u.prewarmQueue, PrewarmBurst: u.prewarmBurst,
			}
		}
		report.Phases = append(report.Phases, phaseOut)
	}
	return report
}

func durationMS(d time.Duration) float64 {
	return float64(d) / float64(time.Millisecond)
}

func holdForReport(g *profileGame) int {
	if g.mode == "cycle" {
		return g.hold
	}
	return 0
}

func addWarnings(report *profileReport, focusRequested bool) {
	report.FocusRequested = focusRequested
	if !focusRequested {
		report.Warnings = append(report.Warnings,
			"window was not requested to take focus; frameInterval/ActualFPS are only meaningful "+
				"with --focus on a visible, idle machine")
	} else if report.ActualFPS < 30 {
		report.Warnings = append(report.Warnings,
			"ActualFPS is below 30; check that the window is visible and unobstructed before using frameInterval")
	}
	if report.EndedEarly {
		report.Warnings = append(report.Warnings,
			"mission ended before the requested updates; metrics cover fewer updates and phases")
	}
}

func printReport(report profileReport) {
	fmt.Printf(
		"mission=%s mode=%s size=%dx%d fog=%t aiControl=%t gcPercent=%d startZoom=%d "+
			"warmup=%d recordedUpdates=%d recordedDraws=%d focus=%t\n",
		report.Mission,
		report.Mode,
		report.Width,
		report.Height,
		report.Fog,
		report.AIControl,
		report.GCPercent,
		report.StartZoom,
		report.Warmup,
		report.RecordedUpdates,
		report.RecordedDraws,
		report.FocusRequested,
	)
	fmt.Printf(
		"update       n=%d p50=%.2fms p95=%.2fms p99=%.2fms max=%.2fms\n",
		report.Update.Count, report.Update.P50MS, report.Update.P95MS, report.Update.P99MS, report.Update.MaxMS,
	)
	fmt.Printf(
		"draw         n=%d p50=%.2fms p95=%.2fms p99=%.2fms max=%.2fms\n",
		report.Draw.Count, report.Draw.P50MS, report.Draw.P95MS, report.Draw.P99MS, report.Draw.MaxMS,
	)
	fmt.Printf(
		"frame CPU    n=%d p50=%.2fms p95=%.2fms p99=%.2fms max=%.2fms overBudget(%.2fms)=%d\n",
		report.FrameCPU.Count, report.FrameCPU.P50MS, report.FrameCPU.P95MS, report.FrameCPU.P99MS,
		report.FrameCPU.MaxMS, report.BudgetMS, report.OverBudgetFrames,
	)
	fmt.Printf(
		"frame interval n=%d p50=%.2fms p99=%.2fms max=%.2fms actualFPS=%.2f actualTPS=%.2f\n",
		report.FrameInterval.Count, report.FrameInterval.P50MS, report.FrameInterval.P99MS,
		report.FrameInterval.MaxMS, report.ActualFPS, report.ActualTPS,
	)
	for _, phase := range report.Phases {
		fmt.Printf(
			"phase %d zoom=%d updates=%d updateP99=%.2fms draws=%d frameCpuP99=%.2fms\n",
			phase.Phase, phase.Zoom, phase.Updates.Count, phase.Updates.P99MS, phase.Draws.Count, phase.FrameCPU.P99MS,
		)
		fmt.Printf(
			"      gcCycles=%d gcCpu=%.2fms prewarmTiles=%d prewarmMs=%.2fms prewarmQueueMax=%d prewarmBursts=%d\n",
			phase.GCs, phase.GCCPUMS, phase.PrewarmTiles, phase.PrewarmMS, phase.PrewarmQueueMax, phase.PrewarmBursts,
		)
		if phase.Slowest != nil {
			fmt.Printf(
				"      slowest tick=%d update=%.2fms gc=%d gcCpu=%.2fms prewarm=%.2fms tiles=%d queue=%d burst=%t\n",
				phase.Slowest.Tick,
				phase.Slowest.DurationMS,
				phase.Slowest.GCs,
				phase.Slowest.GCCPUMS,
				phase.Slowest.PrewarmMS,
				phase.Slowest.PrewarmTiles,
				phase.Slowest.PrewarmQueue,
				phase.Slowest.PrewarmBurst,
			)
		}
	}
	for _, warning := range report.Warnings {
		fmt.Fprintln(os.Stderr, "warning: "+warning)
	}
}

func ensureParent(path string) error {
	if path == "" {
		return nil
	}
	if dir := filepath.Dir(path); dir != "." {
		return os.MkdirAll(dir, 0o755)
	}
	return nil
}

func run() error {
	mission := flag.String("mission", "PearlHarbor1941", "mission name")
	mode := flag.String("mode", "static", "static or cycle")
	width := flag.Int("width", 1280, "logical screen width")
	height := flag.Int("height", 720, "logical screen height")
	zoom := flag.Int("zoom", state.DefaultZoom(), "initial map zoom: 1, 2, 4, 8 or 16")
	updates := flag.Int("updates", 300, "recorded update ticks in static mode")
	hold := flag.Int("hold", 30, "recorded update ticks per zoom phase in cycle mode")
	warmup := flag.Int("warmup", 120, "simulation updates to run before recording")
	budget := flag.Float64("budget-ms", 16.7, "frame budget used when counting over-budget frames")
	cpuProfile := flag.String("cpuprofile", "", "write a CPU pprof profile for the recorded window")
	out := flag.String("out", "", "write the JSON report to this path")
	focus := flag.Bool("focus", false, "let the window take focus (needed for foreground frame pacing)")
	fog := flag.Bool("fog", false, "enable fog of war")
	aiControl := flag.Bool("ai-control", false, "hand the player side to the AI")
	gcPercent := flag.Int("gc-percent", 50, "GC target percent applied before the run; -1 disables GC")
	flag.Usage = func() {
		fmt.Fprint(os.Stderr, usageText)
		flag.PrintDefaults()
	}
	flag.Parse()

	if *mode != "static" && *mode != "cycle" {
		return fmt.Errorf("mode must be static or cycle, got %q", *mode)
	}
	if *width <= 0 || *height <= 0 {
		return fmt.Errorf("width and height must be positive")
	}
	if *warmup < 0 {
		return fmt.Errorf("warmup must not be negative")
	}
	if *budget <= 0 {
		return fmt.Errorf("budget-ms must be positive")
	}
	if *gcPercent < -1 {
		return fmt.Errorf("gc-percent must be -1 or greater")
	}
	if *mode == "static" && *updates <= 0 {
		return fmt.Errorf("updates must be positive in static mode")
	}
	if *mode == "cycle" && *hold <= 0 {
		return fmt.Errorf("hold must be positive in cycle mode")
	}
	normalizedZoom := state.NormalizeZoom(*zoom)
	if normalizedZoom != *zoom {
		return fmt.Errorf("zoom %d is not one of %v", *zoom, state.AvailableZooms)
	}

	plan := sim.BuildZoomCyclePlan(normalizedZoom, state.AvailableZooms)
	if plan == nil {
		return fmt.Errorf("build zoom cycle plan for zoom %d", normalizedZoom)
	}
	targetUpdates := *updates
	if *mode == "cycle" {
		targetUpdates = len(plan) * *hold
	} else {
		plan = []int{normalizedZoom}
	}

	// 主程序会设置 GC 百分比；诊断工具默认沿用同一口径，避免把 GC 差异误当成代码回归。
	// --gc-percent=-1 仅用于诊断阶段归因，不代表推荐的生产设置。
	debug.SetGCPercent(*gcPercent)
	config.G = config.NewDefaultGameSettings()
	config.G.EnableFogOfWar = *fog
	m := manager.New(*mission, faction.SideP1)
	if *aiControl {
		m.State().Core.PlayerAIControl = true
	}
	m.EnablePrewarmProfile()
	m.Resize(*width, *height)
	m.State().UI.GameOpts.Zoom = normalizedZoom
	m.State().RefreshCameraSize()

	var profileFile *os.File
	if *cpuProfile != "" {
		if err := ensureParent(*cpuProfile); err != nil {
			return err
		}
		f, err := os.Create(*cpuProfile)
		if err != nil {
			return err
		}
		profileFile = f
	}

	game := &profileGame{
		m: m, width: *width, height: *height, mode: *mode,
		startZoom: normalizedZoom, plan: plan,
		warmup: *warmup, hold: *hold, targetUpdates: targetUpdates,
		loading: true, profileFile: profileFile, gcPercent: *gcPercent,
	}

	ebiten.SetTPS(constants.MaxTPS)
	ebiten.SetInitFocused(*focus)
	ebiten.SetWindowSize(*width, *height)
	ebiten.SetWindowTitle("jutland-profile")
	runErr := ebiten.RunGame(game)
	if game.profileOn {
		pprof.StopCPUProfile()
	}
	if profileFile != nil {
		_ = profileFile.Close()
	}
	if runErr != nil {
		return runErr
	}

	report := buildReport(game, *budget)
	addWarnings(&report, *focus)
	report.CPUProfile = *cpuProfile
	printReport(report)
	if *out != "" {
		if err := ensureParent(*out); err != nil {
			return err
		}
		payload, err := json.MarshalIndent(report, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(*out, append(payload, '\n'), 0o644); err != nil {
			return err
		}
		fmt.Printf("report: %s\n", *out)
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
