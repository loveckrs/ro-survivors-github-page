package main

import (
	"strconv"
	"strings"
)

// The client sends l for the named lobby (Asgard through Muspelheim)
// and sends n separately when moving between the lobby's channels.
const (
	lobbyWorldCount   = 9
	lobbyChannelCount = 80
	lobbyFullClose    = 4001
)

type lobbyRoom struct{ world, channel int }

func parseLobbyWorld(s string) (int, bool) {
	if s == "" {
		return 1, true
	}
	n, e := strconv.Atoi(s)
	return n, e == nil && n >= 1 && n <= lobbyWorldCount
}
func readLobbyChannel(v any) (int, bool) {
	n, ok := v.(float64)
	if !ok || n < 1 || n > lobbyChannelCount {
		return 0, false
	}
	return int(n), float64(int(n)) == n
}
func lobbyChannelCapacity(n int) int {
	if n >= 10 && n <= 20 {
		return 100
	}
	return 25
}
func lobbyChannelRoster(rooms map[lobbyRoom]map[*lobbyPeer]bool, world int) [][2]int {
	// Start with public channels 1–3; always show channels users actually
	// occupy and the first empty channel after the current compact roster.
	out := make([][2]int, 0, 8)
	for n := 1; n <= lobbyChannelCount; n++ {
		count := len(rooms[lobbyRoom{world, n}])
		if n <= 3 || count != 0 {
			out = append(out, [2]int{n, count})
		}
	}
	for n := 4; n <= lobbyChannelCount; n++ {
		if len(rooms[lobbyRoom{world, n}]) == 0 {
			allFull := true
			for _, ch := range out {
				if ch[1] < lobbyChannelCapacity(ch[0]) {
					allFull = false
					break
				}
			}
			if allFull {
				out = append(out, [2]int{n, 0})
			}
			break
		}
	}
	return out
}
func firstLobbyChannel(rooms map[lobbyRoom]map[*lobbyPeer]bool, world int) int {
	for n := 1; n <= lobbyChannelCount; n++ {
		if len(rooms[lobbyRoom{world, n}]) < lobbyChannelCapacity(n) {
			return n
		}
	}
	return 0
}
func lobbyList(rooms map[lobbyRoom]map[*lobbyPeer]bool) []map[string]any {
	totalCap := 0
	for n := 1; n <= lobbyChannelCount; n++ {
		totalCap += lobbyChannelCapacity(n)
	}
	counts := [lobbyWorldCount + 1]int{}
	for r, people := range rooms {
		counts[r.world] += len(people)
	}
	list := make([]map[string]any, 0, lobbyWorldCount)
	for id := 1; id <= lobbyWorldCount; id++ {
		state := "normal"
		if counts[id] >= totalCap {
			state = "full"
		} else if counts[id]*4 >= totalCap*3 {
			state = "crowded"
		}
		list = append(list, map[string]any{"id": id, "up": true, "state": state, "players": counts[id]})
	}
	return list
}
func localeLobbyChat(ch string) bool { return ch == "cn" || ch == "ind" || ch == "jp" }
func findLobbyPlayer(active map[uint64]*lobbyPeer, except uint64, name string) *lobbyPeer {
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 256 {
		return nil
	}
	var found *lobbyPeer
	for id, p := range active {
		if id == except || !strings.EqualFold(p.name, name) {
			continue
		}
		if found != nil {
			return nil
		} // Do not send whispers/invitations to an ambiguous fallback name.
		found = p
	}
	return found
}
