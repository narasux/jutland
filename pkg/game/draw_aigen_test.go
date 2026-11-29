package game

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/metadata"
)

// TestDrawAIGenerateLaysOutControlsInsideScreen 验证生成界面在常见分辨率下热区完整且不出屏。
// 场景：全屏 1920×1080 与 1280×720 两种窗口，俄语等长标签会把控件列右推，布局容易挤出屏幕。
// 预期：所有热区都有正宽高、落在屏幕内，左右箭头/规模/输入/生成/返回按阅读顺序排列；
// 失败意味着按钮重叠或出屏，玩家点不到生成或返回。
// 覆盖：两种分辨率各绘制一次 ebiten 画布，遍历 AIGenerateUI 的 18 个固定热区与 3 个模型弹层项做边界与顺序断言。
func TestDrawAIGenerateLaysOutControlsInsideScreen(t *testing.T) {
	for _, size := range [][2]int{{1920, 1080}, {1280, 720}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			screen := ebiten.NewImage(size[0], size[1])
			states := &objStates{}
			state := newAIGenState()
			state.modelList = []string{"deepseek-chat", "deepseek-reasoner", "gpt-4o-mini"}
			state.modelListOpen = true
			NewDrawer().drawAIGenerate(screen, state, states)

			ui := states.AIGenerateUI
			require.NotNil(t, ui)
			width, height := float64(size[0]), float64(size[1])
			areas := map[string]clickableArea{
				"map-left":       ui.MapLeft,
				"map-right":      ui.MapRight,
				"ally-left":      ui.AllyLeft,
				"ally-right":     ui.AllyRight,
				"enemy-left":     ui.EnemyLeft,
				"enemy-right":    ui.EnemyRight,
				"scale-small":    ui.ScaleSmall,
				"scale-medium":   ui.ScaleMedium,
				"scale-large":    ui.ScaleLarge,
				"endpoint":       ui.EndpointInput,
				"endpoint-paste": ui.EndpointPaste,
				"key":            ui.KeyInput,
				"key-paste":      ui.KeyPaste,
				"model":          ui.ModelInput,
				"model-fetch":    ui.ModelFetch,
				"model-paste":    ui.ModelPaste,
				"native-input":   ui.NativeInput,
				"generate":       ui.Generate,
				"back":           ui.Back,
			}
			for name, area := range areas {
				require.Greater(t, area.W, 0.0, name)
				require.Greater(t, area.H, 0.0, name)
				require.GreaterOrEqual(t, area.X, 0.0, name)
				require.GreaterOrEqual(t, area.Y, 0.0, name)
				require.LessOrEqual(t, area.X+area.W, width, name)
				require.LessOrEqual(t, area.Y+area.H, height, name)
			}
			require.Less(t, ui.MapLeft.X+ui.MapLeft.W, ui.MapRight.X+1)
			require.Less(t, ui.ScaleSmall.X+ui.ScaleSmall.W, ui.ScaleMedium.X+1)
			require.Less(t, ui.ScaleMedium.X+ui.ScaleMedium.W, ui.ScaleLarge.X+1)
			// API 三行自上而下排列，粘贴图标紧跟输入框右侧。
			require.Less(t, ui.EndpointInput.Y+ui.EndpointInput.H, ui.KeyInput.Y+1)
			require.Less(t, ui.KeyInput.Y+ui.KeyInput.H, ui.ModelInput.Y+1)
			require.Less(t, ui.ModelInput.Y+ui.ModelInput.H, ui.NativeInput.Y+1)
			require.Less(t, ui.EndpointInput.X+ui.EndpointInput.W, ui.EndpointPaste.X+1)
			require.Less(t, ui.KeyInput.X+ui.KeyInput.W, ui.KeyPaste.X+1)
			require.Less(t, ui.ModelInput.X+ui.ModelInput.W, ui.ModelFetch.X+1)
			require.Less(t, ui.ModelFetch.X+ui.ModelFetch.W, ui.ModelPaste.X+1)
			require.Less(t, ui.NativeInput.X+ui.NativeInput.W, ui.Generate.X+1)
			require.Less(t, ui.Generate.X+ui.Generate.W, ui.Back.X+1)
			require.Greater(t, ui.PromptArea.W, 0.0)

			// 模型弹层展示 3 项，落在模型输入框下方且不越出屏幕。
			require.Len(t, ui.ModelItems, 3)
			for idx, item := range ui.ModelItems {
				require.GreaterOrEqual(t, item.Y, ui.ModelInput.Y+ui.ModelInput.H, idx)
				require.LessOrEqual(t, item.X+item.W, width, idx)
				require.LessOrEqual(t, item.Y+item.H, height, idx)
			}
		})
	}
}

