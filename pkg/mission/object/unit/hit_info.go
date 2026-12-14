package unit

import (
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
)

// HitInfo 最近一次命中使用的武器与实际伤害，供战报详情展示。
type HitInfo struct {
	// WeaponType shell / torpedo / bomb / rocket / laser / ram
	WeaponType string
	// WeaponName 发射器/投放器配置名，用于战报区分深弹、刺猬弹与反潜火箭
	WeaponName string
	// AmmoName 弹药配置名，用于战报显示导弹型号等具体弹药
	AmmoName string
	// SourceAmmoName 释放该弹药的母弹配置名（MIRV 分弹头用）；普通弹药为空
	SourceAmmoName string
	// Diameter 口径整数（旧字段；精确值优先看 Caliber）
	Diameter int
	// Caliber 弹药配置中的精确口径文本，例如 7.62 / 12.7 / 203
	Caliber string
	// Weight 炸弹重量（kg），仅炸弹使用
	Weight int
	// Damage 本次实际伤害
	Damage float64
	// Critical 本次命中的暴击类型：普通 / 三倍 / 十倍
	Critical objBullet.CriticalType
}
