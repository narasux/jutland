package manager

import (
	"math/rand"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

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

// TestUpdateShotBulletsEntersTerminalSprint 验证在飞导弹按时间抛掉发射助推器后，
// 才能在同一套更新链路中抛巡航级并进入末段。
// 场景：YJ-18A 从 (0,0) 朝南飞向 (0,20)，FireDistance=100、入口比例 0.2、助推时长 0.1 秒；
// 目标 uid 不存在，只保留发射时的 GuidePos，连续 6 拍调用 updateShotBullets。
// 预期：第 6 拍后 Arena.Boosters 恰好有尾部助推器和巡航级两件，主弹仍留在 ForwardingBullets，
// BoosterJettisoned 与 TerminalSprintActive 都为真，MaxSpeed 从 0.075 乘到末段倍率。
// 覆盖：updateShotBullets 的 guide→Forward→抛助推器→UpdateTerminalSprint→抛巡航级接线。
func TestUpdateShotBulletsEntersTerminalSprint(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })
	restoreRand := objUnit.SetRandSource(rand.New(rand.NewSource(1)))
	t.Cleanup(restoreRand)

	bt := &objBullet.Bullet{
		Name:            "CN/MSL/2015/YJ-18A",
		Type:            objBullet.TypeMissile,
		Damage:          6000,
		Guidance:        &objBullet.Guidance{Mode: objBullet.GuidanceModePursuit, TurnRate: 120},
		Sections:        []float64{0.862, 0.138},
		BoosterBurnTime: 0.1,
		TerminalSprint: &objBullet.TerminalSprintConfig{
			EntryRangeRatio:  0.2,
			SpeedRatio:       3.6,
			AccelerationTime: 0.8,
			TurnRate:         180,
			WeaveAngleMin:    18,
			WeaveAngleMax:    32,
			WeaveTurns:       4,
			WeaveEndRatio:    0.8,
			Sprite:           "YJ-18A-terminal",
			JettisonSprite:   "YJ-18A-cruise-stage",
		},
		TargetObjType:  object.TypeShip,
		TargetShipUid:  "missing-target",
		Shooter:        "shooter",
		ShooterObjType: object.TypeShip,
		BelongPlayer:   faction.HumanAlpha,
		CurPos:         objPos.NewR(0, 0),
		GuidePos:       objPos.NewR(0, 20),
		Rotation:       180,
		Speed:          0.075,
		MaxSpeed:       0.075,
		Life:           1000,
		Fuel:           1000,
		FireDistance:   100,
	}
	m := &MissionManager{
		headless: true,
		state: &state.MissionState{
			Arena: state.MissionArenaState{
				ForwardingBullets: []*objBullet.Bullet{bt},
			},
			Core: state.MissionCoreState{
				MissionMD: metadata.MissionMetadata{MapCfg: &mapcfg.MapCfg{}},
			},
		},
	}

	for tick := 0; tick < 6; tick++ {
		m.updateShotBullets()
	}

	require.Len(t, m.state.Arena.Boosters, 2)
	assert.True(t, bt.BoosterJettisoned())
	assert.True(t, bt.TerminalSprintActive())
	assert.Len(t, m.state.Arena.ForwardingBullets, 1)
	assert.InDelta(t, 0.075*3.6, bt.MaxSpeed, 1e-9)
}

// TestUpdateShotBulletsYJ18AHitsNarrowTarget 验证真实配置的末端 S 机动会收直并命中窄舰体。
// 场景：200x20 空海图，slava 在 (110,10) 航向 270（舰体长轴横置、宽度窄）；YJ-18A 从 (10,10)
// 沿正东以配置巡航 0.075 格/拍、FireDistance=100 发射，最多 1500 拍，每拍调用 updateShotBullets。
// 预期：导弹按时间抛助推器、在约剩 20 格进入末段并抛巡航级，最终 ForwardingBullets 清空，
// slava.CurHP 从 105300 降到 105300 以下；失败意味着 S 机动把弹道带到舰宽之外后持续绕圈。
// 覆盖：真实 bullets.json5 的 Sections/BoosterBurnTime/TerminalSprint 驱动完整飞行、碰撞与伤害链路。
func TestUpdateShotBulletsYJ18AHitsNarrowTarget(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })
	restoreRand := objUnit.SetRandSource(rand.New(rand.NewSource(1)))
	t.Cleanup(restoreRand)

	rows := make(mapcfg.MapData, 20)
	for y := range rows {
		rows[y] = strings.Repeat(".", 200)
	}
	mapCfg := &mapcfg.MapCfg{Name: "terminal-test", Map: rows, Width: 200, Height: 20}
	target := objUnit.NewShip(
		objUnit.NewShipUidGenerator(faction.ComputerAlpha), "slava",
		objPos.NewR(110, 10), 270, faction.ComputerAlpha,
	)
	bt := objBullet.New(
		"CN/MSL/2015/YJ-18A", objPos.NewR(10, 10), target.CurPos,
		"shooter", object.TypeShip, faction.HumanAlpha, object.TypeShip,
		0.075, 5000, 0,
	)
	bt.Rotation = 90
	bt.TargetShipUid = target.Uid
	bt.GuidePos = target.CurPos
	bt.FireDistance = 100
	bt.Fuel = float64(bt.Life)
	bt.AssignJettisonDistances()

	m := &MissionManager{
		headless: true,
		state: &state.MissionState{
			Arena: state.MissionArenaState{
				Ships:             map[string]*objUnit.BattleShip{target.Uid: target},
				ForwardingBullets: []*objBullet.Bullet{bt},
			},
			Core: state.MissionCoreState{MissionMD: metadata.MissionMetadata{MapCfg: mapCfg}},
		},
	}
	m.rebuildCombatBuckets()
	startHP := target.CurHP
	for tick := 0; tick < 1500 && len(m.state.Arena.ForwardingBullets) > 0; tick++ {
		m.updateShotBullets()
	}

	assert.Empty(t, m.state.Arena.ForwardingBullets)
	assert.Less(t, target.CurHP, startHP)
	assert.Len(t, m.state.Arena.Boosters, 2)
}
