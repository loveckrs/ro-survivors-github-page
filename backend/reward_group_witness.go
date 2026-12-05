package main

import "encoding/json"

// Observations are based on the authenticated host's spawn/death snapshots,
// not independently simulated combat. Older rows only know aggregate kills.
type groupRewardObservation struct {
	Kills     map[string]int         `json:"kills"`
	EggCounts map[string]map[int]int `json:"eggCounts,omitempty"`
}

func readGroupRewardObservation(raw []byte) (groupRewardObservation, error) {
	var out groupRewardObservation
	err := json.Unmarshal(raw, &out)
	if err == nil && out.Kills != nil {
		return out, nil
	}
	out = groupRewardObservation{}
	err = json.Unmarshal(raw, &out.Kills)
	return out, err
}
