package bullet

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/object"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

// TestTakeReleasedWarheadsSplitsSevenIntoSevenPoints 验证三叉戟母弹在目标附近释放 7 枚分弹头，
// 其中 1 个中心点、6 个环向点，7 枚各有独立落点。
// 场景：母弹在 (10,8)、制导点 (10,10)，距离 2 格小于 releaseRadius 2.5；速度为 0.2，
// 分弹头模板为带核战斗部的 missile，count=7、spread=3。
// 预期：TakeReleasedWarheads 返回 7 枚；每枚 Nuclear=true、Damage=22000、BlastRadius=1.2、
// TargetObjType=Ship、MIRV=nil、MIRVSource=test/mirv-bus；目标点去重后为 7 个；
// 再次调用返回 nil 且 MIRVSpent=true。
// 覆盖：释放半径分支、确定性散布、独立落点、母弹只释放一次与分弹头字段继承（含来源母弹名）。
func TestTakeReleasedWarheadsSplitsSevenIntoSevenPoints(t *testing.T) {
	const warheadName = "test/mirv-w76"
	old, had := Map[warheadName]
	Map[warheadName] = &Bullet{
		Name: warheadName, Type: TypeMissile, Nuclear: true,
		Damage: 22000, BlastRadius: 1.2,
	}
	t.Cleanup(func() {
		if had {
			Map[warheadName] = old
		} else {
			delete(Map, warheadName)
		}
	})

	bus := &Bullet{
		Name: "test/mirv-bus", Type: TypeMissile, Nuclear: true,
		CurPos: objPos.NewR(10, 8), TargetPos: objPos.NewR(10, 10), GuidePos: objPos.NewR(10, 10),
		Rotation: 180, Speed: 0.2, Life: 10,
		TargetObjType: object.TypeShip, TargetUID: "target",
		Shooter: "shooter", WeaponName: "US/Trident/16/UGM-133A",
		MIRV: &MIRVConfig{
			Count: 7, Warhead: warheadName, ReleaseRadius: 2.5, Spread: 3,
		},
	}

	warheads := bus.TakeReleasedWarheads()
	require.Len(t, warheads, 7)
	require.True(t, bus.MIRVSpent())
	require.Nil(t, bus.TakeReleasedWarheads())

	points := map[string]struct{}{}
	for _, w := range warheads {
		require.True(t, w.Nuclear)
		require.Equal(t, 22000.0, w.Damage)
		require.Equal(t, 1.2, w.BlastRadius)
		require.Equal(t, object.TypeShip, w.TargetObjType)
		require.Nil(t, w.MIRV)
		require.Equal(t, "test/mirv-bus", w.MIRVSource)
		require.Greater(t, w.Life, 0)
		points[fmt.Sprintf("%.9f,%.9f", w.TargetPos.RX, w.TargetPos.RY)] = struct{}{}
	}
	require.Len(t, points, 7, "each of the seven warheads should have its own impact point")
}

// TestTakeReleasedWarheadsWaitsUntilReleaseRadius 验证母弹在进入释放半径前不会提前丢弹头。
// 场景：同一枚母弹在 (10,0)、制导点 (10,10)，距离 10 格，远大于 releaseRadius 2.5。
// 预期：TakeReleasedWarheads 返回 nil，MIRVSpent 仍为 false；把母弹移到 (10,8) 后才释放。
// 覆盖：释放半径与“未越过制导点”分支，以及 MIRVSpent 的状态转换。
func TestTakeReleasedWarheadsWaitsUntilReleaseRadius(t *testing.T) {
	const warheadName = "test/mirv-w76-wait"
	Map[warheadName] = &Bullet{Name: warheadName, Type: TypeMissile, Nuclear: true, Damage: 22000, BlastRadius: 1.2}
	t.Cleanup(func() { delete(Map, warheadName) })

	bus := &Bullet{
		Name: "test/mirv-bus", Type: TypeMissile, Nuclear: true,
		CurPos: objPos.NewR(10, 0), TargetPos: objPos.NewR(10, 10), GuidePos: objPos.NewR(10, 10),
		Rotation: 180, Speed: 0.2, Life: 10,
		TargetObjType: object.TypeShip,
		MIRV:          &MIRVConfig{Count: 3, Warhead: warheadName, ReleaseRadius: 2.5, Spread: 2},
	}

	require.Nil(t, bus.TakeReleasedWarheads())
	require.False(t, bus.MIRVSpent())
	bus.CurPos = objPos.NewR(10, 8)
	require.Len(t, bus.TakeReleasedWarheads(), 3)
	require.True(t, bus.MIRVSpent())
}
