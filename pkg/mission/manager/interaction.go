package manager

import (
	"math"
	"slices"
	"sort"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/samber/lo"

	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/mission/action"
	"github.com/narasux/jutland/pkg/mission/faction"
	"github.com/narasux/jutland/pkg/mission/object"
	objBuilding "github.com/narasux/jutland/pkg/mission/object/building"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/utils/magnify"
)

// 更新游戏选项
func (m *MissionManager) updateGameOptions(skipCursorInput bool) {
	_, wheelY := ebiten.Wheel()
	magnification := magnify.Poll()

	if skipCursorInput {
		m.pinchWheelAccum = 0
		if m.wheelZoomCooldown > 0 {
			m.wheelZoomCooldown--
		}
		return
	}

	direction := m.consumeZoomInput(wheelY, magnification)
	if direction == 0 {
		return
	}
	sx, sy := ebiten.CursorPosition()
	// 缩放是玩家手动操作，放弃进行中的相机定位，避免缩放锚点与定位目标互相拖拽。
	m.cancelCameraMove()
	m.state.StepZoomAtScreenPoint(direction, sx, sy)
}

// consumeZoomInput 将滚轮与触控板输入转换为单次缩放方向。
// 鼠标滚轮不使用原始增量跨越多档，并用短冷却吸收同一次滚动的连续事件。
func (m *MissionManager) consumeZoomInput(wheelY, magnification float64) int {
	if m.wheelZoomCooldown > 0 {
		m.wheelZoomCooldown--
	}
	if wheelY != 0 {
		m.pinchWheelAccum = 0
		if m.wheelZoomCooldown > 0 {
			return 0
		}
		m.wheelZoomCooldown = wheelZoomCooldownTicks
		if wheelY > 0 {
			return 1
		}
		return -1
	}

	if magnification == 0 {
		m.pinchWheelAccum = 0
		return 0
	}

	// magnification 乘以 2 使得一次完整捏合动作产生 1–2 个变倍步。
	m.pinchWheelAccum += magnification * 2.0

	const accumThreshold = 1.0
	if m.pinchWheelAccum >= accumThreshold {
		m.pinchWheelAccum -= accumThreshold
		return 1
	}
	if m.pinchWheelAccum <= -accumThreshold {
		m.pinchWheelAccum += accumThreshold
		return -1
	}
	return 0
}

// 更新指令集合。保留给测试与一次性推进路径；
// 正式游戏每帧拆成玩家输入采样（每渲染帧一次）和 AI 决策（每模拟拍一次）。
func (m *MissionManager) updateInstructions() {
	m.updateHumanInstructions()
	m.updateSimulationInstructions()
}

// updateHumanInstructions 采样人类玩家的本帧输入。
// 玩家输入只在渲染帧推进，不能随快档的多拍重复采样；指令留在指令集里，
// 由下一次模拟拍执行。
func (m *MissionManager) updateHumanInstructions() {
	if m.skipCommands || m.playerSideIsAI() {
		return
	}
	// 已经执行完的指令，就不再需要
	m.instructionSet.RemoveExecuted()
	// 托管开关由 Hacker 终端秘籍写入；这里把它对账到玩家侧处理器。
	m.syncPlayerAIControl()
	m.instructionSet.Assign(m.activePlayerHandler().Handle(m.instructionSet.Items(), m.state))
}

// updateSimulationInstructions 生成这一模拟拍的 AI 指令。
// 电脑侧与玩家侧托管 AI 都按模拟拍决策；人类输入已由 updateHumanInstructions
// 在帧级采样，这里不能再调用人类处理器，否则快档会重复处理同一次点击。
func (m *MissionManager) updateSimulationInstructions() {
	if m.skipCommands {
		return
	}
	// 已经执行完的指令，就不再需要
	m.instructionSet.RemoveExecuted()
	// 托管开关由 Hacker 终端秘籍写入；这里把它对账到玩家侧处理器。
	m.syncPlayerAIControl()
	if m.playerSideIsAI() {
		m.instructionSet.Assign(m.activePlayerHandler().Handle(m.instructionSet.Items(), m.state))
	}
	m.instructionSet.Assign(m.playerBetaHandler.Handle(m.instructionSet.Items(), m.state))
}

// playerSideIsAI 判断玩家侧当前是否由 AI 驱动：
// 无头模拟固定用电脑处理器，玩家开启全权托管后由同步创建的管理器接管。
func (m *MissionManager) playerSideIsAI() bool {
	return m.headless || (m.state != nil && m.state.Core.PlayerAIControl)
}

