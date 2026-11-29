package game

import (
	"context"
	"log"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/mission/aigen"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/metadata"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

const (
	// aiPromptMaxRunes 限制提示词长度，避免把整篇文档塞进请求。
	aiPromptMaxRunes = 1000
	// aiEndpointMaxRunes / aiKeyMaxRunes / aiModelMaxRunes 限制三个 API 输入框的长度。
	aiEndpointMaxRunes = 512
	aiKeyMaxRunes      = 512
	aiModelMaxRunes    = 128
	// aiGenerateTimeout 是单次生成的上下文超时（含一次重试）。
	aiGenerateTimeout = 5 * time.Minute
	// aiModelListRows 是模型弹层一屏显示的行数，超出的用滚轮滚动。
	aiModelListRows = 8
	// aiModelListTimeout 是拉取模型列表的超时。
	aiModelListTimeout = 20 * time.Second
)

type aiGenStatus int

const (
	aiGenIdle aiGenStatus = iota
	aiGenGenerating
	// aiGenEditing 表示已在系统文本编辑器中打开提示词，等待用户保存。
	aiGenEditing
	aiGenFailed
)

type aiGenResult struct {
	result aigen.Result
	err    error
}

// modelFetchResult 是拉取模型列表的异步结果。
type modelFetchResult struct {
	models []string
	err    error
}

// aiGenFocus 标识当前正在编辑的 API 输入框；零值表示没有输入框获得焦点。
type aiGenFocus int

const (
	aiFocusNone aiGenFocus = iota
	aiFocusEndpoint
	aiFocusKey
	aiFocusModel
)

// aiGenState 是 AI 生成界面的全部状态；生成/对话框都在 goroutine 里执行，这里只保存句柄。
type aiGenState struct {
	mapIndex   int
	allyIndex  int
	enemyIndex int
	scaleIndex int

	// apiEndpoint / apiKey / apiModel 是本次运行内的 OpenAI 兼容端点配置。
	// 只保存在内存：不写 game_settings.json5，重新进生成页也不覆盖玩家改过的值。
	apiEndpoint string
	apiKey      string
	apiModel    string
	// focusField 是当前获得键盘焦点的 API 输入框；未聚焦时按键继续编辑提示词。
	focusField aiGenFocus

	// modelList / modelListOpen / modelListTop 是最近一次拉取的模型列表与弹层状态，只存在内存。
	modelList     []string
	modelListOpen bool
	modelListTop  int
	// modelListRows 是当前弹层实际显示的行数，由绘制按可用高度算出，滚轮用它限制滚动范围。
	modelListRows int
	// promptScroll 是提示词框顶部显示的行号；-1 表示跟随内容底部（新输入自动可见）。
	promptScroll int
	// modelFetching 表示正在请求 /models；modelFetchCh 回传结果，modelFetchCancel 用于退出页面时取消。
	modelFetching    bool
	modelFetchCh     chan modelFetchResult
	modelFetchCancel context.CancelFunc

	prompt string
	status aiGenStatus
	// message 是生成中/失败状态下展示的说明文本。
	message string
	frame   int

	resultCh chan aiGenResult
	cancel   context.CancelFunc

	// editorPath 是当前提示词临时文件；保存后由 Update 轮询读取。
	editorPath string
	editorPoll int
	// promptDirty 表示玩家在游戏输入框里改过提示词，生成前不要被编辑器旧内容覆盖。
	promptDirty bool

	// pending 保存本次运行生成、尚未写入磁盘的关卡。
	pending map[string]aigen.Result
	// saved 记录已经在 missions_ai.json5 里的关卡。
	saved map[string]bool
	// confirmDelete 是需要二次确认删除的关卡名。
	confirmDelete string

	notice        string
	noticeIsError bool

	// 从选关页进入时记录原位置，返回时恢复。
	returnCategory metadata.MissionCategory
	returnMission  string
}

func newAIGenState() *aiGenState {
	maps := mapcfg.MapNames()
	mapIndex := 0
	for idx, name := range maps {
		if name == "pearl_harbor" {
			mapIndex = idx
			break
		}
	}
	nations := aigen.NationOptions()
	allyIndex, enemyIndex := 0, 0
	for idx, nation := range nations {
		if nation == objUnit.NationUS {
			allyIndex = idx
		}
		if nation == objUnit.NationJP {
			enemyIndex = idx
		}
	}
	scales := aigen.ScaleOptions()
	scaleIndex := 0
	for idx, scale := range scales {
		if scale == aigen.ScaleMedium {
			scaleIndex = idx
		}
	}
	return &aiGenState{
		mapIndex: mapIndex, allyIndex: allyIndex, enemyIndex: enemyIndex, scaleIndex: scaleIndex,
		apiEndpoint:  aigen.DefaultEndpoint,
		apiKey:       strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY")),
		apiModel:     aigen.DefaultModel,
		promptScroll: -1,
		pending:      map[string]aigen.Result{},
		saved:        map[string]bool{},
	}
}

func (s *aiGenState) mapName() string {
	names := mapcfg.MapNames()
	if len(names) == 0 {
		return ""
	}
	return names[(s.mapIndex%len(names)+len(names))%len(names)]
}

func (s *aiGenState) allyNation() objUnit.Nation {
	nations := aigen.NationOptions()
	return nations[(s.allyIndex%len(nations)+len(nations))%len(nations)]
}

func (s *aiGenState) enemyNation() objUnit.Nation {
	nations := aigen.NationOptions()
	return nations[(s.enemyIndex%len(nations)+len(nations))%len(nations)]
}

func (s *aiGenState) scale() aigen.Scale {
	scales := aigen.ScaleOptions()
	return scales[(s.scaleIndex%len(scales)+len(scales))%len(scales)]
}

func (s *aiGenState) cycleMap(delta int) {
	s.mapIndex += delta
}

func (s *aiGenState) cycleAlly(delta int) {
	s.allyIndex += delta
}

func (s *aiGenState) cycleEnemy(delta int) {
	s.enemyIndex += delta
}

func (s *aiGenState) cycleScale(delta int) {
	s.scaleIndex += delta
}

func (s *aiGenState) options() aigen.Options {
	return aigen.Options{
		MapName:     s.mapName(),
		AllyNation:  string(s.allyNation()),
		EnemyNation: string(s.enemyNation()),
		Scale:       s.scale(),
		Prompt:      strings.TrimSpace(s.prompt),
		API: aigen.APIConfig{
			Endpoint: s.apiEndpoint, APIKey: s.apiKey, Model: s.apiModel,
		},
	}
}

// apiField 返回输入框绑定的字段与长度上限；aiFocusNone 返回 nil。
func (s *aiGenState) apiField(field aiGenFocus) (*string, int) {
	switch field {
	case aiFocusEndpoint:
		return &s.apiEndpoint, aiEndpointMaxRunes
	case aiFocusKey:
		return &s.apiKey, aiKeyMaxRunes
	case aiFocusModel:
		return &s.apiModel, aiModelMaxRunes
	default:
		return nil, 0
	}
}

// apiFieldText 返回输入框当前文本，供绘制使用。
func (s *aiGenState) apiFieldText(field aiGenFocus) string {
	value, _ := s.apiField(field)
	if value == nil {
		return ""
	}
	return *value
}

// appendAPIInput 把键入字符追加到当前聚焦的输入框，并按字符数截断。
func (s *aiGenState) appendAPIInput(text string) {
	value, limit := s.apiField(s.focusField)
	if value == nil {
		return
	}
	*value = limitRunes(*value+text, limit)
}

// dropAPIInput 删除当前聚焦输入框的最后一个字符。
func (s *aiGenState) dropAPIInput() {
	value, _ := s.apiField(s.focusField)
	if value == nil {
		return
	}
	*value = dropLastRune(*value)
}

// pasteAPIField 用剪贴板内容替换指定输入框，并把焦点移过去方便核对。
func (s *aiGenState) pasteAPIField(field aiGenFocus, text string) {
	value, limit := s.apiField(field)
	if value == nil {
		return
	}
	*value = limitRunes(singleLineText(text), limit)
	s.focusField = field
}

// startModelFetch 拉取当前端点支持的模型列表；并发时忽略重复点击。
func (g *Game) startModelFetch() {
	if g.aiGen.modelFetching || g.aiGen.status == aiGenGenerating {
		return
	}
	if strings.TrimSpace(g.aiGen.apiEndpoint) == "" {
		g.aiGen.status = aiGenFailed
		g.aiGen.message = i18n.Text(i18n.MsgAINeedEndpoint)
		return
	}
	if strings.TrimSpace(g.aiGen.apiKey) == "" {
		g.aiGen.status = aiGenFailed
		g.aiGen.message = i18n.Text(i18n.MsgAINeedKey)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), aiModelListTimeout)
	g.aiGen.modelFetchCancel = cancel
	g.aiGen.modelFetching = true
	g.aiGen.modelListOpen = false
	ch := make(chan modelFetchResult, 1)
	g.aiGen.modelFetchCh = ch
	api := aigen.APIConfig{Endpoint: g.aiGen.apiEndpoint, APIKey: g.aiGen.apiKey}
	go func() {
		models, err := aigen.ListModels(ctx, api)
		ch <- modelFetchResult{models: models, err: err}
	}()
}

