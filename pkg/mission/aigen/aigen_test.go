package aigen

import (
	"os"
	"sort"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/metadata"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

// TestExtractJSONObject 验证从模型输出中截取 JSON 对象。
// 场景：模型有时返回 ```json 代码块，也会在 JSON 前后附带解释文字，描述里还可能出现花括号。
// 预期：extractJSONObject 返回第一个完整对象；含 "}" 的字符串不会提前截断；无对象时报错。
// 覆盖：代码块+前后文字、字符串内花括号、无 JSON 三个输入，断言返回内容与错误。
func TestExtractJSONObject(t *testing.T) {
	raw := "这里是关卡：\n```json\n{\"name\":\"x\",\"description\":\"含 } 的描述\"}\n```\n希望你喜欢"
	body, err := extractJSONObject(raw)
	require.NoError(t, err)
	require.JSONEq(t, `{"name":"x","description":"含 } 的描述"}`, body)

	_, err = extractJSONObject("没有 JSON")
	require.ErrorContains(t, err, "no JSON object")
}

// TestBuildUserPromptIncludesMapTerrainAndCatalogs 验证提示词包含地图地形、双方国家与可用单位目录。
// 场景：玩家选择珍珠港地图、美国对日本、中等规模，并附中文补充说明。
// 预期：提示词含网格尺寸、压缩地形、舰船目录条目 nevada 与补充说明；失败意味着模型缺少布阵依据。
// 覆盖：buildUserPrompt 一次调用后断言关键子串，不使用网络。
func TestBuildUserPromptIncludesMapTerrainAndCatalogs(t *testing.T) {
	prompt, err := buildUserPrompt(Options{
		MapName:     "pearl_harbor",
		AllyNation:  "us",
		EnemyNation: "jp",
		Scale:       ScaleMedium,
		Prompt:      "以航母空袭开场",
	})
	require.NoError(t, err)
	require.Contains(t, prompt, "宽 128、高 192")
	require.Contains(t, prompt, "地形压缩图")
	require.Contains(t, prompt, "- nevada | us |")
	require.Contains(t, prompt, "以航母空袭开场")
	require.Contains(t, prompt, "每方初始舰船 10~18 艘")
}

// TestRepairSpecMovesShipOffLand 验证落陆舰船被吸附到最近可航行格并保留双方。
// 场景：AI 给出的 P1 舰船坐标取自珍珠港地图上的陆地格，P2 用海格；双方国家分别为美国和日本。
// 预期：修复无错误，P1 舰船位置不再是陆地格，且有修复记录；双方舰数仍为 1。
// 覆盖：repairSpec 对真实地图与真实舰船目录运行，断言坐标 IsLand=false、fixes 非空、舰数不变。
func TestRepairSpecMovesShipOffLand(t *testing.T) {
	cfg := mapCfg(t, "pearl_harbor")
	landX, landY := findCoastalLandCell(t, cfg)
	seaX, seaY := findCell(t, cfg, false)

	usShip := firstShipOfNation(t, objUnit.NationUS)
	jpShip := firstShipOfNation(t, objUnit.NationJP)
	spec := missionSpec{
		MapName: "pearl_harbor",
		InitShips: []shipSpec{
			{Name: usShip.Name, Pos: [2]float64{float64(landX), float64(landY)}, Rotation: 90, BelongSide: "P1"},
			{Name: jpShip.Name, Pos: [2]float64{float64(seaX), float64(seaY)}, Rotation: 270, BelongSide: "P2"},
		},
	}
	fixes, err := repairSpec(&spec, Options{
		MapName: "pearl_harbor", AllyNation: "us", EnemyNation: "jp", Scale: ScaleSmall,
	})
	require.NoError(t, err)
	require.Len(t, spec.InitShips, 2)
	require.False(t, cfg.Map.IsLand(
		int(spec.InitShips[0].Pos[0]), int(spec.InitShips[0].Pos[1]),
	))
	require.NotEmpty(t, fixes)
}

// TestRepairSpecRejectsOneSidedFleet 验证只有一方有舰船时拒绝并留给调用方重试。
// 场景：模型输出里只有 P1 舰船，P2 为空；这种情况无法修补成可玩关卡。
// 预期：repairSpec 返回错误，错误信息包含双方舰数（P1=1, P2=0）。
// 覆盖：最小 spec 调用一次，断言 ErrorContains；不依赖网络。
func TestRepairSpecRejectsOneSidedFleet(t *testing.T) {
	cfg := mapCfg(t, "pearl_harbor")
	seaX, seaY := findCell(t, cfg, false)
	usShip := firstShipOfNation(t, objUnit.NationUS)
	spec := missionSpec{
		MapName: "pearl_harbor",
		InitShips: []shipSpec{
			{Name: usShip.Name, Pos: [2]float64{float64(seaX), float64(seaY)}, Rotation: 0, BelongSide: "P1"},
		},
	}
	_, err := repairSpec(&spec, Options{
		MapName: "pearl_harbor", AllyNation: "us", EnemyNation: "jp", Scale: ScaleSmall,
	})
	require.ErrorContains(t, err, "P1=1")
}

// TestSaveAndLoadRoundTrip 验证 AI 关卡写入独立配置文件后可被重新解析与加载。
// 场景：把合法的美国/日本双舰关卡写入临时 configs/missions_ai.json5，再调用 LoadSaved。
// 预期：文件包含任务名，LoadSaved 返回该任务且 metadata.Get 能读到；DeleteSaved 后条目被移除。
// 覆盖：Save→LoadSaved→DeleteSaved 全链路；ConfigBaseDir 指向 t.TempDir 并在 Cleanup 恢复。
func TestSaveAndLoadRoundTrip(t *testing.T) {
	oldBaseDir := config.ConfigBaseDir
	config.ConfigBaseDir = t.TempDir()
	t.Cleanup(func() { config.ConfigBaseDir = oldBaseDir })

	cfg := mapCfg(t, "pearl_harbor")
	seaX, seaY := findCell(t, cfg, false)
	secondX, secondY := findSecondSeaCell(t, cfg, seaX, seaY)
	usShip := firstShipOfNation(t, objUnit.NationUS)
	jpShip := firstShipOfNation(t, objUnit.NationJP)

	spec := missionSpec{
		MapName:     "pearl_harbor",
		DisplayName: "测试生成关",
		Description: "用于测试保存与加载的关卡。",
		InitFunds:   5000,
		InitShips: []shipSpec{
			{Name: usShip.Name, Pos: [2]float64{float64(seaX), float64(seaY)}, Rotation: 90, BelongSide: "P1"},
			{Name: jpShip.Name, Pos: [2]float64{float64(secondX), float64(secondY)}, Rotation: 270, BelongSide: "P2"},
		},
	}
	_, err := repairSpec(&spec, Options{
		MapName: "pearl_harbor", AllyNation: "us", EnemyNation: "jp", Scale: ScaleSmall,
	})
	require.NoError(t, err)
	data, err := specToJSON(spec)
	require.NoError(t, err)
	missions, issues := metadata.ParseMissions(data)
	require.Empty(t, issues)
	result := Result{Mission: missions[0].Name, JSON: data}

	require.NoError(t, Save(result))
	content, err := os.ReadFile(SavedMissionsPath())
	require.NoError(t, err)
	require.Contains(t, string(content), missions[0].Name)

	loaded := LoadSaved()
	require.Contains(t, loaded, missions[0].Name)
	require.Equal(t, missions[0].Name, metadata.Get(missions[0].Name).Name)
	metadata.Unregister(missions[0].Name)

	require.NoError(t, DeleteSaved(missions[0].Name))
	content, err = os.ReadFile(SavedMissionsPath())
	require.NoError(t, err)
	require.NotContains(t, string(content), missions[0].Name)
}

func mapCfg(t *testing.T, name string) *mapcfg.MapCfg {
	t.Helper()
	cfg := mapcfg.GetByName(name)
	require.NotNil(t, cfg)
	return cfg
}

// findCoastalLandCell 返回一个 3 格内能看到海的陆格，模拟 AI 把舰船放在岸边的情况。
func findCoastalLandCell(t *testing.T, cfg *mapcfg.MapCfg) (int, int) {
	t.Helper()
	for y := 0; y < cfg.Height; y++ {
		for x := 0; x < cfg.Width; x++ {
			if !cfg.Map.IsLand(x, y) {
				continue
			}
			for radius := 1; radius <= 3; radius++ {
				for dy := -radius; dy <= radius; dy++ {
					for dx := -radius; dx <= radius; dx++ {
						nx, ny := x+dx, y+dy
						if nx < 0 || ny < 0 || nx >= cfg.Width || ny >= cfg.Height {
							continue
						}
						if !cfg.Map.IsLand(nx, ny) {
							return x, y
						}
					}
				}
			}
		}
	}
	t.Fatal("no coastal land cell")
	return 0, 0
}

func findCell(t *testing.T, cfg *mapcfg.MapCfg, wantLand bool) (int, int) {
	t.Helper()
	for y := 0; y < cfg.Height; y++ {
		for x := 0; x < cfg.Width; x++ {
			if cfg.Map.IsLand(x, y) == wantLand {
				return x, y
			}
		}
	}
	t.Fatalf("no cell with wantLand=%v", wantLand)
	return 0, 0
}

func findSecondSeaCell(t *testing.T, cfg *mapcfg.MapCfg, firstX, firstY int) (int, int) {
	t.Helper()
	for y := 0; y < cfg.Height; y++ {
		for x := 0; x < cfg.Width; x++ {
			if x == firstX && y == firstY {
				continue
			}
			if !cfg.Map.IsLand(x, y) {
				return x, y
			}
		}
	}
	t.Fatal("no second sea cell")
	return 0, 0
}

func firstShipOfNation(t *testing.T, nation objUnit.Nation) *objUnit.BattleShip {
	t.Helper()
	names := make([]string, 0, len(objUnit.ShipMap))
	for name := range objUnit.ShipMap {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if objUnit.ShipMap[name].Nation == nation {
			return objUnit.ShipMap[name]
		}
	}
	t.Fatalf("no ship for nation %s", nation)
	return nil
}
