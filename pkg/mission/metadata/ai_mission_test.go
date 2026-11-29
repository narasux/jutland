package metadata

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestRegisterAndUnregisterRuntimeMission 验证运行期注册的 AI 关卡进入分类列表并可移除。
// 场景：AI 生成成功后注册一个 category=ai 的临时关卡，选关页和绘制都从 AvailableMissions 取列表。
// 预期：注册后 AI 分类返回该关卡且顺序追加在末尾；Unregister 后列表恢复，Get 返回零值。
// 覆盖：Register→AvailableMissions→Unregister 三次断言，Cleanup 兜底移除，避免污染其它测试。
func TestRegisterAndUnregisterRuntimeMission(t *testing.T) {
	name := "AI_TestRegisterRemove"
	t.Cleanup(func() { Unregister(name) })

	md := MissionMetadata{Name: name, Category: MissionCategoryAI, DisplayName: "测试 AI 关"}
	Register(md)

	aiMissions := AvailableMissions(MissionCategoryAI)
	require.Contains(t, aiMissions, name)
	require.Equal(t, name, aiMissions[len(aiMissions)-1])
	require.Equal(t, name, Get(name).Name)

	require.True(t, Unregister(name))
	require.False(t, Unregister(name))
	require.NotContains(t, AvailableMissions(MissionCategoryAI), name)
	require.Empty(t, Get(name).Name)
}

// TestParseMissionsSkipsInvalidEntries 验证逐条解析时坏关卡被报告、好关卡保留。
// 场景：输入数组里第一关缺少 name，第二关使用未知分类，第三关合法且 category=ai。
// 预期：返回 1 条合法元数据；issues 有 2 条且带数组下标；失败意味着单关坏数据会阻断整份配置。
// 覆盖：json5 文本含三个对象，断言 missions 长度、issues 长度与 Index。
func TestParseMissionsSkipsInvalidEntries(t *testing.T) {
	data := []byte(`[
		{ category: "ai", mapName: "pearl_harbor" },
		{ name: "BadCategory", category: "training", mapName: "pearl_harbor" },
		{
			name: "GoodAI", category: "ai", mapName: "pearl_harbor",
			initCameraPos: [[10, 10], [20, 20]],
			initShips: [
				{ name: "nevada", pos: [60, 60], rotation: 0, belongPlayer: "P1" },
				{ name: "yamato", pos: [30, 30], rotation: 0, belongPlayer: "P2" }
			]
		}
	]`)
	missions, issues := ParseMissions(data)
	require.Len(t, missions, 1)
	require.Equal(t, "GoodAI", missions[0].Name)
	require.Equal(t, MissionCategoryAI, missions[0].Category)
	require.Len(t, issues, 2)
	require.Equal(t, 0, issues[0].Index)
	require.Equal(t, 1, issues[1].Index)
}

// TestParseMissionsRejectsUnknownMap 验证未知地图不会生成 MapCfg 为空的元数据。
// 场景：AI 或手写配置把 mapName 写成不存在的地图；绘制缩略图和开局都需要 MapCfg。
// 预期：ParseMissions 只返回 issue，missions 为空，错误信息包含 map 名称。
// 覆盖：单个任务对象调用 ParseMissions，断言 missions 为空、issues 长度与错误文本。
func TestParseMissionsRejectsUnknownMap(t *testing.T) {
	data := []byte(`[{ name: "NoMap", category: "ai", mapName: "not_a_map" }]`)
	missions, issues := ParseMissions(data)
	require.Empty(t, missions)
	require.Len(t, issues, 1)
	require.ErrorContains(t, issues[0].Err, "not_a_map")
}
