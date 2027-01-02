package initialize

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/narasux/jutland/pkg/mission/metadata"
)

// TestMidwayAircraftCopiesKeepShipsAndSplitPlaneTypes 验证两个复制关保留原舰船和机场，并只按喷气式/螺旋桨拆分机队。
// 场景：以 MidwayFourCornersTest 为源关，新增 Props 与 Jets 两个测试关；两者都应保留同一张地图、35 艘初始舰船、两座机场的坐标/朝向/跑道/归属及每型 8 架的库存。
// 预期：两关的 InitShips 与源关完全一致；喷气副本只含17型喷气/火箭动力飞机（左场10型、右场7型），螺旋桨副本包含源关全部非喷气机（左场54型、右场65型，其中右场含 SH-60B 与 Z-20F），且筛选不改变原机队顺序。
// 覆盖：读取三关元数据，比较 InitShips、InitFunds、MaxShipCount 与 InitCameraPositions；逐场比较机场几何参数和筛后机队，并断言两副本机队恰好互补且无交集。
func TestMidwayAircraftCopiesKeepShipsAndSplitPlaneTypes(t *testing.T) {
	const (
		sourceName = "MidwayFourCornersTest"
		propsName  = "MidwayFourCornersPropsTest"
		jetsName   = "MidwayFourCornersJetsTest"
	)
	require.Contains(t, metadata.AllMissions(), propsName)
	require.Contains(t, metadata.AllMissions(), jetsName)

	source := metadata.Get(sourceName)
	props := metadata.Get(propsName)
	jets := metadata.Get(jetsName)
	require.NotEmpty(t, source.Name)

	require.Equal(t, source.InitShips, props.InitShips)
	require.Equal(t, source.InitShips, jets.InitShips)
	require.Equal(t, source.InitFunds, props.InitFunds)
	require.Equal(t, source.InitFunds, jets.InitFunds)
	require.Equal(t, source.MaxShipCount, props.MaxShipCount)
	require.Equal(t, source.MaxShipCount, jets.MaxShipCount)
	require.Equal(t, source.InitCameraPositions, props.InitCameraPositions)
	require.Equal(t, source.InitCameraPositions, jets.InitCameraPositions)
	require.Len(t, source.InitAirfields, 2)
	require.Len(t, props.InitAirfields, 2)
	require.Len(t, jets.InitAirfields, 2)

	jetNames := map[string]bool{
		"J8M1": true, "J9N1": true,
		"Ho229": true, "Ta183": true, "Ba349": true, "He162A": true,
		"Me163B": true, "Me262A": true, "Me262B": true, "Ar234B": true,
		"F-35C": true, "FA-18E": true, "F-24": true, "FA-70": true,
		"J-35": true, "J-15T": true, "J-15": true,
	}
	jetCounts := []int{10, 7}
	propCounts := []int{54, 65}

	for index := range source.InitAirfields {
		sourceField := source.InitAirfields[index]
		propsField := props.InitAirfields[index]
		jetsField := jets.InitAirfields[index]

		for _, field := range []metadata.InitAirfieldMetadata{propsField, jetsField} {
			require.Equal(t, sourceField.Pos, field.Pos)
			require.Equal(t, sourceField.Rotation, field.Rotation)
			require.Equal(t, sourceField.RunwayLength, field.RunwayLength)
			require.Equal(t, sourceField.RunwayWidth, field.RunwayWidth)
			require.Equal(t, sourceField.BelongSide, field.BelongSide)
			require.Equal(t, sourceField.TakeOffTime, field.TakeOffTime)
			require.Equal(t, sourceField.TakeoffPoints, field.TakeoffPoints)
		}

		wantJets := make([]string, 0, len(sourceField.PlaneGroups))
		wantProps := make([]string, 0, len(sourceField.PlaneGroups))
		for _, group := range sourceField.PlaneGroups {
			if jetNames[group.Name] {
				wantJets = append(wantJets, group.Name)
			} else {
				wantProps = append(wantProps, group.Name)
			}
			require.EqualValues(t, 8, group.MaxCount)
		}

		gotJets, gotProps := planeGroupNames(jetsField), planeGroupNames(propsField)
		require.Equal(t, wantJets, gotJets)
		require.Equal(t, wantProps, gotProps)
		require.Len(t, gotJets, jetCounts[index])
		require.Len(t, gotProps, propCounts[index])
		require.EqualValues(t, 8, jetsField.PlaneGroups[0].MaxCount)
		require.EqualValues(t, 8, propsField.PlaneGroups[0].MaxCount)
	}
}

func planeGroupNames(field metadata.InitAirfieldMetadata) []string {
	names := make([]string, 0, len(field.PlaneGroups))
	for _, group := range field.PlaneGroups {
		names = append(names, group.Name)
	}
	return names
}
