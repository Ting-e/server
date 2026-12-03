package texas

import (
	"bytes"
	"fmt"
	"sort"

	"github.com/ratel-online/core/model"
	"github.com/ratel-online/core/util/poker"
	"github.com/ratel-online/server/bot"
	"github.com/ratel-online/server/consts"
	"github.com/ratel-online/server/database"
)

func nextRound(game *database.Texas) error {
	switch game.Round {
	case "start":
		return preFlopRound(game)
	case "per-flop":
		return flopRound(game)
	case "flop":
		return turnRound(game)
	case "turn":
		return riverRound(game)
	case "river":
		return settlementRound(game)
	default:
		return consts.ErrorsUnknownTexasRound
	}
}

func preFlopRound(game *database.Texas) error {
	game.Round = "per-flop"
	rules := gameRulesOf(game.Room)
	// 标准德州：低于 100 分由系统补 2000；比赛服改为转观众，不在这里处理。
	if rules.topUpPoor {
		for id := range database.RoomPlayers(game.Room.ID) {
			player := database.GetPlayer(id)
			if player.Amount < 100 {
				player.Amount += 2000
				database.Broadcast(game.Room.ID, fmt.Sprintf("%s is too poor, system give him 2000\n", player.Name))
				bot.SendGroupMessage(bot.GroupID, fmt.Sprintf("%s is too poor, system give him 2000", player.Name))
			}
		}
	}

	bigBlind, smallBlind := rules.blindAmounts()
	if rules.bigBlind > 0 {
		// 皇家德州：按固定盲注收筹码，筹码不足时按剩余筹码全下
		postBlind(game, game.BBPlayer(), bigBlind)
		postBlind(game, game.SBPlayer(), smallBlind)
	} else {
		game.Pot += 30
		game.BBPlayer().Bet(20)
		game.SBPlayer().Bet(10)
	}

	for id := range database.RoomPlayers(game.Room.ID) {
		player := database.GetPlayer(id)
		texasPlayer := game.Player(id)

		buf := bytes.Buffer{}
		buf.WriteString(fmt.Sprintf("Game starting!\n"))
		if rules.bigBlind > 0 {
			buf.WriteString(fmt.Sprintf("Royal Texas: only 6-A, BB %d / SB %d\n", bigBlind, smallBlind))
		}
		if game.SBPlayer().ID != player.ID {
			buf.WriteString(fmt.Sprintf("Your hand: %s\n", texasPlayer.Hand.TexasString()))
		}
		if game.BBPlayer().ID == player.ID {
			buf.WriteString(fmt.Sprintf("You are big blind, bet %d automatically.\n", bigBlind))
		} else {
			buf.WriteString(fmt.Sprintf("Big blind: %s, Bet %d\n", game.Players[game.BB].Name, bigBlind))
		}
		if game.SBPlayer().ID == player.ID {
			buf.WriteString(fmt.Sprintf("You are small blind, bet %d automatically.\n", smallBlind))
		} else {
			buf.WriteString(fmt.Sprintf("Small blind: %s, Bet %d\n", game.Players[game.SB].Name, smallBlind))
			buf.WriteString(fmt.Sprintf("Pre-flop round, please wait for small blind %s to bet\n", game.Players[game.SB].Name))
		}
		_ = player.WriteString(buf.String())
	}
	game.SBPlayer().State <- stateBet
	return nil
}

// postBlind 按盲注收取筹码。筹码不足时按剩余筹码全下，实际收取额计入底池。
func postBlind(game *database.Texas, player *database.TexasPlayer, amount uint) {
	if amount == 0 {
		return
	}
	if player.Amount() < amount {
		amount = player.Amount()
	}
	if amount == 0 {
		return
	}
	player.Bet(amount)
	game.Pot += amount
	if player.Amount() == 0 {
		player.AllIn = true
		game.AllIn++
	}
}

func flopRound(game *database.Texas) error {
	game.Round = "flop"
	game.MaxBetPlayer = nil
	game.Board = append(game.Board, game.Pool[1:4]...)
	game.Pool = game.Pool[4:]
	database.Broadcast(game.Room.ID, fmt.Sprintf("Flop round, board: %s\n", game.Board.TexasString()))
	game.SBPlayer().State <- stateBet
	return nil
}

