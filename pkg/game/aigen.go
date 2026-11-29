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
	// aiGenerateTimeout 是单次生成的上下文超时（含一次重试）。
	aiGenerateTimeout = 5 * time.Minute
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

// aiGenState 是 AI 生成界面的全部状态；生成/对话框都在 goroutine 里执行，这里只保存句柄。
type aiGenState struct {
	mapIndex   int
	allyIndex  int
	enemyIndex int
	scaleIndex int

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
		pending: map[string]aigen.Result{},
		saved:   map[string]bool{},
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
	}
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
	if g.aiGen.status == aiGenGenerating {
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
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyBackspace) {
		g.aiGen.prompt = dropLastRune(g.aiGen.prompt)
		g.aiGen.promptDirty = true
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyEnter) {
		g.startAIGeneration()
	}
}

func (g *Game) startAIGeneration() {
	if g.aiGen.status == aiGenGenerating {
		return
	}
	// 用户可能刚保存就点生成，这里同步一次编辑器内容，不依赖 0.5s 轮询。
	if text, ok := readPromptFile(g.aiGen.editorPath); ok && !g.aiGen.promptDirty {
		g.aiGen.prompt = text
		if g.aiGen.status == aiGenEditing {
			g.aiGen.status = aiGenIdle
		}
	}
	if strings.TrimSpace(os.Getenv("DEEPSEEK_API_KEY")) == "" {
		g.aiGen.status = aiGenFailed
		g.aiGen.message = i18n.Text(i18n.MsgAINeedKey)
		return
	}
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
