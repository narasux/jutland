package drawer

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"

	"github.com/narasux/jutland/pkg/mission/faction"
	objExplosion "github.com/narasux/jutland/pkg/mission/object/explosion"
	objPos "github.com/narasux/jutland/pkg/mission/object/position"
)

// TestDrawNuclearBlastPhasesDoNotPanic 验证核爆四层特效在闪白 / 火球 / 冲击环 / 烟环各阶段都能绘制。
// 场景：Age 取 0、3、30、54、75、150、299、479，Life=480，Size=6.8，在 900×900 屏幕上绘制。
// 预期：drawNuclearBlast 均正常返回；只验证绘制路径与资源加载，不做像素断言，因为粒子的最终观感
// 依赖 Ebiten 的实际合成，自动化测试无法稳定判断。
// 覆盖：闪白（0~5）、火球（0~179）、冲击环（6~53）、烟环（36~479）四条分支与
// explo_2 / EffectRing / EffectCircle 资源。
func TestDrawNuclearBlastPhasesDoNotPanic(t *testing.T) {
	screen := ebiten.NewImage(900, 900)
	d := &Drawer{}
	assert.NotPanics(t, func() {
		for _, age := range []int{0, 3, 30, 54, 75, 150, 299, 479} {
			e := objExplosion.NewHitEffect(
				objExplosion.KindNuclearBlast, objPos.NewR(10, 10), 0, 6.8, 480, 7, faction.HumanAlpha,
			)
			e.Age = age
			d.drawNuclearBlast(screen, e, 450, 450, 1)
		}
	})
}