// 计算下一帧相机位置
func (m *MissionManager) updateCameraPosition() {
	// 游戏模式 / 全屏地图模式走不同的相机位置更新模式
	if m.state.Core.MissionStatus == state.MissionInMap {
		// 全屏地图模式由点击直接定位，退出全屏依赖位置精确相等（模拟双击效果），
		// 因此这里不做平滑定位，并放弃进行中的定位避免两者抢相机。
		m.cancelCameraMove()
		nextPos := m.getNextCameraPosInFullMapMode()
		if nextPos == nil {
			return
		}
		if m.state.View.Camera.Pos.MEqual(*nextPos) {
			m.state.Core.MissionStatus = state.MissionRunning
		}
		m.state.View.Camera.Pos.AssignRxy(nextPos.RX, nextPos.RY)
		return
	}

	// 程序化定位（编队键、面板定位）优先推进：即使鼠标停在 UI 面板上也要把这一段走完。
	if m.advanceCameraMove() {
		return
	}

	nextPos := m.getNextCameraPosInGameMode()
	// 无法获取下一帧相机位置，不更新
	if nextPos == nil {
		return
	}

	// 直接写入，不再把坐标截断到移动步长的整数倍：相机可能停在缩放锚点、
	// 平滑定位产生的任意小数位，截断会让滚屏第一帧多跳最多一个步长。
	m.state.View.Camera.Pos.AssignRxy(nextPos.RX, nextPos.RY)
}

// 计算下一帧相机位置（全屏地图模式）
// 全屏模式，鼠标点击可以移动相机位置（点击位置居中）
func (m *MissionManager) getNextCameraPosInFullMapMode() *objPos.MapPos {
	if !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return nil
	}

	sx, sy := ebiten.CursorPosition()
	// 缩略地图按地图实际宽高比绘制（见 drawer.NewDrawer），点击换算使用同一尺寸
	abbrMapWidth, abbrMapHeight := m.drawer.AbbrMapSize()
	mapWidth, mapHeight := float64(m.state.Core.MissionMD.MapCfg.Width), float64(m.state.Core.MissionMD.MapCfg.Height)
	xOffset := (float64(m.state.View.Layout.Width) - float64(abbrMapWidth)) / 2

	rx := (float64(sx) - xOffset) / float64(abbrMapWidth) * mapWidth
	ry := float64(sy) / float64(abbrMapHeight) * mapHeight

	pos := m.state.View.Camera.Pos.Copy()
	pos.AssignRxy(rx-float64(m.state.View.Camera.Width)/2, ry-float64(m.state.View.Camera.Height)/2)
	// 防止超出边界
	pos.EnsureBorder(m.state.CameraPosBorder())

	return &pos
}

// 计算下一帧相机位置（游戏模式）
// 游戏模式，可以通过 hover 鼠标在边缘上，移动相机
func (m *MissionManager) getNextCameraPosInGameMode() *objPos.MapPos {
	if m.state.UI.UIConsumesCursor {
		return nil
	}
	pos := m.state.View.Camera.Pos.Copy()
	// TODO 支持在游戏设置内修改相机移动速度
	// 按当前缩放换算步长，避免放大后滚屏一次跨掉半个屏幕、缩小后又慢得几乎不动。
	step := m.state.CameraScrollStep()

	switch action.DetectCursorHoverOnGameMap(m.state.View.Layout) {
	case action.HoverScreenLeft:
		pos.SubRx(step)
	case action.HoverScreenRight:
		pos.AddRx(step)
	case action.HoverScreenTop:
		pos.SubRy(step)
	case action.HoverScreenBottom:
		pos.AddRy(step)
	case action.HoverScreenTopLeft:
		pos.SubRx(step)
		pos.SubRy(step)
	case action.HoverScreenTopRight:
		pos.AddRx(step)
		pos.SubRy(step)
	case action.HoverScreenBottomLeft:
		pos.SubRx(step)
		pos.AddRy(step)
	case action.HoverScreenBottomRight:
		pos.AddRx(step)
		pos.AddRy(step)
	default:
		// DoNothing
		return nil
	}

	// 防止超出边界
	pos.EnsureBorder(m.state.CameraPosBorder())

	return &pos
}

