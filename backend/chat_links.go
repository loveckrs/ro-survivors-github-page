package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"time"
)

// The bundled client sends at most three inventory references and [#n]
// placeholders. It expects {g:equipment} or {card:id} at the same offsets.
const lobbyChatLinkLimit = 3

type lobbyChatLink struct {
	Gear *lobbyChatGear `json:"g,omitempty"`
	Card int            `json:"card,omitempty"`
}

type lobbyChatGear struct {
	Item    int           `json:"itemId"`
	Tier    int           `json:"tier,omitempty"`
	Level   int           `json:"ilvl,omitempty"`
	Refine  int           `json:"refine,omitempty"`
	Quality int           `json:"quality,omitempty"`
	Unid    bool          `json:"unid,omitempty"`
	Cards   []int         `json:"cards"`
	Affixes []rewardAffix `json:"affixes,omitempty"`
	Jewels  []string      `json:"jewels,omitempty"`
}

type lobbyChatRef struct {
	uid  string
	card int
}

func lobbyChatRefs(message string, raw any) []lobbyChatRef {
	list, ok := raw.([]any)
	if !ok || len(list) == 0 || len(list) > lobbyChatLinkLimit {
		return nil
	}
	refs := make([]lobbyChatRef, len(list))
	referenced := false
	for i, v := range list {
		if !strings.Contains(message, "[#"+strconv.Itoa(i+1)+"]") {
			continue
		}
		referenced = true
		switch x := v.(type) {
		case string:
			if x != "" && len(x) <= 128 {
				refs[i].uid = x
			}
		case float64:
			if x > 0 && x <= 1_000_000_000 && x == math.Trunc(x) {
				refs[i].card = int(x)
			}
		}
	}
	if !referenced {
		return nil
	}
	return refs
}

func lobbyChatResolve(ctx context.Context, db *sql.DB, sender uint64, refs []lobbyChatRef) []*lobbyChatLink {
	if len(refs) == 0 {
		return nil
	}
	links := make([]*lobbyChatLink, len(refs))
	hasRef := false
	for _, ref := range refs {
		if ref.uid != "" || ref.card > 0 {
			hasRef = true
			break
		}
	}
	if !hasRef {
		return links
	}
	ctx, cancel := context.WithTimeout(ctx, 1500*time.Millisecond)
	defer cancel()
	var raw []byte
	if err := db.QueryRowContext(ctx, "SELECT doc FROM account_saves WHERE account_id=?", sender).Scan(&raw); err != nil {
		return links
	}
	save, err := parseTradeSave(raw)
	if err != nil {
		return links
	}
	for i, ref := range refs {
		if ref.uid != "" {
			if gear := lobbyGearForChat(save, ref.uid); gear != nil {
				links[i] = &lobbyChatLink{Gear: gear}
			}
		} else if ref.card > 0 && save.Cards[ref.card] > 0 {
			if _, ok := tradeCatalog.Cards[ref.card]; ok {
				links[i] = &lobbyChatLink{Card: ref.card}
			}
		}
	}
	return links
}

func lobbyGearForChat(save tradeSave, uid string) *lobbyChatGear {
	index, item, fields, err := economyFindGear(save, uid)
	if err != nil {
		return nil
	}
	if _, known := tradeCatalog.Gear[item.Item]; !known {
		return nil
	}
	piece, err := pieceOf(save.Gear[index])
	if err != nil {
		return nil
	}
	gear := &lobbyChatGear{
		Item: item.Item, Tier: min(max(item.Tier, 0), 50), Refine: min(max(item.Refine, 0), 10),
		Quality: min(max(item.Quality, 0), 5), Unid: item.Unid, Cards: make([]int, min(len(piece.Cards), 8)),
	}
	if json.Unmarshal(fields["ilvl"], &gear.Level) != nil || gear.Level < 1 || gear.Level > 1000 {
		gear.Level = 0
	}
	for i := range gear.Cards {
		if _, ok := tradeCatalog.Cards[piece.Cards[i]]; ok {
			gear.Cards[i] = piece.Cards[i]
		}
	}
	for i := 0; i < len(item.Jewels) && i < 8; i++ {
		key := ""
		if v := item.Jewels[i]; v != nil {
			if _, ok := economyParseJewel(*v); ok {
				key = *v
			}
		}
		gear.Jewels = append(gear.Jewels, key)
	}
	for i := 0; i < len(piece.Affixes) && i < 16; i++ {
		var a rewardAffix
		if json.Unmarshal(piece.Affixes[i], &a) == nil && lobbyChatAffixOK(a) {
			gear.Affixes = append(gear.Affixes, a)
		}
	}
	return gear
}

func lobbyChatAffixOK(a rewardAffix) bool {
	if math.IsNaN(a.Value) || a.Value < 0 || a.Value > 1000 {
		return false
	}
	rules := rewardRules.Affix
	if a.Stat == "skill" {
		if _, known := economyJewelSkills[a.Skill]; known {
			return true
		}
		// Some original equipment-only skills are not jeweler skills.
		checked := make(map[int]bool)
		for _, item := range rules.Items {
			for _, pool := range item.Skills {
				if checked[pool] {
					continue
				}
				checked[pool] = true
				for _, skill := range rules.Pools[pool] {
					if a.Skill == skill {
						return true
					}
				}
			}
		}
		return false
	}
	if a.Skill != "" {
		return false
	}
	if _, ok := rules.Abilities[a.Stat]; ok || a.Stat == rules.Fallback {
		return true
	}
	for _, key := range rules.Primary {
		if a.Stat == key {
			return true
		}
	}
	return false
}
