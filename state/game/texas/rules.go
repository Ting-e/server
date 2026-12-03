package texas

import (
	"fmt"

	"github.com/ratel-online/core/model"
	"github.com/ratel-online/core/util/poker"
	"github.com/ratel-online/server/consts"
	"github.com/ratel-online/server/database"
)

// gameRules 描述某种德州玩法相对标准德州的差异。
// 目前只有比赛服的皇家德州：牌堆 6~A、最低加注 100、积分低于 100 转观众、人数上限 6。
// 其余规则（盲注大小、底池构成、下注流程、结算方式）一律与标准德州保持一致。
type gameRules struct {
	deck           func() model.Pokers // 牌堆来源
	bigBlind       uint                // 大盲，0 表示沿用标准德州的 20/10 与原有收盲逻辑
	smallBlind     uint                // 小盲
	lowBalance     uint                // 低于该积分转观众，0 表示不转
	topUpPoor      bool                // 低于 100 分时系统补 2000（标准德州的行为）
	maxPlayers     int                 // 人数上限，0 表示由房间配置决定
	demoteOnSettle bool                // 结算后立即把低分玩家转观众
}

// gameRulesOf 按房间类型取出对应玩法的规则。
func gameRulesOf(room *database.Room) gameRules {
	if room != nil && room.Type == consts.GameTypeRoyalTexas {
		return gameRules{
			deck:           royalTexasDeck,
			bigBlind:       consts.RoyalTexasBigBlind,
			smallBlind:     consts.RoyalTexasSmallBlind,
			lowBalance:     consts.RoyalTexasMinPoints,
			maxPlayers:     consts.RoyalTexasMaxPlayers,
			demoteOnSettle: true,
		}
	}
	return gameRules{
		deck:      poker.GetTexasBase,
		topUpPoor: true,
	}
}

// blindAmounts 返回本玩法实际使用的大盲/小盲。
func (r gameRules) blindAmounts() (big, small uint) {
	if r.bigBlind > 0 {
		return r.bigBlind, r.smallBlind
	}
	return 20, 10
}

// royalTexasDeck 只保留 6~A（A 的 Key 为 1，6~13 对应 6~K），共 36 张。
// 不改动核心库的 GetTexasBase，避免影响标准德州。
func royalTexasDeck() model.Pokers {
	base := poker.GetTexasBase()
	deck := make(model.Pokers, 0, 36)
	for _, card := range base {
		if card.Key == 1 || (card.Key >= 6 && card.Key <= 13) {
			deck = append(deck, card)
		}
	}
	return deck
}

// mustSitOut 判断积分是否低于该玩法要求的最低参与额度。
func mustSitOut(points int, rules gameRules) bool {
	return rules.lowBalance > 0 && points < int(rules.lowBalance)
}

// preparePlayers 开局前按规则处理座位：低分玩家转观众，并校验人数。
// 只有声明了人数上限的玩法（皇家德州）才做这些检查，标准德州保持原样。
// 调用方（startGame）需持有房间锁。
func preparePlayers(room *database.Room) error {
	rules := gameRulesOf(room)
	if rules.maxPlayers <= 0 {
		return nil
	}
	demoteLowBalancePlayers(room, int(rules.lowBalance))
	n := len(database.RoomPlayers(room.ID))
	if n < 2 {
		return consts.NewErr(1, false, fmt.Sprintf("%s 至少需要 2 名玩家，当前 %d 人", consts.GameTypes[room.Type], n))
	}
	if n > rules.maxPlayers {
		return consts.NewErr(1, false, fmt.Sprintf("%s 最多支持 %d 名玩家，当前 %d 人", consts.GameTypes[room.Type], rules.maxPlayers, n))
	}
	return nil
}

// demoteLowBalancePlayers 把积分低于阈值的玩家转为观众。调用方需持有房间锁。
func demoteLowBalancePlayers(room *database.Room, threshold int) {
	for playerId := range database.RoomPlayers(room.ID) {
		player := database.GetPlayer(playerId)
		if player == nil || player.Points() >= threshold {
			continue
		}
		database.MoveToSpectatorLocked(room, playerId)
		_ = player.WriteString(fmt.Sprintf(
			"Your points %d are lower than %d, you become a spectator. Leave and rejoin the room to reset your points to %d.\n",
			player.Points(), threshold, consts.RoyalTexasStartAmount))
	}
}
