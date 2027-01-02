package manager

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/samber/lo"

	"github.com/narasux/jutland/pkg/audio"
	"github.com/narasux/jutland/pkg/mission/state"
	audioRes "github.com/narasux/jutland/pkg/resources/audio"
)

// 状态快捷键的输入源；测试可替换为确定性实现，结束时必须恢复。
var (
	isMissionStatusKeyJustPressed = inpututil.IsKeyJustPressed
	isMissionStatusKeyPressed     = ebiten.IsKeyPressed
)

// calcNextStatusByShips 根据双方存活舰船计算下一帧状态；沉没动画未结束时保持当前状态。
func (m *MissionManager) calcNextStatusByShips(curStatus state.MissionStatus) state.MissionStatus {
	// 还有战舰在沉没，游戏继续
	if len(m.state.Arena.DestroyedShips) != 0 {
		return curStatus
	}
	// 检查所有战舰，判定胜利 / 失败
	anySelfShip, anyEnemyShip := false, false
	for _, ship := range m.state.Arena.OrderedShips() {
		if ship.BelongPlayer == m.state.Player.CurPlayer {
			anySelfShip = true
		} else {
			anyEnemyShip = true
		}
	}
	// 自己的船都没了，失败
	if !anySelfShip {
		return state.MissionFailed
	}
	// 敌人都不存在，胜利
	if !anyEnemyShip {
		return state.MissionSuccess
	}
	return curStatus
}

// updateMissionStatusAfterSimulationTick 只按舰船存亡结算一个模拟拍的胜负，不读取键盘输入。
// 模式输入由 Update 在每个渲染帧末尾统一处理：速度档可能让一帧执行 0/1/2 个模拟拍，
// 若把 IsKeyJustPressed 留在模拟拍里，慢档会漏帧、快档会重复触发。
func (m *MissionManager) updateMissionStatusAfterSimulationTick() {
	if m.headless {
		m.updateMissionStatus()
		return
	}
	if m.tutorial != nil {
		return
	}
	switch m.state.Core.MissionStatus {
	case state.MissionRunning, state.MissionInMap:
		m.state.Core.MissionStatus = m.calcNextStatusByShips(m.state.Core.MissionStatus)
	}
}

