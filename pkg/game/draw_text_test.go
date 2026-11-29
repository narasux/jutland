package game

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/resources/font"
)

// TestCenteredButtonTextYCentersEveryLanguage 验证任务选择按钮文字按实际字体 metrics 垂直居中。
// 场景：按钮高度 40px、字号 22px，五种语言各自使用楷体/粉圆/JetBrains/Golos/Zen Kaku；
// 旧版固定写 button.Y+10，在 Noto Serif TC 等高 ascent 字体下文字会整体偏下。
// 预期：line box 中心等于 buttonY+buttonH/2（误差 1e-9），失败说明又退回固定像素偏移。
// 覆盖：遍历 SupportedLanguages，SetLanguage 后用 ForText 实际字体算 ascent/descent 并断言中心。
func TestCenteredButtonTextYCentersEveryLanguage(t *testing.T) {
	previousLanguage := i18n.CurrentLanguage()
	t.Cleanup(func() { i18n.SetLanguage(string(previousLanguage)) })

	const (
		buttonY  = 100.0
		buttonH  = 40.0
		fontSize = 22.0
	)
	for _, lang := range i18n.SupportedLanguages() {
		i18n.SetLanguage(string(lang))
		label := i18n.Text(i18n.MsgMissionStart)
		source := font.LocalizedUI(font.Hang)
		face := &text.GoTextFace{Source: font.ForText(label, source), Size: fontSize}
		metrics := face.Metrics()
		got := centeredButtonTextY(label, buttonY, buttonH, fontSize, source)
		require.InDelta(t, buttonY+buttonH/2, got+(metrics.HAscent+metrics.HDescent)/2, 1e-9, string(lang))
	}
}

// TestWrapTextSplitsExplicitNewlines 验证显式换行不会被当成同一行绘制。
// 场景：多行输入框读回来的文本可能含 \n 或 \r\n；底层文本绘制不处理换行符，
// 直接传多行字符串会出现回车回到行首、文字重叠。
// 预期：\r\n 与 \n 都被拆成独立行，空行保留；失败意味着多行提示词又会叠在一起。
// 覆盖：混合换行、连续空行两种输入，断言返回切片的元素与顺序。
func TestWrapTextSplitsExplicitNewlines(t *testing.T) {
	lines := wrapText("第一行\r\n第二行\n\n第四行", 1000, 18)
	require.Equal(t, []string{"第一行", "第二行", "", "第四行"}, lines)
}
