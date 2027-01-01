package manager

import (
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
)

type renderShipBackup struct {
	ship     *objUnit.BattleShip
	pos      objPos.MapPos
	rotation float64
}

type renderPlaneBackup struct {
	plane    *objUnit.Plane
	pos      objPos.MapPos
	rotation float64
}

type renderBulletBackup struct {
	bullet   *objBullet.Bullet
	pos      objPos.MapPos
	rotation float64
}

type renderBoosterBackup struct {
	booster  *objBullet.Booster
	pos      objPos.MapPos
	rotation float64
}

type renderDecoyBackup struct {
	decoy    *objBullet.SubmarineDecoy
	pos      objPos.MapPos
	rotation float64
}

// renderInterpolationState 是慢档绘制插值的帧级状态。
// 速度只在这里影响渲染：任务以 0.5x 运行时，模拟每两帧才推进一拍，
// 就用上一拍与当前拍之间的中间位姿补足中间帧；碰撞和伤害仍读当前模拟值。
type renderInterpolationState struct {
	active bool
	alpha  float64

	shipBackups    []renderShipBackup
	planeBackups   []renderPlaneBackup
	bulletBackups  []renderBulletBackup
	boosterBackups []renderBoosterBackup
	decoyBackups   []renderDecoyBackup
}

// captureRenderPrev 在每个模拟拍开始前记录可绘制单位的当前位姿，作为下一帧插值的起点。
// 新生成单位在构造或放入战场时已经写入出生位姿；这里只覆盖已存在单位。
func (m *MissionManager) captureRenderPrev() {
	if m.state == nil {
		return
	}
	arena := &m.state.Arena
	for _, ship := range arena.Ships {
		if ship != nil {
			ship.CaptureRenderPrev()
		}
	}
	for _, ship := range arena.DestroyedShips {
		if ship != nil {
			ship.CaptureRenderPrev()
		}
	}
	for _, plane := range arena.Planes {
		if plane != nil {
			plane.UpdateVisualBank()
			plane.UpdateRotorVisual()
			plane.CaptureRenderPrev()
		}
	}
	for _, plane := range arena.DestroyedPlanes {
		if plane != nil {
			plane.CaptureRenderPrev()
		}
	}
	for _, bullet := range arena.ForwardingBullets {
		if bullet != nil {
			bullet.CaptureRenderPrev()
		}
	}
	for _, booster := range arena.Boosters {
		if booster != nil {
			booster.CaptureRenderPrev()
		}
	}
	for _, decoy := range arena.Decoys {
		if decoy != nil {
			decoy.CaptureRenderPrev()
		}
	}
}

// updateRenderInterpolation 根据任务状态和速度预算决定本帧是否补帧。
// 只在正式游戏、任务运行中且慢档时启用；标准/快档、暂停、地图/建筑/终端画面都直接画当前值。
func (m *MissionManager) updateRenderInterpolation() {
	active := !m.headless && m.state != nil && m.simulationSpeed() < 1 &&
		m.state.Core.MissionStatus == state.MissionRunning
	m.renderInterp.active = active
	if active {
		m.renderInterp.alpha = m.simAccumulator
	}
}

// begin 临时把可绘制单位的位姿替换为上一拍与当前拍之间的插值，供 Draw 使用。
// 调用方必须在绘制结束后调用 end 恢复模拟位姿；备份切片复用，避免每帧分配。
func (r *renderInterpolationState) begin(ms *state.MissionState) {
	if !r.active || r.alpha >= 1 || ms == nil {
		return
	}
	r.shipBackups = r.shipBackups[:0]
	r.planeBackups = r.planeBackups[:0]
	r.bulletBackups = r.bulletBackups[:0]
	r.boosterBackups = r.boosterBackups[:0]
	r.decoyBackups = r.decoyBackups[:0]

	arena := &ms.Arena
	for _, ship := range arena.Ships {
		r.backupShip(ship)
	}
	for _, ship := range arena.DestroyedShips {
		r.backupShip(ship)
	}
	for _, plane := range arena.Planes {
		r.backupPlane(plane)
	}
	for _, plane := range arena.DestroyedPlanes {
		r.backupPlane(plane)
	}
	for _, bullet := range arena.ForwardingBullets {
		r.backupBullet(bullet)
	}
	for _, booster := range arena.Boosters {
		r.backupBooster(booster)
	}
	for _, decoy := range arena.Decoys {
		r.backupDecoy(decoy)
	}
}

