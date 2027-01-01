package manager

import (
	"math/rand"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/metadata"
	"github.com/narasux/jutland/pkg/mission/object"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/resources/mapcfg"
)

// seaTestMap 返回全浅海测试地图，避免诱饵点和鱼雷命中测试被陆地分支干扰。
func seaTestMap(size int) *mapcfg.MapCfg {
	rows := make(mapcfg.MapData, size)
	row := strings.Repeat("S", size)
	for idx := range rows {
		rows[idx] = row
	}
	return &mapcfg.MapCfg{Map: rows}
}

// newDecoyTestTorpedo 造一枚位于 target 附近、可选制导的测试鱼雷。
func newDecoyTestTorpedo(
	pos objPos.MapPos, target *objUnit.BattleShip, guided bool,
) *objBullet.Bullet {
	bt := &objBullet.Bullet{
		Name: "test/decoy-torpedo", Type: objBullet.TypeTorpedo,
		CurPos: pos, Speed: 0.1, Life: 100, Rotation: 270,
		TargetShipUid: target.Uid, TargetObjType: object.TypeShip,
		TargetPos: target.CurPos, GuidePos: target.CurPos,
		BelongPlayer: faction.ComputerAlpha,
	}
	if guided {
		bt.Guidance = &objBullet.Guidance{
			Mode: objBullet.GuidanceModePursuit, TurnRate: 120,
		}
	}
	return bt
}

// TestModernSubmarineDecoyDivertsGuidedTorpedoes 验证现代潜艇的声诱饵会改追范围内制导鱼雷并消耗诱饵。
// 场景：HumanAlpha 现代潜艇长 128 米、在 (50,50) 朝北潜航，带 2 枚诱饵，范围内有敌方制导鱼雷、敌方非制导鱼雷和
// 一枚 8 格外的制导鱼雷；第 5 拍触发后再在冷却中与冷却完成后继续触发。
// 预期：只有范围内制导鱼雷改追艇尾释放的自航诱饵并记录来源潜艇，非制导与射程外鱼雷不变；
// 首次消耗 1 枚诱饵并在 Arena.Decoys 生成一枚向南航行的诱饵，不再凭空生成水花；
// 冷却中不再消耗，冷却结束后才消耗第 2 枚；改追后 guideBullet 仍会转向诱饵。
// 覆盖：updateSubmarineTorpedoDefense 的制导过滤、范围门、自航诱饵生成、冷却门与剩余弹量，
// 以及 guideBullet 的 Decoyed 追踪分支。
func TestModernSubmarineDecoyDivertsGuidedTorpedoes(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })
	restoreRand := objUnit.SetRandSource(rand.New(rand.NewSource(9)))
	t.Cleanup(restoreRand)

	sub := &objUnit.BattleShip{
		Uid: "modern-sub", Type: objUnit.ShipTypeSubmarine, CurHP: 100, TotalHP: 100,
		Length: 128,
		CurPos: objPos.NewR(50, 50), CurRotation: 0, BelongPlayer: faction.HumanAlpha,
		Submarine: objUnit.SubmarineState{
			DiveState:               objUnit.DiveStateSubmerged,
			TorpedoDecoyCharges:     2,
			TorpedoDecoyRange:       6,
			TorpedoDecoyChance:      1,
			TorpedoDecoyCooldown:    8,
			TorpedoDecoyChargesLeft: 2,
		},
	}
	near := newDecoyTestTorpedo(objPos.NewR(54, 50), sub, true)
	unguided := newDecoyTestTorpedo(objPos.NewR(53, 50), sub, false)
	far := newDecoyTestTorpedo(objPos.NewR(58, 50), sub, true)
	ms := &state.MissionState{
		Core: state.MissionCoreState{
			SimTick: 5,
			MissionMD: metadata.MissionMetadata{
				MapCfg: seaTestMap(64),
			},
		},
		Arena: state.MissionArenaState{
			Ships:             map[string]*objUnit.BattleShip{sub.Uid: sub},
			ForwardingBullets: []*objBullet.Bullet{near, unguided, far},
		},
	}
	ms.UI.GameOpts.DisplayHitEffects = true
	m := &MissionManager{headless: true, state: ms}

	m.updateSubmarineTorpedoDefense()
	require.Equal(t, 1, sub.TorpedoDecoysLeft(), "首次投放应只消耗 1 枚声诱饵")
	require.True(t, near.Decoyed, "范围内的敌方制导鱼雷应被诱走")
	require.Empty(t, near.TargetShipUid, "被诱走的鱼雷不应再追踪原潜艇")
	require.Equal(t, sub.Uid, near.DecoyTargetUID, "被诱走的鱼雷应记录原潜艇以跳过原艇命中")
	require.Len(t, ms.Arena.Decoys, 1, "投放诱饵应生成一枚可见的自航诱饵")
	decoy := ms.Arena.Decoys[0]
	require.Same(t, decoy, near.Decoy, "被诱走的鱼雷应追踪这枚自航诱饵")
	require.InDelta(t, sub.CurPos.RY+0.58, decoy.Pos.RY, 1e-9, "诱饵应从潜艇艇尾释放")
	require.InDelta(t, 180.0, decoy.Rotation, 1e-9, "朝北潜艇的诱饵应向南航行")
	require.Equal(t, decoy.Pos, near.GuidePos)
	require.Equal(t, near.GuidePos, near.TargetPos)
	require.False(t, unguided.Decoyed, "非制导鱼雷不能被声诱饵欺骗")
	require.False(t, far.Decoyed, "诱饵范围之外的制导鱼雷不能被诱走")
	require.Empty(t, ms.Arena.Explosions, "诱饵由自航对象表现，不应再在远处凭空生成水花")

	before := near.Rotation
	m.guideBullet(near)
	require.NotEqual(t, before, near.Rotation, "被诱走的鱼雷仍应朝自航诱饵转向")

	fresh := newDecoyTestTorpedo(objPos.NewR(53, 50), sub, true)
	ms.Arena.ForwardingBullets = append(ms.Arena.ForwardingBullets, fresh)
	ms.Core.SimTick = 6
	m.updateSubmarineTorpedoDefense()
	require.False(t, fresh.Decoyed, "冷却期间不得继续投放诱饵")
	require.Equal(t, 1, sub.TorpedoDecoysLeft())

	ms.Core.SimTick = 5 + objUnit.ReloadTicks(8)
	m.updateSubmarineTorpedoDefense()
	require.True(t, fresh.Decoyed, "冷却结束后应能投放第二枚诱饵")
	require.Zero(t, sub.TorpedoDecoysLeft())
}

