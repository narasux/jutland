//go:build manual

// 手工截图验收：JUTLAND_UNITPANEL_CAPTURE_DIR=... go test -tags manual -run TestCaptureUnitPanelScenarios
// ./pkg/mission/unitpanel
package unitpanel

import (
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/narasux/jutland/pkg/mission/object"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/utils/layout"
)

const (
	renderTestEnv = "JUTLAND_UNITPANEL_RENDER_TEST"
	captureDirEnv = "JUTLAND_UNITPANEL_CAPTURE_DIR"
)

var (
	renderDrawCh = make(chan func())
	renderEndCh  chan struct{}
)

type renderTestGame struct{}

func (*renderTestGame) Update() error {
	select {
	case <-renderEndCh:
		return ebiten.Termination
	case draw := <-renderDrawCh:
		// 在游戏循环线程执行真实绘制，避免后台窗口暂停 Draw 时阻塞截图流程。
		draw()
		return nil
	default:
		return nil
	}
}

func (*renderTestGame) Draw(*ebiten.Image) {}

func (*renderTestGame) Layout(_, _ int) (int, int) { return 1280, 720 }

// TestMain 验证截图测试入口：仅在显式环境变量下启动 Ebiten 主循环，否则直接跑普通测试。
// 场景：设置了 JUTLAND_UNITPANEL_RENDER_TEST 或 JUTLAND_UNITPANEL_CAPTURE_DIR 时，绘制必须跑在游戏循环线程；
// 未设置时 CI/无窗口环境应正常执行其余测试。
// 预期：两变量为空则 os.Exit(m.Run())；否则 RunGame 持续出帧，测试完成后以测试码退出。
// 覆盖：后台 goroutine 跑 m.Run，经 renderEndCh 通知 Update 返回 Termination，另设 SetRunnableOnUnfocused。
func TestMain(m *testing.M) {
	if os.Getenv(renderTestEnv) == "" && os.Getenv(captureDirEnv) == "" {
		os.Exit(m.Run())
	}
	codeCh := make(chan int)
	renderEndCh = make(chan struct{})
	go func() {
		codeCh <- m.Run()
		close(renderEndCh)
	}()
	// 截图验收可能由后台终端触发；即使测试窗口没有焦点，也必须持续提交绘制帧。
	ebiten.SetRunnableOnUnfocused(true)
	if err := ebiten.RunGame(&renderTestGame{}); err != nil {
		panic(err)
	}
	os.Exit(<-codeCh)
}

