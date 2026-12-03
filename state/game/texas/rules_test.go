package texas

import (
	"testing"

	"github.com/ratel-online/core/model"
	"github.com/ratel-online/core/util/poker"
	"github.com/ratel-online/server/consts"
	"github.com/ratel-online/server/database"
)

func royalRoom() *database.Room {
	return &database.Room{Type: consts.GameTypeRoyalTexas}
}

func normalRoom() *database.Room {
	return &database.Room{Type: consts.GameTypeTexas}
}

// 皇家德州牌堆应为 6~A 共 36 张，每个点数 4 种花色。
func TestRoyalTexasDeck(t *testing.T) {
	deck := royalTexasDeck()
	if len(deck) != 36 {
		t.Fatalf("皇家德州牌堆应为 36 张，实际 %d 张", len(deck))
	}
	count := map[int]int{}
	for _, card := range deck {
		switch card.Key {
		case 1: // A
		case 6, 7, 8, 9, 10, 11, 12, 13: // 6~K
		default:
			t.Fatalf("出现非法牌面 Key=%d (%s)", card.Key, card.Desc)
		}
		count[card.Key]++
	}
	for _, key := range []int{1, 6, 7, 8, 9, 10, 11, 12, 13} {
		if count[key] != 4 {
			t.Fatalf("Key=%d 应有 4 种花色，实际 %d 张", key, count[key])
		}
	}
}

// 标准德州必须保持 52 张牌，不能被皇家德州的规则影响。
func TestNormalTexasDeck(t *testing.T) {
	deck := gameRulesOf(normalRoom()).deck()
	if len(deck) != 52 {
		t.Fatalf("标准德州牌堆应为 52 张，实际 %d 张", len(deck))
	}
}

// 皇家德州的规则差异：最低加注 100、低分转观众、人数上限 6。
func TestRoyalTexasRules(t *testing.T) {
	rules := gameRulesOf(royalRoom())
	if rules.bigBlind != 200 {
		t.Fatalf("大盲应为 200，实际 %d", rules.bigBlind)
	}
	if rules.smallBlind != 100 {
		t.Fatalf("小盲应为 100，实际 %d", rules.smallBlind)
	}
	if rules.lowBalance != 100 {
		t.Fatalf("低分门槛应为 100，实际 %d", rules.lowBalance)
	}
	if rules.maxPlayers != 6 {
		t.Fatalf("人数上限应为 6，实际 %d", rules.maxPlayers)
	}
	if rules.topUpPoor {
		t.Fatal("皇家德州不应给低分玩家补分")
	}
	if !rules.demoteOnSettle {
		t.Fatal("皇家德州结算后应把低分玩家转观众")
	}
}

// 标准德州的规则必须保持原样：无额外加注限制、低分补分、不转观众。
func TestNormalTexasRules(t *testing.T) {
	rules := gameRulesOf(normalRoom())
	if rules.lowBalance != 0 || rules.maxPlayers != 0 {
		t.Fatalf("标准德州不应有额外限制: %+v", rules)
	}
	if !rules.topUpPoor || rules.demoteOnSettle {
		t.Fatalf("标准德州应保持低分补分且不转观众: %+v", rules)
	}
}

func TestMustSitOut(t *testing.T) {
	royal := gameRulesOf(royalRoom())
	if !mustSitOut(99, royal) {
		t.Fatal("99 分应转观众")
	}
	if mustSitOut(100, royal) {
		t.Fatal("100 分不应转观众")
	}
	if mustSitOut(0, gameRulesOf(normalRoom())) {
		t.Fatal("标准德州不启用低分转观众")
	}
}

// 6~A 牌堆仍能正常做 7 张牌型评估（皇家同花顺）。
func TestRoyalFlushEvaluation(t *testing.T) {
	hand := model.Pokers{
		{Key: 1, Desc: "A", Suit: model.Spade},
		{Key: 10, Desc: "10", Suit: model.Spade},
	}
	board := model.Pokers{
		{Key: 11, Desc: "J", Suit: model.Spade},
		{Key: 12, Desc: "Q", Suit: model.Spade},
		{Key: 13, Desc: "K", Suit: model.Spade},
		{Key: 1, Desc: "A", Suit: model.Heart},
		{Key: 10, Desc: "10", Suit: model.Heart},
	}
	faces, err := poker.ParseTexasFaces(hand, board)
	if err != nil {
		t.Fatalf("牌型评估失败: %v", err)
	}
	if faces.Type != model.TexasFacesTypeRoyalFlush {
		t.Fatalf("应为皇家同花顺，实际 %s", faces.Type)
	}
}
