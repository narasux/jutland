package sim

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestParseGitStatusPreservesFirstPath 验证 git status 首行的前导空格不会吞掉文件名的第一个字符。
// 场景：工作区首个修改是 " M .gitignore"；若先 TrimSpace 整段输出，会解析成 "gitignore"。
// 预期：状态为 M，路径为 .gitignore；第二行 ?? cmd/ 也保留。
// 覆盖：直接调用 parseGitStatus，输入带前导空格的两行，断言数量、状态与路径。
func TestParseGitStatusPreservesFirstPath(t *testing.T) {
	files, count := parseGitStatus(" M .gitignore\n?? cmd/\n", 20)
	if count != 2 {
		t.Fatalf("count = %d, want 2", count)
	}
	if len(files) != 2 {
		t.Fatalf("files = %+v, want 2", files)
	}
	if files[0].Status != "M" || files[0].Path != ".gitignore" {
		t.Fatalf("first = %+v, want M .gitignore", files[0])
	}
	if files[1].Status != "??" || files[1].Path != "cmd/" {
		t.Fatalf("second = %+v", files[1])
	}
}

// TestParseGitStatusTruncatesList 验证脏文件只保留前 limit 个，但总数仍完整。
// 场景：25 个未提交文件，报告只展示前 2 个，需知道还有 23 个。
// 预期：files 长度 2，count=25，DirtyTruncated 由上层按 count>len(files) 计算。
// 覆盖：构造 25 行 ?? 路径，调用 parseGitStatus(status, 2)。
func TestParseGitStatusTruncatesList(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 25; i++ {
		b.WriteString("?? file")
		b.WriteByte(byte('a' + i))
		b.WriteByte('\n')
	}
	files, count := parseGitStatus(b.String(), 2)
	if count != 25 {
		t.Fatalf("count = %d, want 25", count)
	}
	if len(files) != 2 {
		t.Fatalf("len(files) = %d, want 2", len(files))
	}
}

// TestGitCommandsIgnoreInheritedGitEnv 验证显式指定目录的 git 调用不受外层 GIT_DIR 等变量影响。
// 场景：pre-commit 钩子会导出 GIT_DIR/GIT_WORK_TREE/GIT_INDEX_FILE；旧实现里 runGit 与
// CollectGitInfo 直接继承环境，git -C <临时目录> 会被 GIT_DIR 覆盖，git init 曾把真实仓库
// 重新初始化为 bare=true（本次“工作树不可用”的根因），CollectGitInfo 也会读到错误的仓库。
// 预期：把三个变量指向 outer 仓库后，runGit 在 target 临时目录建仓提交成功，CollectGitInfo(target)
// 返回 target 的 HEAD 且 Available=true；outer 的 HEAD 不变、core.bare 不为 true、status 仍可执行。
// 覆盖：先建 outer 并记录 HEAD，再 t.Setenv 三个变量模拟钩子环境，对 target 执行 init/config/add/commit，
// 断言 target HEAD 与 CollectGitInfo 一致、outer HEAD 与 core.bare 未变；t.Setenv 在测试结束自动恢复环境。
func TestGitCommandsIgnoreInheritedGitEnv(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	outer := t.TempDir()
	runGit(t, outer, "init")
	runGit(t, outer, "config", "user.email", "outer@example.com")
	runGit(t, outer, "config", "user.name", "outer")
	if err := os.WriteFile(filepath.Join(outer, "outer.txt"), []byte("outer"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, outer, "add", "outer.txt")
	runGit(t, outer, "commit", "-m", "outer")
	outerHead := strings.TrimSpace(runGit(t, outer, "rev-parse", "HEAD"))

	target := t.TempDir()
	// 模拟 pre-commit 钩子环境：这些变量指向 outer 仓库，旧实现会让 target 的 git 命令打到 outer。
	t.Setenv("GIT_DIR", filepath.Join(outer, ".git"))
	t.Setenv("GIT_WORK_TREE", outer)
	t.Setenv("GIT_INDEX_FILE", filepath.Join(outer, ".git", "index"))

	runGit(t, target, "init")
	runGit(t, target, "config", "user.email", "target@example.com")
	runGit(t, target, "config", "user.name", "target")
	if err := os.WriteFile(filepath.Join(target, "target.txt"), []byte("target"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, target, "add", "target.txt")
	runGit(t, target, "commit", "-m", "target")
	targetHead := strings.TrimSpace(runGit(t, target, "rev-parse", "HEAD"))
	if targetHead == outerHead {
		t.Fatalf("target HEAD = outer HEAD = %s, target commit did not land in target repo", targetHead)
	}

	info := CollectGitInfo(target)
	if !info.Available || info.Commit != targetHead {
		t.Fatalf("CollectGitInfo(target) = %+v, want commit %s", info, targetHead)
	}

	if got := strings.TrimSpace(runGit(t, outer, "rev-parse", "HEAD")); got != outerHead {
		t.Fatalf("outer HEAD = %s, want unchanged %s", got, outerHead)
	}
	if bare := strings.TrimSpace(runGit(t, outer, "config", "--get", "core.bare")); bare == "true" {
		t.Fatal("outer repo was reinitialized as bare")
	}
	runGit(t, outer, "status", "--short")
}

// TestCollectGitInfoCleanAndDirty 验证在真实临时 git 仓库中能识别 clean/dirty 与 worktree hash。
// 场景：git init + 提交一个文件；首次 clean，修改后 dirty；同一提交下 dirty hash 稳定。
// 预期：clean 时 Available/Commit 非空、Dirty=false、WorktreeHash=clean；
// 修改后 Dirty=true、DirtyCount=1、WorktreeHash 非 clean 且两次采集一致。
// 覆盖：跳过无 git 环境；exec git 建仓提交，CollectGitInfo 两次比较。
func TestCollectGitInfoCleanAndDirty(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir := t.TempDir()
	runGit(t, dir, "init")
	runGit(t, dir, "config", "user.email", "test@example.com")
	runGit(t, dir, "config", "user.name", "test")
	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("one"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "add", "file.txt")
	runGit(t, dir, "commit", "-m", "initial")

	clean := CollectGitInfo(dir)
	if !clean.Available || clean.Commit == "" {
		t.Fatalf("clean info = %+v", clean)
	}
	if clean.Dirty {
		t.Fatalf("clean.Dirty = true, files=%+v", clean.DirtyFiles)
	}
	if clean.WorktreeHash != "clean" {
		t.Fatalf("clean.WorktreeHash = %q", clean.WorktreeHash)
	}

	if err := os.WriteFile(filepath.Join(dir, "file.txt"), []byte("two"), 0o644); err != nil {
		t.Fatal(err)
	}
	dirty := CollectGitInfo(dir)
	if !dirty.Dirty || dirty.DirtyCount != 1 {
		t.Fatalf("dirty info = %+v", dirty)
	}
	if dirty.WorktreeHash == "clean" {
		t.Fatal("dirty.WorktreeHash should not be clean")
	}
	again := CollectGitInfo(dir)
	if again.WorktreeHash != dirty.WorktreeHash {
		t.Fatalf("worktree hash unstable: %q vs %q", dirty.WorktreeHash, again.WorktreeHash)
	}
}

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	// 与生产代码一致：剔除 git 钩子导出的仓库定位变量，防止 -C 被 GIT_DIR 覆盖。
	cmd.Env = gitEnv()
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}
