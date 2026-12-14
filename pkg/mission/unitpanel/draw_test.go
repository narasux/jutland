package unitpanel

import "testing"

// TestMissilePipCellRoundsCountsFourRoundsPerCell 验证一坑四弹的格子按每 4 发减一格，单格剩余 0–4 发。
// 场景：ESSM 72 格 × 4 发 = 288 发；从满仓打掉 1、3、4、5 发后，最后一格与倒数第二格的剩余弹数不同；
// 若按弹逐格扣减或四舍五入，整格变暗的时机就会错位。
// 预期：288 发时第 71 格剩 4；287 发时剩 3；285 发时剩 1；284 发时第 71 格剩 0 且第 70 格仍剩 4；283 发时第 70 格剩 3。
// 覆盖：表驱动 rounds=288/287/285/284/283，对第 70、71 格调用 missilePipCellRounds，断言每格 4 发的扣减边界。
func TestMissilePipCellRoundsCountsFourRoundsPerCell(t *testing.T) {
	const (
		perCell  = 4
		lastCell = 71
	)
	cases := []struct {
		rounds       int
		last, second int
	}{
		{288, 4, 4},
		{287, 3, 4},
		{285, 1, 4},
		{284, 0, 4},
		{283, 0, 3},
	}
	for _, tc := range cases {
		if got := missilePipCellRounds(tc.rounds, lastCell, perCell); got != tc.last {
			t.Fatalf("rounds=%d cell %d = %d, want %d", tc.rounds, lastCell, got, tc.last)
		}
		if got := missilePipCellRounds(tc.rounds, lastCell-1, perCell); got != tc.second {
			t.Fatalf("rounds=%d cell %d = %d, want %d", tc.rounds, lastCell-1, got, tc.second)
		}
	}
}
