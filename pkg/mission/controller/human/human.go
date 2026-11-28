package human

import (
	"math/rand"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/samber/lo"

	"github.com/narasux/jutland/pkg/common/constants"
	"github.com/narasux/jutland/pkg/mission/action"
	"github.com/narasux/jutland/pkg/mission/controller"
	"github.com/narasux/jutland/pkg/mission/faction"
	instr "github.com/narasux/jutland/pkg/mission/instruction"
	objMark "github.com/narasux/jutland/pkg/mission/object/mark"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	textureImg "github.com/narasux/jutland/pkg/resources/images/texture"
	"github.com/narasux/jutland/pkg/utils/geometry"
)

// HumanInputHandler 人类输入处理器
type HumanInputHandler struct {
	player faction.Player
	// pendingScouts 玩家已经下令、但基地起飞点还在冷却的侦察方向，按点击先后排队。
	// 连点多个方向时靠它依次放飞，而不是把先派出去的侦察机改点。
	pendingScouts []pendingScout
}

// NewHandler ...
func NewHandler(player faction.Player) *HumanInputHandler {
	return &HumanInputHandler{player: player}
}

var _ controller.InputHandler = (*HumanInputHandler)(nil)

// Handle 处理用户输入，更新指令集
func (h *HumanInputHandler) Handle(
	_ map[string]instr.Instruction, misState *state.MissionState,
) map[string]instr.Instruction {
	instructions := map[string]instr.Instruction{}

	// 部分场景需要屏蔽用户输入
	if misState.Core.MissionStatus != state.MissionRunning {
		return instructions
	}
	// 起飞点冷却期间排队的侦察方向先补放飞：连续点了多个方向时，
	// 甲板一空就依次出发，而不是把先派出去的那架改成最后一个方向。
	instructions = lo.Assign(instructions, h.flushPendingScouts(misState))
	// AI 托管期间玩家只观察；这里再做一道闸门，避免未来新增入口绕过 manager 的处理器路由。
	if misState.Core.PlayerAIControl {
		return instructions
	}

	// Shift + 右键是侦察指令：一旦选中列表里有航空基地，这次点击就被侦察消费，
	// 不能再落回下面的舰船移动 / 攻击，免得航母自己冲向目标点。
	scoutInstructions, scouted := h.handleScout(misState)
	instructions = lo.Assign(instructions, scoutInstructions)
	if scouted {
		return instructions
	}
	instructions = lo.Assign(instructions, h.handleShipMove(misState))
	instructions = lo.Assign(instructions, h.handleDiveToggle(misState))

	return instructions
}

// handleDiveToggle 按 D 键切换选中潜艇的下潜/上浮状态。
// 只对潜艇生效；非潜艇、过渡态和已沉没的船由 NewDiveToggle 过滤。
func (h *HumanInputHandler) handleDiveToggle(misState *state.MissionState) map[string]instr.Instruction {
	instructions := map[string]instr.Instruction{}
	if !inpututil.IsKeyJustPressed(ebiten.KeyD) {
		return instructions
	}
	for _, shipUid := range misState.Interaction.SelectedShips {
		instruction := instr.NewDiveToggle(misState.Arena.Ships[shipUid])
		if instruction == nil {
			continue
		}
		instructions[instruction.Uid()] = instruction
	}
	return instructions
}

