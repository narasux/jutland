package manager

import (
	"testing"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/metadata"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

// TestASROCTerminalTorpedoHitsSubmergedSubmarine 验证 ASROC 在真实配置下分离后转成鱼雷并命中下潜潜艇。
// 场景：ASROC 从 (10,1.5) 向 10 格外的静止下潜潜艇发射，开启 IgnoreFog 保证声呐可见；
// 使用 bullets.json5 的真实 ASROC 模板（含 terminalTorpedo）与 324mm Mk44 末端鱼雷，
// 按发射流程写入 JettisonDistance、目标 UID 与追踪点，推进最多 400 拍。
// 预期：潜艇 CurHP 下降，且弹药最终 Type=torpedo（说明不是以导弹身份命中）；
// 失败意味着分离后的前段没有入水转成鱼雷，或转换后仍无法命中水下目标。
// 覆盖：objBullet.New 的真实配置加载、BoostDistance/JettisonDistance、guideBullet 追踪、
// resolveDamage 对反潜鱼雷命中下潜潜艇的结算。
func TestASROCTerminalTorpedoHitsSubmergedSubmarine(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	sub := &objUnit.BattleShip{
		Uid:          "sub",
		Type:         objUnit.ShipTypeSubmarine,
		TotalHP:      1000,
		CurHP:        1000,
		Length:       100,
		Width:        8,
		CurPos:       objPos.NewR(20, 1.5),
		BelongPlayer: faction.ComputerAlpha,
		Submarine:    objUnit.SubmarineState{DiveState: objUnit.DiveStateSubmerged},
	}

	const life = 300
	speed := 315.0 / 4000 * config.G.SpeedMultiplier
	bt := objBullet.New(
		"US/MSL/1961/ASROC", objPos.NewR(10, 1.5), sub.CurPos,
		"shooter", object.TypeShip, faction.HumanAlpha,
		object.TypeShip, speed, life, 0,
	)
	bt.TargetShipUid = sub.Uid
	bt.GuidePos = sub.CurPos
	bt.JettisonDistance = bt.BoostDistance()
	bt.Fuel = float64(life)

	m := &MissionManager{state: &state.MissionState{
		Player: state.MissionPlayerState{CurPlayer: faction.HumanAlpha, IgnoreFog: true},
		Core: state.MissionCoreState{
			MissionMD: metadata.MissionMetadata{MapCfg: &mapcfg.MapCfg{Map: mapcfg.MapData{
				"................................",
				"................................",
			}}},
		},
		Arena: state.MissionArenaState{
			Ships:             map[string]*objUnit.BattleShip{sub.Uid: sub},
			ForwardingBullets: []*objBullet.Bullet{bt},
		},
	}}

	advanceBullets(m, 400)

	if sub.CurHP >= sub.TotalHP {
		t.Fatalf("sub HP = %.1f, want less than %.1f (ASROC missed)", sub.CurHP, sub.TotalHP)
	}
	if bt.Type != objBullet.TypeTorpedo {
		t.Fatalf("ASROC hit as %q, want terminal torpedo", bt.Type)
	}
}
