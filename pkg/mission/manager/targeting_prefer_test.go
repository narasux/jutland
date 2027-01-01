package manager

import (
	"fmt"
	"testing"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	instr "github.com/narasux/jutland/pkg/mission/instruction"
	"github.com/narasux/jutland/pkg/mission/object"
	objBuilding "github.com/narasux/jutland/pkg/mission/object/building"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/mission/targeting"
)

const (
	preferTestPlaneName  = "test-prefer-bomber"
	preferTestBulletName = "test-prefer-bomb"
)

// registerPreferTestBomber 注册带一枚炸弹的测试轰炸机模板，载弹面板伤害 500。
func registerPreferTestBomber(t *testing.T) {
	t.Helper()
	oldBullet, hadBullet := objBullet.Map[preferTestBulletName]
	objBullet.Map[preferTestBulletName] = &objBullet.Bullet{Type: objBullet.TypeBomb, Damage: 500}
	oldTemplate, hadTemplate := objUnit.PlaneMap[preferTestPlaneName]
	objUnit.PlaneMap[preferTestPlaneName] = &objUnit.Plane{
		Name:   preferTestPlaneName,
		Type:   objUnit.PlaneTypeDiveBomber,
		Weapon: objUnit.PlaneWeapon{Bombs: []*objUnit.Releaser{{BulletName: preferTestBulletName}}},
	}
	t.Cleanup(func() {
		if hadBullet {
			objBullet.Map[preferTestBulletName] = oldBullet
		} else {
			delete(objBullet.Map, preferTestBulletName)
		}
		if hadTemplate {
			objUnit.PlaneMap[preferTestPlaneName] = oldTemplate
		} else {
			delete(objUnit.PlaneMap, preferTestPlaneName)
		}
	})
}

// newPreferTestManager 创建带两艘敌舰（残血 wounded / 满血 healthy）目标队列的管理器。
// 队列顺序为 [wounded, healthy]，游标由各测试自行设置。
func newPreferTestManager(t *testing.T) *MissionManager {
	t.Helper()
	wounded := &objUnit.BattleShip{
		Uid: "wounded", CurHP: 100, TotalHP: 3000,
		CurPos: objPos.NewR(60, 50), BelongPlayer: faction.ComputerAlpha,
	}
	healthy := &objUnit.BattleShip{
		Uid: "healthy", CurHP: 9000, TotalHP: 9000,
		CurPos: objPos.NewR(70, 50), BelongPlayer: faction.ComputerAlpha,
	}
	return &MissionManager{
		state: &state.MissionState{
			Arena: state.MissionArenaState{
				Ships: map[string]*objUnit.BattleShip{
					wounded.Uid: wounded,
					healthy.Uid: healthy,
				},
			},
		},
		targetingPlan: targeting.Plan{
			BaseQueues: map[string]map[object.Type][]targeting.TargetRef{
				"base": {object.TypeShip: {{UID: "wounded"}, {UID: "healthy"}}},
			},
		},
		targetingCursors: map[string]map[object.Type]int{},
	}
}