// updateShipSelectionForTick 处理本拍的选中集更新。
// groupID 是本拍按下的编组键（没按数字键时为 GroupIDNone）：编组键属于键盘输入，
// 即使光标停在侧栏 / 单位面板上（UIConsumesCursor）也必须生效，面板只挡鼠标框选。
func (m *MissionManager) updateShipSelectionForTick(groupID object.GroupID) {
	// 光标被面板占用时不能开始或继续拖框，同时把上一帧遗留的框选状态复位。
	if m.state.UI.UIConsumesCursor {
		m.state.Interaction.IsAreaSelecting = false
	} else {
		m.updateAreaSelectedShips()
	}
	// 正在分组（按住左 Ctrl）时数字键用于写入编组，不在这里切换选中。
	if !m.state.Interaction.IsGrouping && groupID != object.GroupIDNone {
		m.selectShipsByGroup(groupID)
	}
	m.normalizeSelectedShips()
}

// updateAreaSelectedShips 用鼠标框选刷新选中的战舰列表；光标被面板占用时不会走到这里。
func (m *MissionManager) updateAreaSelectedShips() {
	if m.state.Core.MissionStatus != state.MissionRunning {
		return
	}
	if area := action.DetectCursorSelectArea(m.state); area != nil {
		m.state.Interaction.SelectedShips = selectShipsInArea(
			area, m.state.Arena.Ships, m.state.Player.CurPlayer,
		)
	}
}

// shipSelectionPadding 框选命中判定给舰体外扩的容差（地图格）。
// 默认缩放下驱逐舰舰体只有十来像素高，玩家把框拖到刚压住舰体就松手时，
// 只按中心点判定会漏选；0.15 格约等于一艘驱逐舰的舰体高度，不会串到相邻纵列。
const shipSelectionPadding = 0.15

// selectShipsInArea 返回选区覆盖的指定玩家舰船：
// 舰体中心落在选区内，或舰体包围盒（含容差）与选区重叠都算命中。
func selectShipsInArea(
	area *action.SelectedArea, ships map[string]*objUnit.BattleShip, player faction.Player,
) []string {
	selected := make([]string, 0, len(ships))
	for _, ship := range ships {
		if ship.BelongPlayer != player {
			continue
		}
		left, top, right, bottom := shipSelectionBounds(ship)
		if area.Contain(ship.CurPos) || area.Overlaps(left, top, right, bottom) {
			selected = append(selected, ship.Uid)
		}
	}
	return selected
}

// shipSelectionBounds 返回战舰舰体（按朝向旋转后）在地图坐标下的轴对齐包围盒，外扩框选容差。
func shipSelectionBounds(ship *objUnit.BattleShip) (left, top, right, bottom float64) {
	// 未旋转的舰体长度沿 Y 轴、宽度沿 X 轴，见 geometry.IsPointInRotatedRectangle。
	halfLength := ship.Length / constants.MapBlockSize / 2
	halfWidth := ship.Width / constants.MapBlockSize / 2
	radians := ship.CurRotation * math.Pi / 180
	sin, cos := math.Abs(math.Sin(radians)), math.Abs(math.Cos(radians))
	halfX := halfLength*sin + halfWidth*cos + shipSelectionPadding
	halfY := halfLength*cos + halfWidth*sin + shipSelectionPadding
	return ship.CurPos.RX - halfX, ship.CurPos.RY - halfY,
		ship.CurPos.RX + halfX, ship.CurPos.RY + halfY
}

// normalizeSelectedShips 剔除已沉没的战舰、稳定选中集顺序，并补齐焦点舰。
// 框选、编组键、沉船清理都依赖它给出稳定顺序，因此每拍都要跑，不受光标是否被 UI 占用影响。
func (m *MissionManager) normalizeSelectedShips() {
	// 检查选中的战舰，如果已经被摧毁，则要去掉，并保持面板展示顺序稳定。
	selectedShips := m.state.Interaction.SelectedShips[:0]
	for _, uid := range m.state.Interaction.SelectedShips {
		ship, ok := m.state.Arena.Ships[uid]
		if ok && ship != nil && ship.CurHP > 0 {
			selectedShips = append(selectedShips, uid)
		}
	}
	sort.Slice(selectedShips, func(i, j int) bool {
		left, right := m.state.Arena.Ships[selectedShips[i]], m.state.Arena.Ships[selectedShips[j]]
		leftName, rightName := objUnit.GetShipDisplayName(left.Name), objUnit.GetShipDisplayName(right.Name)
		if leftName == rightName {
			return left.Uid < right.Uid
		}
		return leftName < rightName
	})
	m.state.Interaction.SelectedShips = selectedShips
	// 没有战舰被选中，应该重置 SelectedGroupID
	if m.state.Interaction.SelectedGroupID != object.GroupIDNone && len(m.state.Interaction.SelectedShips) == 0 {
		m.state.Interaction.SelectedGroupID = object.GroupIDNone
	}
	// 战舰与机场选择互斥：有任何战舰被选中时清空机场选中
	if len(m.state.Interaction.SelectedShips) > 0 {
		m.state.Interaction.SelectedAirfieldUid = ""
	}
	// 框选拖动过程中不能移动镜头，否则选区的地图坐标会发生跳变。
	if !m.state.Interaction.IsAreaSelecting {
		m.syncFocusedShip()
	}
}