// pollAIGenModels 收取模型列表结果；失败时在状态行提示，成功时打开弹层。
func (g *Game) pollAIGenModels() {
	if g.aiGen.modelFetchCh == nil {
		return
	}
	select {
	case res := <-g.aiGen.modelFetchCh:
		if g.aiGen.modelFetchCancel != nil {
			g.aiGen.modelFetchCancel()
			g.aiGen.modelFetchCancel = nil
		}
		g.aiGen.modelFetchCh = nil
		g.aiGen.modelFetching = false
		g.applyModelFetch(res)
	default:
	}
}

// applyModelFetch 处理拉取结果：成功后打开列表，失败或空列表写入状态行。
func (g *Game) applyModelFetch(res modelFetchResult) {
	if res.err != nil {
		g.aiGen.modelListOpen = false
		g.aiGen.status = aiGenFailed
		g.aiGen.message = i18n.Format(i18n.MsgAIModelsFailed, map[string]any{"Error": res.err.Error()})
		return
	}
	if len(res.models) == 0 {
		g.aiGen.modelListOpen = false
		g.aiGen.status = aiGenFailed
		g.aiGen.message = i18n.Text(i18n.MsgAIModelsEmpty)
		return
	}
	g.aiGen.modelList = res.models
	g.aiGen.modelListTop = 0
	g.aiGen.modelListOpen = true
	g.aiGen.status = aiGenIdle
	g.aiGen.message = ""
}