// TestNextTargetUIDForPlanePrefersOneSalvoKillableShip 验证在空轰炸机重选目标时优先剩余载弹能一波击沉的残血舰。
// 场景：测试轰炸机挂 1 枚 500 伤害炸弹、RemainRange=1000；wounded 100/3000、healthy 9000/9000，队列 [wounded, healthy]，游标先停在 healthy。
// 预期：游标在 healthy 也先选 wounded；wounded 补满 9000 后回退游标顺序选 healthy；载弹不足以一波带走的飞机纯按游标选 wounded。
// 覆盖：oneSalvoKillablePrefer(payloadDamage) 与 findTargetAtCursorWhere 的 prefer/fallback 分支，配合 setTargetCursor。
func TestNextTargetUIDForPlanePrefersOneSalvoKillableShip(t *testing.T) {
	registerPreferTestBomber(t)
	manager := newPreferTestManager(t)

	plane := &objUnit.Plane{
		Uid:          "bomber",
		Name:         preferTestPlaneName,
		Type:         objUnit.PlaneTypeDiveBomber,
		BelongShip:   "base",
		BelongPlayer: faction.HumanAlpha,
		CurPos:       objPos.NewR(50, 50),
		RemainRange:  1000,
		Weapon:       objUnit.PlaneWeapon{Bombs: []*objUnit.Releaser{{BulletName: preferTestBulletName}}},
	}

	// 游标停在 healthy 上，但 wounded 只剩 100 血、载弹 500 → 优先 wounded
	manager.setTargetCursor("base", object.TypeShip, 1)
	uid, ok := manager.nextTargetUIDForPlane(plane, map[string]targetLoad{})
	if !ok || uid != "wounded" {
		t.Fatalf("target = %q ok=%v, want wounded (killable in one salvo)", uid, ok)
	}

	// 没有能一波带走的目标时，回退到游标轮转顺序（游标已被推进到 healthy）
	manager.state.Arena.Ships["wounded"].CurHP = 9000
	uid, ok = manager.nextTargetUIDForPlane(plane, map[string]targetLoad{})
	if !ok || uid != "healthy" {
		t.Fatalf("target = %q ok=%v, want healthy (cursor order fallback)", uid, ok)
	}

	// 载弹伤害不足以一波带走的飞机不做偏好，纯按游标轮转
	manager.setTargetCursor("base", object.TypeShip, 0)
	plain := &objUnit.Plane{
		Uid:          "fighter",
		Name:         preferTestPlaneName,
		Type:         objUnit.PlaneTypeFighter,
		BelongShip:   "base",
		BelongPlayer: faction.HumanAlpha,
		CurPos:       objPos.NewR(50, 50),
		RemainRange:  1000,
		Weapon:       objUnit.PlaneWeapon{Bombs: []*objUnit.Releaser{{}}},
	}
	uid, ok = manager.nextTargetUIDForPlane(plain, map[string]targetLoad{})
	if !ok || uid != "wounded" {
		t.Fatalf("target = %q ok=%v, want wounded (not one-salvo-killable, cursor order)", uid, ok)
	}
}

// TestUpdatePlaneAttackOrReturnReturnsPlaneWithoutPayload 验证只剩不可投放弹药的飞机直接返航而不是继续绕圈。
// 场景：飞机只挂 1 枚反潜深弹、普通炸弹已投完，目标队列里只有两艘水面敌舰；若仍分配水面目标，
// PlaneAttack 每拍都投不出任何东西，飞机会在舰上方永久盘旋。
// 预期：updatePlaneAttackOrReturn 不添加 PlaneAttack，而是添加 PlaneReturn 指令。
// 覆盖：newPreferTestManager 的 [wounded, healthy] 队列 + 仅深弹飞机，直接跑一帧后检查指令集。
func TestUpdatePlaneAttackOrReturnReturnsPlaneWithoutPayload(t *testing.T) {
	registerPreferTestBomber(t)
	manager := newPreferTestManager(t)
	manager.instructionSet = NewInstructionSet()

	plane := &objUnit.Plane{
		Uid:          "asw-bomber",
		Name:         preferTestPlaneName,
		Type:         objUnit.PlaneTypeDiveBomber,
		BelongShip:   "base",
		BelongPlayer: faction.HumanAlpha,
		CurPos:       objPos.NewR(50, 50),
		RemainRange:  1000,
		Weapon:       objUnit.PlaneWeapon{Bombs: []*objUnit.Releaser{{AntiSubmarine: true}}},
	}
	manager.state.Arena.Planes = map[string]*objUnit.Plane{plane.Uid: plane}

	manager.updatePlaneAttackOrReturn()

	if manager.instructionSet.Exists(instr.GenInstrUid(instr.NamePlaneAttack, plane.Uid)) {
		t.Fatal("plane without usable payload must not receive a surface attack instruction")
	}
	if !manager.instructionSet.Exists(instr.GenInstrUid(instr.NamePlaneReturn, plane.Uid)) {
		t.Fatal("plane without usable payload should be sent home instead of circling the target")
	}
}