// TestCaptureUnitPanelScenarios 验证截图验收流程能按多种场景绘制单位面板并导出 PNG。
// 场景：未设 JUTLAND_UNITPANEL_CAPTURE_DIR 时跳过；设置后借 Ebiten 主循环绘制，避免后台窗口暂停 Draw。
// 预期：未设目录 t.Skip；设置后为 4 个场景各生成 <name>.png，绘制与编码不报错；失败意味着渲染或面板绘制崩溃。
// 覆盖：1280 战列舰、1280 航母、1920 导弹巡洋舰、1920 双舰四场景，region 宽 280，runOnRenderFrame 内 Draw 并 png.Encode。
func TestCaptureUnitPanelScenarios(t *testing.T) {
	captureDir := os.Getenv(captureDirEnv)
	if captureDir == "" {
		t.Skip("screenshots are generated only by the explicit capture workflow")
	}
	if err := os.MkdirAll(captureDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// 截图里的装填灯需要有确定的游戏拍：统一把时间轴拨到 600 拍，多门炮设不同装填起点。
	objUnit.SetSimTick(600)

	scenarios := []struct {
		name   string
		screen layout.ScreenLayout
		state  *state.MissionState
	}{
		{
			name:   "1280-battleship-weapons",
			screen: layout.ScreenLayout{Width: 1280, Height: 720},
			state:  captureState([]*objUnit.BattleShip{captureBattleship()}),
		},
		{
			name:   "1280-carrier-aircraft",
			screen: layout.ScreenLayout{Width: 1280, Height: 720},
			state:  captureState([]*objUnit.BattleShip{captureCarrier()}),
		},
		{
			name:   "1920-missile-cruiser",
			screen: layout.ScreenLayout{Width: 1920, Height: 1080},
			state:  captureState([]*objUnit.BattleShip{captureMissileCruiser()}),
		},
		{
			name:   "1920-nanchang",
			screen: layout.ScreenLayout{Width: 1920, Height: 1080},
			state:  captureState([]*objUnit.BattleShip{captureNanchang()}),
		},
		{
			name:   "1920-rocket-capital",
			screen: layout.ScreenLayout{Width: 1920, Height: 1080},
			state:  captureState([]*objUnit.BattleShip{captureRocketCapital()}),
		},
		{
			name:   "1920-multi",
			screen: layout.ScreenLayout{Width: 1920, Height: 1080},
			state:  captureState([]*objUnit.BattleShip{captureBattleship(), captureCarrier()}),
		},
	}
	for _, scenario := range scenarios {
		scenario := scenario
		t.Run(scenario.name, func(t *testing.T) {
			scenario.state.View.Layout = scenario.screen
			region := Rect{
				X: float64(scenario.screen.Width) - 312,
				Y: 40,
				W: 280,
				H: float64(scenario.screen.Height) - 80,
			}
			runOnRenderFrame(func() {
				screen := ebiten.NewImage(scenario.screen.Width, scenario.screen.Height)
				screen.Fill(color.RGBA{R: 16, G: 48, B: 58, A: 255})
				panel := New()
				panel.updateWithPointer(scenario.state, region, 0, pointerInput{})
				if scenario.name == "1920-rocket-capital" {
					// 航母默认落在航空页，这里强制切回武器页以验收火箭炮聚合行。
					panel.tab = TabWeapons
				}
				panel.Draw(screen, scenario.state, region, 0)
				path := filepath.Join(captureDir, scenario.name+".png")
				file, err := os.Create(path)
				if err != nil {
					t.Error(err)
					return
				}
				defer file.Close()
				if err = png.Encode(file, screen); err != nil {
					t.Error(err)
				}
			})
		})
	}
}

// TestDrawWeaponPanelOffscreen 验证逐炮位武器面板能在无游戏主循环时离屏绘制而不 panic。
// 场景：战列舰（主/副炮分舷）、导弹巡洋舰（舰空/反潜逐发射架）、双舰多选（汇总行）三种状态，
// 各自在滚动偏移 0 与 120 下 updateWithPointer + Draw 到离屏 Ebiten 图像。
// 预期：只验证不 panic、不验证像素/数值；本环境无法读取离屏图像像素，因此不做截图像素断言，
// 像素级验收仍需有窗口的机器跑 TestCaptureUnitPanelScenarios。
// 覆盖：captureBattleship/captureMissileCruiser/captureState 三种状态 + 两个滚动偏移，共 6 次绘制。
func TestDrawWeaponPanelOffscreen(t *testing.T) {
	previousTick := objUnit.SimTick()
	objUnit.SetSimTick(600)
	t.Cleanup(func() { objUnit.SetSimTick(previousTick) })

	region := Rect{X: 0, Y: 0, W: 300, H: 900}
	screen := ebiten.NewImage(320, 920)
	cases := []*state.MissionState{
		captureState([]*objUnit.BattleShip{captureBattleship()}),
		captureState([]*objUnit.BattleShip{captureMissileCruiser()}),
		captureState([]*objUnit.BattleShip{captureNanchang()}),
		captureState([]*objUnit.BattleShip{captureBattleship(), captureCarrier()}),
	}
	for _, missionState := range cases {
		panel := New()
		for _, scroll := range []float64{0, 120} {
			panel.updateWithPointer(missionState, region, scroll, pointerInput{})
			panel.Draw(screen, missionState, region, scroll)
		}
	}
}

func captureState(ships []*objUnit.BattleShip) *state.MissionState {
	shipMap := make(map[string]*objUnit.BattleShip, len(ships)+1)
	selected := make([]string, 0, len(ships))
	for _, ship := range ships {
		shipMap[ship.Uid] = ship
		selected = append(selected, ship.Uid)
	}
	if len(ships) > 0 {
		target := &objUnit.BattleShip{Uid: "target", Name: "hood", CurHP: 1, CurPos: objPos.NewR(45, 36)}
		shipMap[target.Uid] = target
		ships[0].AttackTarget = target.Uid
	}
	focus := ""
	if len(ships) > 0 {
		focus = ships[0].Uid
	}
	planes := map[string]*objUnit.Plane{}
	for _, ship := range ships {
		if !ship.Aircraft.HasPlane {
			continue
		}
		planes["fighter-active"] = &objUnit.Plane{
			Name:       "F6F-3",
			BelongShip: ship.Uid,
			Flight:     objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseCruising},
		}
		planes["fighter-return"] = &objUnit.Plane{
			Name:       "F6F-3",
			BelongShip: ship.Uid,
			Flight:     objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseLandingApproach},
		}
	}
	return &state.MissionState{
		Core: state.MissionCoreState{MissionStatus: state.MissionRunning},
		Interaction: state.MissionInteractionState{
			SelectedShips:  selected,
			FocusedShipUid: focus,
		},
		Arena: state.MissionArenaState{Ships: shipMap, Planes: planes},
	}
}

