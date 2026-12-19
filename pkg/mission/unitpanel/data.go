package unitpanel

import (
	"math/bits"
	"slices"
	"sort"
	"strconv"
	"strings"

	objBuilding "github.com/narasux/jutland/pkg/mission/object/building"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
)

// selectedAirfield 返回仍存在的选中机场；未选中时返回 nil。
func selectedAirfield(ms *state.MissionState) *objBuilding.Airfield {
	if ms.Interaction.SelectedAirfieldUid == "" {
		return nil
	}
	for _, af := range ms.Arena.Airfields {
		if af.Uid == ms.Interaction.SelectedAirfieldUid {
			return af
		}
	}
	return nil
}

// airfieldSquadRow 是驻场机队单机型的展示行（兼作生产机型选择行）。
type airfieldSquadRow struct {
	Name      string
	Stock     int64 // 机库库存
	Max       int64 // 编制上限
	Flying    int64 // 空中数量
	Lost      int64 // 累计损失
	Producing bool  // 是否为当前生产机型（满编自动顺延后的实际生产机型）
	Progress  int   // 生产进度百分比（0-100，非生产机型为 0）
}

// airfieldSquadRows 统计选中机场各机型的库存、出击与损失数量及生产进度。
func airfieldSquadRows(ms *state.MissionState, af *objBuilding.Airfield) []airfieldSquadRow {
	flying := map[string]int64{}
	for _, plane := range ms.Arena.Planes {
		if plane.BelongShip == af.Uid && plane.CurHP > 0 {
			flying[plane.Name]++
		}
	}
	target := af.ProducingTargetIdx(flying)
	rows := make([]airfieldSquadRow, 0, len(af.Aircraft.Groups))
	for idx, group := range af.Aircraft.Groups {
		rows = append(rows, airfieldSquadRow{
			Name:   group.Name,
			Stock:  group.CurCount,
			Max:    group.MaxCount,
			Flying: flying[group.Name],
			Lost:   af.Losses[group.Name],
			// 待命 + 出击 < 上限才生产（只补充损失）；指定机型满编后
			// 自动顺延到下一个未满编机型，全部满编则无人标记
			Producing: idx == target,
			Progress:  af.ProductionProgress(group.Name),
		})
	}
	return rows
}

// airfieldCapacityFull 全部机型满编（待命 + 出击 >= 上限）：无可生产机型。
func airfieldCapacityFull(rows []airfieldSquadRow) bool {
	for _, row := range rows {
		if row.Stock+row.Flying < row.Max {
			return false
		}
	}
	return len(rows) > 0
}

// fundsLow 判断己方机场是否因资金不足而无法开工 / 暂停生产（与生产逻辑
// 一致：按当前应生产机型的单价判断，满编顺延后即顺延后的机型；全部满编时
// 无生产，不提示；敌方机场不提示）。
func fundsLow(ms *state.MissionState, af *objBuilding.Airfield) bool {
	if af.BelongPlayer != ms.Player.CurPlayer || len(af.Aircraft.Groups) == 0 {
		return false
	}
	flying := map[string]int64{}
	for _, plane := range ms.Arena.Planes {
		if plane.BelongShip == af.Uid && plane.CurHP > 0 {
			flying[plane.Name]++
		}
	}
	target := af.ProducingTargetIdx(flying)
	// 全部满编：没有生产，不需要资金提示
	if target < 0 {
		return false
	}
	group := af.Aircraft.Groups[target]
	fundsCost, _ := objUnit.GetPlaneCost(group.Name)
	return ms.Player.CurFunds < fundsCost
}

type toggleState int

const (
	toggleAllowed toggleState = iota
	toggleDisabled
	toggleMixed
)

// weaponMountSide 是炮位/鱼雷管可射方向或舷别，用于面板标注。
type weaponMountSide uint8

const (
	// mountSideBoth 双舷：左右射界都可用。
	mountSideBoth weaponMountSide = iota
	// mountSidePort 左舷。
	mountSidePort
	// mountSideStarboard 右舷。
	mountSideStarboard
	// mountSideForward 前向：射界只覆盖舰艏方向。
	mountSideForward
	// mountSideAft 后向：射界只覆盖舰艉方向。
	mountSideAft
)

// missileRole 是导弹发射装置承担的任务类型，面板按用途区分展示。
type missileRole uint8

