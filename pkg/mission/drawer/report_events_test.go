package drawer

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/i18n"
	"github.com/narasux/jutland/pkg/mission/faction"
	objBullet "github.com/narasux/jutland/pkg/mission/object/bullet"
	objRef "github.com/narasux/jutland/pkg/mission/object/reference"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
	"github.com/narasux/jutland/pkg/mission/state"
	"github.com/narasux/jutland/pkg/utils/colorx"
)

// TestBattleReportEventSegmentsColorsCriticalDamage 验证战报伤害数字按暴击档位着色：普通白、三倍黄、十倍红。
// 场景：iowa 以 shell 命中 yamato（Tick=60、Count=1、Damage=123），分别使用 CriticalTypeNone /
// ThreeTimes / TenTimes；伤害颜色由 battleReportDamageColor 决定，与浮动伤害数字保持一致。
// 预期：文本中不残留内部占位符 \x01；含 "123" 的段颜色依次为 battleReportValueClr、colorx.Yellow、colorx.Red。
// 覆盖：battleReportEventSegments 拆段 + battleReportSegmentsText 拼全文，逐档断言伤害段颜色与数字存在。
func TestBattleReportEventSegmentsColorsCriticalDamage(t *testing.T) {
	cases := []struct {
		name     string
		critical objBullet.CriticalType
		want     any
	}{
		{name: "normal", critical: objBullet.CriticalTypeNone, want: battleReportValueClr},
		{name: "threeTimes", critical: objBullet.CriticalTypeThreeTimes, want: colorx.Yellow},
		{name: "tenTimes", critical: objBullet.CriticalTypeTenTimes, want: colorx.Red},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entry := state.BattleLogEntry{
				Tick:      60,
				ActorName: "iowa", ActorType: "battleship",
				TargetName: "yamato", TargetType: "battleship",
				Action: state.BattleLogShipHit,
				Count:  1,
				Hit: objUnit.HitInfo{
					WeaponType: "shell",
					Damage:     123,
					Critical:   tc.critical,
				},
			}
			segments := battleReportEventSegments(entry)
			require.NotContains(t, battleReportSegmentsText(segments), battleReportDamageMarker)

			found := false
			for _, segment := range segments {
				if !strings.Contains(segment.Text, "123") {
					continue
				}
				require.Equal(t, tc.want, segment.Color)
				found = true
			}
			require.True(t, found, "伤害数字应出现在某一段里")
		})
	}
}

// TestBattleReportPlaneLossMarksSidePlayer 验证非战斗损失按损失方标敌我，行内不再重复阵营。
// 场景：BattleLogPlaneLost 没有攻击者（ActorName 为空），Tick=60、F4F-3（fighter）、Count=1，
// TargetPlayer 分别取 HumanAlpha（己方视角）与 ComputerAlpha；战况页左侧标签由
// battleReportSidePlayer 决定，阵营信息只保留在标签里，避免同一行两次出现「我方/敌方」。
// 预期：损失行的 side player 恒等于 TargetPlayer，行文本不含「我方」「敌方」；
// 普通命中行的 side player 等于 ActorPlayer；失败说明标签会标错阵营或行内又出现重复文案。
// 覆盖：BattleLogPlaneLost 与 BattleLogShipHit 两条分支，先断言 side player 再检查行文本。
func TestBattleReportPlaneLossMarksSidePlayer(t *testing.T) {
	lost := state.BattleLogEntry{
		Tick:          60,
		TargetPlayer:  faction.HumanAlpha,
		TargetName:    "F4F-3",
		TargetType:    "fighter",
		TargetIsPlane: true,
		Action:        state.BattleLogPlaneLost,
		Count:         1,
	}
	require.Equal(t, faction.HumanAlpha, battleReportSidePlayer(lost))
	lostText := battleReportSegmentsText(battleReportEventSegments(lost))
	require.NotContains(t, lostText, "我方")
	require.NotContains(t, lostText, "敌方")

	lost.TargetPlayer = faction.ComputerAlpha
	require.Equal(t, faction.ComputerAlpha, battleReportSidePlayer(lost))

	hit := state.BattleLogEntry{
		Tick:         60,
		ActorPlayer:  faction.HumanAlpha,
		ActorName:    "fletcher",
		ActorType:    string(objUnit.ShipTypeDestroyer),
		TargetPlayer: faction.ComputerAlpha,
		TargetName:   "fubuki",
		TargetType:   string(objUnit.ShipTypeDestroyer),
		Action:       state.BattleLogShipHit,
		Count:        1,
		Hit:          objUnit.HitInfo{WeaponType: string(objBullet.TypeShell), Damage: 120},
	}
	require.Equal(t, faction.HumanAlpha, battleReportSidePlayer(hit))
}

