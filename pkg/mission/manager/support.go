package manager

import (
	"fmt"
	"sort"

	"github.com/samber/lo"

	instr "github.com/narasux/jutland/pkg/mission/instruction"
	objMark "github.com/narasux/jutland/pkg/mission/object/mark"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/utils/colorx"
)

// 更新游戏标识
func (m *MissionManager) updateGameMarks() {
	for markID, mark := range m.state.UI.GameMarks {
		mark.Life--

		// 检查游戏标识，如果生命值为 0，则删除
		if mark.Life <= 0 {
			delete(m.state.UI.GameMarks, markID)
		}
	}

	// 集结点设置失败提示倒计时
	if m.state.UI.RallySetFailedTick > 0 {
		m.state.UI.RallySetFailedTick--
	}
}

// 更新建筑物
func (m *MissionManager) updateBuildings() {
	// 增援点当然算是建筑物！
	for _, rp := range m.state.Arena.OrderedReinforcePoints() {
		if ship := rp.Update(
			m.state.Arena.ShipUidGenerators[rp.BelongPlayer],
			// FIXME 目前电脑玩家先不限制金钱
			lo.Ternary(rp.BelongPlayer == m.state.Player.CurPlayer, m.state.Player.CurFunds, 50000),
		); ship != nil {
			m.state.Arena.PutShip(ship)
			m.state.Stats.RecordShipBuilt(ship)
			m.markTargetingDirty()
			if rp.BelongPlayer == m.state.Player.CurPlayer {
				fundsCost, _ := objUnit.GetShipCost(ship.Name)
				m.state.Player.CurFunds -= fundsCost
				m.state.Stats.RecordFundsSpent(fundsCost)
			}
			// 战舰移动到集结点 & 随机散开 [-3, 3] 的范围。
			// 走寻路而不是直线指令：直线撞岸会被当作“已到达”而停在岸边，
			// 之后再也不会重试；抖动落点落在陆格上时退回集结点本身。
			x, y := objUnit.RandIntn(7)-3, objUnit.RandIntn(7)-3
			targetPos := objPos.New(rp.RallyPos.MX+x, rp.RallyPos.MY+y)
			if m.state.Core.MissionMD.MapCfg.Map.IsLand(targetPos.MX, targetPos.MY) {
				targetPos = rp.RallyPos
			}
			m.instructionSet.Add(instr.NewShipMovePath(ship.Uid, ship.CurPos, targetPos, ship.CurSpeed))
		}
	}

	// 陆地机场当然算是建筑物！自动生产推进（生产完成的飞机直接入库；
	// 出击中的按机型统计，与待命合计判断是否满编，只补充损失）
	var flyingByField map[string]map[string]int64
	if len(m.state.Arena.Airfields) > 0 {
		flyingByField = make(map[string]map[string]int64, len(m.state.Arena.Airfields))
		for _, plane := range m.state.Arena.Planes {
			if plane.BelongShip == "" || plane.CurHP <= 0 {
				continue
			}
			byName := flyingByField[plane.BelongShip]
			if byName == nil {
				byName = map[string]int64{}
				flyingByField[plane.BelongShip] = byName
			}
			byName[plane.Name]++
		}
	}
	for _, af := range m.state.Arena.OrderedAirfields() {
		flying := flyingByField[af.Uid]
		if flying == nil {
			flying = map[string]int64{}
		}
		completed := af.Update(
			// FIXME 目前电脑玩家先不限制金钱（与增援点保持一致）
			lo.Ternary(af.BelongPlayer == m.state.Player.CurPlayer, m.state.Player.CurFunds, int64(50000)),
			flying,
		)
		for _, planeName := range completed {
			m.state.Stats.RecordPlaneBuilt(af.BelongPlayer, planeName)
			if af.BelongPlayer == m.state.Player.CurPlayer {
				fundsCost, _ := objUnit.GetPlaneCost(planeName)
				m.state.Player.CurFunds -= fundsCost
				m.state.Stats.RecordFundsSpent(fundsCost)
			}
			af.StockPlane(planeName)
		}
	}

	// 油井当然算是建筑物！
	fontSize := float64(24)
	for _, op := range m.state.Arena.OrderedOilPlatforms() {
		text := fmt.Sprintf("+%d $", op.Yield)
		for _, ship := range m.state.Arena.OrderedShips() {
			if ship.Type != objUnit.ShipTypeCargo || ship.BelongPlayer != m.state.Player.CurPlayer {
				continue
			}

			// TODO 目前是只要货轮在油井附近就给钱，后续考虑开采 & 存储 & 货轮容量的设计
			if ship.CurPos.Near(op.Pos, float64(op.Radius)) {
				op.AddShip(ship)
			} else {
				op.RemoveShip(ship.Uid)
			}
		}

		loadingUIDs := make([]string, 0, len(op.LoadingOilShips))
		for uid := range op.LoadingOilShips {
			loadingUIDs = append(loadingUIDs, uid)
		}
		sort.Strings(loadingUIDs)
		for _, uid := range loadingUIDs {
			ship := op.LoadingOilShips[uid]
			// 如果货轮不在了，需要及时移除掉
			cargo, ok := m.state.Arena.Ships[uid]
			if !ok {
				op.RemoveShip(uid)
			} else if cargo.BelongPlayer == m.state.Player.CurPlayer && ship.Update() {
				m.state.Player.CurFunds += int64(ship.FundYield)
				m.state.Stats.RecordFundsEarned(int64(ship.FundYield))
				mark := objMark.NewText(cargo.CurPos, text, fontSize, colorx.Gold, 50)
				m.state.UI.GameMarks[mark.ID] = mark
			}
		}
	}
}

// 更新支援舰治疗逻辑
// 医疗船和维修船自动治疗范围内同阵营战舰（含自身），显示绿色浮动文字。
// 治疗间隔按游戏拍计时，与装填、移动共用同一模拟时钟。
func (m *MissionManager) updateHospitalShipHealing() {
	const healIntervalSeconds = 5
	nowTick := max(objUnit.SimTick(), 1)
	healTicks := objUnit.ReloadTicks(healIntervalSeconds)
	for _, ship := range m.state.Arena.OrderedShips() {
		// 只有存活的医疗船或维修船才能治疗
		if (ship.Type != objUnit.ShipTypeHospital && ship.Type != objUnit.ShipTypeRepair) ||
			ship.CurHP <= 0 {
			continue
		}
		// 检查距上次治疗是否已过 5 秒（按游戏拍换算）
		if ship.LastHealTick > 0 && nowTick-ship.LastHealTick < healTicks {
			continue
		}
		// 遍历同阵营战舰目标
		for _, target := range m.state.Arena.OrderedShips() {
			// 目标必须是同阵营、存活且未满血
			if target.BelongPlayer != ship.BelongPlayer || target.CurHP <= 0 || target.CurHP >= target.TotalHP {
				continue
			}
			// 检查目标是否在治疗范围内
			if !ship.CurPos.Near(target.CurPos, objUnit.HospitalShipEffectRange) {
				continue
			}
			// 恢复 HP（不超过上限）
			healAmount := ship.Length * ship.Width / 6
			target.CurHP = min(target.TotalHP, target.CurHP+healAmount)
			// 创建绿色浮动治疗文字
			text := fmt.Sprintf("+ %d HP", int(healAmount))
			mark := objMark.NewText(target.CurPos, text, 20, colorx.Green, 50)
			m.state.UI.GameMarks[mark.ID] = mark
		}
		// 治疗完成后更新冷却起点
		ship.LastHealTick = nowTick
	}
}