const (
	// missileRoleAntiAircraft 舰空导弹（只打飞机）。
	missileRoleAntiAircraft missileRole = iota
	// missileRoleAntiShip 反舰导弹（只打舰船）。
	missileRoleAntiShip
	// missileRoleAntiSubmarine 反潜导弹（主要反潜，近程可应急对舰）。
	missileRoleAntiSubmarine
	// missileRoleMulti 多用途导弹（可打多种目标）。
	missileRoleMulti
	// missileRoleVLS 垂发：按 loadout 装填的发射架（单型或多型），逐型弹药在明细行里分组展示。
	missileRoleVLS
)

// weaponMountRow 是单个炮位/发射装置或同型号聚合行的展示数据。
type weaponMountRow struct {
	// pos 是相对舰体中心的位置，只用于按艏→艉排序。
	pos float64
	// name 是展示名：导弹用本地化名称，火炮用型号短标签（如「25mm×3 Type96」）。
	name string
	// key 是火炮型号的原始武器名，仅用于同型号聚合。
	key  string
	side weaponMountSide
	role missileRole
	// pointDefense 是近防导弹发射架，面板排在所有其他导弹之后。
	pointDefense bool
	// steps 是 0-8 档装填进度，8 表示已装填完成。
	steps    uint8
	capacity int
	rounds   int
	// cellCount 是物理弹仓单元数（如 Mk41 72 格）；0 表示一弹一格。
	cellCount int
	// progress 是该行聚合后的最快就绪进度（0-1）。
	progress      float64
	disabledCount int
	ready         bool
	disabled      bool
	// loadStart / loadCount 是主炮/副炮行内各炮位装填档位在 Panel.weaponLoads 中的区间；
	// loadCount=0 表示该行按型号聚合，只画一根聚合装填条。
	loadStart int
	loadCount int
	// ammo 是导弹发射架剩余弹量；empty 表示备弹打空、不再装填。
	ammo  uint16
	empty bool
	// loadout 是混装垂发逐型弹药的展示行；单型发射架为空。
	loadout []missileLoadoutRow
}

// pipCells 返回弹仓在面板上绘制的格子数：配置了物理单元数时按单元绘制，否则一弹一格。
func (m weaponMountRow) pipCells() int {
	if m.cellCount > 0 {
		return m.cellCount
	}
	return m.capacity
}

// missileLoadoutRow 是混装垂发内一型导弹的展示行：用途、图鉴展示名与逐型余弹。
type missileLoadoutRow struct {
	role     missileRole
	name     string
	rounds   int
	capacity int
}

// rocketTypeRow 是同一型号火箭发射器聚合后的展示行。
// 火箭炮位可能多达十余座，逐座展开会撑爆面板；这里按型号合并，
// 用“就绪/总数 + 本轮余弹”表达整型的装填状态。
type rocketTypeRow struct {
	// key 是发射器模板名，仅用于同型号聚合。
	key string
	// role 是按可打击目标推导的用途，沿用导弹的用途标签与配色。
	role missileRole
	// salvo 是单座发射器一轮装填的火箭数（RocketCount）。
	salvo int
	// ready / equipped 是就绪座数与同型总座数。
	ready    int
	equipped int
	// rounds 是同型各座当前一轮的待发弹合计；整轮装填中的座计 0。
	rounds int
	// disabledCount 是同型中因总开关/战损不可用的座数。
	disabledCount int
	// progress 是同型中装填最靠前一座的进度（0-1），用于聚合灯。
	progress float64
	// steps 是 0-8 档聚合装填进度，8 表示该型至少有一座可发射。
	steps    uint8
	disabled bool
}

// weaponGroupRow 是一类武器的展示数据。
// detail 为 true 时展开逐型号/逐发射架明细，否则保持一行汇总。
type weaponGroupRow struct {
	Type       objUnit.WeaponType
	Toggle     toggleState
	Equipped   int
	Ready      int
	Progress   float64
	MountStart int
	MountCount int
	// sideCount 是主炮/副炮聚合行中出现的舷别数；大于 1 时明细行标注左/右舷。
	sideCount uint8
	// Ammo 是导弹类武器的剩余备弹合计；其他武器不适用。
	Ammo   int
	detail bool
	// switchOnly 表示只画一个启停开关（多选舰队），不展示任何装填进度。
	switchOnly bool
}

// weaponProgressSteps 是装填进度灯的分档数量：0-7 表示装填中，8 表示完成。
const weaponProgressSteps = 8

// weaponLoadDisabled 是主炮/副炮逐炮位装填档位里的禁用标记（正常档位为 0-8）。
const weaponLoadDisabled uint8 = 255

