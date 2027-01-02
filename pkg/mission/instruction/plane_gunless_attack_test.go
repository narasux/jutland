package instruction

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/object"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
)

// TestGunlessPlaneAttackStopsWithoutAirMissiles 验证没有机炮且空空导弹打空的飞机不会继续追踪空中目标。
// 场景：无对空机炮/火箭的飞机只挂一具已打空的空空导弹架，在巡航阶段锁定敌机，
// CurAttackTarget 指向该敌机后执行 PlaneAttack。
// 预期：Exec 后指令立即 Executed、CurAttackTarget 被清空，且飞机位置不变；失败说明飞机会继续执行 MoveTo 尾随敌机。
// 覆盖：构造无机炮、无火箭、空空导弹耗尽的攻击机与敌机，断言 MustReturn 分支在追踪前终止指令并清空目标。
func TestGunlessPlaneAttackStopsWithoutAirMissiles(t *testing.T) {
	attacker := &objUnit.Plane{
		Uid: "gunless-jet", Type: objUnit.PlaneTypeFighter, TargetType: object.TypePlane,
		CurHP: 100, TotalHP: 100, CurPos: objPos.NewR(20, 20), CurRotation: 0,
		RemainRange: 100, MaxSpeed: 0.12,
		Flight: objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseCruising},
		Weapon: objUnit.PlaneWeapon{Missiles: []*objUnit.MissileLauncher{{
			AntiAircraft: true, BulletName: "test-empty-aa", BulletCount: 1,
			ShotCountBeforeReload: 1,
		}}},
	}
	enemy := &objUnit.Plane{
		Uid: "enemy-plane", CurHP: 100, TotalHP: 100, CurPos: objPos.NewR(30, 20),
		Flight: objUnit.FlightState{Phase: objUnit.PlaneFlightPhaseCruising},
	}
	attacker.CurAttackTarget = enemy.Uid
	missionState := &state.MissionState{
		Arena: state.MissionArenaState{
			Planes: map[string]*objUnit.Plane{
				attacker.Uid: attacker,
				enemy.Uid:    enemy,
			},
		},
	}
	attack := NewPlaneAttack(attacker.Uid, object.TypePlane, enemy.Uid)
	before := attacker.CurPos

	require.NoError(t, attack.Exec(missionState))
	require.True(t, attack.Executed(), "没有空空导弹与机炮的飞机应立即结束攻击指令")
	require.Empty(t, attacker.CurAttackTarget, "结束攻击后不应继续保留追踪目标")
	require.Equal(t, before, attacker.CurPos, "结束攻击后不应再执行 MoveTo 尾随")
}