// TestBattleReportDepthChargeSinkShowsWeapon 验证深弹击沉行写出投弹舰与「深水炸弹」，不退化未知武器。
// 场景：中文语言下，gurkha（destroyer）以 TypeDepthCharge 击沉 nautilus（submarine），
// Tick=60、Count=1、单发伤害 1200、TotalDamage=2770（大于单发伤害，追加累计伤害）。
// 预期：文本含 MsgBattleReportWeaponDepthCharge 与 "gurkha"，且不出现 MsgBattleReportWeaponUnknown。
// 覆盖：battleReportWeaponText 的 TypeDepthCharge 分支、带 Actor 的 BattleLogShipSunk 击杀行与 i18n 语言切换 Cleanup。
func TestBattleReportDepthChargeSinkShowsWeapon(t *testing.T) {
	previousLanguage := i18n.CurrentLanguage()
	i18n.SetLanguage(string(i18n.LanguageZhHans))
	t.Cleanup(func() { i18n.SetLanguage(string(previousLanguage)) })

	entry := state.BattleLogEntry{
		Tick:         60,
		ActorPlayer:  faction.HumanAlpha,
		ActorName:    "gurkha",
		ActorType:    string(objUnit.ShipTypeDestroyer),
		TargetPlayer: faction.ComputerAlpha,
		TargetName:   "nautilus",
		TargetType:   string(objUnit.ShipTypeSubmarine),
		Action:       state.BattleLogShipSunk,
		Count:        1,
		Hit: objUnit.HitInfo{
			WeaponType: string(objBullet.TypeDepthCharge),
			Damage:     1200,
		},
		TotalDamage: 2770,
	}
	text := battleReportSegmentsText(battleReportEventSegments(entry))
	require.Contains(t, text, i18n.Text(i18n.MsgBattleReportWeaponDepthCharge))
	require.Contains(t, text, "gurkha")
	require.NotContains(t, text, i18n.Text(i18n.MsgBattleReportWeaponUnknown))
}

// TestBattleReportSelfHitRow 验证没有配对撞击记录的撞击自伤仍按原样成行。
// 场景：中文语言下，Yamato 撞击后自伤 450，记录 Action=BattleLogShipSelfHit、
// Hit.WeaponType=ram、Tick=60。
// 预期：行文本含 Yamato、「自伤」与 450，且不出现「未知武器」；失败说明自伤仍只扣血不入详情。
// 覆盖：battleReportEventSegments 的 SelfHit 分支、TypeRam 武器文案与伤害片段渲染。
func TestBattleReportSelfHitRow(t *testing.T) {
	previousLanguage := i18n.CurrentLanguage()
	i18n.SetLanguage(string(i18n.LanguageZhHans))
	t.Cleanup(func() { i18n.SetLanguage(string(previousLanguage)) })

	entry := state.BattleLogEntry{
		Tick:         60,
		ActorPlayer:  faction.HumanAlpha,
		ActorName:    "Yamato",
		ActorType:    string(objUnit.ShipTypeBattleShip),
		TargetPlayer: faction.HumanAlpha,
		TargetName:   "Yamato",
		TargetType:   string(objUnit.ShipTypeBattleShip),
		Action:       state.BattleLogShipSelfHit,
		Count:        1,
		Hit:          objUnit.HitInfo{WeaponType: string(objBullet.TypeRam), Damage: 450},
	}
	text := battleReportSegmentsText(battleReportEventSegments(entry))
	require.Contains(t, text, "Yamato")
	require.Contains(t, text, "自伤")
	require.Contains(t, text, "450")
	require.NotContains(t, text, i18n.Text(i18n.MsgBattleReportWeaponUnknown))
}

