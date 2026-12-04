package aigen

import (
	"fmt"
	"log"
	"os"

	"github.com/narasux/jutland/pkg/mission/metadata"
	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

// LoadSaved 读取 configs/missions_ai.json5，把校验通过的 AI 关卡注册到运行期任务表。
// 单关心智：任何一条配置坏掉只跳过该关，不影响游戏启动。
func LoadSaved() []string {
	data, err := os.ReadFile(SavedMissionsPath())
	if err != nil {
		if !os.IsNotExist(err) {
			log.Printf("[WARN] failed to read %s: %v", SavedMissionsPath(), err)
		}
		return nil
	}
	missions, issues := metadata.ParseMissions(data)
	for _, issue := range issues {
		log.Printf("[WARN] skip invalid AI mission: %v", issue)
	}
	loaded := make([]string, 0, len(missions))
	for _, md := range missions {
		if md.Category != metadata.MissionCategoryAI {
			log.Printf("[WARN] skip non-AI mission %q in %s", md.Name, savedMissionsFile)
			continue
		}
		if metadata.Get(md.Name).Name != "" {
			log.Printf("[WARN] skip AI mission %q: name already exists", md.Name)
			continue
		}
		if err = validateSavedMission(md); err != nil {
			log.Printf("[WARN] skip AI mission %q: %v", md.Name, err)
			continue
		}
		metadata.Register(md)
		loaded = append(loaded, md.Name)
	}
	if len(loaded) > 0 {
		log.Printf("[INFO] loaded %d AI mission(s) from %s", len(loaded), savedMissionsFile)
	}
	return loaded
}

// validateSavedMission 对磁盘上的 AI 关卡做静态校验：舰船/机型存在、不在陆地、双方都有舰船。
func validateSavedMission(md metadata.MissionMetadata) error {
	if md.MapCfg == nil {
		return errNoMap
	}
	if len(md.InitShips) == 0 {
		return errNoShips
	}
	sides := map[string]bool{}
	for _, ship := range md.InitShips {
		if _, ok := objUnit.ShipMap[ship.ShipName]; !ok {
			return errUnknownShip(ship.ShipName)
		}
		if md.MapCfg.Map.IsLand(ship.Pos.MX, ship.Pos.MY) {
			return errShipOnLand(ship.ShipName)
		}
		sides[string(ship.BelongSide)] = true
	}
	if !sides["P1"] || !sides["P2"] {
		return errNoShips
	}
	for _, field := range md.InitAirfields {
		for _, group := range field.PlaneGroups {
			if _, ok := objUnit.PlaneMap[group.Name]; !ok {
				return errUnknownPlane(group.Name)
			}
		}
	}
	for _, point := range md.InitReinforcePoints {
		for _, name := range point.ProvidedShipNames {
			if _, ok := objUnit.ShipMap[name]; !ok {
				return errUnknownShip(name)
			}
		}
	}
	for _, side := range []string{"P1", "P2"} {
		enemy := "P1"
		if side == "P1" {
			enemy = "P2"
		}
		if missionSideHasSubmarines(md, enemy) && !missionSideHasASW(md, side) {
			return errNoASW
		}
	}
	return nil
}

func missionSideHasSubmarines(md metadata.MissionMetadata, side string) bool {
	for _, ship := range md.InitShips {
		if string(ship.BelongSide) != side {
			continue
		}
		if model, ok := objUnit.ShipMap[ship.ShipName]; ok && model.Type == objUnit.ShipTypeSubmarine {
			return true
		}
	}
	for _, point := range md.InitReinforcePoints {
		if string(point.BelongSide) != side {
			continue
		}
		for _, name := range point.ProvidedShipNames {
			if model, ok := objUnit.ShipMap[name]; ok && model.Type == objUnit.ShipTypeSubmarine {
				return true
			}
		}
	}
	return false
}

func missionSideHasASW(md metadata.MissionMetadata, side string) bool {
	for _, ship := range md.InitShips {
		if string(ship.BelongSide) != side {
			continue
		}
		if model, ok := objUnit.ShipMap[ship.ShipName]; ok && model.Weapon.HasAntiSubWeapon {
			return true
		}
	}
	for _, point := range md.InitReinforcePoints {
		if string(point.BelongSide) != side {
			continue
		}
		for _, name := range point.ProvidedShipNames {
			if model, ok := objUnit.ShipMap[name]; ok && model.Weapon.HasAntiSubWeapon {
				return true
			}
		}
	}
	for _, field := range md.InitAirfields {
		if string(field.BelongSide) != side {
			continue
		}
		for _, group := range field.PlaneGroups {
			if plane, ok := objUnit.PlaneMap[group.Name]; ok && plane.HasAntiSubWeapon() {
				return true
			}
		}
	}
	return false
}

// 用 fmt.Errorf 逐条构造，避免在 load.go 里散落大量字符串拼接。
func errUnknownShip(name string) error  { return fmt.Errorf("unknown ship %q", name) }
func errUnknownPlane(name string) error { return fmt.Errorf("unknown plane %q", name) }
func errShipOnLand(name string) error   { return fmt.Errorf("ship %q is on land", name) }

var (
	errNoMap   = fmt.Errorf("mission map not found")
	errNoShips = fmt.Errorf("mission must have ships on both sides")
	errNoASW   = fmt.Errorf("mission has submarines but the opposing side has no anti-submarine weapon")
)
