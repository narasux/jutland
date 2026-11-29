package game

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/mission/aigen"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/resources/font"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
	"github.com/narasux/jutland/pkg/utils/layout"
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

// TestAIGenAPIFieldsDefaultAndEdit 验证 API 输入框的默认值、环境变量与编辑行为。
// 场景：启动时环境变量里有 DEEPSEEK_API_KEY；玩家在端点/Key/模型输入框里追加、退格、粘贴后再次进入生成页。
// 预期：默认预填官方端点与 deepseek-chat，Key 取环境变量；编辑只作用于聚焦字段并按字符截断；
// 粘贴把多行剪贴板压成单行并替换字段；同一份 state 复用时保留玩家改过的值。失败意味着自定义配置会被重置。
// 覆盖：t.Setenv 设置/清空 Key 各构造一次 state，再对三个字段做追加、退格、粘贴与读取断言。
func TestAIGenAPIFieldsDefaultAndEdit(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "env-key")
	state := newAIGenState()
	require.Equal(t, aigen.DefaultEndpoint, state.apiEndpoint)
	require.Equal(t, aigen.DefaultModel, state.apiModel)
	require.Equal(t, "env-key", state.apiKey)
	require.Equal(t, aiFocusNone, state.focusField)

	state.focusField = aiFocusKey
	state.appendAPIInput("-suffix")
	require.Equal(t, "env-key-suffix", state.apiKey)
	state.dropAPIInput()
	require.Equal(t, "env-key-suffi", state.apiKey)

	state.pasteAPIField(aiFocusEndpoint, " https://proxy.example/v1/chat/completions\n")
	require.Equal(t, "https://proxy.example/v1/chat/completions", state.apiEndpoint)
	require.Equal(t, aiFocusEndpoint, state.focusField)
	require.Equal(t, "env-key-suffi", state.apiFieldText(aiFocusKey))

	// 状态挂在 Game.aiGen 上复用：再次进页面不能把玩家填的值重置回默认。
	require.Equal(t, "https://proxy.example/v1/chat/completions", state.apiFieldText(aiFocusEndpoint))
	require.Equal(t, aigen.DefaultModel, state.apiFieldText(aiFocusModel))

	t.Setenv("DEEPSEEK_API_KEY", "")
	require.Equal(t, "", newAIGenState().apiKey)
}

// TestAIGenAPIPasteAndMaskHelpers 验证密钥遮罩、剪贴板单行化与单行截断。
// 场景：Key 失焦时用 ASCII 星号遮住并只显示末尾 4 位；剪贴板内容常带换行与首尾空白；端点/模型可能比输入框宽。
// 预期：maskSecret 对短 Key 全遮、长 Key 保留末 4 位；singleLineText 去换行与首尾空白；
// fitSingleLine 对超宽文本从左侧截断并以 ... 开头，宽度不超过限制。
// 覆盖：四个长度不同的 Key、带 CRLF 的 URL、200 字符长串，分别断言字符串与宽度。
func TestAIGenAPIPasteAndMaskHelpers(t *testing.T) {
	require.Equal(t, "****", maskSecret("abcd"))
	require.Equal(t, strings.Repeat("*", 9)+"7890", maskSecret("sk-1234567890"))
	require.Equal(t, "https://x/v1", singleLineText(" https://x/v1\r\n"))

	face := font.LocalizedUI(font.Kai)
	require.Equal(t, "short", fitSingleLine("short", 1000, 18, face))
	fitted := fitSingleLine(strings.Repeat("a", 200), 120, 18, face)
	require.True(t, strings.HasPrefix(fitted, "..."))
	require.True(t, strings.HasSuffix(fitted, "a"))
	require.LessOrEqual(t, layout.CalcTextWidth(fitted, 18, face), 120.0)
}

// TestStartAIGenerationRequiresEndpointAndKey 验证缺端点或 Key 时给出对应提示且不发起请求。
// 场景：玩家清空端点或 API Key 就点生成；必须在本地拦截，不能起 goroutine。
// 预期：状态变为 aiGenFailed，message 为对应 i18n 文案，resultCh 保持 nil。
// 覆盖：两次构造只缺端点/只缺 Key 的 Game，调用 startAIGeneration 后断言状态、文案与 resultCh。
func TestStartAIGenerationRequiresEndpointAndKey(t *testing.T) {
	g := &Game{aiGen: &aiGenState{apiKey: "k", apiModel: aigen.DefaultModel}}
	g.startAIGeneration()
	require.Equal(t, aiGenFailed, g.aiGen.status)
	require.Equal(t, i18n.Text(i18n.MsgAINeedEndpoint), g.aiGen.message)
	require.Nil(t, g.aiGen.resultCh)

	g = &Game{aiGen: &aiGenState{
		apiEndpoint: aigen.DefaultEndpoint, apiKey: "  ", apiModel: aigen.DefaultModel,
	}}
	g.startAIGeneration()
	require.Equal(t, aiGenFailed, g.aiGen.status)
	require.Equal(t, i18n.Text(i18n.MsgAINeedKey), g.aiGen.message)
	require.Nil(t, g.aiGen.resultCh)
}

