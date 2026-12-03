package texas

import (
	"testing"

	"github.com/ratel-online/core/model"
)

// splitPot 必须把底池全部分完，余数按赢家顺序逐个补 1。
func TestSplitPot(t *testing.T) {
	cases := []struct {
		name string
		pot  uint
		n    int
		want []uint
	}{
		{"两人平分有余数", 101, 2, []uint{51, 50}},
		{"两人平分整除", 100, 2, []uint{50, 50}},
		{"三人平分有余数", 100, 3, []uint{34, 33, 33}},
		{"底池为零", 0, 2, []uint{0, 0}},
		{"单人赢全部", 10, 1, []uint{10}},
		{"无赢家", 10, 0, nil},
	}
	for _, c := range cases {
		got := splitPot(c.pot, c.n)
		if len(got) != len(c.want) {
			t.Fatalf("%s: 分得人数不符，got %v want %v", c.name, got, c.want)
		}
		var sum uint
		for i := range c.want {
			if got[i] != c.want[i] {
				t.Fatalf("%s: got %v want %v", c.name, got, c.want)
			}
			sum += got[i]
		}
		if c.n > 0 && sum != c.pot {
			t.Fatalf("%s: 分配总额 %d 与底池 %d 不符", c.name, sum, c.pot)
		}
	}
}

// 短筹码全下时底池应切分成主池和边池。
func TestBuildPotLayersShortStack(t *testing.T) {
	// 6 人：玩家 1 只投入 100 全下，其余 5 人各投入 200
	contrib := map[int64]uint{1: 100, 2: 200, 3: 200, 4: 200, 5: 200, 6: 200}
	folded := map[int64]bool{}
	layers := buildPotLayers(contrib, folded)

	if len(layers) != 2 {
		t.Fatalf("应分为主池和边池两层，实际 %d 层", len(layers))
	}
	if layers[0].amount != 600 || len(layers[0].eligible) != 6 {
		t.Fatalf("主池应为 600 且 6 人有资格: %+v", layers[0])
	}
	if layers[1].amount != 500 || len(layers[1].eligible) != 5 {
		t.Fatalf("边池应为 500 且 5 人有资格: %+v", layers[1])
	}
	for _, id := range layers[1].eligible {
		if id == 1 {
			t.Fatalf("短筹码玩家不应有资格赢边池: %v", layers[1].eligible)
		}
	}
}

// 短筹码玩家牌力最好时，也只能赢到与投入匹配的主池。
func TestComputePotWinningsShortStack(t *testing.T) {
	layers := []potLayer{
		{amount: 600, eligible: []int64{1, 2, 3, 4, 5, 6}},
		{amount: 500, eligible: []int64{2, 3, 4, 5, 6}},
	}
	faces := map[int64]*model.TexasFaces{
		1: {Type: model.TexasFacesTypeRoyalFlush, Score: 100},
		2: {Type: model.TexasFacesTypeStraightFlush, Score: 90},
		3: {Type: model.TexasFacesTypeFourOfAKind, Score: 80},
	}
	winnings := computePotWinnings(layers, faces)
	if winnings[1] != 600 {
		t.Fatalf("短筹码玩家只应赢主池 600，实际 %d", winnings[1])
	}
	if winnings[2] != 500 {
		t.Fatalf("边池 500 应归牌力更好的玩家 2，实际 %d", winnings[2])
	}
}

// 弃牌玩家投入超过其他人时，超出部分应原路退还。
func TestBuildPotLayersRefund(t *testing.T) {
	contrib := map[int64]uint{1: 300, 2: 100, 3: 100}
	folded := map[int64]bool{1: true}
	layers := buildPotLayers(contrib, folded)

	if len(layers) != 2 {
		t.Fatalf("应分两层，实际 %d", len(layers))
	}
	if layers[0].amount != 300 || len(layers[0].eligible) != 2 {
		t.Fatalf("主池应为 300 且 2 人有资格: %+v", layers[0])
	}
	if layers[1].amount != 200 || len(layers[1].eligible) != 0 {
		t.Fatalf("第二层应为 200 且无人有资格: %+v", layers[1])
	}
	if layers[1].refunds[1] != 200 {
		t.Fatalf("退还给玩家 1 的金额应为 200，实际 %d", layers[1].refunds[1])
	}
}

// 多个池层由不同玩家获胜时，播报应按实际所得汇总。
func TestFormatWinnings(t *testing.T) {
	names := map[int64]string{1: "A", 2: "B", 3: "C"}

	if got, want := formatWinnings(names, map[int64]uint{1: 600, 2: 500}, map[int64]bool{}, 1100), "Winners: A got 600, B got 500\n"; got != want {
		t.Fatalf("主池/边池不同赢家: got %q want %q", got, want)
	}
	if got, want := formatWinnings(names, map[int64]uint{1: 300, 2: 800}, map[int64]bool{}, 1100), "Winners: A got 300, B got 800\n"; got != want {
		t.Fatalf("平手但所得不同: got %q want %q", got, want)
	}
	if got, want := formatWinnings(names, map[int64]uint{1: 1100}, map[int64]bool{}, 1100), "Winner: A, got all pot: 1100\n"; got != want {
		t.Fatalf("单人全赢: got %q want %q", got, want)
	}
	// 弃牌玩家的退款不算赢家
	if got, want := formatWinnings(names, map[int64]uint{1: 600, 3: 200}, map[int64]bool{3: true}, 800), "Winners: A got 600\n"; got != want {
		t.Fatalf("退款不应计入赢家: got %q want %q", got, want)
	}
}
