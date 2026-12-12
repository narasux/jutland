package unit

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/i18n"
	objRef "github.com/narasux/jutland/pkg/mission/object/reference"
)

// TestTypeDisplayNamePrefersReferenceType 验证单位面板舰种名优先取图鉴类型文案。
// 场景：海南舰的游戏舰种是 amphibs（默认翻译「两栖战舰」），图鉴条目写的却是「两栖攻击舰」；
// 面板若直接用 ToDisplay，同一艘舰在面板和图鉴里会出现两种叫法。
// 预期：有图鉴条目时返回图鉴 type；没有条目时回退到舰种默认翻译。
// 覆盖：临时注册 zh-Hans 的测试舰条目后调用 TypeDisplayName，对比注册前后两种输入。
func TestTypeDisplayNamePrefersReferenceType(t *testing.T) {
	previousLanguage := i18n.CurrentLanguage()
	t.Cleanup(func() { i18n.SetLanguage(string(previousLanguage)) })
	i18n.SetLanguage(string(i18n.LanguageZhHans))

	ship := &BattleShip{Name: "test-type-display-ship", Type: ShipTypeAmphibs}
	require.Equal(t, "两栖战舰", ship.TypeDisplayName(), "无图鉴条目时应回退舰种默认翻译")

	objRef.SetReference(i18n.LanguageZhHans, ship.Name, &objRef.Reference{Type: "两栖攻击舰"})
	require.Equal(t, "两栖攻击舰", ship.TypeDisplayName(), "有图鉴条目时应使用图鉴类型文案")
}
