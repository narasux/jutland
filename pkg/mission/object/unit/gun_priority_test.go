package unit

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestValidGunPriority 验证目标优先级只接受空/air/ship/submarine/land 五个值。
// 场景：配置写错（大小写、中文、缩写）时应在初始化阶段直接报错，而不是静默按默认顺序。
// 预期：空串与四个合法值返回 true；"Air"、"plane"、"海"、"sub" 返回 false。
// 覆盖：表驱动遍历 5 个合法值与 4 个非法值，覆盖 ValidGunPriority 的全部分支。
func TestValidGunPriority(t *testing.T) {
	for _, priority := range []string{
		GunPriorityNone, GunPriorityAir, GunPriorityShip, GunPrioritySubmarine, GunPriorityLand,
	} {
		require.True(t, ValidGunPriority(priority), "priority %q should be valid", priority)
	}
	for _, priority := range []string{"Air", "plane", "海", "sub"} {
		require.False(t, ValidGunPriority(priority), "priority %q should be rejected", priority)
	}
}