// syncFocusedShip 保留仍在选区中的焦点舰，否则选择稳定排序后的第一艘。
// 焦点变化只影响信息面板，不应隐式移动玩家相机。
func (m *MissionManager) syncFocusedShip() {
	selected := m.state.Interaction.SelectedShips
	if len(selected) == 0 {
		m.state.Interaction.FocusedShipUid = ""
		return
	}
	if slices.Contains(selected, m.state.Interaction.FocusedShipUid) {
		return
	}
	m.state.Interaction.FocusedShipUid = selected[0]
}

// selectShipsByGroup 用编组键（0-9）选中该编组的我方战舰。
// 第一次按下只选中；再次按下同一编组键时，把相机平滑定位到编队中心。
// 定位目标取存活舰船包围盒的中心，是确定性的：连按同一个编组键不会在编队内乱跳。
func (m *MissionManager) selectShipsByGroup(groupID object.GroupID) {
	m.state.Interaction.SelectedShips = m.state.Interaction.SelectedShips[:0]
	for _, ship := range m.state.Arena.Ships {
		if ship.BelongPlayer == m.state.Player.CurPlayer && ship.GroupID == groupID {
			m.state.Interaction.SelectedShips = append(m.state.Interaction.SelectedShips, ship.Uid)
		}
	}

	// 第一次按下该编组键：只记录当前选中的编组，不动相机
	if m.state.Interaction.SelectedGroupID != groupID {
		m.state.Interaction.SelectedGroupID = groupID
		return
	}

	// 再次按下同一编组键：定位到编队包围盒中心
	center, ok := m.formationCenter(m.state.Interaction.SelectedShips)
	if !ok {
		return
	}
	m.centerCameraOn(center)
}

// formationCenter 返回编队内存活舰船包围盒的中心，全灭时返回 false。
// 用包围盒中心而不是某艘船，保证一次定位就能把整个编队带进视野。
func (m *MissionManager) formationCenter(uids []string) (objPos.MapPos, bool) {
	var (
		minX, minY float64
		maxX, maxY float64
		found      bool
	)
	for _, uid := range uids {
		ship := m.state.Arena.Ships[uid]
		if ship == nil || ship.CurHP <= 0 {
			continue
		}
		x, y := ship.CurPos.RX, ship.CurPos.RY
		if !found {
			minX, minY, maxX, maxY = x, y, x, y
			found = true
			continue
		}
		minX, minY = min(minX, x), min(minY, y)
		maxX, maxY = max(maxX, x), max(maxY, y)
	}
	if !found {
		return objPos.MapPos{}, false
	}
	return objPos.NewR((minX+maxX)/2, (minY+maxY)/2), true
}

const (
	// cameraMoveEase 是相机每次更新向目标推进的比例；越接近目标步子越小，形成平滑定位。
	cameraMoveEase = 0.2
	// cameraMoveSnap 是判定定位已经完成的距离阈值（地图格），避免浮点尾巴长期轻微抖动。
	cameraMoveSnap = 0.02
)

// centerCameraOn 将地图坐标设为相机定位目标，由 updateCameraPosition 逐帧平滑推进。
func (m *MissionManager) centerCameraOn(pos objPos.MapPos) {
	target := centeredCameraPos(m.state, pos)
	m.state.View.Camera.Target = &target
}

// cancelCameraMove 放弃进行中的相机定位，用于玩家手动操作（缩放、小地图点击、框选）接管相机。
func (m *MissionManager) cancelCameraMove() {
	m.state.View.Camera.Target = nil
}