// weaponProgressStepsOf 把 [0,1] 装填进度量化为 0-8 档。
func weaponProgressStepsOf(progress float64) uint8 {
	if progress >= 1 {
		return weaponProgressSteps
	}
	steps := int(progress * weaponProgressSteps)
	if steps < 0 {
		steps = 0
	}
	if steps > weaponProgressSteps-1 {
		steps = weaponProgressSteps - 1
	}
	return uint8(steps)
}

// firingArcMountSide 根据左右射界判断炮位/发射管可射舷别。
// 一侧射界为空（Start == End）表示该武器只能射另一侧；两侧都有射界视为双舷。
func firingArcMountSide(left, right objUnit.FiringArc) weaponMountSide {
	leftEmpty := left.Start == left.End
	rightEmpty := right.Start == right.End
	switch {
	case leftEmpty && !rightEmpty:
		return mountSideStarboard
	case rightEmpty && !leftEmpty:
		return mountSidePort
	default:
		return mountSideBoth
	}
}

// gunMountSide 根据左右射界判断炮位可射舷别。
func gunMountSide(g *objUnit.Gun) weaponMountSide {
	return firingArcMountSide(g.LeftFiringArc, g.RightFiringArc)
}

// firingArcWithinRange 判断射界区间是否完全落在 [min, max] 内；空射界（Start == End）视为满足。
func firingArcWithinRange(arc objUnit.FiringArc, min, max float64) bool {
	if arc.Start == arc.End {
		return true
	}
	return arc.Start >= min && arc.End <= max
}

// torpedoAimHalfAngleDegrees 是艏/艉固定鱼雷管射界的半锥角。
// 配置的舰艏管都落在艏前 ±45°（艇艏）或艉后 ±45°（艇艉），舷侧可回旋发射管覆盖两侧，不在此范围。
const torpedoAimHalfAngleDegrees = 45.0

// torpedoMountSide 根据鱼雷管左右射界判断可射方向：
// 只覆盖艏前 ±45° 为前向，只覆盖艉后 ±45° 为后向，其余沿用左舷/右舷/双舷。
func torpedoMountSide(lc *objUnit.TorpedoLauncher) weaponMountSide {
	hasArc := lc.LeftFiringArc.Start != lc.LeftFiringArc.End ||
		lc.RightFiringArc.Start != lc.RightFiringArc.End
	if hasArc &&
		firingArcWithinRange(lc.LeftFiringArc, 360-torpedoAimHalfAngleDegrees, 360) &&
		firingArcWithinRange(lc.RightFiringArc, 0, torpedoAimHalfAngleDegrees) {
		return mountSideForward
	}
	if hasArc &&
		firingArcWithinRange(lc.LeftFiringArc, 180, 180+torpedoAimHalfAngleDegrees) &&
		firingArcWithinRange(lc.RightFiringArc, 180-torpedoAimHalfAngleDegrees, 180) {
		return mountSideAft
	}
	return firingArcMountSide(lc.LeftFiringArc, lc.RightFiringArc)
}

// mountSideRank 是面板展示顺序：前向、左舷、右舷、双舷、后向。
func mountSideRank(side weaponMountSide) int {
	switch side {
	case mountSideForward:
		return 0
	case mountSidePort:
		return 1
	case mountSideStarboard:
		return 2
	case mountSideBoth:
		return 3
	case mountSideAft:
		return 4
	default:
		return 3
	}
}

// missileMountRole 根据装填方式与可打击目标推导导弹发射装置用途。
// 按 loadout 装填的发射架统一算垂发，不论单型还是多型。
func missileMountRole(m *objUnit.MissileLauncher) missileRole {
	if len(m.Loadout) > 0 {
		return missileRoleVLS
	}
	return missileRoleOf(m.AntiAircraft, m.AntiShip, m.AntiSubmarine)
}

// launcherCellCount 返回面板绘制格子用的物理单元数；多型混装、未配置或不能整除时回退为一弹一格。
func launcherCellCount(m *objUnit.MissileLauncher, capacity int) int {
	if len(m.Loadout) > 1 || m.CellCount <= 0 || m.CellCount > capacity || capacity%m.CellCount != 0 {
		return 0
	}
	return m.CellCount
}

// missileRoleOf 按可打击目标推导导弹用途；发射架与混装垂发的逐型弹药共用。
func missileRoleOf(antiAircraft, antiShip, antiSubmarine bool) missileRole {
	switch {
	case antiAircraft && !antiShip && !antiSubmarine:
		return missileRoleAntiAircraft
	case antiShip && !antiAircraft && !antiSubmarine:
		return missileRoleAntiShip
	case antiSubmarine && !antiAircraft && !antiShip:
		return missileRoleAntiSubmarine
	default:
		return missileRoleMulti
	}
}