// TestSubmarineDecoyTravelsFromSternAndGuidesTorpedo 验证自航诱饵从艇尾向后航行并持续牵引被诱走的鱼雷。
// 场景：下潜现代潜艇在 (50,50) 朝北、长 128 米，带 1 枚诱饵；敌制导鱼雷在正东 4 格。
// 预期：首拍在艇尾生成一枚位于 (50,50.58)、航向 180°、航速 20 节、寿命 180 拍的诱饵；
// 推进一拍后诱饵向南移动，被诱走鱼雷的追踪点同步到新位置；诱饵寿命耗尽后从 Arena.Decoys 移除，鱼雷保留最后追踪点。
// 覆盖：spawnSubmarineDecoy 的艇尾几何与航向、updateSubmarineDecoys 的移动和寿命清理，
// 以及 guideBullet 对自航诱饵的逐拍追踪与消失后冻结。
func TestSubmarineDecoyTravelsFromSternAndGuidesTorpedo(t *testing.T) {
	sub := &objUnit.BattleShip{
		Uid: "modern-sub", Type: objUnit.ShipTypeSubmarine, CurHP: 100, TotalHP: 100,
		Length: 128, CurPos: objPos.NewR(50, 50), CurRotation: 0, BelongPlayer: faction.HumanAlpha,
		Submarine: objUnit.SubmarineState{
			DiveState:               objUnit.DiveStateSubmerged,
			TorpedoDecoyCharges:     1,
			TorpedoDecoyRange:       6,
			TorpedoDecoyChance:      1,
			TorpedoDecoyCooldown:    8,
			TorpedoDecoyChargesLeft: 1,
		},
	}
	torpedo := newDecoyTestTorpedo(objPos.NewR(54, 50), sub, true)
	ms := &state.MissionState{
		Core: state.MissionCoreState{SimTick: 5, MissionMD: metadata.MissionMetadata{MapCfg: seaTestMap(64)}},
		Arena: state.MissionArenaState{
			Ships:             map[string]*objUnit.BattleShip{sub.Uid: sub},
			ForwardingBullets: []*objBullet.Bullet{torpedo},
		},
	}
	m := &MissionManager{headless: true, state: ms}
	m.updateSubmarineTorpedoDefense()
	require.True(t, torpedo.Decoyed)
	require.Len(t, ms.Arena.Decoys, 1)
	decoy := ms.Arena.Decoys[0]
	require.Same(t, decoy, torpedo.Decoy)
	require.InDelta(t, 50.58, decoy.Pos.RY, 1e-9, "诱饵应位于潜艇艇尾外沿")
	require.InDelta(t, 180.0, decoy.Rotation, 1e-9)
	require.InDelta(t, submarineDecoySpeedKnots/objUnit.ShipSpeedScale, decoy.Speed, 1e-12)
	require.Equal(t, submarineDecoyLifeTicks, decoy.Life)

	startY := decoy.Pos.RY
	m.updateSubmarineDecoys()
	require.InDelta(t, startY+decoy.Speed, decoy.Pos.RY, 1e-12, "诱饵应沿艇尾方向向后移动")
	m.guideBullet(torpedo)
	require.Equal(t, decoy.Pos, torpedo.GuidePos, "被诱走的鱼雷应追踪移动诱饵的当前位置")

	lastAim := torpedo.GuidePos
	decoy.Life = 1
	m.updateSubmarineDecoys()
	require.Empty(t, ms.Arena.Decoys, "诱饵寿命耗尽后应从战场移除")
	m.guideBullet(torpedo)
	require.Equal(t, lastAim, torpedo.GuidePos, "诱饵消失后鱼雷应保留最后追踪点")
}