// handleAIGenModelListClick 处理模型弹层与拉取按钮；返回 true 表示点击已被消费。
func (g *Game) handleAIGenModelListClick(ui *aiGenerateUI) bool {
	if g.aiGen.modelListOpen {
		for idx, area := range ui.ModelItems {
			if !isHoverArea(area) {
				continue
			}
			index := g.aiGen.modelListTop + idx
			if index >= 0 && index < len(g.aiGen.modelList) {
				g.aiGen.apiModel = g.aiGen.modelList[index]
				g.aiGen.focusField = aiFocusModel
			}
			g.aiGen.modelListOpen = false
			return true
		}
	}
	if isHoverArea(ui.ModelFetch) {
		if g.aiGen.modelListOpen {
			g.aiGen.modelListOpen = false
			return true
		}
		g.startModelFetch()
		return true
	}
	// 点模型输入框时先收起弹层，再交给输入框聚焦逻辑处理。
	if g.aiGen.modelListOpen && isHoverArea(ui.ModelInput) {
		g.aiGen.modelListOpen = false
		return false
	}
	if g.aiGen.modelListOpen {
		// 弹层打开时点其它位置只关闭弹层，避免误触下面的按钮。
		g.aiGen.modelListOpen = false
		return true
	}
	return false
}

// openAIGenerate 从选关页进入生成界面，并记住返回位置。
func (g *Game) openAIGenerate() {
	if g.aiGen == nil {
		g.aiGen = newAIGenState()
	}
	g.aiGen.returnCategory = g.curMissionCategory
	g.aiGen.returnMission = g.curMission
	g.aiGen.confirmDelete = ""
	g.aiGen.status = aiGenIdle
	g.aiGen.message = ""
	if g.objStates != nil {
		g.objStates.MissionSelectCategoryOpen = false
	}
	g.mode = GameModeAIGenerate
}