// TestBattleReportRamHitUsesRamColor 验证撞击命中行只把「撞击」关键词染成品红。
// 场景：中文下 Yamato 以 ram 命中 Monterey，造成 3420 伤害、非暴击；旧实现整行品红，
// 长战报里船名和普通文案也一起变色，可读性差。
// 预期：含「撞击」的段为 battleReportRamClr，含 "3,420" 的伤害段为 battleReportValueClr，
// 含船名的普通段恢复正文色；失败说明整行仍被染成撞击色。
// 覆盖：battleReportEventSegments 的武器 marker 拆段、伤害档位与普通文字选色。
func TestBattleReportRamHitUsesRamColor(t *testing.T) {
	previousLanguage := i18n.CurrentLanguage()
	i18n.SetLanguage(string(i18n.LanguageZhHans))
	t.Cleanup(func() { i18n.SetLanguage(string(previousLanguage)) })

	entry := state.BattleLogEntry{
		Tick:         60,
		ActorPlayer:  faction.HumanAlpha,
		ActorName:    "Yamato",
		ActorType:    string(objUnit.ShipTypeBattleShip),
		TargetPlayer: faction.ComputerAlpha,
		TargetName:   "monterey_m_6",
		TargetType:   string(objUnit.ShipTypeBattleShip),
		Action:       state.BattleLogShipHit,
		Count:        1,
		Hit: objUnit.HitInfo{
			WeaponType: string(objBullet.TypeRam),
			Damage:     3420,
		},
	}
	segments := battleReportEventSegments(entry)
	text := battleReportSegmentsText(segments)
	require.Contains(t, text, i18n.Text(i18n.MsgBattleReportWeaponRam))
	require.Contains(t, text, "3,420")

	weaponClr, damageClr, actorClr := false, false, false
	for _, segment := range segments {
		if strings.Contains(segment.Text, i18n.Text(i18n.MsgBattleReportWeaponRam)) {
			require.Equal(t, battleReportRamClr, segment.Color)
			weaponClr = true
		}
		if strings.Contains(segment.Text, "3,420") {
			require.Equal(t, battleReportValueClr, segment.Color)
			damageClr = true
		}
		if strings.Contains(segment.Text, "Yamato") {
			require.Equal(t, battleReportValueClr, segment.Color)
			actorClr = true
		}
	}
	require.True(t, weaponClr, "撞击武器文案应出现在某一段里")
	require.True(t, damageClr, "撞击伤害数字应单独成段")
	require.True(t, actorClr, "普通船名不应被整行染成品红")
}

// TestBattleReportRamSinkKeepsKillColor 验证撞击击沉行只染「撞击」与「击沉」，其余回正文色。
// 场景：中文下 Yamato 以 ram 击沉 Monterey，单发 3420、累计 4084、吨位 4084。
// 预期：「撞击」为 battleReportRamClr，动作词「击沉」为 battleReportKillClr，
// 船名等普通文字为 battleReportValueClr；失败说明整行仍被染红或丢失击杀色。
// 覆盖：battleReportEventSegments 的武器 marker、击杀动作覆盖与吨位后缀拼行。
func TestBattleReportRamSinkKeepsKillColor(t *testing.T) {
	previousLanguage := i18n.CurrentLanguage()
	i18n.SetLanguage(string(i18n.LanguageZhHans))
	t.Cleanup(func() { i18n.SetLanguage(string(previousLanguage)) })

	entry := state.BattleLogEntry{
		Tick:         60,
		ActorPlayer:  faction.HumanAlpha,
		ActorName:    "Yamato",
		ActorType:    string(objUnit.ShipTypeBattleShip),
		TargetPlayer: faction.ComputerAlpha,
		TargetName:   "monterey_m_6",
		TargetType:   string(objUnit.ShipTypeBattleShip),
		Action:       state.BattleLogShipSunk,
		Count:        1,
		Tonnage:      4084,
		Hit: objUnit.HitInfo{
			WeaponType: string(objBullet.TypeRam),
			Damage:     3420,
		},
		TotalDamage: 4084,
	}
	segments := battleReportEventSegments(entry)
	require.True(t, strings.Contains(battleReportSegmentsText(segments), "撞击"))

	ramClr, killClr := false, false
	for _, segment := range segments {
		if strings.Contains(segment.Text, "撞击") {
			require.Equal(t, battleReportRamClr, segment.Color)
			ramClr = true
		}
		if strings.Contains(segment.Text, "击沉") {
			require.Equal(t, battleReportKillClr, segment.Color)
			killClr = true
		}
	}
	require.True(t, ramClr, "撞击文案应为撞击色")
	require.True(t, killClr, "击沉动作应保留击杀红")
}