// TestDecoyedTorpedoDetonatesAtSelfPropelledDecoy 验证被诱走的鱼雷追向自航诱饵并在接近时自毁，不再命中潜艇。
// 场景：下潜现代潜艇在 (50,50) 朝北、长 128 米，敌制导鱼雷在其东侧 4 格、速度 0.1 格/拍、寿命 1000 拍；
// 从第 1 拍起逐拍调用 updateShotBullets，让诱饵、鱼雷引导与到达判定完整运行。
// 预期：鱼雷以 torpedo_decoy 结局落水并退出结算，潜艇 HP 保持不变；若仍追固定侧舷点、未自毁或仍命中原艇则失败。
// 覆盖：updateSubmarineDecoys、updateSubmarineTorpedoDefense、guideBullet 和 combat.go 的诱饵鱼雷到达自毁分支。
func TestDecoyedTorpedoDetonatesAtSelfPropelledDecoy(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	sub := &objUnit.BattleShip{
		Uid: "modern-sub", Type: objUnit.ShipTypeSubmarine, CurHP: 100, TotalHP: 100,
		Length: 128, CurPos: objPos.NewR(50, 50), CurRotation: 0, BelongPlayer: faction.HumanAlpha,
		Submarine: objUnit.SubmarineState{
			DiveState:               objUnit.DiveStateSubmerged,
			TorpedoDecoyCharges:     1,
			TorpedoDecoyRange:       6,
			TorpedoDecoyChance:      1,
			TorpedoDecoyCooldown:    8,
			TorpedoDecoyChargesLeft: 1,
		},
	}
	torpedo := newDecoyTestTorpedo(objPos.NewR(54, 50), sub, true)
	torpedo.Life = 1000
	ms := &state.MissionState{
		Core: state.MissionCoreState{SimTick: 1, MissionMD: metadata.MissionMetadata{MapCfg: seaTestMap(64)}},
		Arena: state.MissionArenaState{
			Ships:             map[string]*objUnit.BattleShip{sub.Uid: sub},
			ForwardingBullets: []*objBullet.Bullet{torpedo},
		},
	}
	m := &MissionManager{headless: true, state: ms}
	for tick := 1; tick <= 2000; tick++ {
		ms.Core.SimTick = int64(tick)
		m.updateShotBullets()
		if torpedo.HitObjType != object.TypeNone {
			break
		}
	}
	require.Equal(t, object.TypeWater, torpedo.HitObjType)
	require.Equal(t, torpedoDecoyHitKind, torpedo.HitKind)
	require.Equal(t, sub.TotalHP, sub.CurHP, "声诱饵应使原艇免于被诱走的鱼雷命中")
}

