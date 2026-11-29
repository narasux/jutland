package game

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// readClipboard 读取系统剪贴板文本；没有可用的剪贴板工具时返回空串。
// 只在玩家点击粘贴图标或按 Ctrl/Cmd+V 时调用，避免在游戏循环里反复起进程。
func readClipboard() string {
	switch runtime.GOOS {
	case "darwin":
		return clipboardCommandOutput("pbpaste")
	case "windows":
		return clipboardCommandOutput("powershell", "-NoProfile", "-Command", "Get-Clipboard -Raw")
	default:
		// Wayland 优先，X11 退后备；两者都缺时返回空串，由玩家手动输入。
		if value := clipboardCommandOutput("wl-paste", "--no-newline"); value != "" {
			return value
		}
		return clipboardCommandOutput("xclip", "-selection", "clipboard", "-o")
	}
}

// clipboardCommandOutput 执行剪贴板命令并返回原始输出；失败、超时或未安装都视为空剪贴板。
func clipboardCommandOutput(name string, args ...string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return ""
	}
	return string(out)
}

// singleLineText 把剪贴板文本压成输入框可用的一行：去掉换行并裁掉首尾空白。
func singleLineText(value string) string {
	value = strings.ReplaceAll(value, "\r", "")
	value = strings.ReplaceAll(value, "\n", "")
	return strings.TrimSpace(value)
}
