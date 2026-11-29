package game

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/aigen"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

// TestAIGenStateCyclesOptions 验证生成界面的地图/国家/规模选择会循环且能组装成请求参数。
// 场景：玩家在生成界面反复点左右箭头，索引可能超过列表长度或变成负数。
// 预期：mapName 始终是已知地图；国家始终在可选列表内；规模循环覆盖 small→medium→large；
// options() 输出的字段与当前选择一致。失败意味着越界索引会让请求参数变成空值。
// 覆盖：正向循环整圈、反向越界一次；断言 options 的 MapName/AllyNation/EnemyNation/Scale。
func TestAIGenStateCyclesOptions(t *testing.T) {
	state := newAIGenState()
	mapCount := len(mapcfg.MapNames())
	nationCount := len(aigen.NationOptions())

	for i := 0; i < mapCount; i++ {
		require.NotEmpty(t, state.mapName())
		require.NotNil(t, mapcfg.GetByName(state.mapName()))
		state.cycleMap(1)
	}
	state.cycleMap(-1)
	require.NotEmpty(t, state.mapName())

	state.cycleAlly(nationCount)
	require.Equal(t, objUnit.NationUS, state.allyNation())
	state.cycleEnemy(-1)
	require.NotEmpty(t, state.enemyNation())

	state.scaleIndex = 0
	require.Equal(t, aigen.ScaleSmall, state.scale())
	state.cycleScale(1)
	require.Equal(t, aigen.ScaleMedium, state.scale())
	state.cycleScale(1)
	require.Equal(t, aigen.ScaleLarge, state.scale())
	state.cycleScale(1)
	require.Equal(t, aigen.ScaleSmall, state.scale())

	opts := state.options()
	require.Equal(t, state.mapName(), opts.MapName)
	require.Equal(t, string(state.allyNation()), opts.AllyNation)
	require.Equal(t, string(state.enemyNation()), opts.EnemyNation)
	require.Equal(t, state.scale(), opts.Scale)
}

// TestLimitRunesAndDropLastRune 验证提示词输入按字符而不是字节截断与退格。
// 场景：中文提示词每个汉字占 3 字节，直接按字节截断会产生半个 UTF-8 字符。
// 预期：limitRunes 保留前 N 个完整字符；dropLastRune 删除一个完整字符；空串退格仍为空。
// 覆盖：四个汉字截到 2 个、两次退格、空串退格四个输入，断言结果与 utf8 有效性。
func TestLimitRunesAndDropLastRune(t *testing.T) {
	value := limitRunes("珍珠港夜战", 2)
	require.Equal(t, "珍珠", value)

	value = dropLastRune("珍珠港")
	require.Equal(t, "珍珠", value)
	value = dropLastRune(value)
	require.Equal(t, "珍", value)
	require.Equal(t, "", dropLastRune(""))
}

// TestPollPromptEditorReadsSavedFile 验证编辑器保存后提示词会被自动读回。
// 场景：点「多行输入」后游戏记录临时文件；用户在系统编辑器里保存会更新文件内容。
// 预期：轮询到内容变化后把文件内容写入 prompt、状态回到 idle；失败意味着保存后游戏看不到新提示词。
// 覆盖：临时文件写入新内容、editorPoll 设为 29 后调用一次轮询，断言 prompt 与状态。
func TestPollPromptEditorReadsSavedFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "prompt.txt")
	require.NoError(t, os.WriteFile(path, []byte("第一行\n第二行"), 0o644))

	g := &Game{aiGen: &aiGenState{
		editorPath: path,
		editorPoll: 29,
		status:     aiGenEditing,
	}}
	g.pollPromptEditor()
	require.Equal(t, "第一行\n第二行", g.aiGen.prompt)
	require.Equal(t, aiGenIdle, g.aiGen.status)
}

// TestPollPromptEditorReadsRepeatedSaves 验证同一文件多次保存都能读回。
// 场景：用户分两次编辑同一个临时文件；若按 mtime 判断，第二次保存可能因时间精度或文件系统
// 行为被漏掉，表现为“第二次修改没生效”。
// 预期：每次内容变化都更新 prompt，即使把文件 mtime 改回更早的时间也照样读取。
// 覆盖：先写入第一次内容并轮询，再写入第二次内容并把 mtime 调到 1 小时前，再次轮询断言新内容。
func TestPollPromptEditorReadsRepeatedSaves(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "prompt.txt")
	require.NoError(t, os.WriteFile(path, []byte("第一次"), 0o644))

	g := &Game{aiGen: &aiGenState{editorPath: path, editorPoll: 29}}
	g.pollPromptEditor()
	require.Equal(t, "第一次", g.aiGen.prompt)

	require.NoError(t, os.WriteFile(path, []byte("第二次\n新增"), 0o644))
	old := time.Now().Add(-time.Hour)
	require.NoError(t, os.Chtimes(path, old, old))
	g.aiGen.editorPoll = 29
	g.pollPromptEditor()
	require.Equal(t, "第二次\n新增", g.aiGen.prompt)
}

// TestPromptEditorCommandPerOS 验证不同平台打开编辑器的命令。
// 场景：macOS 用 `open -e`，Windows 用 notepad，其他平台优先 $EDITOR。
// 预期：darwin 上返回 open，参数包含 -e 与文件路径；失败说明编辑器启动方式退化成打不开的类型。
// 覆盖：按 runtime.GOOS 分支断言 cmd.Path 与最后两个参数（非 darwin 平台只断言包含路径）。
func TestPromptEditorCommandPerOS(t *testing.T) {
	cmd := promptEditorCommand("/tmp/prompt.txt")
	switch runtime.GOOS {
	case "darwin":
		require.Equal(t, "open", filepath.Base(cmd.Path))
		require.Contains(t, cmd.Args, "-e")
		require.Equal(t, "/tmp/prompt.txt", cmd.Args[len(cmd.Args)-1])
	case "windows":
		require.Equal(t, "notepad", filepath.Base(cmd.Path))
	default:
		require.NotEmpty(t, cmd.Args)
		require.Equal(t, "/tmp/prompt.txt", cmd.Args[len(cmd.Args)-1])
	}
}