// weaponHasMountDetail 判断该武器类型是否展开明细。
// 主炮/副炮按型号与舷别聚合，防空炮按型号聚合；鱼雷/导弹逐发射装置展开。
func weaponHasMountDetail(weaponType objUnit.WeaponType) bool {
	switch weaponType {
	case objUnit.WeaponTypeMainGun, objUnit.WeaponTypeSecondaryGun,
		objUnit.WeaponTypeAntiAircraftGun, objUnit.WeaponTypeTorpedo,
		objUnit.WeaponTypeRocket, objUnit.WeaponTypeMissile:
		return true
	default:
		return false
	}
}

// fillWeaponMount 写入单个炮位的装填档位；禁用炮位不显示装填态。
func fillWeaponMount(mount *weaponMountRow, ready bool, progress float64, disabled bool) {
	if disabled {
		mount.disabled = true
		return
	}
	mount.ready = ready
	if ready {
		mount.steps = weaponProgressSteps
		return
	}
	mount.steps = weaponProgressStepsOf(progress)
}

// buildWeaponSnapshot 重建武器分区展示数据。
// 单选时主炮/副炮/鱼雷/导弹逐炮位展开，防空炮与火箭炮按型号聚合，多选舰队保持汇总行。
// 数据写入 Panel 上复用的切片，稳态下除导弹/鱼雷名查表外不产生额外分配。
func (p *Panel) buildWeaponSnapshot(ms *state.MissionState, now int64) {
	p.weaponGroups = p.weaponGroups[:0]
	p.weaponMounts = p.weaponMounts[:0]
	p.weaponLoads = p.weaponLoads[:0]
	p.rocketRows = p.rocketRows[:0]
	ships := selectedShips(ms)
	if len(ships) == 0 {
		return
	}
	detailable := len(ships) == 1
	for _, weaponType := range equippedWeaponTypes(ships) {
		group := weaponGroupRow{Type: weaponType, Progress: 1}
		equipped, disabled := 0, 0
		for _, ship := range ships {
			if !hasWeapon(ship, weaponType) {
				continue
			}
			equipped++
			if weaponDisabled(ship, weaponType) {
				disabled++
			}
		}
		switch {
		case disabled == 0:
			group.Toggle = toggleAllowed
		case disabled == equipped:
			group.Toggle = toggleDisabled
		default:
			group.Toggle = toggleMixed
		}
		switch {
		case !detailable:
			// 多选舰队时装填进度无法合并（取平均没有意义），只保留武器类型开关。
			group.switchOnly = true
		case weaponHasMountDetail(weaponType):
			p.appendWeaponMounts(ships[0], weaponType, now, &group)
		default:
			p.appendWeaponSummary(ships, weaponType, now, &group)
		}
		p.weaponGroups = append(p.weaponGroups, group)
	}
}

