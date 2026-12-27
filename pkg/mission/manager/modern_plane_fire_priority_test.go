package manager

import (
	"testing"

	"github.com/stretchr/testify/require"

	audioPlayer "github.com/narasux/jutland/pkg/audio/player"
	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	_ "github.com/narasux/jutland/pkg/mission/object/initialize"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
)

// TestModernShipAttackerFiresAntiShipMissileBeforeSelfDefense 验证混装现代对舰机优先打反舰弹，再考虑自卫。
// 场景：F-35C 对海挂载 (#anti_ship) 经 FinishTakeoff 后等待 2 秒稳定期，在 (50,50) 正北 25 格放敌舰、6 格放敌机；
// 第 131 拍和 161 拍各跑一次 updatePlaneWeaponFire，期间同时存在 AGM-154、AIM-120、AIM-9X 与自卫机炮。
// 预期：第 131 拍只发射 AGM-154，不发射任何空空弹；到 0.5 秒间隔后的第 161 拍优先把第二枚 AGM-154 也打出去，
// 两枚反舰弹打空后飞机立即 MustReturn 即使还留有自卫空空弹；失败意味着自卫弹占用了共用的发射间隔，把反舰弹拖到更近。
// 覆盖：updatePlaneWeaponFire 的 primaryFirst 分支、混装发射架对舰选弹、现代对舰机打完反舰弹即返航的接线。
func TestModernShipAttackerFiresAntiShipMissileBeforeSelfDefense(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	oldTick := objUnit.SimTick()
	t.Cleanup(func() {
		config.G = oldSettings
		objUnit.SetSimTick(oldTick)
	})

	objUnit.SetSimTick(1)
	attacker := objUnit.NewPlaneWithLoadout(
		"F-35C", "anti_ship", objPos.NewR(50, 50), 0, "carrier", faction.HumanAlpha,
	)
	attacker.FinishTakeoff()
	attacker.CurAttackTarget = "target-ship"
	require.Len(t, attacker.Weapon.Missiles, 1)
	launcher := attacker.Weapon.Missiles[0]
	require.Equal(t, "US/F-35C/AIR/6", launcher.Name)

	ship := &objUnit.BattleShip{
		Uid: "target-ship", Type: objUnit.ShipTypeCruiser, CurHP: 1000, TotalHP: 1000,
		CurPos: objPos.NewR(50, 25), BelongPlayer: faction.ComputerAlpha,
	}
	enemyPlane := &objUnit.Plane{
		Uid: "nearby-enemy", CurHP: 30, TotalHP: 30, CurPos: objPos.NewR(50, 44),
		BelongPlayer: faction.ComputerAlpha,
		Flight:       objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseCruising},
	}
	enemyPlane.Weapon = objUnit.PlaneWeapon{}

	missionState := &state.MissionState{
		Player: state.MissionPlayerState{
			CurPlayer: faction.HumanAlpha, IgnoreFog: true,
		},
		Arena: state.MissionArenaState{
			Planes: map[string]*objUnit.Plane{
				attacker.Uid:   attacker,
				enemyPlane.Uid: enemyPlane,
			},
			Ships: map[string]*objUnit.BattleShip{ship.Uid: ship},
		},
	}
	missionState.UI.GameOpts.FriendlyFire = false
	manager := &MissionManager{
		state:            missionState,
		instructionSet:   NewInstructionSet(),
		weaponFirePlayer: audioPlayer.NewWeaponFire(),
	}

	objUnit.SetSimTick(131)
	manager.updatePlaneWeaponFire()
	require.Len(t, missionState.Arena.ForwardingBullets, 1, "同一拍只应优先发射一枚反舰弹")
	require.Equal(t, "US/MSL/1999/AGM-154", missionState.Arena.ForwardingBullets[0].Name)
	require.Equal(t, 1, launcher.Loadout[0].Loaded)
	require.Equal(t, 2, launcher.Loadout[1].Loaded, "自卫 AIM-120 不应占用这一拍")
	require.Equal(t, 2, launcher.Loadout[2].Loaded, "自卫 AIM-9X 不应占用这一拍")
	require.False(t, attacker.MustReturn(), "还有一枚反舰弹时应继续任务")

	missionState.Arena.ForwardingBullets = nil
	objUnit.SetSimTick(161)
	manager.updatePlaneWeaponFire()
	require.Len(t, missionState.Arena.ForwardingBullets, 1)
	require.Equal(t, "US/MSL/1999/AGM-154", missionState.Arena.ForwardingBullets[0].Name)
	require.Zero(t, launcher.Loadout[0].Loaded)
	require.True(t, attacker.MustReturn(), "反舰弹打空后应立即返航，不留下用机炮或剩余自卫弹缠斗")
}
