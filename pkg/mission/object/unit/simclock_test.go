package unit

import (
	"testing"
	"time"

	"github.com/narasux/jutland/pkg/config"
)

// TestReloadTicksUsesFixedRateAndIgnoresWallClock 验证装填按固定模拟拍推进，不受速度档与真实时间影响。
// 场景：玩家分别切到 1x/2x 速度，1 秒装填都应是 60 个基准拍（速度只决定每帧推进几拍）；
// 测试进程真实等待 20ms 不应让炮提前装好。
// 预期：1x=60 拍、2x=60 拍；SimTick 69 未装好、70 装好。
// 覆盖：设置 SpeedMultiplier 后断言 ReloadTicks；再用 ReloadStartTick/SetSimTick/Reloaded 验证拍驱动。
func TestReloadTicksUsesFixedRateAndIgnoresWallClock(t *testing.T) {
	if config.G == nil {
		config.G = config.NewDefaultGameSettings()
	}
	prev := config.G.SpeedMultiplier
	t.Cleanup(func() { config.G.SpeedMultiplier = prev })

	config.G.SpeedMultiplier = 1
	if got := ReloadTicks(1); got != 60 {
		t.Fatalf("1x reload ticks = %d, want 60", got)
	}
	config.G.SpeedMultiplier = 2
	if got := ReloadTicks(1); got != 60 {
		t.Fatalf("2x reload ticks = %d, want 60", got)
	}

	config.G.SpeedMultiplier = 1
	SetSimTick(10)
	gun := &Gun{ReloadTime: 1, ReloadStartTick: 10}
	time.Sleep(20 * time.Millisecond)
	if gun.Reloaded() {
		t.Fatal("wall clock advanced but gun reloaded before 60 ticks")
	}
	SetSimTick(69)
	if gun.Reloaded() {
		t.Fatal("gun reloaded one tick early")
	}
	SetSimTick(70)
	if !gun.Reloaded() {
		t.Fatal("gun still reloading after 60 ticks")
	}
}
