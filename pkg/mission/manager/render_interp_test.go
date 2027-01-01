package manager

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
)

// TestUpdateRenderInterpolationOnlyEnablesSlowRunningMission 验证插值只在慢档运行中开启。
// 场景：0.5x 下模拟每两帧推进一拍，需要读取累积器小数补帧；
// 标准/快档已按当前值绘制，暂停或非运行状态也不应继续插值。
// 预期：0.5x+running 时 active=true、alpha=累积器值；切换速度、暂停或 headless 时 active=false。
// 覆盖：表驱动四组任务状态/速度/headless，调用 updateRenderInterpolation 断言 active 与 alpha。
func TestUpdateRenderInterpolationOnlyEnablesSlowRunningMission(t *testing.T) {
	oldSettings := config.G
	t.Cleanup(func() { config.G = oldSettings })
	config.G = config.NewDefaultGameSettings()

	cases := []struct {
		name     string
		speed    float64
		status   state.MissionStatus
		headless bool
		alpha    float64
		want     bool
	}{
		{
			name:   "slow running",
			speed:  config.SpeedSlowMultiplier,
			status: state.MissionRunning,
			alpha:  0.5,
			want:   true,
		},
		{
			name:   "standard running",
			speed:  config.SpeedStandardMultiplier,
			status: state.MissionRunning,
			alpha:  0.5,
			want:   false,
		},
		{name: "slow paused", speed: config.SpeedSlowMultiplier, status: state.MissionPaused, alpha: 0.5, want: false},
		{
			name:     "slow headless",
			speed:    config.SpeedSlowMultiplier,
			status:   state.MissionRunning,
			alpha:    0.5,
			headless: true,
			want:     false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			config.G.SpeedMultiplier = tc.speed
			m := &MissionManager{
				headless: tc.headless,
				state:    &state.MissionState{Core: state.MissionCoreState{MissionStatus: tc.status}},
			}
			m.simAccumulator = tc.alpha
			m.updateRenderInterpolation()
			require.Equal(t, tc.want, m.renderInterp.active)
			if tc.want {
				require.InDelta(t, tc.alpha, m.renderInterp.alpha, 1e-9)
			}
		})
	}
}

// TestRenderInterpolationTemporarilySwapsAndRestoresPoses 验证绘制插值只临时替换位姿，绘制后恢复模拟值。
// 场景：慢档绘制时，渲染层把舰船、飞机、弹丸、助推段和自航声诱饵临时画成两拍中点；
// 若绘制后不还原，下一次 Update 的碰撞、命中和寻路会读到被改过的位置。
// 预期：begin 后各对象为上一拍与当前拍的中点，end 后全部恢复为 begin 前的当前位姿。
// 覆盖：活动/已毁灭舰船与飞机、正在飞行的弹药、助推段和自航声诱饵各一组，断言换入与还原。
func TestRenderInterpolationTemporarilySwapsAndRestoresPoses(t *testing.T) {
	ship := &objUnit.BattleShip{CurPos: objPos.NewR(2, 2), CurRotation: 90}
	destroyedShip := &objUnit.BattleShip{CurPos: objPos.NewR(6, 6)}
	plane := &objUnit.Plane{CurPos: objPos.NewR(10, 10)}
	destroyedPlane := &objUnit.Plane{CurPos: objPos.NewR(14, 14)}
	bullet := &objBullet.Bullet{CurPos: objPos.NewR(20, 20)}
	booster := &objBullet.Booster{Pos: objPos.NewR(30, 30)}
	decoy := &objBullet.SubmarineDecoy{Pos: objPos.NewR(34, 34)}

	ms := &state.MissionState{Arena: state.MissionArenaState{
		Ships:             map[string]*objUnit.BattleShip{"ship": ship},
		DestroyedShips:    []*objUnit.BattleShip{destroyedShip},
		Planes:            map[string]*objUnit.Plane{"plane": plane},
		DestroyedPlanes:   []*objUnit.Plane{destroyedPlane},
		ForwardingBullets: []*objBullet.Bullet{bullet},
		Boosters:          []*objBullet.Booster{booster},
		Decoys:            []*objBullet.SubmarineDecoy{decoy},
	}}
	m := &MissionManager{state: ms}
	m.captureRenderPrev()
	ship.CurPos = objPos.NewR(4, 4)
	destroyedShip.CurPos = objPos.NewR(8, 8)
	plane.CurPos = objPos.NewR(12, 12)
	destroyedPlane.CurPos = objPos.NewR(16, 16)
	bullet.CurPos = objPos.NewR(22, 22)
	booster.Pos = objPos.NewR(32, 32)
	decoy.Pos = objPos.NewR(36, 36)
	m.renderInterp.active = true
	m.renderInterp.alpha = 0.5

	m.renderInterp.begin(ms)
	require.Equal(t, objPos.NewR(3, 3), ship.CurPos)
	require.Equal(t, objPos.NewR(7, 7), destroyedShip.CurPos)
	require.Equal(t, objPos.NewR(11, 11), plane.CurPos)
	require.Equal(t, objPos.NewR(15, 15), destroyedPlane.CurPos)
	require.Equal(t, objPos.NewR(21, 21), bullet.CurPos)
	require.Equal(t, objPos.NewR(31, 31), booster.Pos)
	require.Equal(t, objPos.NewR(35, 35), decoy.Pos)

	m.renderInterp.end()
	require.Equal(t, objPos.NewR(4, 4), ship.CurPos)
	require.Equal(t, objPos.NewR(8, 8), destroyedShip.CurPos)
	require.Equal(t, objPos.NewR(12, 12), plane.CurPos)
	require.Equal(t, objPos.NewR(16, 16), destroyedPlane.CurPos)
	require.Equal(t, objPos.NewR(22, 22), bullet.CurPos)
	require.Equal(t, objPos.NewR(32, 32), booster.Pos)
	require.Equal(t, objPos.NewR(36, 36), decoy.Pos)
}