// appendWeaponMounts 追加一类武器的明细行。
func (p *Panel) appendWeaponMounts(
	ship *objUnit.BattleShip, weaponType objUnit.WeaponType, now int64, group *weaponGroupRow,
) {
	group.detail = true
	group.MountStart = len(p.weaponMounts)
	groupDisabled := weaponDisabled(ship, weaponType)
	if weaponType == objUnit.WeaponTypeRocket {
		group.MountStart = len(p.rocketRows)
		p.appendRocketTypeRows(ship.Weapon.Rockets, now, groupDisabled, group)
		return
	}
	switch weaponType {
	case objUnit.WeaponTypeMainGun, objUnit.WeaponTypeSecondaryGun:
		guns := ship.Weapon.MainGuns
		if weaponType == objUnit.WeaponTypeSecondaryGun {
			guns = ship.Weapon.SecondaryGuns
		}
		p.appendGunTypeRows(guns, now, groupDisabled, true, group)
	case objUnit.WeaponTypeAntiAircraftGun:
		p.appendGunTypeRows(ship.Weapon.AntiAircraftGuns, now, groupDisabled, false, group)
	case objUnit.WeaponTypeTorpedo:
		for _, launcher := range ship.Weapon.Torpedoes {
			status := launcher.MountStatus(now)
			mount := weaponMountRow{
				pos:      launcher.PosPercent,
				side:     torpedoMountSide(launcher),
				name:     objBullet.DisplayName(launcher.BulletName),
				capacity: status.Capacity,
				rounds:   status.Rounds,
			}
			fillWeaponMount(&mount, status.Ready, status.Progress, groupDisabled || launcher.Disable)
			p.weaponMounts = append(p.weaponMounts, mount)
		}
		mounts := p.weaponMounts[group.MountStart:]
		slices.SortFunc(mounts, weaponMountOrder)
	case objUnit.WeaponTypeMissile:
		for _, launcher := range ship.Weapon.Missiles {
			status := launcher.MountStatus(now)
			// 空发射架没有弹种名，用发射架自己的显示名兜底，避免面板出现空白行。
			name := objBullet.DisplayName(launcher.PrimaryBulletName())
			if name == "" {
				name = launcher.DisplayName
			}
			if name == "" {
				name = "VLS"
			}
			mount := weaponMountRow{
				pos:          launcher.PosPercent,
				role:         missileMountRole(launcher),
				pointDefense: launcher.PointDefense,
				name:         name,
				capacity:     status.Capacity,
				rounds:       status.RoundsLeft,
				cellCount:    launcherCellCount(launcher, status.Capacity),
				ammo:         uint16(min(status.Ammo, 65535)),
				empty:        status.Empty,
			}
			// 多型混装再按用途逐型分组；单型垂发只保留一行（型号 + 总余弹），
			// 避免把前面的 64 格写成「舰空」。
			if len(launcher.Loadout) > 1 {
				mount.loadout = make([]missileLoadoutRow, 0, len(launcher.Loadout))
				for index := range launcher.Loadout {
					ammo := &launcher.Loadout[index]
					mount.loadout = append(mount.loadout, missileLoadoutRow{
						role:     missileRoleOf(ammo.AntiAircraft, ammo.AntiShip, ammo.AntiSubmarine),
						name:     objBullet.DisplayName(ammo.BulletName),
						rounds:   max(0, ammo.Loaded+ammo.Spare),
						capacity: ammo.Count,
					})
				}
			}
			if status.Empty {
				mount.ready = false
				mount.steps = 0
			} else {
				fillWeaponMount(&mount, status.Ready, status.Progress, groupDisabled || launcher.Disable)
			}
			group.Ammo += status.Ammo
			p.weaponMounts = append(p.weaponMounts, mount)
		}
		mounts := p.weaponMounts[group.MountStart:]
		slices.SortFunc(mounts, missileMountOrder)
	}
	mounts := p.weaponMounts[group.MountStart:]
	if weaponType == objUnit.WeaponTypeMainGun || weaponType == objUnit.WeaponTypeSecondaryGun {
		slices.SortStableFunc(mounts, func(a, b weaponMountRow) int {
			return mountSideRank(a.side) - mountSideRank(b.side)
		})
	}
	group.MountCount = len(mounts)
	if weaponType == objUnit.WeaponTypeMainGun || weaponType == objUnit.WeaponTypeSecondaryGun ||
		weaponType == objUnit.WeaponTypeAntiAircraftGun {
		// 火炮的一行代表一个型号（主炮/副炮还分舷别），就绪数按炮位合计。
		var sideMask uint8
		for index := range mounts {
			group.Equipped += mounts[index].capacity
			group.Ready += mounts[index].rounds
			if weaponType != objUnit.WeaponTypeAntiAircraftGun {
				sideMask |= 1 << mounts[index].side
			}
		}
		if weaponType != objUnit.WeaponTypeAntiAircraftGun {
			group.sideCount = uint8(bits.OnesCount8(sideMask))
		}
		return
	}
	for index := range mounts {
		group.Equipped++
		if mounts[index].ready {
			group.Ready++
		}
	}
}

// appendRocketTypeRows 把同型号火箭发射器聚合成一行：就绪座数、本轮余弹与最快装填进度。
// 火箭炮位可达十余座，逐座展开会把面板顶出屏幕；同型号的装填相位通常一致，按型聚合更易读。
func (p *Panel) appendRocketTypeRows(
	launchers []*objUnit.RocketLauncher, now int64, groupDisabled bool, group *weaponGroupRow,
) {
	for _, launcher := range launchers {
		status := launcher.MountStatus(now)
		rowIndex := -1
		for index := group.MountStart; index < len(p.rocketRows); index++ {
			if p.rocketRows[index].key == launcher.Name {
				rowIndex = index
				break
			}
		}
		if rowIndex < 0 {
			p.rocketRows = append(p.rocketRows, rocketTypeRow{
				key:   launcher.Name,
				role:  missileRoleOf(launcher.AntiAircraft, launcher.AntiShip, launcher.AntiSubmarine),
				salvo: status.Capacity,
			})
			rowIndex = len(p.rocketRows) - 1
		}
		row := &p.rocketRows[rowIndex]
		row.equipped++
		if groupDisabled || launcher.Disable {
			row.disabledCount++
			continue
		}
		row.rounds += status.Rounds
		if status.Ready {
			row.ready++
			continue
		}
		if status.Progress > row.progress {
			row.progress = status.Progress
		}
	}
	for index := group.MountStart; index < len(p.rocketRows); index++ {
		row := &p.rocketRows[index]
		active := row.equipped - row.disabledCount
		switch {
		case active <= 0:
			row.disabled = true
			row.steps = 0
		case row.ready >= active:
			row.steps = weaponProgressSteps
		default:
			row.steps = weaponProgressStepsOf(row.progress)
		}
		group.Ready += row.ready
		group.Equipped += row.equipped
	}
	group.MountCount = len(p.rocketRows) - group.MountStart
}