func turnRound(game *database.Texas) error {
	game.Round = "turn"
	game.MaxBetPlayer = nil
	game.Board = append(game.Board, game.Pool[1:2]...)
	game.Pool = game.Pool[2:]
	database.Broadcast(game.Room.ID, fmt.Sprintf("Turn round, board: %s\n", game.Board.TexasString()))
	game.SBPlayer().State <- stateBet
	return nil
}

func riverRound(game *database.Texas) error {
	game.Round = "river"
	game.MaxBetPlayer = nil
	game.Board = append(game.Board, game.Pool[1:2]...)
	game.Pool = game.Pool[2:]
	database.Broadcast(game.Room.ID, fmt.Sprintf("River round, board: %s\n", game.Board.TexasString()))
	game.SBPlayer().State <- stateBet
	return nil
}

func settlementRound(game *database.Texas) error {
	buf := bytes.Buffer{}
	buf.WriteString("Settlement round\n")
	buf.WriteString(fmt.Sprintf("Board: %s\n", game.Board.TexasString()))

	if game.Folded == len(game.Players)-1 {
		var winner *database.TexasPlayer
		for _, player := range game.Players {
			if !player.Folded {
				winner = player
				break
			}
		}
		if winner != nil {
			winner.Add(game.Pot)
			buf.WriteString(fmt.Sprintf("Winner: %s, got all pot: %d\n", winner.Name, game.Pot))
		} else {
			buf.WriteString("All players folded\n")
		}
	} else {
		buf.WriteString("Players' hands:\n")
		facesByID := make(map[int64]*model.TexasFaces, len(game.Players))
		for _, player := range game.Players {
			if player.Folded {
				continue
			}
			faces, err := poker.ParseTexasFaces(player.Hand, game.Board)
			if err != nil {
				return err
			}
			facesByID[player.ID] = faces
			buf.WriteString(fmt.Sprintf("%s: %s, type: %s, score: %d\n", player.Name, player.Hand.TexasString(), faces.Type, faces.Score))
		}

		// 按本局累计投入切分主池/边池：短筹码全下者只能赢到与自己投入匹配的部分
		contrib, folded := gameContributions(game)
		winnings := computePotWinnings(buildPotLayers(contrib, folded), facesByID)
		for id, amount := range winnings {
			if amount == 0 {
				continue
			}
			if winner := game.Player(id); winner != nil {
				winner.Add(amount)
			}
		}

		names := make(map[int64]string, len(game.Players))
		for _, player := range game.Players {
			names[player.ID] = player.Name
		}
		buf.WriteString(formatWinnings(names, winnings, folded, game.Pot))
	}
	buf.WriteString(fmt.Sprintf("Please room owner %s to start a new game\n", database.GetPlayer(game.Room.Creator).Name))
	database.Broadcast(game.Room.ID, buf.String())

	// 比赛服：结算后积分低于最低加注额的玩家直接转为观众（房间人数随之减少）
	rules := gameRulesOf(game.Room)
	if rules.demoteOnSettle {
		for _, player := range game.Players {
			if !mustSitOut(int(player.Amount()), rules) {
				continue
			}
			database.MoveToSpectator(game.Room.ID, player.ID)
			database.Broadcast(game.Room.ID, fmt.Sprintf(
				"%s has %d points, lower than %d, and becomes a spectator. Leave and rejoin the room to reset to %d.\n",
				player.Name, player.Amount(), rules.lowBalance, consts.RoyalTexasStartAmount))
		}
	}

	room := game.Room
	room.State = consts.RoomStateWaiting
	for _, player := range game.Players {
		player.State <- stateWaiting
	}
	return nil
}

// splitPot 把底池平均分给 n 个赢家，除不尽的余数按顺序逐个补 1。
// 返回每个赢家实际分得的数额，顺序与赢家一致；n <= 0 时返回 nil。
func splitPot(pot uint, n int) []uint {
	if n <= 0 {
		return nil
	}
	shares := make([]uint, n)
	share := pot / uint(n)
	remainder := pot % uint(n)
	for i := range shares {
		shares[i] = share
		if uint(i) < remainder {
			shares[i]++
		}
	}
	return shares
}

// potLayer 是主池/边池的一层。
type potLayer struct {
	amount   uint
	eligible []int64        // 未弃牌且本局投入达到该层的玩家
	refunds  map[int64]uint // 该层没有可赢家时，按投入原路退还
}