// closeAIGenerate 退出生成界面；正在生成的请求会被取消。
func (g *Game) closeAIGenerate() {
	if g.aiGen == nil {
		g.mode = GameModeMissionSelect
		return
	}
	if g.aiGen.cancel != nil {
		g.aiGen.cancel()
		g.aiGen.cancel = nil
	}
	if g.aiGen.modelFetchCancel != nil {
		g.aiGen.modelFetchCancel()
		g.aiGen.modelFetchCancel = nil
	}
	g.aiGen.modelFetchCh = nil
	g.aiGen.modelFetching = false
	g.aiGen.modelListOpen = false
	g.aiGen.status = aiGenIdle
	g.aiGen.resultCh = nil
	g.aiGen.confirmDelete = ""
	// 清理提示词临时文件；编辑器里未保存的内容会丢失，这是预期行为。
	if g.aiGen.editorPath != "" {
		_ = os.Remove(g.aiGen.editorPath)
		g.aiGen.editorPath = ""
	}
	g.aiGen.promptDirty = false
	g.mode = GameModeMissionSelect
	category := g.aiGen.returnCategory
	if len(metadata.AvailableMissions(category)) == 0 {
		category = metadata.MissionCategoryClassic
	}
	if g.aiGen.returnMission != "" && metadata.Get(g.aiGen.returnMission).Name != "" {
		g.curMissionCategory = category
		g.curMission = g.aiGen.returnMission
		g.normalizeMissionPlayerSide()
		return
	}
	g.selectMissionCategory(category)
}

// handleAIGenerate 处理生成界面的输入与异步结果。
func (g *Game) handleAIGenerate() error {
	if g.aiGen == nil {
		g.aiGen = newAIGenState()
	}
	g.aiGen.frame++
	g.pollAIGenResult()
	g.pollAIGenModels()
	g.pollPromptEditor()
	g.handleAIGenInput()
	return nil
}

func (g *Game) pollAIGenResult() {
	if g.aiGen.resultCh == nil {
		return
	}
	select {
	case res := <-g.aiGen.resultCh:
		g.aiGen.resultCh = nil
		if g.aiGen.cancel != nil {
			g.aiGen.cancel()
			g.aiGen.cancel = nil
		}
		if res.err != nil {
			g.aiGen.status = aiGenFailed
			g.aiGen.message = i18n.Format(i18n.MsgAIFailed, map[string]any{"Error": res.err.Error()})
			return
		}
		// 冒烟验证必须在主线程执行（会读取 ebiten.Monitor）；阻塞约几百毫秒可接受。
		if err := aigen.Smoke(res.result.Metadata, faction.SideP1); err != nil {
			g.aiGen.status = aiGenFailed
			g.aiGen.message = i18n.Format(i18n.MsgAIFailed, map[string]any{"Error": err.Error()})
			return
		}
		metadata.Register(res.result.Metadata)
		g.aiGen.pending[res.result.Mission] = res.result
		g.aiGen.status = aiGenIdle
		g.aiGen.message = ""
		g.curMission = res.result.Mission
		g.curMissionCategory = metadata.MissionCategoryAI
		g.curMissionPlayerSide = faction.SideP1
		g.aiGen.notice = i18n.Text(i18n.MsgAIDone)
		g.aiGen.noticeIsError = false
		if len(res.result.Fixes) > 0 {
			// 修复数量只对开发调试有用，写到日志里，不打扰玩家。
			log.Printf(
				"[INFO] AI mission %q generated with %d auto-fixes",
				res.result.Mission, len(res.result.Fixes),
			)
		}
		g.mode = GameModeMissionSelect
	default:
	}
}