func captureBattleship() *objUnit.BattleShip {
	port := objUnit.FiringArc{Start: 180, End: 360}
	star := objUnit.FiringArc{Start: 0, End: 180}
	empty := objUnit.FiringArc{}
	gun := func(pos float64, left, right objUnit.FiringArc, startTick int64) *objUnit.Gun {
		return &objUnit.Gun{
			PosPercent: pos, LeftFiringArc: left, RightFiringArc: right,
			ReloadTime: 3, ReloadStartTick: startTick,
		}
	}
	var secondary []*objUnit.Gun
	for _, entry := range []struct {
		pos   float64
		start int64
	}{
		{0.23, 0}, {0.15, 560}, {0.05, 0}, {-0.05, 520}, {-0.12, 0}, {-0.2, 580}, {-0.25, 0},
	} {
		portGun := gun(entry.pos, port, empty, entry.start)
		portGun.Name = "GER/150/55/2/SKC28"
		secondary = append(secondary, portGun)
		starboardGun := gun(entry.pos, empty, star, entry.start)
		starboardGun.Name = "GER/150/55/2/SKC28"
		secondary = append(secondary, starboardGun)
	}
	mainGuns := []*objUnit.Gun{
		gun(0.55, port, star, 0),
		gun(0.4, port, star, 0),
		gun(-0.45, port, star, 500),
		gun(-0.6, port, star, 0),
	}
	for _, gun := range mainGuns {
		gun.Name = "GER/380/52/2/SKC34"
	}
	return &objUnit.BattleShip{
		Uid: "bismarck-1", Name: "bismarck", Type: objUnit.ShipTypeBattleShip,
		TotalHP: 10_000, CurHP: 8_200, MaxSpeed: 0.05, CurSpeed: 0.035,
		CurRotation: 65, CurPos: objPos.NewR(30, 30), GroupID: object.GroupID2,
		Weapon: objUnit.ShipWeapon{
			MainGuns:         mainGuns,
			SecondaryGuns:    secondary,
			AntiAircraftGuns: captureAntiAircraftGuns(gun),
		},
	}
}

// captureAntiAircraftGuns 构造两种型号的防空炮，用于截图验收按型号聚合的明细行。
func captureAntiAircraftGuns(
	gun func(pos float64, left, right objUnit.FiringArc, startTick int64) *objUnit.Gun,
) []*objUnit.Gun {
	port := objUnit.FiringArc{Start: 180, End: 360}
	star := objUnit.FiringArc{Start: 0, End: 180}
	mounts := make([]*objUnit.Gun, 0, 6)
	for index := range 4 {
		m := gun(0.39, port, star, 0)
		m.Name = "JP/25/60/3/Type96"
		if index == 1 {
			m.ReloadStartTick = 560
		}
		mounts = append(mounts, m)
	}
	for range 2 {
		m := gun(0.39, port, star, 0)
		m.Name = "JP/127/40/2/Type89/DP"
		mounts = append(mounts, m)
	}
	return mounts
}