func (r *renderInterpolationState) backupShip(ship *objUnit.BattleShip) {
	if ship == nil {
		return
	}
	pos, rotation := ship.RenderTransform(r.alpha)
	r.shipBackups = append(r.shipBackups, renderShipBackup{
		ship: ship, pos: ship.CurPos, rotation: ship.CurRotation,
	})
	ship.CurPos, ship.CurRotation = pos, rotation
}

func (r *renderInterpolationState) backupPlane(plane *objUnit.Plane) {
	if plane == nil {
		return
	}
	pos, rotation := plane.RenderTransform(r.alpha)
	r.planeBackups = append(r.planeBackups, renderPlaneBackup{
		plane: plane, pos: plane.CurPos, rotation: plane.CurRotation,
	})
	plane.CurPos, plane.CurRotation = pos, rotation
}

func (r *renderInterpolationState) backupBullet(bullet *objBullet.Bullet) {
	if bullet == nil {
		return
	}
	pos, rotation := bullet.RenderTransform(r.alpha)
	r.bulletBackups = append(r.bulletBackups, renderBulletBackup{
		bullet: bullet, pos: bullet.CurPos, rotation: bullet.Rotation,
	})
	bullet.CurPos, bullet.Rotation = pos, rotation
}

func (r *renderInterpolationState) backupBooster(booster *objBullet.Booster) {
	if booster == nil {
		return
	}
	pos, rotation := booster.RenderTransform(r.alpha)
	r.boosterBackups = append(r.boosterBackups, renderBoosterBackup{
		booster: booster, pos: booster.Pos, rotation: booster.Rotation,
	})
	booster.Pos, booster.Rotation = pos, rotation
}

func (r *renderInterpolationState) backupDecoy(decoy *objBullet.SubmarineDecoy) {
	if decoy == nil {
		return
	}
	pos, rotation := decoy.RenderTransform(r.alpha)
	r.decoyBackups = append(r.decoyBackups, renderDecoyBackup{
		decoy: decoy, pos: decoy.Pos, rotation: decoy.Rotation,
	})
	decoy.Pos, decoy.Rotation = pos, rotation
}

// end 把 begin 临时替换的模拟位姿全部还原；逆序恢复可容忍同一对象重复出现在列表中。
func (r *renderInterpolationState) end() {
	for i := len(r.shipBackups) - 1; i >= 0; i-- {
		b := r.shipBackups[i]
		b.ship.CurPos, b.ship.CurRotation = b.pos, b.rotation
	}
	for i := len(r.planeBackups) - 1; i >= 0; i-- {
		b := r.planeBackups[i]
		b.plane.CurPos, b.plane.CurRotation = b.pos, b.rotation
	}
	for i := len(r.bulletBackups) - 1; i >= 0; i-- {
		b := r.bulletBackups[i]
		b.bullet.CurPos, b.bullet.Rotation = b.pos, b.rotation
	}
	for i := len(r.boosterBackups) - 1; i >= 0; i-- {
		b := r.boosterBackups[i]
		b.booster.Pos, b.booster.Rotation = b.pos, b.rotation
	}
	for i := len(r.decoyBackups) - 1; i >= 0; i-- {
		b := r.decoyBackups[i]
		b.decoy.Pos, b.decoy.Rotation = b.pos, b.rotation
	}
	clear(r.shipBackups)
	clear(r.planeBackups)
	clear(r.bulletBackups)
	clear(r.boosterBackups)
	clear(r.decoyBackups)
	r.shipBackups = r.shipBackups[:0]
	r.planeBackups = r.planeBackups[:0]
	r.bulletBackups = r.bulletBackups[:0]
	r.boosterBackups = r.boosterBackups[:0]
	r.decoyBackups = r.decoyBackups[:0]
}