func (h *HumanInputHandler) handleShipMove(misState *state.MissionState) map[string]instr.Instruction {
	instructions := map[string]instr.Instruction{}
	if misState.UI.UIConsumesCursor {
		return instructions
	}
	// 选中增援点时，主地图右键用于设置集合点，不再同时下发舰船移动命令。
	if misState.UI.ShowRallyLinePointUid != "" && inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
		return instructions
	}

	// 当前选中的战舰数量
	selectedShipCount := len(misState.Interaction.SelectedShips)

	// 检查鼠标是否在某个敌方战舰上，需要显示锁定
	var lockOnEnemy *objUnit.BattleShip
	if selectedShipCount != 0 {
		pos := action.DetectCursorPosOnMap(misState)
		for _, ship := range misState.Arena.Ships {
			if ship.BelongPlayer == misState.Player.CurPlayer {
				continue
			}
			if !misState.CanSeeShip(misState.Player.CurPlayer, ship) {
				continue
			}
			if geometry.IsPointInRotatedRectangle(
				pos.RX, pos.RY,
				ship.CurPos.RX, ship.CurPos.RY,
				ship.Length/constants.MapBlockSize,
				ship.Width/constants.MapBlockSize,
				ship.CurRotation,
			) {
				lockOnEnemy = ship

				// 默认为锁定标志
				markID, markImg := objMark.IDLockOn, textureImg.LockOnTarget
				// 如果选中战舰中某艘已经设置该战舰为攻击目标，则应显示攻击标志而非锁定标志
				for _, shipUid := range misState.Interaction.SelectedShips {
					if s, ok := misState.Arena.Ships[shipUid]; ok {
						if s.AttackTarget == lockOnEnemy.Uid {
							markID, markImg = objMark.IDAttack, textureImg.AttackTarget
							break
						}
					}
				}
				mark := objMark.NewImg(markID, *pos, markImg, 2)
				misState.UI.GameMarks[mark.ID] = mark
				break
			}
		}
	}

	// 按下鼠标右键，如果有选中战舰，则移动选中战舰到指定位置
	if pos := action.DetectMouseButtonClickOnMap(
		misState, ebiten.MouseButtonRight,
	); pos != nil && selectedShipCount != 0 {
		for _, shipUid := range misState.Interaction.SelectedShips {
			// 如果是多艘战舰，则需要区分下终点位置，不要聚在一起挨揍
			targetPos := pos.Copy()
			if selectedShipCount > 1 {
				targetPos.AddRx(float64(rand.Intn(5) - 2))
				targetPos.AddRy(float64(rand.Intn(5) - 2))
				// 多舰编队去同一个点时，用小幅抖动分散落点，防止战舰堆积。
				// 抖动后需要确保目标仍在海面上，否则路径计算会因终点在
				// 陆地或海岸地图格上而失败，导致该艘战舰原地不动。
				if misState.Core.MissionMD.MapCfg.Map.IsLand(targetPos.MX, targetPos.MY) {
					targetPos = pos.Copy()
				}
			}
			// 通过 ShipMovePath 指令实现移动行为
			ship, ok := misState.Arena.Ships[shipUid]
			if !ok {
				continue
			}
			// 右键点击前往并攻击指定目标
			if lockOnEnemy != nil {
				ship.Attack(lockOnEnemy.Uid)
			}
			// 航母攻击的话，不要移动过去突脸
			// FIXME 可以有其他的逻辑，比如战列舰就不该直接突脸
			if lockOnEnemy == nil || ship.Type != objUnit.ShipTypeAircraftCarrier {
				var moveInstr instr.Instruction
				if ship.CanOnLand() {
					moveInstr = instr.NewShipMove(ship.Uid, targetPos)
				} else {
					moveInstr = instr.NewShipMovePath(ship.Uid, ship.CurPos, targetPos, ship.CurSpeed)
				}
				instructions[moveInstr.Uid()] = moveInstr
			}
		}
		// 有战舰被选中的情况下，标记目标位置
		markID, markImg := objMark.IDTarget, textureImg.TargetPos
		if lockOnEnemy != nil {
			markID, markImg = objMark.IDAttack, textureImg.AttackTarget
		}
		mark := objMark.NewImg(markID, *pos, markImg, 20)
		misState.UI.GameMarks[markID] = mark
	}

	// 通过 ShipMove 指令实现移动
	handleMove := func(shipUid string, curPos objPos.MapPos, dx, dy int) {
		moveInstr := instr.NewShipMove(
			shipUid,
			objPos.NewR(
				curPos.RX+float64(dx),
				curPos.RY+float64(dy),
			),
		)
		instructions[moveInstr.Uid()] = moveInstr
	}

	// 随机散开，用于战舰重叠的情况（按下 X 键）
	if inpututil.IsKeyJustPressed(ebiten.KeyX) {
		for _, shipUid := range misState.Interaction.SelectedShips {
			// 如果战舰不是静止状态，则散开指令无效
			if misState.Arena.Ships[shipUid].CurSpeed != 0 {
				continue
			}
			// 随机散开 [-3, 3] 的范围
			dx, dy := rand.Intn(7)-3, rand.Intn(7)-3
			// 通过 ShipMove 指令实现散开行为
			handleMove(shipUid, misState.Arena.Ships[shipUid].CurPos, dx, dy)
		}
	}

	// 按下 D 切换选中潜艇的下潜/上浮（水面舰忽略；过渡中不响应）
	if inpututil.IsKeyJustPressed(ebiten.KeyD) {
		for _, shipUid := range misState.Interaction.SelectedShips {
			if diveInstr := instr.NewDiveToggle(misState.Arena.Ships[shipUid]); diveInstr != nil {
				instructions[diveInstr.Uid()] = diveInstr
			}
		}
	}

	// 方向键，让选中的战舰往对应方向移动一个单位
	dx, dy := 0, 0
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) {
		dx, dy = 0, -1
	} else if inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) {
		dx, dy = 0, 1
	} else if inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft) {
		dx, dy = -1, 0
	} else if inpututil.IsKeyJustPressed(ebiten.KeyArrowRight) {
		dx, dy = 1, 0
	}
	if dx != 0 || dy != 0 {
		for _, shipUid := range misState.Interaction.SelectedShips {
			if ship, ok := misState.Arena.Ships[shipUid]; ok {
				handleMove(shipUid, ship.CurPos, dx, dy)
			}
		}
	}
	return instructions
}
