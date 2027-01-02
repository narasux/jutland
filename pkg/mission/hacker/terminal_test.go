package hacker

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/resources/font"
	"github.com/narasux/jutland/pkg/utils/colorx"
)

// TestTerminalFillHistoryWalksBackAndForward 验证上下键浏览历史时索引边界与输入内容。
// 场景：玩家在终端按 ↑ 回看命令、按 ↓ 前进；历史为空/索引为负时不能 panic 或残留旧输入。
// 预期：索引 1 取最近一条 "debug"，2 取 "clear"，超过长度夹到最旧 "help"；索引 <=0 清空输入。
// 覆盖：构造三条历史后依次设置 HistoryIndex，调用 fillHistory 并断言 Input.String()。
func TestTerminalFillHistoryWalksBackAndForward(t *testing.T) {
	terminal := &Terminal{History: []string{"help", "clear", "debug"}}

	terminal.HistoryIndex = 1
	terminal.fillHistory()
	require.Equal(t, "debug", terminal.Input.String())

	terminal.HistoryIndex = 2
	terminal.fillHistory()
	require.Equal(t, "clear", terminal.Input.String())

	terminal.HistoryIndex = 99
	terminal.fillHistory()
	require.Equal(t, "help", terminal.Input.String())

	terminal.HistoryIndex = -1
	terminal.fillHistory()
	require.Empty(t, terminal.Input.String())
}

// TestTerminalExecCommandHandlesLocalAndUnknownCommands 验证 clear/help/:set color/:set font/未知命令的分支。
// 场景：玩家输入 clear 清屏、help 查命令、:set color pink 改颜色、:set font italic 改字体，或输入拼错命令。
// 预期：clear 清空 Buffer；help 追加 "Commands:"；颜色/字体指针被替换；未知命令追加 command not found 与空行。
// 覆盖：零值 Terminal 上逐个调用 execCommand，检查 Buffer 文本、Color、Font 指针。
func TestTerminalExecCommandHandlesLocalAndUnknownCommands(t *testing.T) {
	ms := &state.MissionState{}
	terminal := &Terminal{Buffer: []Line{{Text: "old"}}}

	terminal.execCommand(ms, "clear")
	require.Empty(t, terminal.Buffer)

	terminal.execCommand(ms, "help")
	require.NotEmpty(t, terminal.Buffer)
	foundHelp := false
	for _, line := range terminal.Buffer {
		if line.Text == "Commands:" {
			foundHelp = true
			break
		}
	}
	require.True(t, foundHelp, "help should append command list")

	terminal.execCommand(ms, ":set color pink")
	require.Equal(t, colorx.Pink, terminal.Color)

	terminal.execCommand(ms, ":set font italic")
	require.Equal(t, font.JetbrainsMonoItalic, terminal.Font)

	terminal.execCommand(ms, "definitely-not-a-command")
	foundError := false
	for _, line := range terminal.Buffer {
		if line.Text == "command not found: definitely-not-a-command" {
			foundError = true
			break
		}
	}
	require.True(t, foundError, "unknown command should append an error line")
}

// TestTerminalNoLongerExecutesDebugCommands 验证调试指令已从终端移除，不会继续修改任务状态。
// 场景：调试开关迁到局内设置后，玩家仍可能在终端输入 debug、debug all、show hit boxes 或 dump mission state；
// 若保留旧分发，终端和设置页会出现两个入口，且终端命令可能在未保存时改写对局。
// 预期：四条输入都追加 command not found 与空行，DebugFlags 保持零值且不会导出文件。
// 覆盖：清空 Buffer 后逐条调用 execCommand，检查首行报错文本，最后断言 IsActive 为 false。
func TestTerminalNoLongerExecutesDebugCommands(t *testing.T) {
	ms := &state.MissionState{}
	terminal := &Terminal{}
	for _, cmd := range []string{"debug", "debug all", "show hit boxes", "dump mission state"} {
		terminal.Buffer = nil
		terminal.execCommand(ms, cmd)
		require.Len(t, terminal.Buffer, 2)
		require.Equal(t, "command not found: "+cmd, terminal.Buffer[0].Text)
		require.Empty(t, terminal.Buffer[1].Text)
	}
	require.False(t, ms.UI.DebugFlags.IsActive())
}