// TestTakeOffFromBasePrefersOneSalvoKillableShip 验证机场起飞分配目标时同样优先一波可带走的残血舰。
// 场景：机场 (50,50) 库存 1 架 500 伤害测试轰炸机；wounded 100/3000 在 (60,50)、healthy 9000/9000 在 (70,50)，队列 [healthy, wounded]。
// 预期：takeOffFromBase 返回飞机且目标为 wounded，而不是游标在前的 healthy；伤害按基地可出机型的最大单机载弹估算；
// 游标停在 wounded（下一架继续打同一目标），不会像旧实现那样每架飞机轮换目标。
// 覆盖：maxGroupPayloadDamage(aircraft, TypeShip) 配合 oneSalvoKillablePrefer 注入 peekTargetUIDWhere，使用真实
// Airfield/StockPlane，并断言 targetCursor 未推进。
func TestTakeOffFromBasePrefersOneSalvoKillableShip(t *testing.T) {
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	t.Cleanup(func() { config.G = oldSettings })

	registerPreferTestBomber(t)
	af := objBuilding.NewAirfield(
		objPos.New(50, 50), 0, 6, 0.8, faction.HumanAlpha, 0,
		[]objUnit.PlaneGroup{{Name: preferTestPlaneName, MaxCount: 1}},
	)
	af.StockPlane(preferTestPlaneName)
	wounded := &objUnit.BattleShip{
		Uid: "wounded", CurHP: 100, TotalHP: 3000,
		CurPos: objPos.NewR(60, 50), BelongPlayer: faction.ComputerAlpha,
	}
	healthy := &objUnit.BattleShip{
		Uid: "healthy", CurHP: 9000, TotalHP: 9000,
		CurPos: objPos.NewR(70, 50), BelongPlayer: faction.ComputerAlpha,
	}
	manager := &MissionManager{
		state: &state.MissionState{
			Arena: state.MissionArenaState{
				Airfields: map[string]*objBuilding.Airfield{af.Uid: af},
				Planes:    map[string]*objUnit.Plane{},
				Ships: map[string]*objUnit.BattleShip{
					wounded.Uid: wounded,
					healthy.Uid: healthy,
				},
			},
		},
		targetingPlan: targeting.Plan{
			BaseQueues: map[string]map[object.Type][]targeting.TargetRef{
				af.Uid: {object.TypeShip: {{UID: "healthy"}, {UID: "wounded"}}},
			},
		},
		targetingCursors: map[string]map[object.Type]int{},
	}

	plane, targetType, targetUID, ok := manager.takeOffFromBase(af, map[string]targetLoad{})
	if !ok || plane == nil {
		t.Fatal("airfield should launch a bomber against the enemy ships")
	}
	if targetType != object.TypeShip || targetUID != "wounded" {
		t.Fatalf("target = %q (%v), want wounded ship (killable in one salvo)", targetUID, targetType)
	}
	// 起飞后游标停在当前目标：同一基地应先把这一波打完，而不是每架飞机换一艘船。
	if cursor := manager.targetCursor(af.Uid, object.TypeShip); cursor != 1 {
		t.Fatalf("cursor = %d, want 1 (keep striking the current target)", cursor)
	}
}

// TestNextTargetUIDForPlaneSkipsSurfaceTargetWithoutPayload 验证只剩反潜弹的飞机不会再接水面舰任务。
// 场景：飞机只挂 1 枚 AntiSubmarine 深弹（普通炸弹已投完），目标队列里只有两艘水面敌舰；
// 若仍把水面舰分配给飞机，PlaneAttack 无法投放任何弹药，飞机会在舰上方永久盘旋。
// 预期：nextTargetUIDForPlane 返回 ok=false，交由 updatePlaneAttackOrReturn 触发返航。
// 覆盖：复用 newPreferTestManager 的 [wounded, healthy] 队列，构造仅深弹机并断言无目标；
// 同一测试里用仅普通炸弹机做对照，确认过滤只针对不可投放的挂载。
func TestNextTargetUIDForPlaneSkipsSurfaceTargetWithoutPayload(t *testing.T) {
	registerPreferTestBomber(t)
	manager := newPreferTestManager(t)

	aswPlane := &objUnit.Plane{
		Uid:          "asw-bomber",
		Name:         preferTestPlaneName,
		Type:         objUnit.PlaneTypeDiveBomber,
		BelongShip:   "base",
		BelongPlayer: faction.HumanAlpha,
		CurPos:       objPos.NewR(50, 50),
		RemainRange:  1000,
		Weapon:       objUnit.PlaneWeapon{Bombs: []*objUnit.Releaser{{AntiSubmarine: true}}},
	}
	if uid, ok := manager.nextTargetUIDForPlane(aswPlane, map[string]targetLoad{}); ok {
		t.Fatalf("target = %q ok=true, want no surface target for anti-sub-only loadout", uid)
	}

	bombPlane := &objUnit.Plane{
		Uid:          "bomb-bomber",
		Name:         preferTestPlaneName,
		Type:         objUnit.PlaneTypeDiveBomber,
		BelongShip:   "base",
		BelongPlayer: faction.HumanAlpha,
		CurPos:       objPos.NewR(50, 50),
		RemainRange:  1000,
		Weapon:       objUnit.PlaneWeapon{Bombs: []*objUnit.Releaser{{}}},
	}
	if uid, ok := manager.nextTargetUIDForPlane(bombPlane, map[string]targetLoad{}); !ok || uid == "" {
		t.Fatal("bomber with a droppable bomb should still receive a surface target")
	}
}

