package main

import (
	"bytes"
	"encoding/json"
	"strconv"
)

type presetData struct {
	At   int64           `json:"at"`
	Data json.RawMessage `json:"data"`
}

type presetRow struct {
	Slot int             `json:"slot"`
	At   int64           `json:"at,omitempty"`
	Name *string         `json:"name,omitempty"`
	Data json.RawMessage `json:"data"`
}

func presetSlot(raw json.RawMessage) (string, bool) {
	var key string
	if len(raw) == 0 {
		return "", false
	}
	if json.Unmarshal(raw, &key) != nil {
		key = string(raw)
	}
	return key, len(key) == 1 && key[0] >= '0' && key[0] <= '2'
}

func presetV1(raw json.RawMessage) bool {
	var version struct {
		V int `json:"v"`
	}
	return json.Unmarshal(raw, &version) == nil && version.V == 1
}

func presetRowFromSave(key string, raw json.RawMessage, label *string) (presetRow, bool) {
	slot, err := strconv.Atoi(key)
	if err != nil || slot < 0 || slot > 2 || strconv.Itoa(slot) != key {
		return presetRow{}, false
	}
	row := presetRow{Slot: slot, Name: label}
	var stored presetData
	if json.Unmarshal(raw, &stored) != nil {
		return row, false
	}
	if stored.At > 0 && presetV1(stored.Data) {
		row.At, row.Data = stored.At, stored.Data
		return row, true
	}
	// Existing rows stored the v1 payload directly and have no saved time.
	if presetV1(raw) {
		row.Data = raw
		return row, true
	}
	return row, false
}

func presetIsClear(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}