// appendGunTypeRows 把同型号火炮聚合为一行：容量、就绪数、最快就绪进度。
// splitBySide 为主炮/副炮打开时同型号不同舷别分行，防空炮只按型号合并。
func (p *Panel) appendGunTypeRows(
	guns []*objUnit.Gun, now int64, groupDisabled, splitBySide bool, group *weaponGroupRow,
) {
	for _, gun := range guns {
		status := gun.MountStatus(now)
		disabled := groupDisabled || gun.Disable
		load := uint8(weaponProgressSteps)
		switch {
		case disabled:
			load = weaponLoadDisabled
		case !status.Ready:
			load = weaponProgressStepsOf(status.Progress)
		}
		side := mountSideBoth
		if splitBySide {
			side = gunMountSide(gun)
		}
		rowIndex := -1
		for index := group.MountStart; index < len(p.weaponMounts); index++ {
			if p.weaponMounts[index].key == gun.Name && p.weaponMounts[index].side == side {
				rowIndex = index
				break
			}
		}
		if rowIndex < 0 {
			p.weaponMounts = append(p.weaponMounts, weaponMountRow{
				key:       gun.Name,
				name:      gunTypeLabel(gun.Name),
				side:      side,
				ready:     true,
				steps:     weaponProgressSteps,
				capacity:  0,
				loadStart: len(p.weaponLoads),
			})
			rowIndex = len(p.weaponMounts) - 1
		}
		row := &p.weaponMounts[rowIndex]
		row.capacity++
		if splitBySide {
			p.weaponLoads = append(p.weaponLoads, load)
			row.loadCount++
		}
		switch {
		case disabled:
			row.disabledCount++
		case status.Ready:
			row.rounds++
		default:
			row.ready = false
			if status.Progress > row.progress {
				row.progress = status.Progress
			}
		}
	}
	for index := group.MountStart; index < len(p.weaponMounts); index++ {
		row := &p.weaponMounts[index]
		active := row.capacity - row.disabledCount
		switch {
		case active <= 0:
			row.ready = false
			row.disabled = true
			row.steps = 0
		case row.rounds >= active:
			row.ready = true
			row.steps = weaponProgressSteps
		default:
			row.steps = weaponProgressStepsOf(row.progress)
		}
	}
}

// gunTypeLabel 从武器配置名生成防空炮型号短标签。
// 配置名形如「JP/25/60/3/Type96」：国别/口径/倍径/联装数/型号，部分配置省略联装数。
func gunTypeLabel(name string) string {
	if name == "" {
		return ""
	}
	parts := strings.Split(name, "/")
	if len(parts) < 2 || parts[1] == "" {
		return name
	}
	label := parts[1] + "mm"
	if len(parts) >= 4 {
		if _, err := strconv.Atoi(parts[3]); err == nil {
			label += "×" + parts[3]
			if len(parts) >= 5 && parts[4] != "" && parts[4] != "DP" {
				label += " " + parts[4]
			}
		} else if parts[3] != "" && parts[3] != "DP" {
			label += " " + parts[3]
		}
	}
	return label
}

// weaponMountOrder 按方向/舷别（前向→左舷→右舷→双舷→后向）再按艏→艉排序。
func weaponMountOrder(a, b weaponMountRow) int {
	if rank := mountSideRank(a.side) - mountSideRank(b.side); rank != 0 {
		return rank
	}
	switch {
	case a.pos > b.pos:
		return -1
	case a.pos < b.pos:
		return 1
	default:
		return 0
	}
}

