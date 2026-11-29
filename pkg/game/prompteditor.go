package game

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// createPromptFile 把提示词写入新的临时文件，返回文件路径。
func createPromptFile(initial string) (string, error) {
	file, err := os.CreateTemp("", "jutland-prompt-*.txt")
	if err != nil {
		return "", err
	}
	path := file.Name()
	if _, err = file.WriteString(initial); err != nil {
		_ = file.Close()
		_ = os.Remove(path)
		return "", err
	}
	if err = file.Close(); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

// launchPromptEditor 用系统文本编辑器打开指定文件；不阻塞主循环。
func launchPromptEditor(path string) error {
	cmd := promptEditorCommand(path)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%s: %w", cmd.Path, err)
	}
	// 编辑器进程退出时回收资源。
	go func() { _ = cmd.Wait() }()
	return nil
}

func promptEditorCommand(path string) *exec.Cmd {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", "-e", path)
	case "windows":
		return exec.Command("notepad", path)
	default:
		if editor := strings.Fields(os.Getenv("EDITOR")); len(editor) > 0 {
			return exec.Command(editor[0], append(editor[1:], path)...)
		}
		return exec.Command("xdg-open", path)
	}
}
