package unit

import (
	"math"

	"github.com/narasux/jutland/pkg/common/constants"
)

var simTick int64

// SetSimTick 由任务主循环在每拍开始时写入当前游戏拍。
func SetSimTick(tick int64) {
	simTick = tick
}

// SimTick 返回当前游戏拍。
func SimTick() int64 {
	return simTick
}

// ReloadTicks 把装填秒数换成游戏拍。模拟固定为 60 拍/秒，
// 全局速度倍率只决定每渲染帧推进几拍，不再改变单拍时长。
func ReloadTicks(seconds float64) int64 {
	if seconds <= 0 {
		return 0
	}
	ticks := int64(math.Round(seconds * float64(constants.MaxTPS)))
	if ticks < 1 {
		return 1
	}
	return ticks
}

func ticksReady(start int64, seconds float64) bool {
	if start <= 0 {
		return true
	}
	return SimTick()-start >= ReloadTicks(seconds)
}