// missileMountOrder 按 垂发 → 普通导弹 → 近防导弹 → 同用途弹仓从大到小 →
// 艏→艉排序。垂发排在最前，海红旗-10 这类近防发射架落在最后。
func missileMountOrder(a, b weaponMountRow) int {
	if a.pointDefense != b.pointDefense {
		if a.pointDefense {
			return 1
		}
		return -1
	}
	aVLS, bVLS := a.role == missileRoleVLS, b.role == missileRoleVLS
	if aVLS != bVLS {
		if aVLS {
			return -1
		}
		return 1
	}
	if role := int(a.role) - int(b.role); role != 0 {
		return role
	}
	switch {
	case a.capacity > b.capacity:
		return -1
	case a.capacity < b.capacity:
		return 1
	case a.pos > b.pos:
		return -1
	case a.pos < b.pos:
		return 1
	default:
		return 0
	}
}

// appendWeaponSummary 追加一类武器的汇总行数据（多选舰队或不展开的武器类型）。
func (p *Panel) appendWeaponSummary(
	ships []*objUnit.BattleShip, weaponType objUnit.WeaponType, now int64, group *weaponGroupRow,
) {
	nextRemaining := int64(0)
	nextProgress := 1.0
	for _, ship := range ships {
		if !hasWeapon(ship, weaponType) {
			continue
		}
		status := ship.Weapon.ReloadStatus(weaponType, now)
		group.Equipped += status.Equipped
		group.Ready += status.Ready
		if status.RemainingMillis > 0 && (nextRemaining == 0 || status.RemainingMillis < nextRemaining) {
			nextRemaining = status.RemainingMillis
			nextProgress = status.Progress
		}
	}
	group.Progress = nextProgress
}

// weaponSnapshotKey 是武器快照的失效键：游戏拍、页签、选中舰变化才重建。
type weaponSnapshotKey struct {
	tick      int64
	tab       Tab
	selection uint64
}

// selectionHash 用 FNV-1a 计算选中舰与焦点舰的轻量哈希，避免为缓存键拼字符串。
func selectionHash(ms *state.MissionState) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	hash := uint64(offset64)
	write := func(value string) {
		for index := 0; index < len(value); index++ {
			hash ^= uint64(value[index])
			hash *= prime64
		}
		hash ^= 0xff
		hash *= prime64
	}
	for _, uid := range ms.Interaction.SelectedShips {
		write(uid)
	}
	write(ms.Interaction.FocusedShipUid)
	return hash
}

// refreshWeaponSnapshot 刷新本帧武器分区数据。
// 布局测量、输入命中、绘制会在同一拍内多次调用，这里用轻量键缓存，避免重复重建。
func (p *Panel) refreshWeaponSnapshot(ms *state.MissionState) {
	key := weaponSnapshotKey{
		tick:      objUnit.SimTick(),
		tab:       p.tab,
		selection: selectionHash(ms),
	}
	if p.weaponKeyValid && p.weaponKey == key {
		return
	}
	p.weaponKey = key
	p.weaponKeyValid = true
	if p.tab != TabWeapons {
		p.weaponGroups = p.weaponGroups[:0]
		p.weaponMounts = p.weaponMounts[:0]
		p.weaponLoads = p.weaponLoads[:0]
		p.rocketRows = p.rocketRows[:0]
		return
	}
	p.buildWeaponSnapshot(ms, key.tick)
}

// selectedShips 返回仍存活的选中舰，并按展示名称和 Uid 稳定排序。
func selectedShips(ms *state.MissionState) []*objUnit.BattleShip {
	ships := make([]*objUnit.BattleShip, 0, len(ms.Interaction.SelectedShips))
	for _, uid := range ms.Interaction.SelectedShips {
		if ship := ms.Arena.Ships[uid]; ship != nil && ship.CurHP > 0 {
			ships = append(ships, ship)
		}
	}
	sort.Slice(ships, func(i, j int) bool {
		left, right := objUnit.GetShipDisplayName(ships[i].Name), objUnit.GetShipDisplayName(ships[j].Name)
		if left == right {
			return ships[i].Uid < ships[j].Uid
		}
		return left < right
	})
	return ships
}

// focusedShip 返回仍存活的焦点舰。
func focusedShip(ms *state.MissionState) *objUnit.BattleShip {
	ship := ms.Arena.Ships[ms.Interaction.FocusedShipUid]
	if ship == nil || ship.CurHP <= 0 {
		return nil
	}
	return ship
}

