package hacker

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/samber/lo"

	"github.com/narasux/jutland/pkg/mission/hacker/cheat"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/resources/font"
	"github.com/narasux/jutland/pkg/utils/colorx"
	"github.com/narasux/jutland/pkg/utils/layout"
)

const (
	// 终端字体大小
	terminalFontSize = 24
	// 终端行间距
	terminalLineSpacing = 6
	// TerminalTextX 终端正文起始横坐标
	TerminalTextX = 150.0
	// TerminalTextY 终端正文起始纵坐标
	TerminalTextY = 170.0
	// terminalBottomPadding 正文底部到屏幕下沿的安全距离，避免压到终端边框
	terminalBottomPadding = 64.0
	// 输入行前缀
	inputPrefix = ">>> "
)

type LineType int

const (
	LineTypeOutput LineType = iota
	LineTypeInput
)

// Line 缓冲区行
type Line struct {
	Text string
	Type LineType
}

// String ...
func (l *Line) String() string {
	return lo.Ternary(l.Type == LineTypeInput, inputPrefix, "") + l.Text
}

// Terminal 作弊器终端
type Terminal struct {
	// 缓冲区最大行数（不含当前输入行）
	ReservedLines int
	// 行间距
	LineSpacing float64
	// 字体大小
	FontSize float64
	// 字体
	Font *text.GoTextFaceSource
	// 颜色
	Color color.Color
	// 用户输入历史记录
	History []string
	// 历史命令索引
	HistoryIndex int
	// 缓冲区
	Buffer []Line
	// 当前输入内容
	Input strings.Builder
}

// NewTerminal 新建终端
func NewTerminal() *Terminal {
	misLayout := layout.NewScreenLayout()

	terminal := &Terminal{
		LineSpacing: terminalLineSpacing,
		FontSize:    terminalFontSize,
		Font:        font.JetbrainsMono,
		Color:       colorx.Gold,
		Buffer:      []Line{{Text: "Welcome to use Jutland terminal! Type `help` to get started."}},
	}
	terminal.Resize(misLayout.Height)
	return terminal
}

// CurInputString ...
func (t *Terminal) CurInputString() string {
	cursor := lo.Ternary(time.Now().Unix()&1 == 0, "_", "")
	return inputPrefix + t.Input.String() + cursor
}

// Update ...
func (t *Terminal) Update(misState *state.MissionState) {
	keys := inpututil.AppendJustPressedKeys(nil)
	if len(keys) == 0 {
		return
	}
	for _, k := range keys {
		switch k {
		case ebiten.KeyEnter:
			t.submit(misState)
		case ebiten.KeyBackspace:
			if t.Input.Len() > 0 {
				str := t.Input.String()
				str = str[0 : len(str)-1]
				t.Input.Reset()
				t.Input.WriteString(str)
			}
		case ebiten.KeyDelete:
			t.Input.Reset()
		case ebiten.KeyArrowUp:
			t.HistoryIndex++
			t.fillHistory()
		case ebiten.KeyArrowDown:
			t.HistoryIndex--
			t.fillHistory()
		default:
			if ebiten.IsKeyPressed(ebiten.KeyShift) {
				t.Input.WriteString(keyWithShiftCharMap[k])
			} else {
				t.Input.WriteString(keyCharMap[k])
			}
		}
	}
	return
}

// submit 提交当前输入；空回车也会追加输入行并裁剪缓冲区，避免连续空行溢出屏幕。
func (t *Terminal) submit(misState *state.MissionState) {
	cmd := t.Input.String()
	// 填充缓冲区
	t.Buffer = append(t.Buffer, Line{Text: cmd, Type: LineTypeInput})
	// 如果命令不为空，则执行 & 记录历史
	if cmd != "" {
		t.History = append(t.History, cmd)
		// 执行命令
		t.execCommand(misState, cmd)
		// 重置输入行
		t.Input.Reset()
		t.HistoryIndex = 0
	}
	t.trimBuffer()
}

