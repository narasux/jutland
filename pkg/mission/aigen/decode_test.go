package aigen

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestDecodeMissionSpecCoercesDriftingTypes 验证模型输出的常见类型漂移会被逐字段纠正。
// 场景：复杂提示词下模型偶尔把数字写成字符串、把标量包成单元素数组、把坐标写成 {x,y}；
// 旧实现会直接报 "cannot unmarshal array into Go value of type int" 并整次失败。
// 预期：字符串数字、[12]、{x,y} 坐标都能解析成目标字段，单字符串的舰名列表也能展开。
// 覆盖：一份包含 10 类漂移字段的 JSON（资金/数量/朝向/半径/产量/跑道/机队/增援点），逐字段断言。
func TestDecodeMissionSpecCoercesDriftingTypes(t *testing.T) {
	raw := `{
  "name": 123,
  "category": "ai",
  "mapName": "pearl_harbor",
  "initFunds": "8000",
  "maxShipCount": [12],
  "initCameraPos": [[1, 2], [3, "4"]],
  "initShips": [
    {"name": "uss_nevada", "pos": ["10", "20"], "rotation": "90", "belongPlayer": "P1"}
  ],
  "initReinforcePoints": [
    {"pos": [1, 2], "rotation": 0, "rallyPos": [3, 4], "belongPlayer": "P1",
     "maxOncomingShip": "10", "providedShipNames": "uss_nevada"}
  ],
  "initOilPlatforms": [
    {"pos": {"x": 5, "y": 6}, "radius": ["3"], "yield": [10]}
  ],
  "initAirfields": [
    {"pos": [7, 8], "rotation": "15", "runwayLength": "8", "runwayWidth": 1,
     "belongPlayer": "P1", "takeOffTime": 3, "takeoffPoints": [2],
     "planeGroups": [{"name": "F6F-3", "maxCount": [4], "initCount": "2"}]}
  ]
}`
	spec, err := decodeMissionSpec(raw)
	require.NoError(t, err)

	require.Equal(t, "123", spec.Name)
	require.Equal(t, int64(8000), spec.InitFunds)
	require.Equal(t, 12, spec.MaxShipCount)
	require.Equal(t, [2][2]float64{{1, 2}, {3, 4}}, spec.InitCameraPos)

	require.Len(t, spec.InitShips, 1)
	require.Equal(t, "uss_nevada", spec.InitShips[0].Name)
	require.Equal(t, [2]float64{10, 20}, spec.InitShips[0].Pos)
	require.Equal(t, 90.0, spec.InitShips[0].Rotation)

	require.Len(t, spec.InitReinforcePoints, 1)
	require.Equal(t, 10, spec.InitReinforcePoints[0].MaxOncomingShip)
	require.Equal(t, []string{"uss_nevada"}, spec.InitReinforcePoints[0].ProvidedShipNames)

	require.Len(t, spec.InitOilPlatforms, 1)
	require.Equal(t, [2]float64{5, 6}, spec.InitOilPlatforms[0].Pos)
	require.Equal(t, 3, spec.InitOilPlatforms[0].Radius)
	require.Equal(t, 10, spec.InitOilPlatforms[0].Yield)

	require.Len(t, spec.InitAirfields, 1)
	field := spec.InitAirfields[0]
	require.Equal(t, 15.0, field.Rotation)
	require.Equal(t, 8.0, field.RunwayLength)
	require.Equal(t, 2, field.TakeoffPoints)
	require.Len(t, field.PlaneGroups, 1)
	require.Equal(t, int64(4), field.PlaneGroups[0].MaxCount)
	require.Equal(t, int64(2), field.PlaneGroups[0].InitCount)
}

// TestDecodeMissionSpecCameraShapes 验证相机坐标的四种写法都能归一化。
// 场景：模型可能输出 [[x,y],[x,y]]、只有一对坐标、拍平成 4 个数字，或只给一个点。
// 预期：两对坐标原样使用；单对坐标复制给双方；拍平 4 数按前两/后两拆成双方。
// 覆盖：表驱动 4 种输入，断言 InitCameraPos。
func TestDecodeMissionSpecCameraShapes(t *testing.T) {
	cases := []struct {
		name string
		raw  string
		want [2][2]float64
	}{
		{"pairs", `{"initCameraPos": [[1, 2], [3, 4]]}`, [2][2]float64{{1, 2}, {3, 4}}},
		{"single-pair", `{"initCameraPos": [[7, 8]]}`, [2][2]float64{{7, 8}, {7, 8}}},
		{"flat-four", `{"initCameraPos": [10, 20, 30, 40]}`, [2][2]float64{{10, 20}, {30, 40}}},
		{"flat-two", `{"initCameraPos": [5, 6]}`, [2][2]float64{{5, 6}, {5, 6}}},
	}
	for _, tc := range cases {
		spec, err := decodeMissionSpec(tc.raw)
		require.NoError(t, err, tc.name)
		require.Equal(t, tc.want, spec.InitCameraPos, tc.name)
	}
}

// TestDecodeMissionSpecRejectsUnterminatedObject 验证截断的模型输出仍会报错并触发重试。
// 场景：响应在 JSON 中间被截断（网络或 max_tokens 限制），不能静默当成空关卡。
// 预期：返回 "unterminated" 错误；失败意味着会拿半截关卡进入修复流程。
// 覆盖：只给一个未闭合的对象，断言错误文本。
func TestDecodeMissionSpecRejectsUnterminatedObject(t *testing.T) {
	_, err := decodeMissionSpec(`{"initShips": [`)
	require.ErrorContains(t, err, "unterminated")
}