// updateMissionStatus 在每个渲染帧处理一次模式快捷键并结算任务状态。
func (m *MissionManager) updateMissionStatus() {
	if m.headless {
		if m.tutorial == nil {
			switch m.state.Core.MissionStatus {
			case state.MissionRunning, state.MissionInMap, state.MissionInBuilding:
				m.state.Core.MissionStatus = m.calcNextStatusByShips(m.state.Core.MissionStatus)
			}
		}
		return
	}
	switch m.state.Core.MissionStatus {
	case state.MissionRunning:
		// 暂停游戏
		if isMissionStatusKeyJustPressed(ebiten.KeyEscape) {
			m.state.Core.MissionStatus = state.MissionPaused
			m.state.Core.ConfirmQuitMission = false
			m.state.UI.PauseStats = false
		}
		if m.tutorial == nil {
			m.state.Core.MissionStatus = m.calcNextStatusByShips(m.state.Core.MissionStatus)
		}
	case state.MissionPaused:
		if m.state.UI.DebugFlags.CompactPauseHint {
			// 紧凑暂停提示模式下不展示暂停面板与实时战报，Q 直接退出，Esc 直接继续
			m.state.UI.PauseStats = false
			if isMissionStatusKeyJustPressed(ebiten.KeyQ) {
				if m.tutorial != nil {
					m.tutorial.Abort()
					m.state.Core.MissionStatus = state.MissionRunning
					m.state.Core.ConfirmQuitMission = false
					return
				}
				m.state.Core.MissionStatus = state.MissionFailed
				m.state.Core.ConfirmQuitMission = true
				return
			}
			if isMissionStatusKeyJustPressed(ebiten.KeyEscape) {
				m.state.Core.MissionStatus = state.MissionRunning
				m.state.Core.ConfirmQuitMission = false
				return
			}
			return
		}

		// 实时战报页独立处理输入，避免点击到被遮住的暂停按钮。
		if m.state.UI.PauseStats {
			if isMissionStatusKeyJustPressed(ebiten.KeyTab) {
				step := 1
				if isMissionStatusKeyPressed(ebiten.KeyShift) {
					step = -1
				}
				m.CycleBattleReportPage(step)
				return
			}
			if isMissionStatusKeyJustPressed(ebiten.KeyEscape) {
				m.state.UI.PauseStats = false
				m.state.UI.BattleReportScrollDrag = state.BattleReportScrollDragNone
				m.state.UI.BattleReportScrollDragOffset = 0
				m.state.Core.MissionStatus = state.MissionRunning
				m.state.Core.ConfirmQuitMission = false
				return
			}
			sx, sy := ebiten.CursorPosition()
			if _, dy := ebiten.Wheel(); dy != 0 {
				m.ScrollBattleReportByWheel(dy, sx, sy)
			}
			if m.UpdateBattleReportScrollDrag(sx, sy) {
				return
			}
			if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
				layout := state.CalcBattleReportLayout(
					m.state.View.Layout.Width,
					m.state.View.Layout.Height,
					false,
				)
				if m.HandleBattleReportEventFilterClick(sx, sy) {
					return
				}
				if m.HandleBattleReportTrendModeClick(sx, sy) {
					return
				}
				if page, ok := layout.PageAt(sx, sy); ok {
					m.SetBattleReportPage(page)
				}
			}
			return
		}
		// 确认放弃期间不允许打开实时战报，避免与退出确认互相遮挡。
		if m.tutorial == nil && isMissionStatusKeyJustPressed(ebiten.KeyTab) && !m.state.Core.ConfirmQuitMission {
			m.openBattleReport()
			return
		}

		input := state.PauseInputNone
		if isMissionStatusKeyJustPressed(ebiten.KeyQ) {
			input = state.PauseInputQuit
		} else if isMissionStatusKeyJustPressed(ebiten.KeyEscape) {
			input = state.PauseInputResume
		} else if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
			sx, sy := ebiten.CursorPosition()
			ui := state.CalcPauseUILayout(
				m.state.View.Layout,
				m.state.Core.ConfirmQuitMission,
				m.tutorial == nil,
			)
			if ui.ReportButton.Contains(sx, sy) {
				m.openBattleReport()
				return
			}
			if ui.PrimaryButton.Contains(sx, sy) {
				input = state.PauseInputResume
			} else if ui.DangerButton.Contains(sx, sy) {
				input = state.PauseInputQuit
			}
		}
		m.state.Core.MissionStatus, m.state.Core.ConfirmQuitMission = state.ApplyPauseInput(
			m.state.Core.MissionStatus,
			m.state.Core.ConfirmQuitMission,
			input,
		)
		if m.tutorial != nil && m.state.Core.MissionStatus == state.MissionFailed {
			// 教学里的“放弃”是退出教学，不进入失败图 / 战役总结。
			m.tutorial.Abort()
			m.state.Core.MissionStatus = state.MissionRunning
			m.state.Core.ConfirmQuitMission = false
			m.state.UI.PauseStats = false
			return
		}
		if m.state.Core.MissionStatus != state.MissionPaused {
			m.state.UI.PauseStats = false
		}
		return
	case state.MissionInMap:
		// 退出全屏地图模式
		if isMissionStatusKeyJustPressed(ebiten.KeyEscape) {
			m.state.Core.MissionStatus = state.MissionRunning
		}
		if m.tutorial == nil {
			m.state.Core.MissionStatus = m.calcNextStatusByShips(m.state.Core.MissionStatus)
		}
	case state.MissionInTerminal:
		// 退出终端模式
		if isMissionStatusKeyJustPressed(ebiten.KeyEscape) {
			m.state.Core.MissionStatus = state.MissionRunning
		}
		return
	case state.MissionInBuilding:
		// 退出建筑物交互模式
		if isMissionStatusKeyJustPressed(ebiten.KeyEscape) {
			m.state.Core.MissionStatus = state.MissionRunning
		}
	default:
		m.state.Core.MissionStatus = state.MissionRunning
	}

	// 按下 m 键，切换地图展示模式
	if isMissionStatusKeyJustPressed(ebiten.KeyM) {
		m.state.Core.MissionStatus = lo.Ternary(
			m.state.Core.MissionStatus != state.MissionInMap,
			state.MissionInMap,
			state.MissionRunning,
		)
	}

	// 按下 b 键，开启查看增援点模式
	if isMissionStatusKeyJustPressed(ebiten.KeyB) {
		m.state.Core.MissionStatus = lo.Ternary(
			m.state.Core.MissionStatus != state.MissionInBuilding,
			state.MissionInBuilding,
			state.MissionRunning,
		)
	}

	// 按下 LeftCtrl，LeftShift 的同时按下 ` 键开启终端；教学任务禁用秘籍。
	if m.tutorial == nil &&
		isMissionStatusKeyPressed(ebiten.KeyControlLeft) &&
		isMissionStatusKeyPressed(ebiten.KeyShiftLeft) &&
		isMissionStatusKeyJustPressed(ebiten.KeyBackquote) {
		m.state.Core.MissionStatus = state.MissionInTerminal
		audio.PlayAudioToEnd(audioRes.NewCheating())
		// 进入终端会按下 ctrl，此时会导致进入编组模式，需要强制退出下
		m.state.Interaction.IsGrouping = false
	}
}
