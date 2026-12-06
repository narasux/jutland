package drawer

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestAITakeoverBadgeClearsFPSLine 验证 AI 托管徽标不压住左上角的版本/FPS 行。
// 场景：pkg/game 在 (0,0) 用 Ebiten 点阵字体（字格 6×16，即高 16px）画 "VER x FPS y"，
// 且该行最后绘制；托管徽标若仍从 y=12 开始，边框会压进 FPS 文字。
// 预期：aiTakeoverBadgeY（当前 22.0）≥ 16px 行高 + 6px 余量；失败意味着徽标又贴回 FPS 行。
// 覆盖：直接断言徽标 Y 常量与 FPS 行高/余量的关系，不依赖 Ebiten 窗口。
func TestAITakeoverBadgeClearsFPSLine(t *testing.T) {
	const fpsLineHeight = 16.0
	const gap = 6.0
	require.GreaterOrEqual(t, aiTakeoverBadgeY, fpsLineHeight+gap)
}
