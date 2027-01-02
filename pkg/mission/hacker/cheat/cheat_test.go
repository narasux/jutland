package cheat

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
)

// TestShowMeTheMoneyAddsFundsAndMatchesCaseInsensitive 验证加钱命令归一大小写/空格并累加 10000。
// 场景：玩家在终端输入 "show me the money"/"SHOW  ME  THE MONEY"；命令匹配应忽略大小写与多余空格，
// 每次执行都应在当前资金上累加，而不是覆盖成固定值。
// 预期：Match 对两种写法都为 true；CurFunds 500→10500→20500；返回串包含当前资金。
// 覆盖：构造 CurFunds=500 的 MissionState，连续 Exec 两次并断言资金与返回文本。
func TestShowMeTheMoneyAddsFundsAndMatchesCaseInsensitive(t *testing.T) {
	ms := &state.MissionState{Player: state.MissionPlayerState{CurFunds: 500}}
	cheat := &ShowMeTheMoney{}

	require.True(t, cheat.Match("show me the money"))
	require.True(t, cheat.Match("SHOW  ME  THE MONEY"))
	require.False(t, cheat.Match("show me money"))

	got := cheat.Exec(ms)
	require.Equal(t, int64(10500), ms.Player.CurFunds)
	require.Contains(t, got, "10500")

	cheat.Exec(ms)
	require.Equal(t, int64(20500), ms.Player.CurFunds)
}

// TestShowMeTheShipMatchesConfiguredNameOnly 验证 "show me the ship <name>" 只匹配配置表中存在的舰名。
// 场景：终端输入舰名时大小写/空格可归一；拼错或输入未配置舰名必须返回 false，不能生成空模板。
// 预期：存在舰名（取 AllShipNames[0]）匹配 true 且记录原始名称；未知名称匹配 false。
// 覆盖：以当前配置的 AllShipNames[0] 构造命令，另测 "definitely-not-a-ship"。
func TestShowMeTheShipMatchesConfiguredNameOnly(t *testing.T) {
	const name = "test-cheat-ship"
	previousMap, previousNames := objUnit.ShipMap, objUnit.AllShipNames
	if objUnit.ShipMap == nil {
		objUnit.ShipMap = map[string]*objUnit.BattleShip{}
	}
	objUnit.ShipMap[name] = &objUnit.BattleShip{Name: name}
	objUnit.AllShipNames = append(objUnit.AllShipNames, name)
	t.Cleanup(func() {
		delete(objUnit.ShipMap, name)
		objUnit.ShipMap, objUnit.AllShipNames = previousMap, previousNames
	})

	cheat := &ShowMeTheShip{}
	require.True(t, cheat.Match("show me the ship "+name))
	require.Equal(t, name, cheat.shipName)
	require.False(t, (&ShowMeTheShip{}).Match("show me the ship definitely-not-a-ship"))
	require.False(t, (&ShowMeTheShip{}).Match("show me the ship"))
}

// TestCheatDescriptionsAndStringStayNonEmpty 验证所有作弊命令的 String/Desc 可用于终端帮助列表。
// 场景：终端 help 逐条打印命令与说明；空字符串会让玩家看到空白行，无法发现命令。
// 预期：五条代表性命令的 String/Desc 都非空，且 String 能被自身 Match 命中。
// 覆盖：表驱动 ShowMeTheMoney/LetMeSeeTheBadKids/BlackSheepWall/HelpMeAISama 的元数据。
func TestCheatDescriptionsAndStringStayNonEmpty(t *testing.T) {
	cheats := []Cheat{
		&ShowMeTheMoney{},
		&LetMeSeeTheBadKids{},
		&BlackSheepWall{},
		&HelpMeAISama{},
	}
	for _, cheat := range cheats {
		require.NotEmpty(t, strings.TrimSpace(cheat.String()))
		require.NotEmpty(t, strings.TrimSpace(cheat.Desc()))
		require.True(t, cheat.Match(cheat.String()), cheat.String())
	}

	param := &ShowMeTheShip{}
	require.NotEmpty(t, strings.TrimSpace(param.String()))
	require.NotEmpty(t, strings.TrimSpace(param.Desc()))
}
