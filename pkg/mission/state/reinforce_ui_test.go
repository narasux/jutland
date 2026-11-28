package state

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/utils/layout"
)

const reinforceUIRectTolerance = 1e-9

// TestCalcReinforceUILayoutKeepsHelpRowsInsideCard 验证各分辨率下控制状态按钮不越出卡片。
// 场景：全屏任务在 1080p/1440p/900p 与 720p 窗口下进入增援点界面，按钮行既要可点击，
// 也不能画到控制台面板之外；高度不足时只保留排在前面的关键操作。
// 预期：1920×1080 与 2560×1440 为 6 行，1440×900 保留 5 行可点击操作，1280×720 行数减少但 ≥2；
// 每行都在 HelpCard 内、按顺序不重叠，键帽在行内，说明文字起点在最后一个键帽右侧。
// 覆盖：4 组屏幕尺寸调用 CalcReinforceUILayout，逐行比对矩形边界、行间距与 LabelX。
func TestCalcReinforceUILayoutKeepsHelpRowsInsideCard(t *testing.T) {
	tests := []struct {
		name      string
		screen    layout.ScreenLayout
		wantRows  int
		exactRows bool
	}{
		{
			name:      "1080p",
			screen:    layout.ScreenLayout{Width: 1920, Height: 1080},
			wantRows:  6,
			exactRows: true,
		},
		{
			name:      "1440p",
			screen:    layout.ScreenLayout{Width: 2560, Height: 1440},
			wantRows:  6,
			exactRows: true,
		},
		{
			name:      "900p",
			screen:    layout.ScreenLayout{Width: 1440, Height: 900},
			wantRows:  5,
			exactRows: true,
		},
		{
			name:     "720p",
			screen:   layout.ScreenLayout{Width: 1280, Height: 720},
			wantRows: 2,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ui := CalcReinforceUILayout(tt.screen)

			require.Positive(t, ui.HelpCard.W)
			require.Positive(t, ui.HelpCard.H)
			if tt.exactRows {
				require.Len(t, ui.HelpRows, tt.wantRows)
			} else {
				require.GreaterOrEqual(t, len(ui.HelpRows), tt.wantRows)
			}
			require.Less(t, ui.HelpFundsLabelY, ui.HelpFundsValueY)
			require.Less(t, ui.HelpFundsValueY, ui.HelpDividerY)

			cardRight := ui.HelpCard.X + ui.HelpCard.W
			cardBottom := ui.HelpCard.Y + ui.HelpCard.H
			previousBottom := ui.HelpDividerY
			for idx, row := range ui.HelpRows {
				require.GreaterOrEqual(t, row.Rect.X+reinforceUIRectTolerance, ui.HelpCard.X)
				require.LessOrEqual(t, row.Rect.X+row.Rect.W, cardRight+reinforceUIRectTolerance)
				require.GreaterOrEqual(t, row.Rect.Y+reinforceUIRectTolerance, previousBottom)
				require.LessOrEqual(t, row.Rect.Y+row.Rect.H, cardBottom+reinforceUIRectTolerance)
				require.Greater(t, row.Rect.H, 0.0)
				require.NotEmpty(t, row.Label)
				previousBottom = row.Rect.Y + row.Rect.H

				require.NotEmpty(t, row.Keys)
				for _, key := range row.Keys {
					require.NotEmpty(t, key.Label)
					require.GreaterOrEqual(t, key.Rect.X+reinforceUIRectTolerance, row.Rect.X)
					require.LessOrEqual(t, key.Rect.X+key.Rect.W, row.Rect.X+row.Rect.W+reinforceUIRectTolerance)
					require.GreaterOrEqual(t, key.Rect.Y+reinforceUIRectTolerance, row.Rect.Y)
					require.LessOrEqual(t, key.Rect.Y+key.Rect.H, row.Rect.Y+row.Rect.H+reinforceUIRectTolerance)
					require.GreaterOrEqual(t, key.Hit.Y+reinforceUIRectTolerance, row.Rect.Y)
					require.LessOrEqual(t, key.Hit.Y+key.Hit.H, row.Rect.Y+row.Rect.H+reinforceUIRectTolerance)
				}
				lastKey := row.Keys[len(row.Keys)-1]
				require.GreaterOrEqual(t, row.LabelX, lastKey.Rect.X+lastKey.Rect.W)
				require.LessOrEqual(t, row.LabelX, cardRight)
				require.Positive(t, row.FontSize)

				if idx == 0 {
					require.GreaterOrEqual(t, row.Rect.Y, ui.HelpDividerY)
				}
			}
		})
	}
}

// TestReinforceHelpActionAtMapsRowsAndKeys 验证控制状态面板的点击命中与显示动作一致。
// 场景：玩家用鼠标点击 ↑/↓、←/→ 键帽，或点击 Enter/退格/Esc 整行按钮；点击箭头行说明文字、
// 「左键」地图提示行和面板外空白不应误触发。
// 预期：两个方向键帽分别返回 PointUp/PointDown、ShipLeft/ShipRight；三个单键行任意位置返回
// Summon/Cancel/Close；箭头行说明区、地图提示行与面板外返回 false。
// 覆盖：1920×1080 布局下取每个键帽中心和单键行右侧空白，逐项断言 HelpActionAt 结果。
func TestReinforceHelpActionAtMapsRowsAndKeys(t *testing.T) {
	ui := CalcReinforceUILayout(layout.ScreenLayout{Width: 1920, Height: 1080})
	require.Len(t, ui.HelpRows, 6)

	pointRow, shipRow := ui.HelpRows[0], ui.HelpRows[1]
	require.Equal(t, ReinforceHelpActionPointUp, actionAtRectCenter(ui, pointRow.Keys[0].Rect))
	require.Equal(t, ReinforceHelpActionPointDown, actionAtRectCenter(ui, pointRow.Keys[1].Rect))
	require.Equal(t, ReinforceHelpActionShipLeft, actionAtRectCenter(ui, shipRow.Keys[0].Rect))
	require.Equal(t, ReinforceHelpActionShipRight, actionAtRectCenter(ui, shipRow.Keys[1].Rect))

	// 单键行整行可点击：点说明文字一侧也应触发。
	for idx, want := range []ReinforceHelpAction{
		ReinforceHelpActionSummon,
		ReinforceHelpActionCancel,
		ReinforceHelpActionClose,
	} {
		row := ui.HelpRows[idx+2]
		x := int(row.Rect.X + row.Rect.W - 4)
		y := int(row.Rect.Y + row.Rect.H/2)
		action, ok := ui.HelpActionAt(x, y)
		require.True(t, ok)
		require.Equal(t, want, action)
	}

	// 箭头行的说明文字只做提示，不应把点击当成某个方向。
	labelX := int(pointRow.Rect.X + pointRow.Rect.W - 4)
	labelY := int(pointRow.Rect.Y + pointRow.Rect.H/2)
	_, ok := ui.HelpActionAt(labelX, labelY)
	require.False(t, ok)

	// 地图提示行没有绑定动作。
	rally := ui.HelpRows[5]
	action, ok := ui.HelpActionAt(int(rally.Rect.X+rally.Rect.W/2), int(rally.Rect.Y+rally.Rect.H/2))
	require.False(t, ok)
	require.Equal(t, ReinforceHelpActionNone, action)

	_, ok = ui.HelpActionAt(0, 0)
	require.False(t, ok)
}

func actionAtRectCenter(ui ReinforceUILayout, rect ReinforceRect) ReinforceHelpAction {
	action, _ := ui.HelpActionAt(
		int(rect.X+rect.W/2),
		int(rect.Y+rect.H/2),
	)
	return action
}