func (g *Game) handleAIGenInput() {
	ui := g.objStates.AIGenerateUI
	if ui == nil {
		return
	}
	if isMouseButtonLeftJustPressed() {
		if g.handleAIGenModelListClick(ui) {
			return
		}
		if g.handleAIGenAPIClick(ui) {
			return
		}
		g.aiGen.focusField = aiFocusNone
		switch {
		case isHoverArea(ui.MapLeft):
			g.aiGen.cycleMap(-1)
		case isHoverArea(ui.MapRight):
			g.aiGen.cycleMap(1)
		case isHoverArea(ui.AllyLeft):
			g.aiGen.cycleAlly(-1)
		case isHoverArea(ui.AllyRight):
			g.aiGen.cycleAlly(1)
		case isHoverArea(ui.EnemyLeft):
			g.aiGen.cycleEnemy(-1)
		case isHoverArea(ui.EnemyRight):
			g.aiGen.cycleEnemy(1)
		case isHoverArea(ui.ScaleSmall):
			g.aiGen.scaleIndex = 0
		case isHoverArea(ui.ScaleMedium):
			g.aiGen.scaleIndex = 1
		case isHoverArea(ui.ScaleLarge):
			g.aiGen.scaleIndex = 2
		case isHoverArea(ui.NativeInput):
			g.openPromptInEditor()
		case isHoverArea(ui.Generate):
			g.startAIGeneration()
		case isHoverArea(ui.Back):
			g.closeAIGenerate()
		}
	}
	if g.aiGen.modelListOpen {
		visible := g.aiGen.modelListRows
		if visible <= 0 {
			visible = aiModelListRows
		}
		if _, wheelY := ebiten.Wheel(); wheelY > 0 {
			g.aiGen.modelListTop = max(0, g.aiGen.modelListTop-1)
		} else if wheelY < 0 {
			maxTop := max(0, len(g.aiGen.modelList)-visible)
			g.aiGen.modelListTop = min(maxTop, g.aiGen.modelListTop+1)
		}
	} else if ui.PromptMaxScroll > 0 && isHoverArea(ui.PromptArea) {
		if _, wheelY := ebiten.Wheel(); wheelY != 0 {
			g.scrollAIGenPrompt(wheelY, ui.PromptMaxScroll)
		}
	}
	if g.aiGen.status == aiGenGenerating {
		return
	}
	if g.aiGen.focusField != aiFocusNone {
		g.handleAIGenAPIKeyboard()
		return
	}
	if chars := ebiten.AppendInputChars(nil); len(chars) > 0 {
		printable := make([]rune, 0, len(chars))
		for _, chr := range chars {
			if chr >= 0x20 && chr != 0x7f {
				printable = append(printable, chr)
			}
		}
		if len(printable) > 0 {
			g.aiGen.prompt = limitRunes(g.aiGen.prompt+string(printable), aiPromptMaxRunes)
			g.aiGen.promptDirty = true
			g.aiGen.promptScroll = -1
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyBackspace) {
		g.aiGen.prompt = dropLastRune(g.aiGen.prompt)
		g.aiGen.promptDirty = true
		g.aiGen.promptScroll = -1
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
		g.startAIGeneration()
	}
}

// handleAIGenAPIClick 处理三个 API 输入框与粘贴图标；返回 true 表示点击已被消费。
// 点击其它区域由调用方清除焦点，避免键盘输入同时落到输入框和提示词上。
func (g *Game) handleAIGenAPIClick(ui *aiGenerateUI) bool {
	switch {
	case isHoverArea(ui.EndpointInput):
		g.aiGen.focusField = aiFocusEndpoint
	case isHoverArea(ui.EndpointPaste):
		g.aiGen.pasteAPIField(aiFocusEndpoint, readClipboard())
	case isHoverArea(ui.KeyInput):
		g.aiGen.focusField = aiFocusKey
	case isHoverArea(ui.KeyPaste):
		g.aiGen.pasteAPIField(aiFocusKey, readClipboard())
	case isHoverArea(ui.ModelInput):
		g.aiGen.focusField = aiFocusModel
	case isHoverArea(ui.ModelPaste):
		g.aiGen.pasteAPIField(aiFocusModel, readClipboard())
	default:
		return false
	}
	return true
}

// handleAIGenAPIKeyboard 把按键送进聚焦的 API 输入框；Enter 只退出编辑，不会误触发生成。
func (g *Game) handleAIGenAPIKeyboard() {
	if chars := ebiten.AppendInputChars(nil); len(chars) > 0 {
		printable := make([]rune, 0, len(chars))
		for _, chr := range chars {
			if chr >= 0x20 && chr != 0x7f {
				printable = append(printable, chr)
			}
		}
		if len(printable) > 0 {
			g.aiGen.appendAPIInput(string(printable))
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyBackspace) {
		g.aiGen.dropAPIInput()
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyV) &&
		(ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)) {
		g.aiGen.pasteAPIField(g.aiGen.focusField, readClipboard())
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
		g.aiGen.focusField = aiFocusNone
	}
}

// scrollAIGenPrompt 按滚轮方向滚动提示词框；滚到底部时恢复“跟随内容”的 -1 状态。
func (g *Game) scrollAIGenPrompt(wheelY float64, maxScroll int) {
	if maxScroll <= 0 {
		g.aiGen.promptScroll = -1
		return
	}
	scroll := g.aiGen.promptScroll
	if scroll < 0 {
		scroll = maxScroll
	}
	const promptWheelLines = 3
	if wheelY > 0 {
		scroll -= promptWheelLines
	} else {
		scroll += promptWheelLines
	}
	scroll = min(max(scroll, 0), maxScroll)
	if scroll >= maxScroll {
		g.aiGen.promptScroll = -1
		return
	}
	g.aiGen.promptScroll = scroll
}

func (g *Game) startAIGeneration() {
	if g.aiGen.status == aiGenGenerating {
		return
	}
	// 用户可能刚保存就点生成，这里同步一次编辑器内容，不依赖 0.5s 轮询。
	if text, ok := readPromptFile(g.aiGen.editorPath); ok && !g.aiGen.promptDirty {
		g.aiGen.prompt = text
		g.aiGen.promptScroll = -1
		if g.aiGen.status == aiGenEditing {
			g.aiGen.status = aiGenIdle
		}
	}
	if strings.TrimSpace(g.aiGen.apiEndpoint) == "" {
		g.aiGen.status = aiGenFailed
		g.aiGen.message = i18n.Text(i18n.MsgAINeedEndpoint)
		return
	}
	if strings.TrimSpace(g.aiGen.apiKey) == "" {
		g.aiGen.status = aiGenFailed
		g.aiGen.message = i18n.Text(i18n.MsgAINeedKey)
		return
	}
	g.aiGen.focusField = aiFocusNone
	opts := g.aiGen.options()
	ctx, cancel := context.WithTimeout(context.Background(), aiGenerateTimeout)
	g.aiGen.cancel = cancel
	g.aiGen.status = aiGenGenerating
	g.aiGen.message = i18n.Text(i18n.MsgAIGenerating)
	ch := make(chan aiGenResult, 1)
	g.aiGen.resultCh = ch
	go func() {
		result, err := aigen.Generate(ctx, opts)
		ch <- aiGenResult{result: result, err: err}
	}()
}

// openPromptInEditor 用系统文本编辑器打开提示词临时文件，保存后自动读取。
// 重复点击会复用同一个文件，避免第二次保存落到旧文件、编辑器里看不到最新内容。
func (g *Game) openPromptInEditor() {
	if g.aiGen.status == aiGenGenerating {
		return
	}
	path := g.aiGen.editorPath
	if path == "" {
		var err error
		path, err = createPromptFile(g.aiGen.prompt)
		if err != nil {
			g.aiGen.status = aiGenFailed
			g.aiGen.message = i18n.Format(i18n.MsgAIEditorFailed, map[string]any{"Error": err.Error()})
			return
		}
		g.aiGen.editorPath = path
	} else if g.aiGen.promptDirty {
		// 若游戏内的提示词被改过（例如在输入框里删改），同步回同一个文件；
		// 编辑器里未保存的改动不在磁盘上，不会被覆盖。
		_ = os.WriteFile(path, []byte(g.aiGen.prompt), 0o644)
		g.aiGen.promptDirty = false
	}
	if err := launchPromptEditor(path); err != nil {
		g.aiGen.status = aiGenFailed
		g.aiGen.message = i18n.Format(i18n.MsgAIEditorFailed, map[string]any{"Error": err.Error()})
		return
	}
	g.aiGen.editorPoll = 0
	g.aiGen.status = aiGenEditing
	g.aiGen.message = i18n.Text(i18n.MsgAIEditorOpened)
}

// pollPromptEditor 每 0.5 秒左右读取一次编辑器文件；按内容判断是否变化，
// 不依赖 mtime（多次保存、文件系统时间精度都不会漏读）。
func (g *Game) pollPromptEditor() {
	if g.aiGen.editorPath == "" {
		return
	}
	g.aiGen.editorPoll++
	if g.aiGen.editorPoll%30 != 0 {
		return
	}
	text, ok := readPromptFile(g.aiGen.editorPath)
	if !ok || text == g.aiGen.prompt {
		return
	}
	g.aiGen.prompt = text
	g.aiGen.promptDirty = false
	g.aiGen.promptScroll = -1
	g.aiGen.status = aiGenIdle
	g.aiGen.message = ""
}

// readPromptFile 读取编辑器保存的提示词，统一换行并限制长度。
func readPromptFile(path string) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	text := strings.ReplaceAll(strings.ReplaceAll(string(data), "\r\n", "\n"), "\r", "\n")
	return limitRunes(text, aiPromptMaxRunes), true
}