// TestShipTargetSlotsSpreadBombers 验证多架轰炸机不会全部堆向同一艘低血量敌舰。
// 场景：测试轰炸机载弹 500；wounded 100 HP、transport 900 HP、bb 2000 HP，目标队列 [wounded, transport, bb]；
// 连续为 6 架飞机调用 nextTargetUIDForPlane，并像真实分配链路一样同步累加 base 的 targetLoad.damage。
// 预期：wounded 只分到 1 架（再派就超过 2×100=200 的预算）、transport 分到 3 架
// （3×500=1500，未超过 2×900=1800）、bb 分到 2 架（受 6 架总数与游标轮转限制）；
// 失败意味着对舰目标仍没有容量限制，或 oneSalvoKillablePrefer 会绕过预算继续把所有飞机导向 wounded。
// 覆盖：targetHasSlotFor 的 TypeShip 分支、单基地两倍残血预算与已分配伤害的累加，以及 prefer 与游标轮转的配合。
func TestShipTargetSlotsSpreadBombers(t *testing.T) {
	registerPreferTestBomber(t)
	wounded := &objUnit.BattleShip{
		Uid: "wounded", CurHP: 100, TotalHP: 100,
		CurPos: objPos.NewR(60, 50), BelongPlayer: faction.ComputerAlpha,
	}
	transport := &objUnit.BattleShip{
		Uid: "transport", CurHP: 900, TotalHP: 900,
		CurPos: objPos.NewR(70, 50), BelongPlayer: faction.ComputerAlpha,
	}
	bb := &objUnit.BattleShip{
		Uid: "bb", CurHP: 2000, TotalHP: 2000,
		CurPos: objPos.NewR(80, 50), BelongPlayer: faction.ComputerAlpha,
	}
	manager := &MissionManager{
		state: &state.MissionState{
			Arena: state.MissionArenaState{
				Ships: map[string]*objUnit.BattleShip{
					wounded.Uid: wounded, transport.Uid: transport, bb.Uid: bb,
				},
			},
		},
		targetingPlan: targeting.Plan{
			BaseQueues: map[string]map[object.Type][]targeting.TargetRef{
				"base": {object.TypeShip: {{UID: "wounded"}, {UID: "transport"}, {UID: "bb"}}},
			},
		},
		targetingCursors: map[string]map[object.Type]int{},
	}

	loads := map[string]targetLoad{}
	counts := map[string]int{}
	for i := 0; i < 6; i++ {
		plane := &objUnit.Plane{
			Uid:          fmt.Sprintf("bomber-%d", i),
			Name:         preferTestPlaneName,
			Type:         objUnit.PlaneTypeDiveBomber,
			BelongShip:   "base",
			BelongPlayer: faction.HumanAlpha,
			CurPos:       objPos.NewR(50, 50),
			RemainRange:  1000,
			Weapon:       objUnit.PlaneWeapon{Bombs: []*objUnit.Releaser{{BulletName: preferTestBulletName}}},
		}
		uid, ok := manager.nextTargetUIDForPlane(plane, loads)
		if !ok {
			t.Fatalf("bomber %d got no target", i)
		}
		addAttackerLoad(loads, uid, "base", payloadDamage(plane))
		counts[uid]++
	}

	if counts["wounded"] != 1 || counts["transport"] != 3 || counts["bb"] != 2 {
		t.Fatalf("target counts = %v, want wounded=1 transport=3 bb=2", counts)
	}
}

