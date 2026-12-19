package manager

import (
	"testing"

	"github.com/narasux/jutland/pkg/mission/faction"
	objMark "github.com/narasux/jutland/pkg/mission/object/mark"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
)

// TestSupportShipHealing 验证医疗船/维修船按 3 格范围、5 秒间隔治疗友军并生成治疗标记。
// 场景：分别用 ShipTypeHospital 与 ShipTypeRepair 跑子测试；支援舰在 (10,10)、尺寸 30x12 且满血，
// 周围放受损友舰 (12,10) 40/100、满血友舰 (11,10)、敌舰 (11,11) 40/100，以及 10 格外的友舰 (20,10)。
// SimTick=1 首次治疗，同拍与提前 1 拍再次调用，最后推进到满 ReloadTicks(5) 拍。
// 预期：受损友舰被治满（单次 healAmount=30*12/6=60），满血舰、敌舰、范围外舰血量不变；
// LastHealTick=1 表示已进入冷却，首次 UI.GameMarks 恰好 1 个；冷却内不会重复治疗，
// 满 ReloadTicks(5) 拍后再治疗一次并生成第二个标记。
// 失败意味着支援舰会给敌方或远处单位回血、一次治疗溢出，或无视冷却连刷治疗标记。
// 覆盖：MissionManager.updateHospitalShipHealing 四轮调用，断言 HP、LastHealTick 与标记数量。
func TestSupportShipHealing(t *testing.T) {
	for _, supportType := range []objUnit.ShipType{
		objUnit.ShipTypeHospital,
		objUnit.ShipTypeRepair,
	} {
		t.Run(string(supportType), func(t *testing.T) {
			oldTick := objUnit.SimTick()
			objUnit.SetSimTick(1)
			t.Cleanup(func() { objUnit.SetSimTick(oldTick) })
			support := &objUnit.BattleShip{
				Uid:          "support",
				Type:         supportType,
				CurHP:        100,
				TotalHP:      100,
				CurPos:       objPos.New(10, 10),
				BelongPlayer: faction.HumanAlpha,
				Length:       30,
				Width:        12,
			}
			damaged := &objUnit.BattleShip{
				Uid:          "damaged",
				CurHP:        40,
				TotalHP:      100,
				CurPos:       objPos.New(12, 10),
				BelongPlayer: faction.HumanAlpha,
			}
			full := &objUnit.BattleShip{
				Uid:          "full",
				CurHP:        100,
				TotalHP:      100,
				CurPos:       objPos.New(11, 10),
				BelongPlayer: faction.HumanAlpha,
			}
			enemy := &objUnit.BattleShip{
				Uid:          "enemy",
				CurHP:        40,
				TotalHP:      100,
				CurPos:       objPos.New(11, 11),
				BelongPlayer: faction.ComputerAlpha,
			}
			far := &objUnit.BattleShip{
				Uid:          "far",
				CurHP:        40,
				TotalHP:      100,
				CurPos:       objPos.New(20, 10),
				BelongPlayer: faction.HumanAlpha,
			}

			manager := &MissionManager{state: &state.MissionState{
				Arena: state.MissionArenaState{
					Ships: map[string]*objUnit.BattleShip{
						support.Uid: support,
						damaged.Uid: damaged,
						full.Uid:    full,
						enemy.Uid:   enemy,
						far.Uid:     far,
					},
				},
				UI: state.MissionUIState{
					GameMarks: map[objMark.ID]*objMark.Mark{},
				},
			}}

			manager.updateHospitalShipHealing()

			if damaged.CurHP != damaged.TotalHP {
				t.Fatalf("nearby friendly ship HP = %.1f, want %.1f", damaged.CurHP, damaged.TotalHP)
			}
			if full.CurHP != full.TotalHP {
				t.Fatalf("full-health ship HP = %.1f, want %.1f", full.CurHP, full.TotalHP)
			}
			if enemy.CurHP != 40 {
				t.Fatalf("enemy ship was healed to %.1f", enemy.CurHP)
			}
			if far.CurHP != 40 {
				t.Fatalf("out-of-range ship was healed to %.1f", far.CurHP)
			}
			if support.LastHealTick != 1 {
				t.Fatalf("support ship heal tick = %d, want 1", support.LastHealTick)
			}
			if len(manager.state.UI.GameMarks) != 1 {
				t.Fatalf("healing marks = %d, want 1", len(manager.state.UI.GameMarks))
			}

			damaged.CurHP = 40
			manager.updateHospitalShipHealing()
			if damaged.CurHP != 40 {
				t.Fatalf("ship HP changed on the same tick: %.1f", damaged.CurHP)
			}
			objUnit.SetSimTick(1 + objUnit.ReloadTicks(5) - 1)
			manager.updateHospitalShipHealing()
			if damaged.CurHP != 40 {
				t.Fatalf("ship healed one tick early: %.1f", damaged.CurHP)
			}
			objUnit.SetSimTick(1 + objUnit.ReloadTicks(5))
			manager.updateHospitalShipHealing()
			if damaged.CurHP != damaged.TotalHP {
				t.Fatalf("ship was not healed after cooldown: %.1f", damaged.CurHP)
			}
			if len(manager.state.UI.GameMarks) != 2 {
				t.Fatalf("healing marks after cooldown = %d, want 2", len(manager.state.UI.GameMarks))
			}
		})
	}
}