// captureMissileCruiser 构造同型导弹巡洋舰（主炮 + 舰空/反潜导弹），用于验证导弹逐发射架明细。
func captureMissileCruiser() *objUnit.BattleShip {
	launcher := func(name, bullet string, count int, antiAir, antiSub bool, startTick int64) *objUnit.MissileLauncher {
		return &objUnit.MissileLauncher{
			Name: name, BulletName: bullet, BulletCount: count,
			ShotInterval: 1, ReloadTime: 15,
			AntiAircraft: antiAir, AntiSubmarine: antiSub,
			ReloadStartTick: startTick,
		}
	}
	return &objUnit.BattleShip{
		Uid: "long-beach-1", Name: "long_beach", Type: objUnit.ShipTypeCruiser,
		TotalHP: 5_000, CurHP: 4_300, MaxSpeed: 0.06, CurSpeed: 0.03,
		CurRotation: 200, CurPos: objPos.NewR(32, 34),
		Weapon: objUnit.ShipWeapon{
			MainGuns: []*objUnit.Gun{{Name: "US/127/38/MK12", PosPercent: -0.24, ReloadTime: 3}},
			Missiles: []*objUnit.MissileLauncher{
				launcher("US/Mk10/2/RIM-2D", "US/MSL/1962/RIM-2D", 2, true, false, 0),
				launcher("US/Mk10/2/RIM-2D", "US/MSL/1962/RIM-2D", 2, true, false, 560),
				launcher("US/Mk12/2/RIM-8G", "US/MSL/1959/RIM-8G", 2, true, false, 0),
				launcher("US/Mk16/8/ASROC", "US/MSL/1961/ASROC", 8, false, true, 500),
			},
		},
	}
}

func captureNanchang() *objUnit.BattleShip {
	empty := objUnit.FiringArc{}
	return &objUnit.BattleShip{
		Uid: "nanchang", Name: "nanchang", Type: objUnit.ShipTypeDestroyer,
		TotalHP: 13_000, CurHP: 12_000, MaxSpeed: 0.08, CurSpeed: 0.04,
		CurRotation: 90, CurPos: objPos.NewR(32, 34),
		Weapon: objUnit.ShipWeapon{
			MainGuns:         []*objUnit.Gun{{Name: "CN/130/70/1/PJ45", PosPercent: 0.66, ReloadTime: 4}},
			AntiAircraftGuns: []*objUnit.Gun{{Name: "CN/30/70/11/PJ11", PosPercent: 0.36, ReloadTime: 2}},
			Torpedoes: []*objUnit.TorpedoLauncher{
				{
					BulletName: "CN/TB/324/2005/Yu7", BulletCount: 3,
					ShotInterval: 1, ReloadTime: 25, PosPercent: -0.46,
					LeftFiringArc:  objUnit.FiringArc{Start: 360, End: 360},
					RightFiringArc: objUnit.FiringArc{Start: 10, End: 170},
					LatestFireTick: 590, ShotCountBeforeReload: 1,
				},
				{
					BulletName: "CN/TB/324/2005/Yu7", BulletCount: 3,
					ShotInterval: 1, ReloadTime: 25, PosPercent: -0.46,
					LeftFiringArc:  objUnit.FiringArc{Start: 190, End: 350},
					RightFiringArc: empty,
				},
			},
			Missiles: []*objUnit.MissileLauncher{
				{
					Name: "CN/HT-1/64/055/A", PosPercent: 0.52,
					Loadout: []objUnit.MissileAmmo{
						{BulletName: "CN/MSL/2025/HHQ-9C", Count: 128, Loaded: 111, AntiAircraft: true},
					},
					LoadedTotal: 111, AntiAircraft: true, ShotInterval: 1, ReloadTime: 15,
				},
				{
					Name: "CN/HT-1/48/055/B", PosPercent: -0.38,
					Loadout: []objUnit.MissileAmmo{
						{BulletName: "CN/MSL/2006/CY-8", Count: 16, Loaded: 16, AntiSubmarine: true},
						{BulletName: "CN/MSL/2025/YJ-20", Count: 24, Loaded: 8, AntiShip: true},
						{BulletName: "CN/MSL/2025/HHQ-9C", Count: 16, Loaded: 16, AntiAircraft: true},
					},
					LoadedTotal: 40, AntiAircraft: true, AntiShip: true, AntiSubmarine: true,
					ShotInterval: 1, ReloadTime: 20,
				},
				{
					Name: "CN/HQ-10/24", PosPercent: -0.65,
					BulletName: "CN/MSL/2013/HQ-10", BulletCount: 24,
					AntiAircraft: true, PointDefense: true,
					ShotInterval: 0.5, ReloadTime: 40,
				},
			},
			Rockets: []*objUnit.RocketLauncher{
				// 两座同型反潜火箭：一座待发，一座整轮装填，用来验收型号聚合行的就绪数与余弹。
				{
					Name: "CN/240/6/Type87", BulletName: "CN/RB/240/1988/Type87",
					RocketCount: 6, GroupCount: 1, ShotInterval: 0.15, ReloadTime: 30,
					AntiSubmarine: true, PosPercent: 0.72,
				},
				{
					Name: "CN/240/6/Type87", BulletName: "CN/RB/240/1988/Type87",
					RocketCount: 6, GroupCount: 1, ShotInterval: 0.15, ReloadTime: 30,
					AntiSubmarine: true, PosPercent: 0.72, ReloadStartTick: 300,
				},
			},
		},
	}
}

