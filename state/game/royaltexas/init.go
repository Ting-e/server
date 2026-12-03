package royaltexas

import (
	"github.com/ratel-online/server/database"
	"github.com/ratel-online/server/state/game/texas"
)

// 皇家德州 = 标准德州 + 少量规则差异（6~A 牌堆、最低加注 100、
// 积分低于 100 转观众、人数上限 6、进房重置积分）。
// 差异统一在 texas 包内按房间类型处理，这里只做转发，保证两套玩法共用同一份实现。
func Init(room *database.Room) (database.RoomGame, error) {
	return texas.Init(room)
}

// RoyalTexas 复用标准德州的状态机。
type RoyalTexas = texas.Texas