// TestShipTargetSlotBudgetMatchesMissionTargets 验证对舰目标按「两倍残血 / 载弹」计算可接架数。
// 场景：Do217K 单机载弹 2×5000=10000；cargo 11468、destroyer 2286、cruiser 17031、battleship 37000。
// 预期：destroyer 1 架；cargo/cruiser 分别 2/3 架；battleship 7 架；200000 HP 的超级战列舰 40 架；
// 全部卡在「已分配伤害不超过 2×残血」，不再被旧的固定 4 架上限截断。
// 覆盖：targetHasSlotFor 的 TypeShip 分支反复加派到超过两倍残血为止，覆盖最少 1 架与高血量边界。
func TestShipTargetSlotBudgetMatchesMissionTargets(t *testing.T) {
	cases := []struct {
		name string
		hp   float64
		want int
	}{
		{"destroyer", 2286, 1},
		{"cargo", 11468, 2},
		{"cruiser", 17031, 3},
		{"battleship", 37000, 7},
		{"super battleship", 200000, 40},
		{"nearly dead", 1, 1},
	}
	for _, tc := range cases {
		ship := &objUnit.BattleShip{Uid: tc.name, CurHP: tc.hp, TotalHP: tc.hp}
		manager := &MissionManager{state: &state.MissionState{
			Arena: state.MissionArenaState{Ships: map[string]*objUnit.BattleShip{ship.Uid: ship}},
		}}
		loads := map[string]targetLoad{}
		got := 0
		for manager.targetHasSlotFor("base", object.TypeShip, ship.Uid, loads, 10000) {
			addAttackerLoad(loads, ship.Uid, "base", 10000)
			got++
			if got > 1000 {
				t.Fatalf("%s 名额计算没有收敛", tc.name)
			}
		}
		if got != tc.want {
			t.Fatalf("%s slots = %d, want %d", tc.name, got, tc.want)
		}
	}
}

// TestShipTargetSlotBudgetCapsAtTwiceRemainingHP 验证对舰预算卡在两倍残血。
// 场景：1000 HP 目标、500 载弹，已分配 3 架共 1500 伤害；再加一架到 2000，正好 2 倍残血。
// 预期：1500+500=2000 时允许；再加第 5 架到 2500 时拒绝，避免无限堆机。
// 覆盖：targetHasSlotFor 的 TypeShip 分支在 shipAttackerOverkillFactor=2.0 的边界。
func TestShipTargetSlotBudgetCapsAtTwiceRemainingHP(t *testing.T) {
	target := &objUnit.BattleShip{Uid: "target", CurHP: 1000, TotalHP: 1000}
	manager := &MissionManager{
		state: &state.MissionState{
			Arena: state.MissionArenaState{
				Ships: map[string]*objUnit.BattleShip{target.Uid: target},
			},
		},
	}
	loads := map[string]targetLoad{target.Uid: {
		planes: 3, damage: 1500,
		byBase: map[string]targetBaseLoad{"base": {planes: 3, damage: 1500}},
	}}
	if !manager.targetHasSlotFor("base", object.TypeShip, target.Uid, loads, 500) {
		t.Fatal("1500+500=2000 正好两倍残血，应允许加派")
	}
	addAttackerLoad(loads, target.Uid, "base", 500)
	if manager.targetHasSlotFor("base", object.TypeShip, target.Uid, loads, 500) {
		t.Fatal("2000+500 超过两倍残血，不应继续加派")
	}
}

// TestShipTargetSlotsScaleWithTargetHP 验证高血量对舰目标的飞机名额不再被固定 4 架上限截断。
// 场景：TestAntiAircraft 的 Duck 有 150000 HP，单机载弹按 1000 计；旧实现
// maxShipAttackersPerTarget=4 会让第 5 架起被拒绝，16 艘航母里只有 4 架能起飞，
// 其余航母全程不出动，表现为「飞机攻击欲望很弱」。
// 预期：已经分配 8 架、16 架后 targetHasSlotFor 仍返回 true（两倍残血额度为 300 架）；
// 失败意味着单一高血量目标再次被固定上限锁死。
// 覆盖：targetHasSlotFor 的 TypeShip 分支与已分配伤害累加，验证名额随目标 HP 增长。
func TestShipTargetSlotsScaleWithTargetHP(t *testing.T) {
	duck := &objUnit.BattleShip{Uid: "duck", CurHP: 150000, TotalHP: 150000}
	manager := &MissionManager{
		state: &state.MissionState{
			Arena: state.MissionArenaState{
				Ships: map[string]*objUnit.BattleShip{duck.Uid: duck},
			},
		},
	}
	loads := map[string]targetLoad{}
	for assigned := 0; assigned < 16; assigned++ {
		if !manager.targetHasSlotFor("base", object.TypeShip, duck.Uid, loads, 1000) {
			t.Fatalf("assigned=%d 时高血量目标不再接受飞机", assigned)
		}
		addAttackerLoad(loads, duck.Uid, "base", 1000)
	}
}