// hasWeapon 判断战舰是否实际装备指定类型武器。
func hasWeapon(ship *objUnit.BattleShip, weaponType objUnit.WeaponType) bool {
	switch weaponType {
	case objUnit.WeaponTypeMainGun:
		return len(ship.Weapon.MainGuns) > 0
	case objUnit.WeaponTypeSecondaryGun:
		return len(ship.Weapon.SecondaryGuns) > 0
	case objUnit.WeaponTypeAntiAircraftGun:
		return len(ship.Weapon.AntiAircraftGuns) > 0
	case objUnit.WeaponTypeTorpedo:
		return len(ship.Weapon.Torpedoes) > 0
	case objUnit.WeaponTypeRocket:
		return len(ship.Weapon.Rockets) > 0
	case objUnit.WeaponTypeMissile:
		return len(ship.Weapon.Missiles) > 0
	default:
		return false
	}
}

// weaponDisabled 判断战舰上该类型武器的玩家总开关是否关闭。
func weaponDisabled(ship *objUnit.BattleShip, weaponType objUnit.WeaponType) bool {
	switch weaponType {
	case objUnit.WeaponTypeMainGun:
		return ship.Weapon.MainGunDisabled
	case objUnit.WeaponTypeSecondaryGun:
		return ship.Weapon.SecondaryGunDisabled
	case objUnit.WeaponTypeAntiAircraftGun:
		return ship.Weapon.AntiAircraftGunDisabled
	case objUnit.WeaponTypeTorpedo:
		return ship.Weapon.TorpedoDisabled
	case objUnit.WeaponTypeRocket:
		return ship.Weapon.RocketDisabled
	case objUnit.WeaponTypeMissile:
		return ship.Weapon.MissileDisabled
	default:
		return false
	}
}

// equippedWeaponTypes 按展示顺序返回选区内实际装备的武器类型。
func equippedWeaponTypes(ships []*objUnit.BattleShip) []objUnit.WeaponType {
	all := []objUnit.WeaponType{
		objUnit.WeaponTypeMainGun,
		objUnit.WeaponTypeSecondaryGun,
		objUnit.WeaponTypeAntiAircraftGun,
		objUnit.WeaponTypeTorpedo,
		objUnit.WeaponTypeRocket,
		objUnit.WeaponTypeMissile,
	}
	result := make([]objUnit.WeaponType, 0, len(all))
	for _, weaponType := range all {
		for _, ship := range ships {
			if hasWeapon(ship, weaponType) {
				result = append(result, weaponType)
				break
			}
		}
	}
	return result
}

func allWeaponsToggle(ships []*objUnit.BattleShip) toggleState {
	total, disabled := 0, 0
	for _, weaponType := range equippedWeaponTypes(ships) {
		for _, ship := range ships {
			if !hasWeapon(ship, weaponType) {
				continue
			}
			total++
			if weaponDisabled(ship, weaponType) {
				disabled++
			}
		}
	}
	switch {
	case disabled == 0:
		return toggleAllowed
	case disabled == total:
		return toggleDisabled
	default:
		return toggleMixed
	}
}

func aircraftToggle(ships []*objUnit.BattleShip) toggleState {
	total, disabled := 0, 0
	for _, ship := range ships {
		if !ship.Aircraft.HasPlane {
			continue
		}
		total++
		if ship.Aircraft.Disable {
			disabled++
		}
	}
	switch {
	case disabled == 0:
		return toggleAllowed
	case disabled == total:
		return toggleDisabled
	default:
		return toggleMixed
	}
}

// aircraftRows 按机型合并选区内全部航空联队，并生成合计行。
func aircraftRows(ms *state.MissionState) ([]objUnit.AircraftGroupStatus, objUnit.AircraftGroupStatus) {
	byName := map[string]objUnit.AircraftGroupStatus{}
	for _, ship := range selectedShips(ms) {
		if !ship.Aircraft.HasPlane {
			continue
		}
		status := ship.Aircraft.Status(ship.Uid, ms.Arena.Planes)
		for _, row := range status.Groups {
			current := byName[row.Name]
			current.Name = row.Name
			current.Standby += row.Standby
			current.InCombat += row.InCombat
			current.Returning += row.Returning
			current.Lost += row.Lost
			byName[row.Name] = current
		}
	}
	rows := make([]objUnit.AircraftGroupStatus, 0, len(byName))
	for _, row := range byName {
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool {
		return objUnit.GetPlaneDisplayName(rows[i].Name) < objUnit.GetPlaneDisplayName(rows[j].Name)
	})
	total := objUnit.AircraftGroupStatus{Name: "total"}
	for _, row := range rows {
		total.Standby += row.Standby
		total.InCombat += row.InCombat
		total.Returning += row.Returning
		total.Lost += row.Lost
	}
	return rows, total
}