// advanceCameraMove 向定位目标推进一帧，返回是否仍在移动中。
// 框选拖动依赖相机静止，此时直接放弃定位。
func (m *MissionManager) advanceCameraMove() bool {
	camera := &m.state.View.Camera
	target := camera.Target
	if target == nil {
		return false
	}
	if m.state.Interaction.IsAreaSelecting {
		camera.Target = nil
		return false
	}

	dx := target.RX - camera.Pos.RX
	dy := target.RY - camera.Pos.RY
	if math.Abs(dx) <= cameraMoveSnap && math.Abs(dy) <= cameraMoveSnap {
		camera.Pos.AssignRxy(target.RX, target.RY)
		camera.Target = nil
		return false
	}

	camera.Pos.AssignRxy(camera.Pos.RX+dx*cameraMoveEase, camera.Pos.RY+dy*cameraMoveEase)
	return true
}

// centeredCameraPos 计算将目标放在战场视野中心后的相机左上角坐标。
func centeredCameraPos(ms *state.MissionState, pos objPos.MapPos) objPos.MapPos {
	blockSize := ms.MapBlockDisplaySize()
	nextPos := pos.Copy()
	nextPos.AssignRxy(
		pos.RX-float64(ms.View.Layout.Width)/blockSize/2,
		pos.RY-float64(ms.View.Layout.Height)/blockSize/2,
	)
	nextPos.EnsureBorder(ms.CameraPosBorder())
	return nextPos
}

// 更新舰队编组状态（左 Ctrl + 0-9 编组）
func (m *MissionManager) updateShipGroups() {
	if m.state.Core.MissionStatus != state.MissionRunning {
		return
	}
	// 按下左边的 ctrl 键：进入 / 退出编组模式
	if inpututil.IsKeyJustPressed(ebiten.KeyControlLeft) {
		m.state.Interaction.IsGrouping = !m.state.Interaction.IsGrouping
	}
	// 设置编组后，如果松开 ctrl，则退出编组模式
	if inpututil.IsKeyJustReleased(ebiten.KeyControlLeft) {
		m.state.Interaction.IsGrouping = false
	}
	// 没有在编组模式，直接返回
	if !m.state.Interaction.IsGrouping {
		return
	}
	groupID := action.GetGroupIDByPressedKey()
	// 没有设置合法的编组
	if groupID == object.GroupIDNone {
		return
	}
	// 重新编组，只有当前选中的拥有这个编组
	for _, ship := range m.state.Arena.Ships {
		if ship.GroupID == groupID {
			ship.GroupID = object.GroupIDNone
		}
	}
	for _, shipUid := range m.state.Interaction.SelectedShips {
		m.state.Arena.Ships[shipUid].GroupID = groupID
	}
}

// 更新终端
func (m *MissionManager) updateTerminal() {
	m.terminal.Update(m.state)
}

// reinforceInput 是增援界面一帧内需要处理的输入快照。
// 键盘和帮助面板按钮都归一到这里，便于直接测试点击路径。
type reinforceInput struct {
	pointUp, pointDown   bool
	shipLeft, shipRight  bool
	summon, cancel       bool
	close                bool
	hasMapClick          bool
	mapClickX, mapClickY int
}

// 更新被选中的待增援战舰
func (m *MissionManager) updateReinforcePoints() {
	if m.state.Core.MissionStatus != state.MissionInBuilding {
		return
	}
	input := reinforceInput{
		pointUp:   inpututil.IsKeyJustPressed(ebiten.KeyArrowUp),
		pointDown: inpututil.IsKeyJustPressed(ebiten.KeyArrowDown),
		shipLeft:  inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft),
		shipRight: inpututil.IsKeyJustPressed(ebiten.KeyArrowRight),
		summon:    inpututil.IsKeyJustPressed(ebiten.KeyEnter),
		cancel:    inpututil.IsKeyJustPressed(ebiten.KeyBackspace),
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		sx, sy := ebiten.CursorPosition()
		ui := state.CalcReinforceUILayout(m.state.View.Layout)
		if action, ok := ui.HelpActionAt(sx, sy); ok {
			switch action {
			case state.ReinforceHelpActionPointUp:
				input.pointUp = true
			case state.ReinforceHelpActionPointDown:
				input.pointDown = true
			case state.ReinforceHelpActionShipLeft:
				input.shipLeft = true
			case state.ReinforceHelpActionShipRight:
				input.shipRight = true
			case state.ReinforceHelpActionSummon:
				input.summon = true
			case state.ReinforceHelpActionCancel:
				input.cancel = true
			case state.ReinforceHelpActionClose:
				input.close = true
			}
		}
		if ui.Map.Contains(sx, sy) {
			input.hasMapClick = true
			input.mapClickX, input.mapClickY = sx, sy
		}
	}
	m.updateReinforcePointsWith(input)
}