// TestShipTargetSlotBudgetUsesCommittedDamage 验证对舰名额看已分配伤害而不是飞机架数。
// 场景：2000 HP 目标已被 4 架各 100 伤害的飞机锁定（共 400 伤害），再派一架 500 载弹的飞机；
// 旧的「架数 < HP/单机载弹」实现会因 4 >= 2000/500 拒绝，尽管 400+500 远未溢出。
// 预期：targetHasSlotFor 返回 true；失败意味着混合载弹机群会被架数上限卡住，目标吃不满火力。
// 覆盖：targetHasSlotFor 的 TypeShip 分支用 byBase 中该基地的 damage 与残血比较的路径。
func TestShipTargetSlotBudgetUsesCommittedDamage(t *testing.T) {
	target := &objUnit.BattleShip{Uid: "target", CurHP: 2000, TotalHP: 2000}
	manager := &MissionManager{
		state: &state.MissionState{
			Arena: state.MissionArenaState{
				Ships: map[string]*objUnit.BattleShip{target.Uid: target},
			},
		},
	}
	loads := map[string]targetLoad{target.Uid: {
		planes: 4, damage: 400,
		byBase: map[string]targetBaseLoad{"base": {planes: 4, damage: 400}},
	}}
	if !manager.targetHasSlotFor("base", object.TypeShip, target.Uid, loads, 500) {
		t.Fatal("已分配 400 伤害、残血 2000 时，再派 500 载弹不应被拒绝")
	}
}

// TestShipTargetSlotBudgetIsPerBase 验证一个基地占满自身预算后不会阻止其他基地继续向同一目标派机。
// 场景：4000 HP 敌舰，base-a 已派 8 架共 8000 伤害（自身两倍残血预算用尽），base-b 尚未派机；
// 全局已分配 8000 伤害仍低于四倍残血的全局硬上限 16000。
// 预期：base-a 再加 1000 载弹被拒绝，base-b 的 1000 载弹仍被接受；失败意味着预算又变回全场共享，
// 先起飞的航母会再次把后续航母饿死，出现甲板满载却全程不出动的现象。
// 覆盖：targetHasSlotFor 的 TypeShip 分支中 byBase 基地预算，以及 shipAttackerGlobalOverkillFactor 全局兜底。
func TestShipTargetSlotBudgetIsPerBase(t *testing.T) {
	target := &objUnit.BattleShip{Uid: "target", CurHP: 4000, TotalHP: 4000}
	manager := &MissionManager{
		state: &state.MissionState{
			Arena: state.MissionArenaState{
				Ships: map[string]*objUnit.BattleShip{target.Uid: target},
			},
		},
	}
	loads := map[string]targetLoad{target.Uid: {
		planes: 8, damage: 8000,
		byBase: map[string]targetBaseLoad{"base-a": {planes: 8, damage: 8000}},
	}}

	if manager.targetHasSlotFor("base-a", object.TypeShip, target.Uid, loads, 1000) {
		t.Fatal("base-a 已用尽两倍残血预算，不应继续加派")
	}
	if !manager.targetHasSlotFor("base-b", object.TypeShip, target.Uid, loads, 1000) {
		t.Fatal("base-b 尚未派机，应能向同一目标派出自己的第一架")
	}
}

// TestClampTargetingCursorsSeedsDistinctStarts 验证多个基地首次拿到目标计划时从队列不同位置起手。
// 场景：3 个基地（UID a/b/c）共享同一份 [ship-0, ship-1, ship-2] 对舰队列，游标表为空。
// 预期：三个基地的对舰游标分别为 0/1/2，失败会让所有航母第一波同时砸向第一艘敌舰。
// 覆盖：clampTargetingCursors 对缺失游标的基地按排序后序号取模播种，同时保留已有游标的钳制路径。
func TestClampTargetingCursorsSeedsDistinctStarts(t *testing.T) {
	queue := []targeting.TargetRef{
		{UID: "ship-0", TargetType: object.TypeShip},
		{UID: "ship-1", TargetType: object.TypeShip},
		{UID: "ship-2", TargetType: object.TypeShip},
	}
	manager := &MissionManager{
		targetingPlan: targeting.Plan{
			BaseQueues: map[string]map[object.Type][]targeting.TargetRef{
				"a": {object.TypeShip: queue},
				"b": {object.TypeShip: queue},
				"c": {object.TypeShip: queue},
			},
		},
		targetingCursors: map[string]map[object.Type]int{},
	}

	manager.clampTargetingCursors()

	for idx, baseUID := range []string{"a", "b", "c"} {
		if cursor := manager.targetCursor(baseUID, object.TypeShip); cursor != idx {
			t.Fatalf("base %s cursor = %d, want %d", baseUID, cursor, idx)
		}
	}
}
