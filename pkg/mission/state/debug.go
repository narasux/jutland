package state

// DebugFlags 调试标志
type DebugFlags struct {
	// DamageColorByTeam 区分敌我伤害颜色
	DamageColorByTeam bool
	// ShowCursorPosObjInfo 显示光标悬停对象信息
	ShowCursorPosObjInfo bool
	// ShowPlaneHP 显示飞机生命值（当前 HP / 总 HP）
	ShowPlaneHP bool
	// ShowHitBoxes 显示舰船和飞机的受打击范围
	ShowHitBoxes bool
	// ShowAirfieldRunway 选中机场时展示跑道方位线（白色带箭头直线）
	ShowAirfieldRunway bool
	// CompactPauseHint 暂停时只在左下角显示提示文字，不绘制暂停面板
	CompactPauseHint bool
}

// IsActive 判断是否有任何调试标志已启用
func (f DebugFlags) IsActive() bool {
	return f.DamageColorByTeam || f.ShowCursorPosObjInfo ||
		f.ShowPlaneHP || f.ShowHitBoxes || f.ShowAirfieldRunway || f.CompactPauseHint
}