// gameContributions 返回每个玩家本局累计投入与弃牌状态。
// TexasPlayer.Bets 每局开始时清零、局内持续累加，等于本局总投入。
func gameContributions(game *database.Texas) (contrib map[int64]uint, folded map[int64]bool) {
	contrib = make(map[int64]uint, len(game.Players))
	folded = make(map[int64]bool, len(game.Players))
	for _, p := range game.Players {
		contrib[p.ID] = p.Bets
		folded[p.ID] = p.Folded
	}
	return contrib, folded
}

// buildPotLayers 按玩家本局累计投入从低到高切分主池和边池。
// 每一层的金额由所有玩家在该层的投入累加，只有未弃牌且投入达到该层的玩家有资格赢。
func buildPotLayers(contrib map[int64]uint, folded map[int64]bool) []potLayer {
	levels := make([]uint, 0, len(contrib))
	for _, c := range contrib {
		if c > 0 {
			levels = append(levels, c)
		}
	}
	sort.Slice(levels, func(i, j int) bool { return levels[i] < levels[j] })
	unique := levels[:0]
	for i, l := range levels {
		if i == 0 || l != levels[i-1] {
			unique = append(unique, l)
		}
	}

	layers := make([]potLayer, 0, len(unique))
	var prev uint
	for _, level := range unique {
		layer := potLayer{}
		for id, c := range contrib {
			if c > prev {
				layer.amount += minUint(c, level) - prev
			}
			if !folded[id] && c >= level {
				layer.eligible = append(layer.eligible, id)
			}
		}
		sort.Slice(layer.eligible, func(i, j int) bool { return layer.eligible[i] < layer.eligible[j] })
		if len(layer.eligible) == 0 {
			// 这一层全部来自已弃牌玩家，按投入原路退还
			layer.refunds = map[int64]uint{}
			for id, c := range contrib {
				if c > prev {
					layer.refunds[id] = minUint(c, level) - prev
				}
			}
		}
		layers = append(layers, layer)
		prev = level
	}
	return layers
}

// computePotWinnings 计算每个玩家在各池层中应得的金额（含无资格层的退还），不修改玩家筹码。
func computePotWinnings(layers []potLayer, faces map[int64]*model.TexasFaces) map[int64]uint {
	winnings := map[int64]uint{}
	for _, layer := range layers {
		if layer.amount == 0 {
			continue
		}
		if len(layer.eligible) == 0 {
			for id, amount := range layer.refunds {
				winnings[id] += amount
			}
			continue
		}
		var best *model.TexasFaces
		var winners []int64
		for _, id := range layer.eligible {
			f := faces[id]
			if f == nil {
				continue
			}
			if best == nil || best.Type < f.Type || (best.Type == f.Type && best.Score < f.Score) {
				best = f
				winners = []int64{id}
				continue
			}
			if best.Type == f.Type && best.Score == f.Score {
				winners = append(winners, id)
			}
		}
		if len(winners) == 0 {
			continue
		}
		shares := splitPot(layer.amount, len(winners))
		for i, id := range winners {
			winnings[id] += shares[i]
		}
	}
	return winnings
}

// formatWinnings 按实际分配结果汇总赢家播报。
// 只有未弃牌的玩家算赢家；单人拿走全部底池时沿用原提示。
func formatWinnings(names map[int64]string, winnings map[int64]uint, folded map[int64]bool, pot uint) string {
	ids := make([]int64, 0, len(winnings))
	var total uint
	for id, amount := range winnings {
		if amount == 0 || folded[id] {
			continue
		}
		ids = append(ids, id)
		total += amount
	}
	if len(ids) == 0 {
		return "All players folded\n"
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	if len(ids) == 1 && total == pot {
		return fmt.Sprintf("Winner: %s, got all pot: %d\n", names[ids[0]], pot)
	}
	var buf bytes.Buffer
	buf.WriteString("Winners: ")
	for i, id := range ids {
		if i != 0 {
			buf.WriteString(", ")
		}
		buf.WriteString(fmt.Sprintf("%s got %d", names[id], winnings[id]))
	}
	buf.WriteString("\n")
	return buf.String()
}

func minUint(a, b uint) uint {
	if a < b {
		return a
	}
	return b
}
