package manager

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	instr "github.com/narasux/jutland/pkg/mission/instruction"
	_ "github.com/narasux/jutland/pkg/mission/object/initialize"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
)

// TestTutorialHelicopterASWScenarioReachesContactAndHit 验证反潜直升机教学关的自动流程能走到吊放声呐接触与鱼雷命中。
// 场景：按 TutorialHelicopterASW 的真实配置创建无头任务，1 架 SH-60B 对首个航点附近的潜艇；
// 玩家侧处理器不发出任何指令，保留敌方潜艇 AI 自行接近，自动起飞、巡逻、吊放、攻击由正式管理器推进。
// 预期：先出现 SH-60B 吊放声呐，再出现该艇的探测记录，随后出现直升机发射的反潜鱼雷命中潜艇战报，
// 全部发生在 1800 拍内；失败意味着教学关配置无法在可接受时间内演示完整流程。
// 覆盖：真实 missions/planes/ships/carrier_decks 配置、机队覆盖、潜艇 AI、自动反潜调度、吊放探测与鱼雷命中战报；
// 不模拟教程步骤切换和真人输入。
func TestTutorialHelicopterASWScenarioReachesContactAndHit(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	ms := state.NewMissionState("TutorialHelicopterASW", faction.SideP1)
	var carrier, sub *objUnit.BattleShip
	for _, ship := range ms.Arena.Ships {
		switch ship.Name {
		case "america":
			carrier = ship
		case "i_168":
			sub = ship
		}
	}
	require.NotNil(t, carrier)
	require.NotNil(t, sub)
	require.Len(t, carrier.Aircraft.Groups, 1)

	m := NewWithState(ms)
	m.SetSimulationOptions(SimulationOptions{Headless: true, SyncTargeting: true, SkipCommands: false})
	m.playerAlphaHandler = tutorialNoopPlayerHandler{}
	const maxTicks = 1800
	dipTick, contactTick, hitTick := int64(0), int64(0), int64(0)
	for tick := int64(1); tick <= maxTicks && hitTick == 0; tick++ {
		_, err := m.UpdateHeadless()
		require.NoError(t, err)

		if dipTick == 0 {
			for _, plane := range ms.Arena.Planes {
				if plane.IsHelicopter() && plane.BelongPlayer == faction.HumanAlpha &&
					plane.DippingSonarActive {
					dipTick = tick
					break
				}
			}
		}
		if contactTick == 0 {
			if detection, ok := sub.Detection(faction.HumanAlpha); ok && detection.UntilTick > tick {
				contactTick = tick
			}
		}
		for _, entry := range ms.Stats.BattleLog {
			if entry.Action != state.BattleLogShipHit && entry.Action != state.BattleLogShipSunk {
				continue
			}
			if entry.ActorPlayer == faction.HumanAlpha && entry.ActorIsPlane &&
				entry.ActorType == string(objUnit.PlaneTypeHelicopter) &&
				entry.TargetType == string(objUnit.ShipTypeSubmarine) &&
				entry.Hit.WeaponType == "torpedo" {
				hitTick = tick
				break
			}
		}
	}
	require.NotZero(t, dipTick, "SH-60B 应进入吊放声呐状态")
	require.NotZero(t, contactTick, "吊放声呐应点亮潜艇")
	require.NotZero(t, hitTick, "SH-60B 应投下反潜鱼雷并命中")
	require.Greater(t, contactTick, dipTick, "接触应在吊放声呐持续工作后才发生")
	require.Greater(t, hitTick, contactTick, "鱼雷命中应晚于声呐接触")
	require.LessOrEqual(t, hitTick, int64(maxTicks))
}

// tutorialNoopPlayerHandler 让反潜教学场景测试只保留敌方潜艇 AI，玩家舰队原地不动。
type tutorialNoopPlayerHandler struct{}

func (tutorialNoopPlayerHandler) Handle(
	curInstructions map[string]instr.Instruction, _ *state.MissionState,
) map[string]instr.Instruction {
	return curInstructions
}