// TestApplyModelFetchOpensListAndReportsErrors 验证拉取模型的结果如何反映到界面状态。
// 场景：服务端返回模型列表时打开弹层；返回 401 或空列表时不能打开空弹层。
// 预期：成功时 modelList 赋值、modelListOpen=true、状态回 idle；失败时弹层关闭、状态 failed 且 message 带原因。
// 覆盖：三次直接调用 applyModelFetch（成功/错误/空列表），断言列表内容、弹层开关与状态文案。
func TestApplyModelFetchOpensListAndReportsErrors(t *testing.T) {
	g := &Game{aiGen: &aiGenState{}}
	g.applyModelFetch(modelFetchResult{models: []string{"deepseek-chat", "deepseek-reasoner"}})
	require.True(t, g.aiGen.modelListOpen)
	require.Equal(t, []string{"deepseek-chat", "deepseek-reasoner"}, g.aiGen.modelList)
	require.Equal(t, aiGenIdle, g.aiGen.status)

	g.applyModelFetch(modelFetchResult{err: errors.New("ai HTTP 401: invalid key")})
	require.False(t, g.aiGen.modelListOpen)
	require.Equal(t, aiGenFailed, g.aiGen.status)
	require.Contains(t, g.aiGen.message, "401")

	g = &Game{aiGen: &aiGenState{}}
	g.applyModelFetch(modelFetchResult{})
	require.False(t, g.aiGen.modelListOpen)
	require.Equal(t, aiGenFailed, g.aiGen.status)
	require.Equal(t, i18n.Text(i18n.MsgAIModelsEmpty), g.aiGen.message)
}

// TestStartModelFetchRequiresEndpointAndKey 验证缺端点或 Key 时拉取模型在本地被拦截。
// 场景：玩家没填 Key 或清空了端点就点拉取模型图标。
// 预期：不进入 fetching 状态、没有结果通道，status=failed 并给出对应提示。
// 覆盖：两次构造只缺 Key/只缺端点 的 Game，调用 startModelFetch 后断言状态与通道。
func TestStartModelFetchRequiresEndpointAndKey(t *testing.T) {
	g := &Game{aiGen: &aiGenState{apiEndpoint: aigen.DefaultEndpoint}}
	g.startModelFetch()
	require.False(t, g.aiGen.modelFetching)
	require.Nil(t, g.aiGen.modelFetchCh)
	require.Equal(t, aiGenFailed, g.aiGen.status)
	require.Equal(t, i18n.Text(i18n.MsgAINeedKey), g.aiGen.message)

	g = &Game{aiGen: &aiGenState{apiKey: "k"}}
	g.startModelFetch()
	require.False(t, g.aiGen.modelFetching)
	require.Equal(t, i18n.Text(i18n.MsgAINeedEndpoint), g.aiGen.message)
}

// TestScrollAIGenPromptMovesAndClamps 验证提示词框滚轮的步进、边界与“跟随底部”状态。
// 场景：需求描述有 10 行可滚动内容；玩家在框内向上翻、翻到顶、再向下翻到接近底部。
// 预期：向上每格减 3 行到 0 为止；向下每格加 3 行；到达底部回到 -1（跟随内容）；不可滚动时为 -1。
// 覆盖：直接调用 scrollAIGenPrompt 覆盖 6 次滚轮事件与 maxScroll=0 的兜底分支。
func TestScrollAIGenPromptMovesAndClamps(t *testing.T) {
	g := &Game{aiGen: &aiGenState{promptScroll: -1}}

	g.scrollAIGenPrompt(1, 10)
	require.Equal(t, 7, g.aiGen.promptScroll)
	g.scrollAIGenPrompt(1, 10)
	require.Equal(t, 4, g.aiGen.promptScroll)
	g.scrollAIGenPrompt(1, 10)
	require.Equal(t, 1, g.aiGen.promptScroll)
	g.scrollAIGenPrompt(1, 10)
	require.Equal(t, 0, g.aiGen.promptScroll)

	g.scrollAIGenPrompt(-1, 10)
	require.Equal(t, 3, g.aiGen.promptScroll)
	g.aiGen.promptScroll = 8
	g.scrollAIGenPrompt(-1, 10)
	require.Equal(t, -1, g.aiGen.promptScroll)

	g.aiGen.promptScroll = 5
	g.scrollAIGenPrompt(1, 0)
	require.Equal(t, -1, g.aiGen.promptScroll)
}
