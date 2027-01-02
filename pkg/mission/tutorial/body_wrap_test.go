package tutorial

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/mission/metadata"
)

// TestTutorialBodiesFitThreeLinesAt1280 验证所有教学步骤在五种语言和 1280 基准屏宽下正文不超过三行。
// 场景：加载全部教学脚本，对每步正文按 1280 屏宽调用 WrapBody；卡片最多画三行正文，超出会被裁掉，
// 玩家读不到完整说明却不知道下方还有文字。
// 预期：每步每种语言的行数都不超过 3；失败意味着文案过长会被截断，需要缩短而不是靠玩家猜。
// 覆盖：七章全部步骤 × zh-Hans/zh-Hant/en/ru/ja，共 43 步每步五档正文；只断言行数上限，不检查字体像素。
func TestTutorialBodiesFitThreeLinesAt1280(t *testing.T) {
	const screenW = 1280.0
	languages := []i18n.Language{
		i18n.LanguageZhHans, i18n.LanguageZhHant, i18n.LanguageEnglish,
		i18n.LanguageRussian, i18n.LanguageJapanese,
	}
	for _, mission := range metadata.AllMissions() {
		if metadata.Get(mission).Category != metadata.MissionCategoryTutorial {
			continue
		}
		script, ok := ScriptForMission(mission)
		require.True(t, ok)
		for _, step := range script.Steps {
			for _, language := range languages {
				wrapped := WrapBody(step.Body.values[language], screenW)
				require.LessOrEqual(t, len(wrapped.Lines), 3,
					"%s/%s 的 %s 正文超过三行，会被卡片裁掉", mission, step.ID, language)
			}
		}
	}
}