// captureRocketCapital 构造 12 座同型喷进炮的主力舰，用于截图验收火箭炮按型号聚合后的单行效果。
// 9 座就绪、2 座整轮装填、1 座齐射中途：聚合行应显示 9/12、本轮余弹 200、装填灯 1/8 档。
func captureRocketCapital() *objUnit.BattleShip {
	rockets := make([]*objUnit.RocketLauncher, 0, 12)
	for index := range 12 {
		launcher := &objUnit.RocketLauncher{
			Name: "JP/120/21/Type4/AA", BulletName: "JP/RB/120/1944/Type4",
			RocketCount: 21, GroupCount: 3, ShotInterval: 0.06, GroupInterval: 0.35,
			ReloadTime: 90, AntiAircraft: true, PosPercent: 0.1,
		}
		switch index {
		case 9:
			launcher.ReloadStartTick = 300
		case 10:
			launcher.ReloadStartTick = 500
		case 11:
			launcher.ShotCountBeforeReload = 10
			launcher.LatestFireTick = 590
			launcher.ShotInterval = 1
		}
		rockets = append(rockets, launcher)
	}
	return &objUnit.BattleShip{
		Uid: "shinano", Name: "shinano", Type: objUnit.ShipTypeAircraftCarrier,
		TotalHP: 40_000, CurHP: 36_000, MaxSpeed: 0.06, CurSpeed: 0.03,
		CurRotation: 90, CurPos: objPos.NewR(32, 34),
		Weapon: objUnit.ShipWeapon{Rockets: rockets},
	}
}

func captureCarrier() *objUnit.BattleShip {
	return &objUnit.BattleShip{
		Uid: "essex-1", Name: "essex", Type: objUnit.ShipTypeAircraftCarrier,
		TotalHP: 9_000, CurHP: 8_100, MaxSpeed: 0.055, CurSpeed: 0.04,
		CurRotation: 128, CurPos: objPos.NewR(34, 33),
		Aircraft: objUnit.ShipAircraft{HasPlane: true, Groups: []objUnit.PlaneGroup{
			{Name: "F6F-3", MaxCount: 24, CurCount: 18},
			{Name: "TBF-1", MaxCount: 12, CurCount: 8},
			{Name: "SB2C-4", MaxCount: 18, CurCount: 12},
		}},
		Weapon: objUnit.ShipWeapon{AntiAircraftGuns: []*objUnit.Gun{{ReloadStartTick: 0, ReloadTime: 1}}},
	}
}

func runOnRenderFrame(draw func()) {
	done := make(chan struct{})
	renderDrawCh <- func() {
		draw()
		close(done)
	}
	<-done
}
