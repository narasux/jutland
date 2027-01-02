package ship

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/narasux/jutland/pkg/config"
)

// TestPlaneImageDirectoriesMatchConfigTypes 验证 planes.json5 的每种机型都有独立图片目录，侦察机不再混在 other。
// 场景：planeTypes 列出 fighter/multirole/dive_bomber/level_bomber/torpedo_bomber/attacker/scout/other 八个目录；scout 必须有图，
// other 只保留无战斗行为的运输机 C-47A.png。
// 预期：八个目录全部存在且 scout 非空，other 下除 C-47A.png 外出现任何文件都报错；失败说明资源目录与 planeTypes 脱节，启动期会 log.Fatal 或图鉴缺图。
// 覆盖：用 os.Stat 检查每个机型目录，os.ReadDir 检查 scout 数量并遍历 other 文件名。
func TestPlaneImageDirectoriesMatchConfigTypes(t *testing.T) {
	for _, planeType := range planeTypes {
		if _, err := os.Stat(filepath.Join(config.ImgResBaseDir, "planes", planeType)); err != nil {
			t.Fatalf("planes.json5 的机型 %s 缺少图片目录: %s", planeType, err)
		}
	}

	scouts, err := os.ReadDir(filepath.Join(config.ImgResBaseDir, "planes", "scout"))
	if err != nil {
		t.Fatal(err)
	}
	if len(scouts) == 0 {
		t.Fatal("scout 图片目录是空的")
	}

	others, err := os.ReadDir(filepath.Join(config.ImgResBaseDir, "planes", "other"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range others {
		if entry.Name() != "C-47A.png" {
			t.Errorf("other 目录只应保留运输机 C-47A，发现 %s", entry.Name())
		}
	}
}

// TestVariableSweepPlaneImagesLoadSeparately 验证可变后掠翼的两张构型贴图各自加载且不会覆盖主图。
// 场景：fighter 目录同时存在 F-24.png（展开）与 F-24_swept.png（后掠），普通飞机 F8F-2 没有后掠贴图。
// 预期：F-24 的 Get/GetSwept 非 nil、机头到尾部的归一化高度相同，后掠图更窄；F8F-2 的 GetSwept 为 nil。
// 覆盖：在 zoom=10 档读取三张贴图，检查尺寸与 nil 分支，覆盖后缀分流、同一显示比例与普通机型回退。
func TestVariableSweepPlaneImagesLoadSeparately(t *testing.T) {
	extended := Get("F-24", 10)
	swept := GetSwept("F-24", 10)
	if extended == nil || swept == nil {
		t.Fatal("F-24 的展开或后掠贴图未加载")
	}
	if extended.Bounds().Dy() != swept.Bounds().Dy() {
		t.Fatalf(
			"构型贴图高度不一致: extended=%d swept=%d",
			extended.Bounds().Dy(), swept.Bounds().Dy(),
		)
	}
	if extended.Bounds().Dx() <= swept.Bounds().Dx() {
		t.Fatalf(
			"展开翼展 %d 应大于后掠翼展 %d",
			extended.Bounds().Dx(), swept.Bounds().Dx(),
		)
	}
	if GetSwept("F8F-2", 10) != nil {
		t.Fatal("没有后掠贴图的 F8F-2 不应返回高速构型")
	}
}

// TestHelicopterRotorLayerSharesBodyCanvas 验证反潜直升机的拆分素材同时加载机体层和主旋翼层，并让它们与整机顶视图共用画布尺寸。
// 场景：SH-60B 与 Z-20F 资源目录都包含 parts/<name>_body.png 和 parts/<name>_rotor.png，普通固定翼 F-24 没有这些拆件。
// 预期：zoom=10 时两型的 GetBody 与 GetRotor 都非 nil，且各自与 Get(name) 的画布尺寸完全一致；F-24 的 GetRotor 为 nil；失败意味着拆分素材加载错位或误影响固定翼。
// 覆盖：表驱动 SH-60B、Z-20F 两型，逐个读取整机图、机体层和旋翼层并比较画布尺寸；最后检查无拆件机型的 nil 回退。
func TestHelicopterRotorLayerSharesBodyCanvas(t *testing.T) {
	for _, name := range []string{"SH-60B", "Z-20F"} {
		full := Get(name, 10)
		body, bodyOK := GetBody(name, 10)
		rotor := GetRotor(name, 10)
		if full == nil || !bodyOK || body == nil || rotor == nil {
			t.Fatalf(
				"%s 拆分素材未加载: full=%v bodyOK=%v body=%v rotor=%v",
				name,
				full != nil,
				bodyOK,
				body != nil,
				rotor != nil,
			)
		}
		if body.Bounds() != full.Bounds() || rotor.Bounds() != full.Bounds() {
			t.Fatalf(
				"%s 层画布尺寸不一致: full=%v body=%v rotor=%v",
				name, full.Bounds(), body.Bounds(), rotor.Bounds(),
			)
		}
	}
	if GetRotor("F-24", 10) != nil {
		t.Fatal("没有拆件资源的 F-24 不应返回旋翼层")
	}
}
