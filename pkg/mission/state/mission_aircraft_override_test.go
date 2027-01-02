package state

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/faction"
	_ "github.com/narasux/jutland/pkg/mission/object/initialize"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

// TestTutorialHelicopterASWOverridesCarrierAirWing 验证教学关只给美利坚号编入一架 SH-60B，且不污染全局模板。
// 场景：按 P1 创建 TutorialHelicopterASW 的局内状态，America 模板本身带 5 个编组、24 架 SH-60B；
// 任务配置用 aircraftGroups 覆盖为单架 SH-60B，避免固定翼和其余直升机抢走教学观察目标。
// 预期：局内航母的 AircraftGroups 只有 SH-60B、MaxCount/CurCount 均为 1、TargetType 已解析、HasPlane 为 true；
// ShipMap 模板仍是 5 个编组且 SH-60B 仍为 24 架；失败意味着覆盖没生效、误改模板或漏算初始库存。
// 覆盖：真实 metadata 解析 + NewMissionState 的覆盖分支、模板副本隔离与 TargetType 初始化。
func TestTutorialHelicopterASWOverridesCarrierAirWing(t *testing.T) {
	ms := NewMissionState("TutorialHelicopterASW", faction.SideP1)
	var carrier *objUnit.BattleShip
	for _, ship := range ms.Arena.Ships {
		if ship.Name == "america" {
			carrier = ship
			break
		}
	}
	require.NotNil(t, carrier)
	require.True(t, carrier.Aircraft.HasPlane)
	require.Len(t, carrier.Aircraft.Groups, 1)
	group := carrier.Aircraft.Groups[0]
	require.Equal(t, "SH-60B", group.Name)
	require.Equal(t, int64(1), group.MaxCount)
	require.Equal(t, int64(1), group.CurCount)
	require.Equal(t, objUnit.GetPlaneTargetObjType("SH-60B"), group.TargetType)

	template := objUnit.ShipMap["america"]
	require.Len(t, template.Aircraft.Groups, 5)
	var templateSH60B int64
	for _, templateGroup := range template.Aircraft.Groups {
		if templateGroup.Name == "SH-60B" {
			templateSH60B = templateGroup.MaxCount
		}
	}
	require.Equal(t, int64(24), templateSH60B, "任务级覆盖不能修改全局航母模板")
}
