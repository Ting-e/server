package database

import (
	"testing"

	"github.com/ratel-online/server/consts"
)

func newTestPlayer(id int64) *Player {
	p := &Player{ID: id}
	players.Set(id, p)
	return p
}

// 房主作为座位玩家离房后，房主应转给仍在座位上的玩家。
func TestLeaveRoomTransfersCreatorFromSeat(t *testing.T) {
	room := CreateRoom(1, consts.GameTypeClassic)
	defer deleteRoom(room)
	p1 := newTestPlayer(1)
	p2 := newTestPlayer(2)
	defer players.Del(1)
	defer players.Del(2)

	getRoomPlayers(room.ID).Add(1)
	getRoomPlayers(room.ID).Add(2)
	room.Players = 2

	leaveRoom(room, p1)

	if room.Creator != 2 {
		t.Fatalf("房主离房后应转给座位玩家 2，实际 %d", room.Creator)
	}
	if p2.Role != RoleOwner {
		t.Fatalf("新房主角色应为 owner，实际 %s", p2.Role)
	}
}

// 房主已被降级为观众，观众席离房时同样要把房主转给座位玩家。
func TestLeaveRoomTransfersCreatorFromSpectator(t *testing.T) {
	room := CreateRoom(1, consts.GameTypeClassic)
	defer deleteRoom(room)
	p1 := newTestPlayer(1)
	newTestPlayer(2)
	defer players.Del(1)
	defer players.Del(2)

	getRoomSpectators(room.ID).Add(1)
	getRoomPlayers(room.ID).Add(2)
	room.Players = 1

	leaveRoom(room, p1)

	if room.Creator != 2 {
		t.Fatalf("观众席房主离房后应转给座位玩家 2，实际 %d", room.Creator)
	}
}

// 房主被降级为观众时，应立即把房主身份转给其他座位玩家。
func TestMoveToSpectatorTransfersCreator(t *testing.T) {
	room := CreateRoom(1, consts.GameTypeClassic)
	defer deleteRoom(room)
	p1 := newTestPlayer(1)
	p2 := newTestPlayer(2)
	defer players.Del(1)
	defer players.Del(2)

	getRoomPlayers(room.ID).Add(1)
	getRoomPlayers(room.ID).Add(2)
	room.Players = 2

	MoveToSpectatorLocked(room, 1)

	if room.Creator != 2 {
		t.Fatalf("房主被降级后应转给座位玩家 2，实际 %d", room.Creator)
	}
	if p1.Role != RoleSpectator {
		t.Fatalf("被降级玩家角色应为 spectator，实际 %s", p1.Role)
	}
	if p2.Role != RoleOwner {
		t.Fatalf("新房主角色应为 owner，实际 %s", p2.Role)
	}
}

// 同一房间重进不重置积分，进入另一个房间才重置。
func TestEnterRoyalRoom(t *testing.T) {
	p := &Player{ID: 1}
	if !p.EnterRoyalRoom(1) {
		t.Fatal("首次进入房间应重置积分")
	}
	if p.EnterRoyalRoom(1) {
		t.Fatal("重进同一房间不应重置积分")
	}
	if !p.EnterRoyalRoom(2) {
		t.Fatal("进入另一个房间应重置积分")
	}
}

// 输光后离房重进同一房间，积分不重置且直接成为观众。
func TestJoinRoomKeepsExhaustedScore(t *testing.T) {
	room := CreateRoom(1, consts.GameTypeRoyalTexas)
	defer deleteRoom(room)
	p1 := newTestPlayer(1)
	newTestPlayer(2)
	defer players.Del(1)
	defer players.Del(2)
	// 保留一个座位玩家，避免玩家 1 离房后房间被回收
	getRoomPlayers(room.ID).Add(2)
	room.Players = 1

	if err := JoinRoom(room.ID, 1); err != nil {
		t.Fatalf("首次进房失败: %v", err)
	}
	if p1.Points() != consts.RoyalTexasStartAmount {
		t.Fatalf("首次进房积分应为 %d，实际 %d", consts.RoyalTexasStartAmount, p1.Points())
	}

	// 模拟输光后离房
	p1.ResetPoints(0)
	LeaveRoom(room.ID, 1)

	// 重进同一房间：不重置积分，直接作为观众
	if err := JoinRoom(room.ID, 1); err != nil {
		t.Fatalf("重进房间失败: %v", err)
	}
	if p1.Points() != 0 {
		t.Fatalf("重进同一房间不应重置积分，实际 %d", p1.Points())
	}
	if p1.Role != RoleSpectator {
		t.Fatalf("积分不足应直接作为观众，实际 %s", p1.Role)
	}
}