// Resize 根据实际逻辑屏幕高度重算缓冲区容量；缓冲行与当前输入行都须落在正文安全区内。
func (t *Terminal) Resize(height int) {
	lineHeight := t.FontSize + t.LineSpacing
	if lineHeight <= 0 {
		t.ReservedLines = 1
	} else {
		usableHeight := float64(height) - TerminalTextY - terminalBottomPadding - lineHeight
		t.ReservedLines = max(int(usableHeight/lineHeight), 1)
	}
	t.trimBuffer()
}

// trimBuffer 只保留最新的 ReservedLines 行，保证旧输出不会把当前输入行挤出屏幕。
func (t *Terminal) trimBuffer() {
	if t.ReservedLines > 0 && len(t.Buffer) > t.ReservedLines {
		t.Buffer = t.Buffer[len(t.Buffer)-t.ReservedLines:]
	}
}

// 填充历史记录
func (t *Terminal) fillHistory() {
	t.Input.Reset()
	historyLength := len(t.History)

	if t.HistoryIndex <= 0 || historyLength == 0 {
		t.HistoryIndex = 0
		return
	}
	t.HistoryIndex = min(t.HistoryIndex, historyLength)
	t.Input.WriteString(t.History[historyLength-t.HistoryIndex])
}

// 执行命令
func (t *Terminal) execCommand(misState *state.MissionState, cmd string) {
	switch cmd {
	case ":q", ":wq", "exit", "quit":
		misState.Core.MissionStatus = state.MissionRunning
		fallthrough
	case "clear":
		t.Buffer = t.Buffer[:0]
	case "help":
		t.showHelpText()
	default:
		// TODO 适当封装，提供前缀匹配的方法，不要直接 HasPrefix
		if strings.HasPrefix(cmd, ":set color") {
			// 修改终端颜色
			t.setColorByCmd(cmd)
		} else if strings.HasPrefix(cmd, ":set font") {
			// 修改终端字体
			t.setFontByCmd(cmd)
		} else {
			match := false
			for _, c := range cheat.Cheats {
				if c.Match(cmd) {
					t.Buffer = append(t.Buffer, Line{Text: c.Exec(misState), Type: LineTypeOutput})
					match = true
					break
				}
			}
			// 无效的命令
			if !match {
				t.Buffer = append(t.Buffer, Line{Text: fmt.Sprintf("command not found: %s", cmd)})
			}
			// 添加空行
			t.Buffer = append(t.Buffer, Line{Text: ""})
		}
	}
}

// 输出终端提示
func (t *Terminal) showHelpText() {
	tips := []string{
		"clear  -->  clear terminal buffer",
		":set font <type>  -->  change terminal font, suggestion: [regular, italic]",
		":set color <name>  -->  change terminal color, suggestion: [gold, cyan, yellow, skyblue, pink, silver]",
		":q | :wq | quit | exit  -->  exit terminal",
	}

	t.Buffer = append(t.Buffer, Line{Text: ""}, Line{Text: "Commands:"})
	for _, line := range tips {
		t.Buffer = append(t.Buffer, Line{Text: fmt.Sprintf("• %s", line)})
	}

	t.Buffer = append(t.Buffer, Line{Text: ""}, Line{Text: "Game Cheats:"})
	for _, c := range cheat.Cheats {
		t.Buffer = append(t.Buffer, Line{Text: fmt.Sprintf("• %s  -->  %s", c.String(), c.Desc())})
	}
	t.Buffer = append(t.Buffer, Line{Text: ""})
}

// 修改终端字体颜色
func (t *Terminal) setColorByCmd(cmd string) {
	clrName := strings.ReplaceAll(cmd, ":set color", "")

	if clr := colorx.GetColorByName(clrName); clr != nil {
		t.Color = clr
	} else {
		t.Buffer = append(t.Buffer, Line{Text: fmt.Sprintf("color not found: %s", clrName)})
	}
}

// 修改终端字体
func (t *Terminal) setFontByCmd(cmd string) {
	fontType := strings.ToLower(
		strings.Trim(strings.ReplaceAll(cmd, ":set font", ""), " "),
	)

	switch fontType {
	case "regular":
		t.Font = font.JetbrainsMono
	case "italic":
		t.Font = font.JetbrainsMonoItalic
	default:
		t.Font = font.JetbrainsMono
	}
}