// TestBattleReportDistinguishesDepthChargeVariants 验证战报按发射器名区分普通深弹与刺猬弹。
// 场景：两类弹药 WeaponType 都是 depth_charge；旧实现统一显示「深水炸弹」，24 发刺猬弹命中也会被误读成普通深弹。
// 预期：Hedgehog/Mk10 显示刺猬弹，MkVII/Type94 仍显示深水炸弹；空发射器名回退普通深弹。
// 覆盖：表驱动构造 WeaponName，调用 battleReportWeaponText 并与对应 i18n 文案比较。
func TestBattleReportDistinguishesDepthChargeVariants(t *testing.T) {
	previousLanguage := i18n.CurrentLanguage()
	i18n.SetLanguage(string(i18n.LanguageZhHans))
	t.Cleanup(func() { i18n.SetLanguage(string(previousLanguage)) })

	cases := []struct {
		weaponName string
		want       i18n.MessageID
	}{
		{"UK/DC/24/Hedgehog", i18n.MsgBattleReportWeaponHedgehog},
		{"US/DC/24/Mk10", i18n.MsgBattleReportWeaponHedgehog},
		{"UK/DC/5/MkVII", i18n.MsgBattleReportWeaponDepthCharge},
		{"JP/DC/2/Type94", i18n.MsgBattleReportWeaponDepthCharge},
		{"", i18n.MsgBattleReportWeaponDepthCharge},
	}
	for _, tc := range cases {
		entry := state.BattleLogEntry{Hit: objUnit.HitInfo{
			WeaponType: string(objBullet.TypeDepthCharge),
			WeaponName: tc.weaponName,
		}}
		require.Equal(t, i18n.Text(tc.want), battleReportWeaponText(entry))
	}
}

// TestBattleReportWeaponTextRailGunUsesName 验证小黄鸭的超电磁炮在战报中显示为武器名，而不是按 1024mm 弹径显示成舰炮。
// 场景：RailGun 使用 1024mm 炮弹走 TypeShell 管线，Hit.WeaponName 记录的是 "RailGun"；普通舰炮则没有该名称。
// 预期：RailGun 命中返回各语言的「超电磁炮 / 超電磁炮 / Railgun / レールガン / Рельсотрон」，无 WeaponName 的 1024mm 炮弹仍回退「1024mm 舰炮」。
// 覆盖：依次切五种语言构造 RailGun 的 TypeShell 命中，断言展示名；中文下再断言普通炮弹口径回退，Cleanup 复位原语言。
func TestBattleReportWeaponTextRailGunUsesName(t *testing.T) {
	previousLanguage := i18n.CurrentLanguage()
	t.Cleanup(func() { i18n.SetLanguage(string(previousLanguage)) })

	railGun := state.BattleLogEntry{Hit: objUnit.HitInfo{
		WeaponType: string(objBullet.TypeShell),
		WeaponName: "RailGun",
		Diameter:   1024,
	}}
	wantByLanguage := map[i18n.Language]string{
		i18n.LanguageZhHans:   "超电磁炮",
		i18n.LanguageZhHant:   "超電磁炮",
		i18n.LanguageEnglish:  "Railgun",
		i18n.LanguageJapanese: "レールガン",
		i18n.LanguageRussian:  "Рельсотрон",
	}
	for language, want := range wantByLanguage {
		i18n.SetLanguage(string(language))
		require.Equal(t, want, battleReportWeaponText(railGun))
	}

	i18n.SetLanguage(string(i18n.LanguageZhHans))
	ordinary := state.BattleLogEntry{Hit: objUnit.HitInfo{
		WeaponType: string(objBullet.TypeShell),
		Diameter:   1024,
	}}
	require.Equal(t, "1024mm 舰炮", battleReportWeaponText(ordinary))
}