// saveCurrentAIMission 把当前选中的 AI 关卡写入 configs/missions_ai.json5。
func (g *Game) saveCurrentAIMission() {
	if g.aiGen == nil {
		return
	}
	name := g.curMission
	if name == "" || metadata.Get(name).Category != metadata.MissionCategoryAI {
		return
	}
	if g.aiGen.saved[name] {
		g.aiGen.notice = i18n.Text(i18n.MsgAISaved)
		g.aiGen.noticeIsError = false
		return
	}
	result, ok := g.aiGen.pending[name]
	if !ok {
		g.aiGen.notice = i18n.Text(i18n.MsgAISaved)
		g.aiGen.noticeIsError = false
		return
	}
	if err := aigen.Save(result); err != nil {
		g.aiGen.notice = i18n.Format(i18n.MsgAISaveFailed, map[string]any{"Error": err.Error()})
		g.aiGen.noticeIsError = true
		return
	}
	g.aiGen.saved[name] = true
	g.aiGen.notice = i18n.Text(i18n.MsgAISaved)
	g.aiGen.noticeIsError = false
}

// deleteCurrentAIMission 删除当前 AI 关卡：先二次确认，再从运行期注册表和本地文件移除。
func (g *Game) deleteCurrentAIMission() {
	if g.aiGen == nil {
		return
	}
	name := g.curMission
	md := metadata.Get(name)
	if name == "" || md.Category != metadata.MissionCategoryAI {
		return
	}
	if g.aiGen.confirmDelete != name {
		g.aiGen.confirmDelete = name
		g.aiGen.notice = i18n.Text(i18n.MsgAIDeleteConfirm)
		g.aiGen.noticeIsError = false
		return
	}
	g.aiGen.confirmDelete = ""
	if g.aiGen.saved[name] {
		if err := aigen.DeleteSaved(name); err != nil {
			g.aiGen.notice = i18n.Format(i18n.MsgAISaveFailed, map[string]any{"Error": err.Error()})
			g.aiGen.noticeIsError = true
			return
		}
	}
	metadata.Unregister(name)
	delete(g.aiGen.pending, name)
	delete(g.aiGen.saved, name)
	g.aiGen.notice = i18n.Format(i18n.MsgAIDeleted, map[string]any{"Name": md.DisplayName})
	g.aiGen.noticeIsError = false
	missions := metadata.AvailableMissions(metadata.MissionCategoryAI)
	if len(missions) == 0 {
		g.curMission = ""
		g.curMissionCategory = metadata.MissionCategoryClassic
		g.selectMissionCategory(metadata.MissionCategoryClassic)
		return
	}
	g.curMission = missions[0]
	g.normalizeMissionPlayerSide()
}

func limitRunes(value string, maxRunes int) string {
	if utf8.RuneCountInString(value) <= maxRunes {
		return value
	}
	return string([]rune(value)[:maxRunes])
}

func dropLastRune(value string) string {
	if value == "" {
		return value
	}
	runes := []rune(value)
	return string(runes[:len(runes)-1])
}
