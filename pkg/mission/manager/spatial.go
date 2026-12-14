package manager

import (
	"math"

	objUnit "github.com/narasux/jutland/pkg/mission/object/unit"
)

const combatCellSize = 8

// 舰体命中半径的上限（地图格）。普通舰取 Length × Width 对角线的一半；
// 多体舰按最外侧船体算，美利坚号（493 m × 255 m）约 2.2 格，仍小于 3。
// 命中查询按弹速再加上它，避免漏掉桶边缘的船。
const maxHullHitRadius = 3

// combatIndex 是只活一拍的均匀格子网。桶键由格子坐标拼成，不给每艘船单独分配对象。
type combatIndex struct {
	ships  map[uint64][]*objUnit.BattleShip
	planes map[uint64][]*objUnit.Plane
}

func combatBucket(v float64) int {
	return int(math.Floor(v / combatCellSize))
}

func combatCellKey(x, y int) uint64 {
	return uint64(uint32(int32(x)))<<32 | uint64(uint32(int32(y)))
}

func bucketRings(radius float64) int {
	if radius <= 0 {
		return 0
	}
	return int(math.Ceil(radius / combatCellSize))
}

func (idx *combatIndex) rebuild(ships map[string]*objUnit.BattleShip, planes map[string]*objUnit.Plane) {
	idx.reset()
	for _, ship := range ships {
		idx.addShip(ship)
	}
	for _, plane := range planes {
		idx.addPlane(plane)
	}
}

// rebuildOrdered 使用按 UID 排好的切片重建，桶内顺序因此稳定；游戏主循环用它。
func (idx *combatIndex) rebuildOrdered(ships []*objUnit.BattleShip, planes []*objUnit.Plane) {
	idx.reset()
	for _, ship := range ships {
		idx.addShip(ship)
	}
	for _, plane := range planes {
		idx.addPlane(plane)
	}
}

func (idx *combatIndex) reset() {
	if idx.ships == nil {
		idx.ships = map[uint64][]*objUnit.BattleShip{}
		idx.planes = map[uint64][]*objUnit.Plane{}
	}
	for key, list := range idx.ships {
		if len(list) > 0 {
			idx.ships[key] = list[:0]
		}
	}
	for key, list := range idx.planes {
		if len(list) > 0 {
			idx.planes[key] = list[:0]
		}
	}
}

func (idx *combatIndex) addShip(ship *objUnit.BattleShip) {
	key := combatCellKey(combatBucket(ship.CurPos.RX), combatBucket(ship.CurPos.RY))
	idx.ships[key] = append(idx.ships[key], ship)
}

func (idx *combatIndex) addPlane(plane *objUnit.Plane) {
	key := combatCellKey(combatBucket(plane.CurPos.RX), combatBucket(plane.CurPos.RY))
	idx.planes[key] = append(idx.planes[key], plane)
}

// eachShip 访问可能落在半径内的船。回调返回 true 时停止。
func (idx *combatIndex) eachShip(x, y, radius float64, fn func(*objUnit.BattleShip) bool) {
	eachBucket(idx.ships, x, y, radius, fn)
}

// eachPlane 访问可能落在半径内的飞机。回调返回 true 时停止。
func (idx *combatIndex) eachPlane(x, y, radius float64, fn func(*objUnit.Plane) bool) {
	eachBucket(idx.planes, x, y, radius, fn)
}

func eachBucket[T any](buckets map[uint64][]T, x, y, radius float64, fn func(T) bool) {
	if radius <= 0 || buckets == nil {
		return
	}
	rings := bucketRings(radius)
	bx, by := combatBucket(x), combatBucket(y)
	for iy := by - rings; iy <= by+rings; iy++ {
		for ix := bx - rings; ix <= bx+rings; ix++ {
			for _, item := range buckets[combatCellKey(ix, iy)] {
				if fn(item) {
					return
				}
			}
		}
	}
}
