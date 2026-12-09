package initialize

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

// TestMainGunFiresAtGunTargetInsteadOfOutOfRangePrimary 验证主炮按 GunTarget 开火而不是对着 Primary 空等。
// 场景：潮州舰主炮射程 8 格；Primary 是 25 格外的敌舰（导弹够得着、主炮够不着），GunTarget 是
// 5 格内的敌舰。旧逻辑主炮只认 Primary，射程判定失败后整门炮一炮不发，表现为"敌舰在眼前也不还击"。
// 预期：传入 GunTarget 时主炮弹丸落点在 5 格敌舰附近、数量大于 0；只传 Primary 时主炮 0 发。
// 覆盖：用真实 chaozhou 配置对比两种传参，断言弹丸数量与 TargetPos 到两艘敌舰的距离关系。
func TestMainGunFiresAtGunTargetInsteadOfOutOfRangePrimary(t *testing.T) {
	old := config.G
	config.G = config.NewDefaultGameSettings()
	defer func() { config.G = old }()

	gen := objUnit.NewShipUidGenerator(faction.HumanAlpha)
	ship := objUnit.NewShip(gen, "chaozhou", objPos.NewR(20, 20), 0, faction.HumanAlpha)
	far := &objUnit.BattleShip{
		Uid: "far", Type: objUnit.ShipTypeDestroyer, CurHP: 1000, TotalHP: 1000,
		Length: 100, Width: 10, CurPos: objPos.NewR(20, -5), BelongPlayer: faction.ComputerAlpha,
	}
	near := &objUnit.BattleShip{
		Uid: "near", Type: objUnit.ShipTypeDestroyer, CurHP: 1000, TotalHP: 1000,
		Length: 100, Width: 10, CurPos: objPos.NewR(20, 15), BelongPlayer: faction.ComputerAlpha,
	}

	onlyPrimary := ship.FireAt(objUnit.FireTargets{Primary: far})
	require.Empty(t, onlyPrimary, "Primary 在射程外时主炮不应开火")

	withGunTarget := ship.FireAt(objUnit.FireTargets{Primary: far, GunTarget: near})
	require.NotEmpty(t, withGunTarget, "有射程内的 GunTarget 时主炮必须开火")
	for _, bullet := range withGunTarget {
		require.Less(
			t,
			bullet.TargetPos.Distance(near.CurPos), bullet.TargetPos.Distance(far.CurPos),
			"主炮弹丸应瞄准 GunTarget 而不是射程外的 Primary",
		)
	}
}
