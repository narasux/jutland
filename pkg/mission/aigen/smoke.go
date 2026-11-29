package aigen

import (
	"fmt"

	"github.com/narasux/jutland/pkg/config"
	"github.com/narasux/jutland/pkg/mission/faction"
	instr "github.com/narasux/jutland/pkg/mission/instruction"
	"github.com/narasux/jutland/pkg/mission/manager"
	"github.com/narasux/jutland/pkg/mission/metadata"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
)

// smokeTicks 是冒烟运行的模拟拍数：约 4 秒游戏内时间，足够覆盖开局生成、AI 指令与首次交火路径。
const smokeTicks = 240

// Smoke 用无头模式跑一段真实任务更新，确认生成关卡不会在开局后 panic 或立刻报错。
// 必须在游戏主线程调用：NewMissionState 会读取 ebiten.Monitor()。
func Smoke(md metadata.MissionMetadata, side faction.Side) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("关卡冒烟运行失败：%v", recovered)
		}
	}()
	oldSettings := config.G
	config.G = config.NewDefaultGameSettings()
	defer func() { config.G = oldSettings }()
	oldTick := objUnit.SimTick()
	objUnit.SetSimTick(0)
	defer objUnit.SetSimTick(oldTick)

	// SetSimulationOptions 会把寻路切成同步模式（全局开关），冒烟结束后必须恢复。
	restorePathSearch := instr.SetSyncPathSearch(true)
	defer restorePathSearch()

	ms := state.NewMissionStateWithMetadata(md, md.NormalizePlayerSide(side))
	mgr := manager.NewWithState(ms)
	mgr.SetSimulationOptions(manager.SimulationOptions{
		Headless: true, SyncTargeting: true, SkipCommands: false,
	})
	for tick := 0; tick < smokeTicks; tick++ {
		status, updateErr := mgr.UpdateHeadless()
		if updateErr != nil {
			return fmt.Errorf("关卡冒烟运行第 %d 拍失败：%w", tick, updateErr)
		}
		if status != state.MissionRunning {
			break
		}
	}
	return nil
}
