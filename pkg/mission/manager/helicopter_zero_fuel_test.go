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

// TestHelicopterWithZeroFuelReturnsAndLands 验证反潜直升机燃油耗尽后不会坠毁，而是继续返航并向航母降落回收。
// 场景：用单架 SH-60B 的 TutorialHelicopterASW 状态创建无头任务，等直升机离舰进入巡航后把它移到舰外 15 格，
// 再把 RemainRange 压到 0；
// 玩家与敌方指令都不执行，只让自动反潜调度继续推进。
// 预期：2000 拍内该机进入 return 与 landing 模式、从 Arena 正常回收入库，期间 CurHP 始终大于 0 且不会进入
// DestroyedPlanes；失败意味着燃油耗尽仍触发坠毁，或零燃料会让直升机停在原地不再追航母。
// 覆盖：stepHelicopter 的零油分支、heloShouldReturn、heloModeReturn→heloModeLanding→Recovery 全链路；
// 使用真实任务机队与航速，不验证教程步骤切换。
func TestHelicopterWithZeroFuelReturnsAndLands(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	ms := state.NewMissionState("TutorialHelicopterASW", faction.SideP1)
	m := NewWithState(ms)
	m.SetSimulationOptions(SimulationOptions{Headless: true, SyncTargeting: true, SkipCommands: true})

	uid := ""
	for tick := 0; tick < 300 && uid == ""; tick++ {
		_, err := m.UpdateHeadless()
		require.NoError(t, err)
		for _, plane := range ms.Arena.Planes {
			if plane.IsHelicopter() && plane.Flight.Phase == objUnit.PlaneFlightPhaseCruising {
				uid = plane.Uid
				break
			}
		}
	}
	require.NotEmpty(t, uid, "SH-60B 应在 300 拍内起飞并进入巡航")
	ms.Arena.Planes[uid].CurPos = objPos.New(180, 225)
	ms.Arena.Planes[uid].RemainRange = 0

	sawReturn, sawLanding, removed := false, false, false
	for tick := 0; tick < 2000 && !removed; tick++ {
		_, err := m.UpdateHeadless()
		require.NoError(t, err)
		require.Empty(t, ms.Arena.DestroyedPlanes, "零燃油直升机不应进入坠毁流程")
		plane := ms.Arena.Planes[uid]
		if plane == nil {
			removed = true
			break
		}
		require.Greater(t, plane.CurHP, 0.0, "零燃油直升机血量不应被清零")
		if agent := m.heloAgents[uid]; agent != nil {
			switch agent.mode {
			case heloModeReturn:
				sawReturn = true
			case heloModeLanding:
				sawLanding = true
			}
		}
	}
	require.True(t, sawReturn, "零燃油直升机应进入返航模式")
	require.True(t, sawLanding, "零燃油直升机应切入起降位垂直降落")
	require.True(t, removed, "零燃油直升机应在 2000 拍内回收入库")
	require.Empty(t, ms.Arena.DestroyedPlanes)
}