// TestBattleReportWeaponTextMarksMIRVSourceMissile 验证 MIRV 分弹头的战报武器文案带出母弹名。
// 场景：三叉戟 II D5 释放的 W76 分弹头命中，HitInfo 记 AmmoName=弹头、SourceAmmoName=母弹；
// 旧文案只按弹头显示名拼成「W76 分弹头 导弹」，看不出它来自哪枚导弹。
// 预期：battleReportWeaponText 返回「三叉戟 II D5 导弹的 W76 分弹头」；
// 不带 SourceAmmoName 的普通导弹仍按「型号 导弹」显示。
// 覆盖：临时注册 W76、三叉戟 II D5 与普通导弹的展示名（用后还原），中文语言下断言带来源与不带来源两条分支。
func TestBattleReportWeaponTextMarksMIRVSourceMissile(t *testing.T) {
	previousLanguage := i18n.CurrentLanguage()
	i18n.SetLanguage(string(i18n.LanguageZhHans))
	t.Cleanup(func() { i18n.SetLanguage(string(previousLanguage)) })

	const (
		warhead = "test/US/MSL/2030/W76"
		missile = "test/US/MSL/2030/UGM-133A"
		plain   = "test/US/MSL/1959/RIM-8G"
	)
	for name, display := range map[string]string{
		warhead: "W76 分弹头",
		missile: "三叉戟 II D5",
		plain:   "黄铜骑士",
	} {
		old := objRef.GetReference(name)
		objRef.SetReference(i18n.LanguageZhHans, name, &objRef.Reference{DisplayName: display})
		t.Cleanup(func() { objRef.SetReference(i18n.LanguageZhHans, name, old) })
	}

	mirv := state.BattleLogEntry{Hit: objUnit.HitInfo{
		WeaponType:     string(objBullet.TypeMissile),
		AmmoName:       warhead,
		SourceAmmoName: missile,
	}}
	require.Equal(t, "三叉戟 II D5 导弹的 W76 分弹头", battleReportWeaponText(mirv))

	ordinary := state.BattleLogEntry{Hit: objUnit.HitInfo{
		WeaponType: string(objBullet.TypeMissile),
		AmmoName:   plain,
	}}
	require.Equal(t, "黄铜骑士 导弹", battleReportWeaponText(ordinary))
}

// TestBattleReportASWRocketShowsASWRocket 验证反潜火箭深弹以 rocket 类型结算后仍显示「反潜火箭」。
// 场景：65 式与 87式弹都是 rocket + antiSubmarine，WeaponType 为 rocket；
// 若战报只按类型分支或只认 65 式，会把反潜火箭写成普通「火箭弹」。
// 预期：WeaponName=CN/250/5/Type65 与 CN/240/6/Type87 返回 MsgBattleReportWeaponASWRocket；
// 未登记或非反潜的普通火箭（JP/120/28/Type4/AA）仍返回 MsgBattleReportWeaponRocket。
// 覆盖：临时注册 RocketLauncherMap 两个反潜模板（用后还原），逐个 case 断言 battleReportWeaponText。
func TestBattleReportASWRocketShowsASWRocket(t *testing.T) {
	previousLanguage := i18n.CurrentLanguage()
	i18n.SetLanguage(string(i18n.LanguageZhHans))
	t.Cleanup(func() { i18n.SetLanguage(string(previousLanguage)) })

	previousLaunchers := objUnit.RocketLauncherMap
	objUnit.RocketLauncherMap = map[string]*objUnit.RocketLauncher{
		"CN/250/5/Type65": {Name: "CN/250/5/Type65", AntiSubmarine: true},
		"CN/240/6/Type87": {Name: "CN/240/6/Type87", AntiSubmarine: true},
	}
	t.Cleanup(func() { objUnit.RocketLauncherMap = previousLaunchers })

	cases := []struct {
		weaponName string
		want       i18n.MessageID
	}{
		{"CN/250/5/Type65", i18n.MsgBattleReportWeaponASWRocket},
		{"CN/240/6/Type87", i18n.MsgBattleReportWeaponASWRocket},
		{"JP/120/28/Type4/AA", i18n.MsgBattleReportWeaponRocket},
	}
	for _, tc := range cases {
		entry := state.BattleLogEntry{Hit: objUnit.HitInfo{
			WeaponType: string(objBullet.TypeRocket),
			WeaponName: tc.weaponName,
		}}
		require.Equal(t, i18n.Text(tc.want), battleReportWeaponText(entry))
	}
}

