package drawer

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/mission/tutorial"
)

// TestDrawTutorialStatesDoNotPanic 验证教学卡在普通、卡关提示、自动观察、单步完成和章节完成状态都能绘制。
// 场景：1280x720 与 1920x1080 两种逻辑分辨率下，输入带键帽的普通步骤、带独立提示行的卡关状态、
// 带“无需操作”标识的观察步骤、成功反馈和带下一关的章节完成卡。
// 预期：每种组合调用 DrawTutorial 都不 panic；本测试只验证不 panic，不验证像素/颜色/文字位置，
// 因为测试进程不能启动 Ebiten 游戏循环读取屏幕像素，排版由无头布局测试覆盖，实际观感需人工看屏。
// 覆盖：两种分辨率 × 五种 View 状态，包含新增的 Hint 行、观察标识、绿色完成态和完成卡按钮分支。
func TestDrawTutorialStatesDoNotPanic(t *testing.T) {
	views := []struct {
		name string
		view tutorial.View
	}{
		{
			name: "instruction",
			view: tutorial.View{
				Visible: true, StepIndex: 2, StepCount: 8, Title: "让舰队移动",
				Body: "在海上右键点击一个位置，选中的舰船会驶向那里。",
				Hint: tutorial.Hint{Actions: []tutorial.ActionID{tutorial.ActionMove}},
				Mode: tutorial.ModeGuided, AllowSkip: true,
			},
		},
		{
			name: "stuck hint",
			view: tutorial.View{
				Visible: true, StepIndex: 3, StepCount: 6, Title: "战舰也带侦察机",
				Body: "战列舰也带水上侦察机。框选战列舰，按住 Shift 右键点海面派出一架。",
				Hint: tutorial.Hint{Actions: []tutorial.ActionID{tutorial.ActionScout}},
				Mode: tutorial.ModeGuided, AllowSkip: true,
				StuckHint: "先选中带水上侦察机的战列舰，再按住 Shift 右键海面。",
			},
		},
		{
			name: "observe",
			view: tutorial.View{
				Visible: true, StepIndex: 2, StepCount: 6, Title: "反潜深弹",
				Body: "观察：驱逐舰的声呐会点亮敌方潜艇，深水炸弹进入射程后会自动投放并命中。",
				Mode: tutorial.ModeGuided, AllowSkip: true, Observe: true,
			},
		},
		{
			name: "step done",
			view: tutorial.View{
				Visible: true, StepIndex: 2, StepCount: 6, Title: "反潜深弹",
				Body: "观察完成：反潜深弹",
				Mode: tutorial.ModeGuided, Observe: true, Succeeded: true,
			},
		},
		{
			name: "chapter finished",
			view: tutorial.View{
				Visible: true, Finished: true, HasNext: true, Succeeded: true,
				StepIndex: 6, StepCount: 6, Title: "本章完成",
				Body: "你已完成本章全部 6 个步骤。点击「下一关」继续，或返回教学列表。",
				Mode: tutorial.ModeInfo,
			},
		},
	}
	for _, size := range []struct {
		width  int
		height int
	}{{width: 1280, height: 720}, {width: 1920, height: 1080}} {
		for _, tc := range views {
			ms := &state.MissionState{}
			ms.Core.MissionStatus = state.MissionRunning
			ms.View.Layout.Width, ms.View.Layout.Height = size.width, size.height
			screen := ebiten.NewImage(size.width, size.height)
			(&Drawer{}).DrawTutorial(screen, ms, tc.view)
		}
	}
}