// TestDrawMissionSelectShowsAIActions 验证选关页的下拉分类、卡片操作与居中主操作布局。
// 场景：分类收成下拉框后，1280×800 / 1024×768 下要保证「分类按钮 + 开始/返回 + 阵营」同一行不重叠，
// 下拉菜单向上弹出不压住主操作，AI 操作留在详情卡底部且提示不越界。
// 预期：开始/返回中点≈屏宽/2、间距 56；分类按钮在主操作左侧、菜单项在按钮上方；
// AI 操作在卡片内并高于主操作行；菜单关闭时菜单项热区为零，打开时四项都在屏幕内。
// 覆盖：1920×1080、1280×800、1024×768 三种画布 × 菜单开/关，检查热区边界、顺序与相交。
func TestDrawMissionSelectShowsAIActions(t *testing.T) {
	const name = "AI_TestDrawLayout"
	md := metadata.Get("PearlHarbor1941")
	md.Name = name
	md.Category = metadata.MissionCategoryAI
	md.DisplayName = "测试 AI 关"
	metadata.Register(md)
	t.Cleanup(func() { metadata.Unregister(name) })

	for _, size := range [][2]int{{1920, 1080}, {1280, 800}, {1024, 768}} {
		for _, menuOpen := range []bool{false, true} {
			t.Run(fmt.Sprintf("%dx%d_open_%v", size[0], size[1], menuOpen), func(t *testing.T) {
				screen := ebiten.NewImage(size[0], size[1])
				states := &objStates{MissionSelectCategoryOpen: menuOpen}
				aiGen := &aiGenState{notice: "已生成"}
				NewDrawer().drawMissionSelect(
					screen, name, metadata.MissionCategoryAI, faction.SideP1, states, aiGen,
				)
				ui := states.MissionSelectUI
				require.NotNil(t, ui)
				width, height := float64(size[0]), float64(size[1])
				areas := map[string]clickableArea{
					"category": ui.CategoryButton,
					"left":     ui.LeftArrow,
					"right":    ui.RightArrow,
					"generate": ui.GenerateButton,
					"save":     ui.SaveButton,
					"delete":   ui.DeleteButton,
					"start":    ui.StartButton,
					"back":     ui.BackButton,
					"side-p1":  ui.SideP1Button,
					"side-p2":  ui.SideP2Button,
				}
				for label, area := range areas {
					require.Greater(t, area.W, 0.0, label)
					require.Greater(t, area.H, 0.0, label)
					require.GreaterOrEqual(t, area.X, 0.0, label)
					require.GreaterOrEqual(t, area.Y, 0.0, label)
					require.LessOrEqual(t, area.X+area.W, width, label)
					require.LessOrEqual(t, area.Y+area.H, height, label)
				}

				// 主操作居中：开始右缘与返回左缘关于屏幕中线对称，中间间距 56。
				pairMid := (ui.StartButton.X + ui.StartButton.W + ui.BackButton.X) / 2
				require.InDelta(t, width/2, pairMid, 1.0)
				require.InDelta(t, 56.0, ui.BackButton.X-(ui.StartButton.X+ui.StartButton.W), 1.0)

				// 分类按钮在主操作左侧；AI 操作在卡片内（高于主操作行）。
				require.Less(t, ui.CategoryButton.X+ui.CategoryButton.W, ui.StartButton.X)
				require.Less(t, ui.GenerateButton.Y+ui.GenerateButton.H, ui.StartButton.Y)
				require.Less(t, ui.BackButton.X+ui.BackButton.W, ui.SideP1Button.X)

				if menuOpen {
					require.Len(t, ui.CategoryItems, len(missionCategoryOrder))
					prevRight := 0.0
					for idx, item := range ui.CategoryItems {
						require.Greater(t, item.W, 0.0, idx)
						// 横向菜单必须落在按钮上方的空档里，不能压到地图或主操作行。
						require.LessOrEqual(t, item.Y+item.H, ui.CategoryButton.Y-8, idx)
						require.GreaterOrEqual(t, item.Y, ui.CategoryButton.Y-52, idx)
						require.GreaterOrEqual(t, item.X, 0.0, idx)
						require.LessOrEqual(t, item.X+item.W, width, idx)
						if idx > 0 {
							require.Greater(t, item.X, prevRight, idx)
						}
						prevRight = item.X + item.W
					}
				} else {
					require.Empty(t, ui.CategoryItems)
				}

				// 同行相邻元素不能重叠。
				pairs := [][2]string{
					{"generate", "save"},
					{"save", "delete"},
					{"start", "back"},
					{"back", "side-p1"},
					{"side-p1", "side-p2"},
				}
				for _, pair := range pairs {
					requireNoOverlap(t, pair[0], areas[pair[0]], pair[1], areas[pair[1]])
				}
				requireNoOverlap(t, "left", ui.LeftArrow, "right", ui.RightArrow)
			})
		}
	}
}

func requireNoOverlap(t *testing.T, nameA string, a clickableArea, nameB string, b clickableArea) {
	t.Helper()
	overlap := a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
	require.Falsef(t, overlap, "%s(%v) overlaps %s(%v)", nameA, a, nameB, b)
}

// TestDrawAIGeneratePromptScrollsLongInput 验证长需求描述会计算滚动范围并暴露提示词框热区。
// 场景：玩家粘贴 20 行需求描述，1280×720 下提示词框只能显示少量行；没有滚动条就看不全。
// 预期：PromptMaxScroll > 0（内容超出可视区），PromptArea 覆盖整个输入框且不越出屏幕；
// 失败意味着滚轮无法定位到框内或无法翻到后面的行。像素级的滚动条外观只做手工截图验证。
// 覆盖：构造 20 行 prompt、promptScroll=0 的 state，绘制一次后断言 maxScroll 与热区边界。
func TestDrawAIGeneratePromptScrollsLongInput(t *testing.T) {
	screen := ebiten.NewImage(1280, 720)
	states := &objStates{}
	state := newAIGenState()
	state.prompt = strings.Repeat("这一行是较长的关卡需求描述。\n", 20)
	state.promptScroll = 0
	NewDrawer().drawAIGenerate(screen, state, states)

	ui := states.AIGenerateUI
	require.NotNil(t, ui)
	require.Greater(t, ui.PromptMaxScroll, 0)
	require.Greater(t, ui.PromptArea.W, 0.0)
	require.GreaterOrEqual(t, ui.PromptArea.X, 0.0)
	require.GreaterOrEqual(t, ui.PromptArea.Y, 0.0)
	require.LessOrEqual(t, ui.PromptArea.X+ui.PromptArea.W, 1280.0)
	require.LessOrEqual(t, ui.PromptArea.Y+ui.PromptArea.H, 720.0)
}
