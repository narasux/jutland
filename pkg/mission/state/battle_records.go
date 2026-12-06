package state

import (
	"github.com/narasux/jutland/pkg/mission/faction"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

// BattleCombatant 战报归因用的参战单位标识。
type BattleCombatant struct {
	Player  faction.Player
	UID     string
	Name    string
	Type    string
	IsPlane bool
}

// BattleRecordUnit 一条「之最」纪录的快照。
// 舰艇按 UID 区分实例；飞机按机型聚合，UID 为空。
type BattleRecordUnit struct {
	UID     string
	Name    string
	Type    string
	IsPlane bool
	// Value 主值：击沉艘数 / 击落架数 / 累计伤害 / 单发伤害 / 被击沉吨位
	Value float64
	// Count 击沉艘数或击落架数
	Count int
	// Tonnage 最佳击沉累计吨位
	Tonnage float64
	Tick    int64
	Alive   bool
	// Hit 最高单发对应的武器信息
	Hit objUnit.HitInfo
	// TargetIsPlane 最高单发的目标是否是飞机
	TargetIsPlane bool
	// Killer 最大战果的击沉者
	Killer BattleCombatant
}

// BattleRecords 单一阵营的六条「之最」。
type BattleRecords struct {
	BestSink      BattleRecordUnit
	BestShootDown BattleRecordUnit
	TopDamage     BattleRecordUnit
	TopTaken      BattleRecordUnit
	TopHit        BattleRecordUnit
	BiggestKill   BattleRecordUnit
}

// battleTally 按攻击者累计的本局输出与击杀，只在事件点更新。
type battleTally struct {
	damageDealt float64
	sinkCount   int
	sinkTonnage float64
	planeKills  int
}

// battleRecordUID 返回纪录里展示的 UID：舰艇按实例，飞机按机型聚合所以留空。
func battleRecordUID(c BattleCombatant) string {
	if c.IsPlane {
		return ""
	}
	return c.UID
}

// battleTallyKey 返回攻击者的累计键：舰按实例，飞机按机型聚合。
func battleTallyKey(c BattleCombatant) string {
	if c.IsPlane {
		return "plane/" + c.Name
	}
	if c.UID != "" {
		return "ship/" + c.UID
	}
	return "ship-name/" + c.Name
}

// tally 返回该阵营中此攻击者的累计记录，缺失时创建。
func (s *BattleSideStats) tally(c BattleCombatant) *battleTally {
	if s.tallies == nil {
		s.tallies = map[string]*battleTally{}
	}
	key := battleTallyKey(c)
	t := s.tallies[key]
	if t == nil {
		t = &battleTally{}
		s.tallies[key] = t
	}
	return t
}

// isSunk 判断该舰是否已经沉没，避免沉没舰的在飞弹药把纪录刷回「存活」。
func (s *BattleSideStats) isSunk(c BattleCombatant) bool {
	if c.IsPlane || c.UID == "" || s.sunk == nil {
		return false
	}
	_, ok := s.sunk[c.UID]
	return ok
}

// RecordDamageDealt 累计攻击者的实际输出并刷新最高单发。
// damage 为本次命中的 applied（含溢出），与 BattleSideStats.DamageDealt 同口径。
func (s *BattleStats) RecordDamageDealt(
	actor, target BattleCombatant, damage float64, hit objUnit.HitInfo, tick int64,
) {
	if !(damage > 0) || actor.Name == "" || actor.Player == "" {
		return
	}
	stats := s.side(actor.Player)
	tally := stats.tally(actor)
	tally.damageDealt += damage
	if tally.damageDealt > stats.Records.TopDamage.Value {
		stats.Records.TopDamage = BattleRecordUnit{
			UID: battleRecordUID(actor), Name: actor.Name, Type: actor.Type, IsPlane: actor.IsPlane,
			Value: tally.damageDealt, Tick: tick, Alive: !stats.isSunk(actor),
		}
	}
	if damage > stats.Records.TopHit.Value {
		hit.Damage = damage
		stats.Records.TopHit = BattleRecordUnit{
			UID: battleRecordUID(actor), Name: actor.Name, Type: actor.Type, IsPlane: actor.IsPlane,
			Value: damage, Tick: tick, Alive: !stats.isSunk(actor),
			Hit: hit, TargetIsPlane: target.IsPlane,
		}
	}
}

// RecordDamageTaken 刷新最高承伤；只统计舰艇，total 为目标当前累计承伤。
func (s *BattleStats) RecordDamageTaken(target BattleCombatant, total float64, tick int64) {
	if !(total > 0) || target.Name == "" || target.Player == "" || target.IsPlane {
		return
	}
	stats := s.side(target.Player)
	if total <= stats.Records.TopTaken.Value {
		return
	}
	stats.Records.TopTaken = BattleRecordUnit{
		UID: target.UID, Name: target.Name, Type: target.Type,
		Value: total, Tick: tick, Alive: !stats.isSunk(target),
	}
}

// RecordShipSink 记录一次击沉：刷新最佳击沉与最大战果。
// 最佳击沉按击沉艘数比较，吨位作为次级比较。
func (s *BattleStats) RecordShipSink(
	killer, victim BattleCombatant, tonnage float64, tick int64,
) {
	if killer.Name == "" || killer.Player == "" || killer.Player == victim.Player {
		return
	}
	stats := s.side(killer.Player)
	tally := stats.tally(killer)
	tally.sinkCount++
	tally.sinkTonnage += tonnage
	best := &stats.Records.BestSink
	if tally.sinkCount > best.Count ||
		(tally.sinkCount == best.Count && tally.sinkTonnage > best.Tonnage) {
		*best = BattleRecordUnit{
			UID: battleRecordUID(killer), Name: killer.Name, Type: killer.Type, IsPlane: killer.IsPlane,
			Value: float64(tally.sinkCount), Count: tally.sinkCount, Tonnage: tally.sinkTonnage,
			Tick: tick, Alive: !stats.isSunk(killer),
		}
	}
	biggest := &stats.Records.BiggestKill
	if tonnage > biggest.Value {
		*biggest = BattleRecordUnit{
			UID: victim.UID, Name: victim.Name, Type: victim.Type,
			Value: tonnage, Tonnage: tonnage, Tick: tick,
			Killer: BattleCombatant{
				Player: killer.Player, UID: battleRecordUID(killer), Name: killer.Name,
				Type: killer.Type, IsPlane: killer.IsPlane,
			},
		}
	}
}

// RecordPlaneShootDown 记录一次击落；舰的防空火力与飞机的空战战果分开累计。
func (s *BattleStats) RecordPlaneShootDown(
	killer, victim BattleCombatant, tick int64,
) {
	if killer.Name == "" || killer.Player == "" || killer.Player == victim.Player {
		return
	}
	stats := s.side(killer.Player)
	tally := stats.tally(killer)
	tally.planeKills++
	best := &stats.Records.BestShootDown
	if tally.planeKills <= best.Count {
		return
	}
	*best = BattleRecordUnit{
		UID: battleRecordUID(killer), Name: killer.Name, Type: killer.Type, IsPlane: killer.IsPlane,
		Value: float64(tally.planeKills), Count: tally.planeKills, Tick: tick,
		Alive: !stats.isSunk(killer),
	}
}

// MarkShipSunk 把该舰持有的纪录标记为已沉，并记住 UID 供后续命中判定使用。
func (s *BattleStats) MarkShipSunk(player faction.Player, uid string) {
	if uid == "" {
		return
	}
	stats := s.side(player)
	if stats.sunk == nil {
		stats.sunk = map[string]struct{}{}
	}
	stats.sunk[uid] = struct{}{}
	for _, record := range []*BattleRecordUnit{
		&stats.Records.BestSink,
		&stats.Records.BestShootDown,
		&stats.Records.TopDamage,
		&stats.Records.TopTaken,
		&stats.Records.TopHit,
	} {
		if !record.IsPlane && record.UID == uid {
			record.Alive = false
		}
	}
}