// TestBattleReportLogRowsMergeRamSelfDamage 验证撞击命中与反作用自伤在展示层并成一行。
// 场景：非击沉时日志顺序是 hit→selfHit，击沉时是 selfHit→sink；两种顺序都必须配对成功。
// 预期：命中行 selfDamage=3423 且自伤行隐藏；selfHit 在前时反伤并到 sink 行；
// 没有配对撞击记录的自伤仍保持可见。失败意味着详情页仍出现 4 行或反伤被吞掉。
// 覆盖：三段日志组合（命中+自伤、自伤+击沉、单独自伤），断言可见行数与 selfDamage。
func TestBattleReportLogRowsMergeRamSelfDamage(t *testing.T) {
	hit := state.BattleLogEntry{
		Tick: 60, ActorName: "Yamato", Action: state.BattleLogShipHit,
		Hit: objUnit.HitInfo{WeaponType: string(objBullet.TypeRam), Damage: 16291},
	}
	self := state.BattleLogEntry{
		Tick: 60, ActorName: "Yamato", Action: state.BattleLogShipSelfHit,
		Hit: objUnit.HitInfo{WeaponType: string(objBullet.TypeRam), Damage: 3423},
	}

	rows := battleReportVisibleRows(battleReportLogRows([]state.BattleLogEntry{hit, self}))
	require.Len(t, rows, 1)
	require.Equal(t, 3423.0, rows[0].selfDamage)
	require.Equal(t, state.BattleLogShipHit, rows[0].entry.Action)

	sink := state.BattleLogEntry{
		Tick: 61, ActorName: "Bismarck", Action: state.BattleLogShipSunk,
		Hit: objUnit.HitInfo{WeaponType: string(objBullet.TypeRam), Damage: 10384},
	}
	selfBismarck := state.BattleLogEntry{
		Tick: 61, ActorName: "Bismarck", Action: state.BattleLogShipSelfHit,
		Hit: objUnit.HitInfo{WeaponType: string(objBullet.TypeRam), Damage: 2794},
	}
	rows = battleReportVisibleRows(battleReportLogRows([]state.BattleLogEntry{selfBismarck, sink}))
	require.Len(t, rows, 1)
	require.Equal(t, 2794.0, rows[0].selfDamage)
	require.Equal(t, state.BattleLogShipSunk, rows[0].entry.Action)

	rows = battleReportVisibleRows(battleReportLogRows([]state.BattleLogEntry{self}))
	require.Len(t, rows, 1)
	require.Equal(t, state.BattleLogShipSelfHit, rows[0].entry.Action)
}

// TestBattleReportMergedRamRowShowsRecoil 验证合并后的撞击行只给关键词和反伤标签上色。
// 场景：中文下 Yamato 撞击 Bismarck，造成 16,291 伤害，自身承担 3,423 反伤。
// 预期：文本同时含「撞击」「承担反伤」「16,291」「3,423」；「撞击」「承担反伤」为撞击色，
// 反伤数字为数值色，船名等普通文字为正文色；失败说明整行仍被染红或反伤没拼进同一行。
// 覆盖：battleReportEventSegmentsWithSelf 的武器 marker、反伤格式与伤害 marker 拆段。
func TestBattleReportMergedRamRowShowsRecoil(t *testing.T) {
	previousLanguage := i18n.CurrentLanguage()
	i18n.SetLanguage(string(i18n.LanguageZhHans))
	t.Cleanup(func() { i18n.SetLanguage(string(previousLanguage)) })

	entry := state.BattleLogEntry{
		Tick:         60,
		ActorPlayer:  faction.HumanAlpha,
		ActorName:    "Yamato",
		ActorType:    string(objUnit.ShipTypeBattleShip),
		TargetPlayer: faction.ComputerAlpha,
		TargetName:   "bismarck",
		TargetType:   string(objUnit.ShipTypeBattleShip),
		Action:       state.BattleLogShipHit,
		Count:        1,
		Hit:          objUnit.HitInfo{WeaponType: string(objBullet.TypeRam), Damage: 16291},
	}
	segments := battleReportEventSegmentsWithSelf(entry, 3423)
	text := battleReportSegmentsText(segments)
	require.Contains(t, text, i18n.Text(i18n.MsgBattleReportWeaponRam))
	require.Contains(t, text, i18n.Text(i18n.MsgBattleReportRamRecoilLabel))
	require.Contains(t, text, "16,291")
	require.Contains(t, text, "3,423")

	ramClr, damageClr, actorClr := false, false, false
	for _, segment := range segments {
		switch {
		case strings.Contains(segment.Text, i18n.Text(i18n.MsgBattleReportWeaponRam)) ||
			strings.Contains(segment.Text, i18n.Text(i18n.MsgBattleReportRamRecoilLabel)):
			require.Equal(t, battleReportRamClr, segment.Color)
			ramClr = true
		case strings.Contains(segment.Text, "3,423"):
			require.Equal(t, battleReportValueClr, segment.Color)
			damageClr = true
		case strings.Contains(segment.Text, "Yamato"):
			require.Equal(t, battleReportValueClr, segment.Color)
			actorClr = true
		}
	}
	require.True(t, ramClr, "撞击与承担反伤应为撞击色")
	require.True(t, damageClr, "反伤数字应为数值色")
	require.True(t, actorClr, "普通船名应保持正文色")
}