// TestSubmarineDecoyChanceCanFail 验证券诱饵按概率生效而不是必定吸走来袭鱼雷。
// 场景：诱饵概率 0.5、固定随机种子 1（首个 Float64 约 0.6047），范围内仅有一枚敌方制导鱼雷。
// 预期：诱饵被消耗并进入冷却，但鱼雷保持原本的追踪目标与未诱走状态；失败意味着概率门被绕过。
// 覆盖：updateSubmarineTorpedoDefense 的 torpedoDecoyChance 随机判定失败分支。
func TestSubmarineDecoyChanceCanFail(t *testing.T) {
	restoreRand := objUnit.SetRandSource(rand.New(rand.NewSource(1)))
	t.Cleanup(restoreRand)

	sub := &objUnit.BattleShip{
		Uid: "modern-sub", Type: objUnit.ShipTypeSubmarine, CurHP: 100, TotalHP: 100,
		CurPos: objPos.NewR(50, 50), BelongPlayer: faction.HumanAlpha,
		Submarine: objUnit.SubmarineState{
			DiveState:               objUnit.DiveStateSubmerged,
			TorpedoDecoyCharges:     1,
			TorpedoDecoyRange:       6,
			TorpedoDecoyChance:      0.5,
			TorpedoDecoyCooldown:    8,
			TorpedoDecoyChargesLeft: 1,
		},
	}
	torpedo := newDecoyTestTorpedo(objPos.NewR(54, 50), sub, true)
	ms := &state.MissionState{
		Core: state.MissionCoreState{
			SimTick: 1,
			MissionMD: metadata.MissionMetadata{
				MapCfg: seaTestMap(64),
			},
		},
		Arena: state.MissionArenaState{
			Ships:             map[string]*objUnit.BattleShip{sub.Uid: sub},
			ForwardingBullets: []*objBullet.Bullet{torpedo},
		},
	}
	m := &MissionManager{headless: true, state: ms}
	m.updateSubmarineTorpedoDefense()

	require.False(t, torpedo.Decoyed, "随机数落在概率区间外时不应吸走鱼雷")
	require.Equal(t, sub.Uid, torpedo.TargetShipUid)
	require.Zero(t, sub.TorpedoDecoysLeft(), "诱饵即使未吸走鱼雷也应消耗")
}

// TestModernSubmarineEvadesIncomingTorpedo 验证现代潜艇的末段闪避命中时免伤，且概率 0 时正常受伤。
// 场景：敌方鱼雷从 (49.6,50) 朝 (50,50) 的 uss_los_angeles 直线前进，分别设置闪避概率 1 与 0；
// 目标保持水下并按规则被鱼雷发射方点亮。
// 预期：概率 1 时舰体不受伤、鱼雷记为落水并带 evade 命中类型；概率 0 时舰体掉血、鱼雷按舰体命中结算。
// 覆盖：updateShotBullets 的舰体命中分支、TryEvadeTorpedo、DecoyTargetUID 无关的普通命中路径。
func TestModernSubmarineEvadesIncomingTorpedo(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })
	oldTick := objUnit.SimTick()
	objUnit.SetSimTick(1)
	t.Cleanup(func() { objUnit.SetSimTick(oldTick) })

	const torpName = "test/evasion-torpedo"
	oldTorp, hadTorp := objBullet.Map[torpName]
	objBullet.Map[torpName] = &objBullet.Bullet{
		Name: torpName, Type: objBullet.TypeTorpedo, Diameter: 533, Damage: 100,
		AntiSubmarine: true,
	}
	t.Cleanup(func() {
		if hadTorp {
			objBullet.Map[torpName] = oldTorp
		} else {
			delete(objBullet.Map, torpName)
		}
	})

	for _, tc := range []struct {
		name   string
		chance float64
		hit    bool
	}{
		{name: "evaded", chance: 1, hit: false},
		{name: "hit", chance: 0, hit: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sub := newNamedShip(t, "uss_los_angeles", faction.ComputerAlpha, 50, 50)
			sub.Submarine.DiveState = objUnit.DiveStateSubmerged
			sub.Submarine.TorpedoDecoyCharges = 0
			sub.Submarine.TorpedoDecoyChargesLeft = 0
			sub.Submarine.TorpedoEvasionChance = tc.chance
			sub.MarkDetected(faction.HumanAlpha, 100, sub.CurPos)

			torp := objBullet.New(
				torpName, objPos.NewR(49.6, 50), sub.CurPos, "enemy",
				object.TypeShip, faction.HumanAlpha, object.TypeShip, 0.25, 100, 0,
			)
			ms := &state.MissionState{
				Core: state.MissionCoreState{
					SimTick: 1,
					MissionMD: metadata.MissionMetadata{
						MapCfg: seaTestMap(64),
					},
				},
				Player: state.MissionPlayerState{IgnoreFog: true},
				Arena: state.MissionArenaState{
					Ships:             map[string]*objUnit.BattleShip{sub.Uid: sub},
					ForwardingBullets: []*objBullet.Bullet{torp},
				},
			}
			m := &MissionManager{headless: true, state: ms}
			m.updateShotBullets()

			if tc.hit {
				require.Less(t, sub.CurHP, sub.TotalHP, "闪避概率为 0 时鱼雷应正常命中")
				require.Equal(t, object.TypeShip, torp.HitObjType)
				return
			}
			require.InDelta(t, sub.TotalHP, sub.CurHP, 1e-9, "闪避成功不应损失舰体生命")
			require.Equal(t, object.TypeWater, torp.HitObjType)
			require.Equal(t, torpedoEvadedHitKind, torp.HitKind)
		})
	}
}