// updateReinforcePointsWith 应用一帧的增援界面输入。
func (m *MissionManager) updateReinforcePointsWith(input reinforceInput) {
	if input.close {
		m.state.Core.MissionStatus = state.MissionRunning
		return
	}

	reinforcePointUIDs := []string{}
	for uid, rp := range m.state.Arena.ReinforcePoints {
		if rp.BelongPlayer == m.state.Player.CurPlayer {
			reinforcePointUIDs = append(reinforcePointUIDs, uid)
		}
	}
	if len(reinforcePointUIDs) == 0 {
		return
	}

	slices.Sort(reinforcePointUIDs)
	rpIndex := lo.IndexOf(reinforcePointUIDs, m.state.Interaction.SelectedReinforcePointUid)

	// 上下方向键 / ↑↓ 键帽切换增援点
	if input.pointUp {
		rpIndex++
	} else if input.pointDown {
		rpIndex--
	}
	uidCount := len(reinforcePointUIDs)
	rpIndex = (rpIndex + uidCount) % uidCount

	rpUID := reinforcePointUIDs[rpIndex]
	m.state.Interaction.SelectedReinforcePointUid = rpUID

	rp := m.state.Arena.ReinforcePoints[rpUID]

	// 左右方向键 / ←→ 键帽选择舰船
	shipIndex := rp.CurSelectedShipIndex
	if input.shipLeft {
		shipIndex--
	} else if input.shipRight {
		shipIndex++
	}
	shipCount := len(rp.ProvidedShipNames)
	if shipCount > 0 {
		shipIndex = (shipIndex + shipCount) % shipCount
	} else {
		shipIndex = 0
	}
	rp.CurSelectedShipIndex = shipIndex
	// 托管期间只保留浏览：召唤、取消和改集结点都由 AI 接管。
	if m.state.Core.PlayerAIControl {
		return
	}

	// Enter / 「召唤舰船」按钮
	if input.summon && shipCount > 0 {
		rp.Summon(rp.ProvidedShipNames[shipIndex])
	}

	// 退格 / 「取消增援」按钮
	if input.cancel && len(rp.OncomingShips) > 0 {
		rp.OncomingShips = rp.OncomingShips[:len(rp.OncomingShips)-1]
	}

	// 缩略地图点击设集结点
	if !input.hasMapClick {
		return
	}
	ui := state.CalcReinforceUILayout(m.state.View.Layout)
	if ui.Map.W <= 0 || ui.Map.H <= 0 || !ui.Map.Contains(input.mapClickX, input.mapClickY) {
		return
	}
	mapWidth := float64(m.state.Core.MissionMD.MapCfg.Width)
	mapHeight := float64(m.state.Core.MissionMD.MapCfg.Height)
	mx := int((float64(input.mapClickX) - ui.Map.X) / ui.Map.W * mapWidth)
	my := int((float64(input.mapClickY) - ui.Map.Y) / ui.Map.H * mapHeight)
	mx = max(min(mx, m.state.Core.MissionMD.MapCfg.Width-1), 0)
	my = max(min(my, m.state.Core.MissionMD.MapCfg.Height-1), 0)
	m.setReinforcePointRallyPos(rp, objPos.New(mx, my))
}

// setReinforcePointRallyPos 设置增援点集合点，并复用陆地拒绝与失败反馈。
func (m *MissionManager) setReinforcePointRallyPos(rp *objBuilding.ReinforcePoint, pos objPos.MapPos) {
	mx := max(min(pos.MX, m.state.Core.MissionMD.MapCfg.Width-1), 0)
	my := max(min(pos.MY, m.state.Core.MissionMD.MapCfg.Height-1), 0)
	if m.state.Core.MissionMD.MapCfg.Map.IsLand(mx, my) {
		m.state.UI.RallySetFailedTick = 60
		return
	}
	pos.AssignRxy(
		max(min(pos.RX, float64(m.state.Core.MissionMD.MapCfg.Width-1)), 0),
		max(min(pos.RY, float64(m.state.Core.MissionMD.MapCfg.Height-1)), 0),
	)
	rp.SetRallyPos(pos)
}

