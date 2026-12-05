package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
)

func rewardFilterOwnedEggs(eggs []int, pets map[string]json.RawMessage) []int {
	available := make([]int, 0, len(eggs))
	for _, egg := range eggs {
		if !rewardHasPet(pets, rewardPetForEgg[egg]) {
			available = append(available, egg)
		}
	}
	return available
}

// At ballot creation, freeze only finished recipients lacking each pet species.
// Polling and retries cannot change the pool or resurrect an all-owned drop.
func groupRewardEggEligible(tx *sql.Tx, group string) (map[string][]int, error) {
	rows, err := tx.Query(`SELECT m.member_index,JSON_EXTRACT(s.doc, '$."pets.v1"')
      FROM op_group_members m JOIN account_saves s ON s.account_id=m.account_id
      WHERE m.group_key=? AND m.done=1 ORDER BY m.member_index`, group)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	eligible := map[string][]int{}
	for rows.Next() {
		var index int
		var petsSection []byte
		if err := rows.Scan(&index, &petsSection); err != nil {
			return nil, err
		}
		_, owned, err := rewardPetSection(map[string]json.RawMessage{"pets.v1": petsSection})
		if errors.Is(err, errTradeMissing) {
			continue
		} // Unknown ownership never qualifies.
		if err != nil {
			return nil, err
		}
		for species := range rewardRules.Eggs {
			if !rewardHasPet(owned, species) {
				eligible[species] = append(eligible[species], index)
			}
		}
	}
	return eligible, rows.Err()
}

func groupResolveRewardItems(group string, members []opMember, items []groupDropItem) []*opRoll {
	contestants := slices.Clone(members)
	for i := range contestants {
		contestants[i].Picks = maps.Clone(contestants[i].Picks)
	}
	for i, item := range items {
		// Pre-ownership ballots have no filter. Their already frozen entries
		// keep their previous behavior and the final account write still dedups.
		if item.Drop.Kind != "egg" || item.EggEligible == nil {
			continue
		}
		for j, m := range contestants {
			if !slices.Contains(item.EggEligible, m.Index) {
				delete(contestants[j].Picks, strconv.Itoa(i))
			}
		}
	}
	return opResolve(group, contestants, len(items))
}
