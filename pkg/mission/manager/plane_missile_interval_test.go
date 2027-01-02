package manager

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	_ "github.com/narasux/jutland/pkg/mission/object/initialize"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
)

// TestJ15TAntiShipMissilesLaunchAtHalfSecondIntervals 验证歼-15T 的三枚鹰击-15不会同拍齐射。
// 场景：J-15T 制海挂载把三枚鹰击-15分挂在左右翼下与机腹三个独立发射架，目标舰位于正北 25 格；
// 飞机在第 1 拍结束起飞稳定等待，第 121 拍起每拍调用 updatePlaneWeaponFire，直到第三枚发射。
// 预期：第 121、151、181 拍各只离架一枚鹰击-15，相邻发射恰好相隔 30 拍（0.5 秒）；
// 第 150、180 拍仍被间隔拦住，三枚打空后 MustReturn 为 true。失败说明跨挂架拦射失效、恢复同拍齐射，或配置间隔不是 0.5 秒。
// 覆盖：从真实 J-15T 制海模板生成飞机，逐拍统计 ForwardingBullets 增量并记录发射拍，同时核对总弹数、单拍上限与返航状态。
func TestJ15TAntiShipMissilesLaunchAtHalfSecondIntervals(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := objUnit.SimTick()
	t.Cleanup(func() {
		config.G = oldSettings
		objUnit.SetSimTick(oldTick)
	})

	objUnit.SetSimTick(1)
	attacker := objUnit.NewPlaneWithLoadout(
		"J-15T", "anti_ship", objPos.NewR(50, 50), 0, "carrier", faction.HumanAlpha,
	)
	attacker.FinishTakeoff()
	attacker.CurAttackTarget = "target-ship"
	require.Len(t, attacker.Weapon.Missiles, 5, "制海挂载应有三枚鹰击-15与两枚霹雳-10")

	ship := &objUnit.BattleShip{
		Uid: "target-ship", Type: objUnit.ShipTypeCruiser, CurHP: 1000, TotalHP: 1000,
		CurPos: objPos.NewR(50, 25), BelongPlayer: faction.ComputerAlpha,
	}
	missionState := &state.MissionState{
		Player: state.MissionPlayerState{
			CurPlayer: faction.HumanAlpha, IgnoreFog: true,
		},
		Arena: state.MissionArenaState{
			Planes: map[string]*objUnit.Plane{attacker.Uid: attacker},
			Ships:  map[string]*objUnit.BattleShip{ship.Uid: ship},
		},
	}
	missionState.UI.GameOpts.FriendlyFire = false
	manager := &MissionManager{
		state:          missionState,
		instructionSet: NewInstructionSet(),
		headless:       true,
	}

	shotTicks := make([]int64, 0, 3)
	for tick := int64(121); tick <= 181; tick++ {
		objUnit.SetSimTick(tick)
		before := len(missionState.Arena.ForwardingBullets)
		manager.updatePlaneWeaponFire()
		fired := len(missionState.Arena.ForwardingBullets) - before
		if fired == 0 {
			continue
		}
		require.Equal(t, 1, fired, "第 %d 拍应只离架一枚导弹", tick)
		shotTicks = append(shotTicks, tick)
	}
	require.Equal(t, []int64{121, 151, 181}, shotTicks)
	require.Len(t, missionState.Arena.ForwardingBullets, 3)
	require.True(t, attacker.MustReturn(), "三枚鹰击-15打空后应立即返航")
}