// 更新集结线显示（游戏模式下点击己方增援点）。
func (m *MissionManager) updateRallyLineClick() {
	if m.state.Core.MissionStatus != state.MissionRunning {
		return
	}

	pos := action.DetectMouseButtonClickOnMap(m.state, ebiten.MouseButtonLeft)
	if pos == nil {
		return
	}

	for _, rp := range m.state.Arena.ReinforcePoints {
		if rp.BelongPlayer != m.state.Player.CurPlayer {
			continue
		}
		if rp.Pos.Distance(*pos) < 3 {
			m.state.UI.ShowRallyLinePointUid = rp.Uid
			return
		}
	}
	m.state.UI.ShowRallyLinePointUid = ""
}

// updateRallyPointRightClick 在主地图中右键设置当前选中增援点的集合点。
func (m *MissionManager) updateRallyPointRightClick() {
	if m.state.Core.MissionStatus != state.MissionRunning || m.state.UI.ShowRallyLinePointUid == "" {
		return
	}
	// 托管期间集结点是 AI 的锚点，玩家不能再用右键改它。
	if m.state.Core.PlayerAIControl {
		return
	}

	pos := action.DetectMouseButtonClickOnMap(m.state, ebiten.MouseButtonRight)
	if pos == nil {
		return
	}

	rp, ok := m.state.Arena.ReinforcePoints[m.state.UI.ShowRallyLinePointUid]
	if !ok || rp.BelongPlayer != m.state.Player.CurPlayer {
		m.state.UI.ShowRallyLinePointUid = ""
		return
	}
	m.setReinforcePointRallyPos(rp, *pos)
}

// 更新陆地机场选中状态：点击跑道命中机场则选中，点击空白处取消选中。
// 选中后由绘制层展示跑道方位线（局内调试设置）与单位面板的机场信息卡。
func (m *MissionManager) updateAirfieldSelection() {
	if m.state.Core.MissionStatus != state.MissionRunning {
		return
	}
	pos := action.DetectMouseButtonClickOnMap(m.state, ebiten.MouseButtonLeft)
	if pos == nil {
		return
	}
	m.selectAirfieldAt(*pos)
}

// selectAirfieldAt 处理地图点击对机场选中的影响：只允许选中己方陆地机场，
// 点击空白处或敌方机场时清空原本的机场选中，敌方机场不能打开状态面板。
func (m *MissionManager) selectAirfieldAt(pos objPos.MapPos) {
	m.state.Interaction.SelectedAirfieldUid = ""
	for _, af := range m.state.Arena.Airfields {
		// 敌方陆地机场只在地图上显示阵营标记，不能打开面板查看机队与生产状态。
		if af.BelongPlayer != m.state.Player.CurPlayer {
			continue
		}
		if hitAirfieldRunway(af, pos) {
			// 机场与战舰选择互斥：选中机场时清空战舰选择
			m.state.Interaction.SelectedShips = []string{}
			m.state.Interaction.FocusedShipUid = ""
			m.state.Interaction.SelectedGroupID = object.GroupIDNone
			m.state.Interaction.SelectedAirfieldUid = af.Uid
			// 选中机场时自动展开战术面板，直接展示机场信息卡
			m.state.UI.SidebarExpanded = true
			return
		}
	}
}

// hitAirfieldRunway 判断点击位置是否落在机场跑道（沿跑道轴的胶囊体）附近。
// 跑道又细又长，命中判定以跑道轴线段为中心：纵向不超过端头外 1 格，
// 横向不超过半宽外加少量余量，保证又长又窄的跑道也容易点中。
func hitAirfieldRunway(af *objBuilding.Airfield, pos objPos.MapPos) bool {
	radians := af.Rotation * math.Pi / 180
	dirX, dirY := math.Sin(radians), -math.Cos(radians)
	relX, relY := pos.RX-af.Pos.RX, pos.RY-af.Pos.RY
	along := relX*dirX + relY*dirY
	halfLength := af.RunwayLength / 2
	if math.Abs(along) > halfLength+1 {
		return false
	}
	perpX, perpY := relX-dirX*along, relY-dirY*along
	halfWidth := max(af.RunwayWidth/2+0.8, 1.2)
	return math.Hypot(perpX, perpY) <= halfWidth
}