// TestTerminalLineStringAddsInputPrefix 验证输入行带 ">>> " 前缀，输出行保持原样。
// 场景：终端缓冲区用 Line.Type 区分玩家输入与命令输出；渲染/复制时依赖 String 加前缀。
// 预期：LineTypeInput → ">>> help"；LineTypeOutput → "plain"。
// 覆盖：两种 LineType 各构造一条 Line，直接比较 String 返回值。
func TestTerminalLineStringAddsInputPrefix(t *testing.T) {
	require.Equal(t, ">>> help", (&Line{Text: "help", Type: LineTypeInput}).String())
	require.Equal(t, "plain", (&Line{Text: "plain", Type: LineTypeOutput}).String())
}

// TestTerminalResizeKeepsTextInsideScreenSafeArea 验证终端按实际逻辑屏幕高度计算容量，缓冲行与当前输入行都不会越过底部安全区。
// 场景：16 寸屏常见逻辑高度 1080、1117，以及 600/720/900/1600/2160 下进入终端；正文从 TerminalTextY 开始，
// 每行高 FontSize+LineSpacing，末尾还要绘制当前输入行，旧公式会在这里溢出到终端边框或屏幕下沿。
// 预期：各高度下 ReservedLines 至少为 1，且 TerminalTextY + (ReservedLines+1)*行高 + terminalBottomPadding <= 屏幕高度。
// 覆盖：表驱动七种屏幕高度调用 Resize，按实际绘制行数与安全区公式断言容量上界。
func TestTerminalResizeKeepsTextInsideScreenSafeArea(t *testing.T) {
	term := &Terminal{FontSize: terminalFontSize, LineSpacing: terminalLineSpacing}
	for _, height := range []int{600, 720, 900, 1080, 1117, 1600, 2160} {
		term.Resize(height)
		lineHeight := term.FontSize + term.LineSpacing
		require.GreaterOrEqual(t, term.ReservedLines, 1, "height %d", height)
		textBottom := TerminalTextY +
			float64(term.ReservedLines+1)*lineHeight +
			terminalBottomPadding
		require.LessOrEqual(t, textBottom, float64(height), "height %d", height)
	}
}

// TestTerminalResizeTrimsOldestBufferLines 验证窗口高度变化时立即裁剪旧输出并保留最新行。
// 场景：终端先在 1600 高度下积累 60 行，随后窗口缩到 1080；若只更新 ReservedLines 不裁剪，下一帧绘制仍会溢出。
// 预期：Resize(1080) 后 Buffer 长度等于新容量，最后一行仍是 "latest"，首行不再是旧首行。
// 覆盖：构造 60 行缓冲、末行标记 "latest"，调用 Resize 后断言长度与新容量一致、首尾内容及截断方向。
func TestTerminalResizeTrimsOldestBufferLines(t *testing.T) {
	term := &Terminal{
		FontSize:      terminalFontSize,
		LineSpacing:   terminalLineSpacing,
		ReservedLines: 60,
		Buffer:        make([]Line, 60),
	}
	for i := range term.Buffer {
		term.Buffer[i].Text = fmt.Sprintf("line-%d", i)
	}
	term.Buffer[len(term.Buffer)-1].Text = "latest"

	term.Resize(1080)

	require.Less(t, term.ReservedLines, 60)
	require.Len(t, term.Buffer, term.ReservedLines)
	require.Equal(t, "latest", term.Buffer[len(term.Buffer)-1].Text)
	require.NotEqual(t, "line-0", term.Buffer[0].Text)
}

// TestTerminalEmptySubmitTrimsOverflow 验证连续空回车也会裁剪缓冲区，不会把当前输入行挤出屏幕。
// 场景：终端容量缩到 3 行且已有 3 行输出，玩家连续两次在空输入下按 Enter；旧实现只在非空命令分支裁剪。
// 预期：两次提交后 Buffer 仍为 3 行，旧首行被裁掉，末尾两行都是空输入提示，且空输入不写入 History。
// 覆盖：直接调用两次 submit（Enter 的提交逻辑），断言缓冲长度、截断后的内容与历史记录为空。
func TestTerminalEmptySubmitTrimsOverflow(t *testing.T) {
	term := &Terminal{
		ReservedLines: 3,
		Buffer: []Line{
			{Text: "a"},
			{Text: "b"},
			{Text: "c"},
		},
	}
	ms := &state.MissionState{}

	term.submit(ms)
	term.submit(ms)

	require.Len(t, term.Buffer, 3)
	require.Equal(t, "c", term.Buffer[0].Text)
	require.Equal(t, LineTypeInput, term.Buffer[1].Type)
	require.Equal(t, LineTypeInput, term.Buffer[2].Type)
	require.Empty(t, term.History)
}