// TestBattleReportFritzXBombShowsName 验证游戏内战报把 Fritz X 显示为型号名，而不是泛化的「1400kg 炸弹」。
// 场景：Do217K 投放的 Fritz X 仍是 bomb 类型、Weight=1400；旧展示只按类型/重量输出，玩家无法从战报区分它和普通 1400kg 炸弹。
// 预期：WeaponName 为 GER/FritzX/1 时返回 Fritz X；普通 1400kg 炸弹仍返回本地化的「1400kg 炸弹」。
// 覆盖：表驱动构造两类 Bomb BattleLogEntry，切换 zh-Hans 后调用 battleReportWeaponText，逐项比较 i18n 文案。
func TestBattleReportFritzXBombShowsName(t *testing.T) {
	previousLanguage := i18n.CurrentLanguage()
	i18n.SetLanguage(string(i18n.LanguageZhHans))
	t.Cleanup(func() { i18n.SetLanguage(string(previousLanguage)) })

	cases := []struct {
		name       string
		weaponName string
		want       string
	}{
		{
			name:       "Fritz X",
			weaponName: "GER/FritzX/1",
			want:       i18n.Text(i18n.MsgBattleReportWeaponFritzX),
		},
		{
			name:       "ordinary 1400kg bomb",
			weaponName: "GER/BB/1400/LB/SC1400",
			want:       i18n.Format(i18n.MsgBattleReportWeaponBomb, map[string]any{"Weight": 1400}),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			entry := state.BattleLogEntry{
				Hit: objUnit.HitInfo{
					WeaponType: string(objBullet.TypeBomb),
					WeaponName: tc.weaponName,
					Weight:     1400,
				},
			}
			require.Equal(t, tc.want, battleReportWeaponText(entry))
		})
	}
}

// TestBattleReportMissileShotDownRow 验证近防炮击落导弹的战报行显示武器口径、击落动作与导弹名。
// 场景：055 用 30mm 防空炮弹击落一枚鹰击-18A，日志 Action=BattleLogMissileShotDown、TargetIsMissile=true；提前注册该弹药的图鉴显示名。
// 预期：整行文本同时包含「30mm 防空炮」「击落」与「鹰击-18A 导弹」，且不再把导弹目标当成舰船类型拼行。
// 覆盖：battleReportEventSegments 的 MissileShotDown 动作和导弹目标分支、battleReportWeaponText 对 TargetIsMissile 的防空炮文案分支。
func TestBattleReportMissileShotDownRow(t *testing.T) {
	previousLanguage := i18n.CurrentLanguage()
	i18n.SetLanguage(string(i18n.LanguageZhHans))
	t.Cleanup(func() { i18n.SetLanguage(string(previousLanguage)) })

	const ammo = "test/CN/MSL/2014/YJ-18A"
	old := objRef.GetReference(ammo)
	objRef.SetReference(i18n.LanguageZhHans, ammo, &objRef.Reference{DisplayName: "鹰击-18A"})
	t.Cleanup(func() { objRef.SetReference(i18n.LanguageZhHans, ammo, old) })

	entry := state.BattleLogEntry{
		Tick:            60,
		ActorPlayer:     faction.HumanAlpha,
		ActorName:       "055",
		ActorType:       "destroyer",
		TargetPlayer:    faction.ComputerAlpha,
		TargetName:      ammo,
		TargetType:      "missile",
		TargetIsMissile: true,
		Action:          state.BattleLogMissileShotDown,
		Count:           1,
		Hit: objUnit.HitInfo{
			WeaponType: string(objBullet.TypeShell), Diameter: 30, WeaponName: "CN/30/70/11/PJ11",
		},
	}
	text := battleReportSegmentsText(battleReportEventSegments(entry))
	require.Contains(t, text, "30mm 防空炮")
	require.Contains(t, text, "击落")
	require.Contains(t, text, "鹰击-18A 导弹")
}
