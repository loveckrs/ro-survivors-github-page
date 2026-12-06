package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"math/big"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// Request and response shapes used by the original /api/op callers.
// Every mutation goes through the same account row lock and revision as trade.
type economyRequest struct {
	Ore    int                 `json:"ore"`
	Count  *int64              `json:"count"`
	ID     int                 `json:"id"`
	Char   string              `json:"char"`
	UID    string              `json:"uid"`
	Hole   *int                `json:"hole"`
	Key    string              `json:"key"`
	Spec   string              `json:"spec"`
	Jewels [][]json.RawMessage `json:"jewels"`
	Ball   *int                `json:"ball"`
}

var errEconomyBad = errors.New("bad")

func economyOp(w http.ResponseWriter, r *http.Request, db *sql.DB, id uint64, op string, rawBody []byte) bool {
	switch op {
	case "buy", "buyWeapon", "refine", "jcraft", "jbreak", "jset", "junset", "gacha", "incense":
	default:
		return false
	}
	var a economyRequest
	if json.Unmarshal(rawBody, &a) != nil {
		failure(w, 400, "bad")
		return true
	}
	if err := economyRun(w, r, db, id, op, a); err != nil {
		switch {
		case errors.Is(err, errEconomyBad):
			failure(w, 400, "bad")
		case errors.Is(err, errTradeMissing):
			failure(w, 409, "missing")
		default:
			log.Printf("economy %s: %v", op, err)
			failure(w, 500, "internal")
		}
	}
	return true
}

type economyRandom func(int) (int, error)

func economyCryptoRandom(n int) (int, error) {
	v, e := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if e != nil {
		return 0, e
	}
	return int(v.Int64()), nil
}

func economyRun(w http.ResponseWriter, r *http.Request, db *sql.DB, id uint64, op string, a economyRequest) error {
	viewOnly := op == "gacha" && a.Ball == nil && a.Count == nil && a.Char == ""
	tx, err := db.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: viewOnly})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	p, err := tradeLoadPlayer(tx, id, !viewOnly)
	if err != nil {
		return err
	}
	data, err := economyApply(tx, &p, op, a, economyCryptoRandom)
	if err != nil {
		return err
	}
	if !viewOnly {
		raw, e := updateTradeSave(tx, id, p.Save)
		if e != nil {
			return e
		}
		// Always persist the verified wallet alongside the account document.
		if e = writeTradeWallet(tx, id, p.Ledger); e != nil {
			return e
		}
		var rev uint64
		if e = tx.QueryRow(selectEconomyRev, id).Scan(&rev); e != nil {
			return e
		}
		data["rev"], data["doc"], data["trade"] = rev, json.RawMessage(raw), tradePublic(p.Save, p.Ledger)
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	reply(w, http.StatusOK, data)
	return nil
}

const selectEconomyRev = "SELECT rev FROM account_saves WHERE account_id=?"
const economyBalanceCap = 1_000_000_000_000

var economyOres = map[int]int64{1010: 15, 1011: 40, 984: 350, 985: 250}
var economyWeaponJobs = map[int][]string{
	1101: {"swordsman"}, 1601: {"mage", "acolyte", "soul_linker"}, 1701: {"archer", "thief", "rogue", "bard", "hunter"},
	1501: {"acolyte", "merchant"}, 1201: {"thief", "ninja"}, 1301: {"merchant"}, 13101: {"gunslinger"},
}
var economyJobBases = map[string]string{
	"knight": "swordsman", "crusader": "swordsman", "wizard": "mage", "sage": "mage",
	"hunter": "archer", "bard": "archer", "priest": "acolyte", "monk": "acolyte",
	"assassin": "thief", "rogue": "thief", "blacksmith": "merchant", "alchemist": "merchant",
	"star_gladiator": "taekwon", "soul_linker": "taekwon",
}

type economyCharacter struct{ ID, Job, Promotion string }

func economyChars(s tradeSave) ([]economyCharacter, error) {
	var chars []economyCharacter
	if raw, ok := s.doc["characters.v1"]; ok {
		var v string
		if json.Unmarshal(raw, &v) != nil || json.Unmarshal([]byte(v), &chars) != nil {
			return nil, errTradeMissing
		}
	}
	return chars, nil
}

func economyFindChar(s tradeSave, id string) (economyCharacter, error) {
	if len(id) == 0 || len(id) > 128 || id == "dev" {
		return economyCharacter{}, errEconomyBad
	}
	cs, e := economyChars(s)
	if e != nil {
		return economyCharacter{}, e
	}
	for _, c := range cs {
		if c.ID == id {
			return c, nil
		}
	}
	return economyCharacter{}, errTradeMissing
}

func economyCanEquipStarter(c economyCharacter, id int) bool {
	allowed := economyWeaponJobs[id]
	job := c.Job
	if job == "novice" {
		job = "swordsman"
	} // Same conversion as the bundled character reader.
	if job == "assassin" && id == 1701 {
		return false
	}
	return slices.Contains(allowed, job) || slices.Contains(allowed, economyJobBases[job])
}

func economySpendKafra(p *tradePlayer, amount int64) error {
	if amount <= 0 || p.Save.Kafra < amount {
		return errTradeMissing
	}
	p.Save.Kafra -= amount
	p.Ledger.UnsafeKafra=max(0,p.Ledger.UnsafeKafra-amount)
	// Spend older/non-tradeable Kafra first. Purchases cannot replenish the
	// provenance ledger, including when old inventory was uploaded by a client.
	p.Ledger.Kafra = max(0, min(p.Ledger.Kafra, p.Save.Kafra))
	return nil
}

func economyCounts(stash map[string]json.RawMessage, key string) (map[string]int64, error) {
	v := map[string]int64{}
	if raw, ok := stash[key]; ok && json.Unmarshal(raw, &v) != nil {
		return nil, errTradeMissing
	}
	if v == nil {
		v = map[string]int64{}
	}
	for _, n := range v {
		if n < 0 || n > economyBalanceCap {
			return nil, errTradeMissing
		}
	}
	return v, nil
}
func economyStoreJSON(m map[string]json.RawMessage, key string, value any) error {
	raw, e := json.Marshal(value)
	if e != nil {
		return e
	}
	m[key] = raw
	return nil
}
func economyIncrement(counts map[string]int64, k string, n int64) error {
	if n < 0 || counts[k] > economyBalanceCap-n {
		return errTradeMissing
	}
	counts[k] += n
	return nil
}
func economyConsume(counts map[string]int64, k string, n int64) error {
	if n < 1 || counts[k] < n {
		return errTradeMissing
	}
	if counts[k] == n {
		delete(counts, k)
	} else {
		counts[k] -= n
	}
	return nil
}
func economyCount(a economyRequest, max int64) (int64, error) {
	if a.Count == nil {
		return 1, nil
	}
	if *a.Count < 1 || *a.Count > max {
		return 0, errEconomyBad
	}
	return *a.Count, nil
}

type economyItem struct {
	Item                  int `json:"itemId"`
	UID, Owner            string
	Tier, Quality, Refine int
	Unid                  bool
	Jewels                []*string `json:"jewels"`
}

func economyFindGear(s tradeSave, uid string) (int, economyItem, map[string]json.RawMessage, error) {
	var one economyItem
	if len(uid) == 0 || len(uid) > 128 {
		return 0, one, nil, errEconomyBad
	}
	index := -1
	for i, v := range s.Gear {
		var item economyItem
		if json.Unmarshal(v, &item) != nil {
			continue
		}
		if item.UID != uid {
			continue
		}
		if index != -1 {
			return 0, one, nil, errTradeMissing
		}
		index, one = i, item
	}
	if index < 0 {
		return 0, one, nil, errTradeMissing
	}
	var raw map[string]json.RawMessage
	if e := json.Unmarshal(s.Gear[index], &raw); e != nil {
		return 0, one, nil, e
	}
	return index, one, raw, nil
}
func economyBindGear(tx *sql.Tx, p *tradePlayer, uid string, state int) error {
	if g, ok := p.Ledger.Gear[uid]; ok {
		if _, err := tx.Exec("UPDATE trade_gear SET state=IF(?=2,2,GREATEST(state,?)) WHERE uid=? AND account_id=?", state,state,uid,p.ID); err != nil {
			return err
		}
		if state == 2 {
			delete(p.Ledger.Gear, uid)
		} else {
			g.Status = max(state, g.Status)
			p.Ledger.Gear[uid] = g
		}
	}
	return nil
}

var economyRefineChances = [...]int{100, 100, 100, 100, 90, 80, 60, 40, 30, 20}

func economyRefineOre(slot string, tier int) int {
	if tier <= 4 {
		return 1010
	}
	if tier <= 7 {
		return 1011
	}
	if slot == "weapon" {
		return 984
	}
	return 985
}
func economyUnwearDestroyed(s *tradeSave, uid string) error {
	raw, ok := s.doc["characters.v1"]
	if !ok {
		return nil
	}
	var encoded string
	var cs []map[string]json.RawMessage
	if json.Unmarshal(raw, &encoded) != nil || json.Unmarshal([]byte(encoded), &cs) != nil {
		return errTradeMissing
	}
	for _, c := range cs {
		var eq map[string]string
		if b := c["equipped"]; b != nil && json.Unmarshal(b, &eq) != nil {
			return errTradeMissing
		}
		for slot, v := range eq {
			if v == uid {
				delete(eq, slot)
			}
		}
		if eq != nil {
			if e := economyStoreJSON(c, "equipped", eq); e != nil {
				return e
			}
		}
	}
	b, e := json.Marshal(cs)
	if e != nil {
		return e
	}
	delete(s.Worn, uid)
	return economyStoreJSON(s.doc, "characters.v1", string(b))
}

func economyRefine(tx *sql.Tx, p *tradePlayer, a economyRequest, rng economyRandom) (map[string]any, error) {
	i, item, raw, err := economyFindGear(p.Save, a.UID)
	if err != nil {
		return nil, err
	}
	meta, ok := tradeCatalog.Gear[item.Item]
	if !ok || meta.Starter || item.Unid || item.Refine < 0 || item.Refine >= len(economyRefineChances) ||
		meta.Slot == "acc" || meta.Slot == "head_mid" || meta.Slot == "head_low" {
		return nil, errEconomyBad
	}
	counts, err := economyCounts(p.Save.stash, "materials")
	if err != nil {
		return nil, err
	}
	ore := strconv.Itoa(economyRefineOre(meta.Slot, item.Refine+1))
	if err = economyConsume(counts, ore, 1); err != nil {
		return nil, err
	}
	if err = economyStoreJSON(p.Save.stash, "materials", counts); err != nil {
		return nil, err
	}
	roll, err := rng(100)
	if err != nil {
		return nil, err
	}
	success := roll < economyRefineChances[item.Refine]
	if success {
		before:=p.Save.Gear[i]
		if err = economyStoreJSON(raw, "refine", item.Refine+1); err != nil {
			return nil, err
		}
		if p.Save.Gear[i], err = json.Marshal(raw); err != nil {
			return nil, err
		}
		// Materials in imported saves are not provenance proof. A refined piece
		// cannot acquire a higher verified price merely from client-owned inputs.
		if err=trackOpenPiece(tx,p,item.UID,before,p.Save.Gear[i]);err==nil {err=economyBindGear(tx,p,item.UID,1)}
	} else {
		p.Save.Gear = append(p.Save.Gear[:i], p.Save.Gear[i+1:]...)
		if err = economyUnwearDestroyed(&p.Save, item.UID); err != nil {
			return nil, err
		}
		err = economyBindGear(tx, p, item.UID, 2)
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"ok": success}, nil
}

// Original Jeweler properties: the allowed targets are restricted by color,
// and a skill-specific craft requires the corresponding account job.
var economyJewelStats = map[string][]string{
	"g": {"str", "agi", "vit", "int", "dex", "luk"}, "o": {"crit", "cd", "area", "critDmg"}, "b": {"hp", "regen", "dr"},
}

type economyJewelSkill struct {
	Job       string
	Damage    bool
	Utilities []string
}

var economyJewelSkills = map[string]economyJewelSkill{
	"basic-swordsman":    {"swordsman", true, []string{"haste", "reach"}},
	"bash":               {"swordsman", true, []string{"haste", "reach"}},
	"magnum":             {"swordsman", true, []string{"haste", "area"}},
	"sword_dance":        {"swordsman", true, []string{"haste", "area"}},
	"provoke":            {"swordsman", false, []string{"haste", "area"}},
	"demoralizing_shout": {"swordsman", true, []string{"haste", "area"}},
	"shield_bash":        {"swordsman", true, []string{"haste", "pierce"}},
	"endure":             {"swordsman", false, []string{"haste"}},
	"hp_recovery":        {"swordsman", false, []string{"haste"}},
	"basic-mage":         {"mage", true, []string{"haste", "pierce"}},
	"napalm":             {"mage", true, []string{"haste", "area"}},
	"fire_wall":          {"mage", true, []string{"haste", "area"}},
	"thunderstorm":       {"mage", true, []string{"haste", "area"}},
	"firebolt":           {"mage", true, []string{"haste"}},
	"coldbolt":           {"mage", true, []string{"haste"}},
	"lightning":          {"mage", true, []string{"haste"}},
	"soul_strike":        {"mage", true, []string{"haste"}},
	"frost_diver":        {"mage", false, []string{"haste"}},
	"sight":              {"mage", true, []string{"haste"}},
	"basic-archer":       {"archer", true, []string{"haste", "pierce"}},
	"double_strafe":      {"archer", true, []string{"haste", "pierce"}},
	"arrow_repel":        {"archer", true, []string{"haste", "pierce"}},
	"retreat":            {"archer", true, []string{"haste", "pierce"}},
	"arrow_shower":       {"archer", true, []string{"haste", "area"}},
	"arrow_rain":         {"archer", true, []string{"haste", "area"}},
	"fire_arrow":         {"archer", true, []string{"haste", "area"}},
	"arcane_shot":        {"archer", true, []string{"haste"}},
	"concentration":      {"archer", false, []string{"haste"}},
	"basic-acolyte":      {"acolyte", true, []string{"haste", "reach", "pierce"}},
	"holy_smite":         {"acolyte", true, []string{"haste", "reach"}},
	"heal":               {"acolyte", true, []string{"haste", "area"}},
	"decrease_agi":       {"acolyte", false, []string{"haste", "area"}},
	"signum_crucis":      {"acolyte", true, []string{"haste", "area"}},
	"aqua_benedicta":     {"acolyte", true, []string{"haste", "area"}},
	"holy_light":         {"acolyte", true, []string{"haste"}},
	"ruwach":             {"acolyte", true, []string{"haste"}},
	"blessing":           {"acolyte", false, []string{"haste"}},
	"basic-thief":        {"thief", true, []string{"haste", "reach"}},
	"envenom":            {"thief", true, []string{"haste", "reach"}},
	"sand_attack":        {"thief", true, []string{"haste", "area", "reach"}},
	"poison_bomb":        {"thief", true, []string{"haste", "area", "reach"}},
	"fan_of_knives":      {"thief", true, []string{"haste", "area"}},
	"caltrops":           {"thief", true, []string{"haste", "area"}},
	"throw_stone":        {"thief", true, []string{"haste", "pierce"}},
	"shadowstep":         {"thief", false, []string{"haste"}},
	"hiding":             {"thief", false, []string{"haste"}},
	"basic-merchant":     {"merchant", true, []string{"haste", "reach"}},
	"mammonite":          {"merchant", true, []string{"haste", "reach"}},
	"cart_revolution":    {"merchant", true, []string{"haste", "area", "reach"}},
	"cart_rush":          {"merchant", true, []string{"haste", "area", "reach"}},
	"zeny_rain":          {"merchant", true, []string{"haste", "area"}},
	"vending":            {"merchant", true, []string{"haste", "area"}},
	"crazy_uproar":       {"merchant", false, []string{"haste"}},
	"enlarge_weight":     {"merchant", false, []string{"haste"}},
}
var economyJewelSlots = map[string][]string{
	"r": {"weapon", "shield"}, "y": {"acc"}, "o": {"head_top", "head_mid", "head_low"}, "b": {"armor", "garment", "shoes"},
}
var economyDustValues = [...]int64{20, 40, 70, 100, 160}
var economyCraftCutoffs = [...]int{350, 650, 850, 965, 1000}

type economyJewel struct {
	Color   string
	Quality int
	Job     string
}

func economyParseJewel(key string) (economyJewel, bool) {
	if len(key) > 48 {
		return economyJewel{}, false
	}
	p := strings.Split(key, ".")
	if len(p) < 3 || len(p) > 4 {
		return economyJewel{}, false
	}
	x, e := strconv.Atoi(p[len(p)-1])
	if e != nil || x < 0 || x >= len(economyDustValues) || strconv.Itoa(x) != p[len(p)-1] {
		return economyJewel{}, false
	}
	j := economyJewel{Color: p[0], Quality: x}
	if stats, ok := economyJewelStats[j.Color]; ok {
		return j, len(p) == 3 && slices.Contains(stats, p[1])
	}
	s, ok := economyJewelSkills[p[1]]
	if !ok {
		return economyJewel{}, false
	}
	j.Job = s.Job
	if j.Color == "r" {
		return j, len(p) == 3 && s.Damage
	}
	if j.Color == "y" {
		return j, len(p) == 4 && slices.Contains(s.Utilities, p[2])
	}
	return economyJewel{}, false
}

func economyJewelOps(tx *sql.Tx, p *tradePlayer, op string, a economyRequest, rng economyRandom) (map[string]any, error) {
	counts, err := economyCounts(p.Save.stash, "jewels")
	if err != nil {
		return nil, err
	}
	out := map[string]any{"ok": true}
	switch op {
	case "jcraft", "jbreak":
		var dust int64
		if src := p.Save.stash["dust"]; src != nil && json.Unmarshal(src, &dust) != nil {
			return nil, errTradeMissing
		}
		if dust < 0 || dust > economyBalanceCap {
			return nil, errTradeMissing
		}
		if op == "jcraft" {
			j, ok := economyParseJewel(a.Spec + ".0")
			if !ok {
				return nil, errEconomyBad
			}
			if j.Job != "" {
				cs, e := economyChars(p.Save)
				if e != nil {
					return nil, e
				}
				match := false
				for _, c := range cs {
					if c.ID != "dev" && (c.Job == j.Job || c.Promotion == j.Job || economyJobBases[c.Job] == j.Job || economyJobBases[c.Promotion] == j.Job) {
						match = true
						break
					}
				}
				if !match {
					return nil, errEconomyBad
				}
			}
			if dust < 100 {
				return nil, errTradeMissing
			}
			if err = economySpendKafra(p, 1000); err != nil {
				return nil, err
			}
			dust -= 100
			roll, e := rng(1000)
			if e != nil {
				return nil, e
			}
			for q, n := range economyCraftCutoffs {
				if roll < n {
					j.Quality = q
					break
				}
			}
			key := a.Spec + "." + strconv.Itoa(j.Quality)
			if err = economyIncrement(counts, key, 1); err != nil {
				return nil, err
			}
			out["key"] = key
		} else {
			if len(a.Jewels) == 0 || len(a.Jewels) > 1024 {
				return nil, errEconomyBad
			}
			seen := map[string]bool{}
			var gained int64
			for _, pair := range a.Jewels {
				var k string
				var n int64
				if len(pair) != 2 || json.Unmarshal(pair[0], &k) != nil || json.Unmarshal(pair[1], &n) != nil || seen[k] || n < 1 || n > economyBalanceCap {
					return nil, errEconomyBad
				}
				seen[k] = true
				j, ok := economyParseJewel(k)
				if !ok {
					return nil, errEconomyBad
				}
				if err = economyConsume(counts, k, n); err != nil {
					return nil, err
				}
				unit := economyDustValues[j.Quality]
				if n > (economyBalanceCap-dust-gained)/unit {
					return nil, errTradeMissing
				}
				gained += n * unit
			}
			dust += gained
			out["dust"] = gained // The animation uses dust gained, not the new total.
		}
		if err = economyStoreJSON(p.Save.stash, "dust", dust); err != nil {
			return nil, err
		}
	case "jset", "junset":
		i, item, raw, e := economyFindGear(p.Save, a.UID)
		if e != nil {
			return nil, e
		}
		meta, ok := tradeCatalog.Gear[item.Item]
		sockets := 1
		if item.Quality >= 5 {
			sockets = 2
		}
		if !ok || meta.Starter || item.Owner != "" || item.Unid || item.Tier < 3 || a.Hole == nil || *a.Hole < 0 || *a.Hole >= sockets {
			return nil, errEconomyBad
		}
		fitted := make([]*string, sockets)
		copy(fitted, item.Jewels)
		if op == "jset" {
			j, ok := economyParseJewel(a.Key)
			if !ok || (j.Color != "g" && !slices.Contains(economyJewelSlots[j.Color], meta.Slot)) {
				return nil, errEconomyBad
			}
			if err = economyConsume(counts, a.Key, 1); err != nil {
				return nil, err
			}
			fitted[*a.Hole] = &a.Key
		} else {
			if fitted[*a.Hole] == nil || *fitted[*a.Hole] == "" {
				return nil, errEconomyBad
			}
			fitted[*a.Hole] = nil // Removing a gem destroys it; binding is permanent.
		}
		before:=p.Save.Gear[i]
		if err = economyStoreJSON(raw, "jewels", fitted); err != nil {
			return nil, err
		}
		if p.Save.Gear[i], err = json.Marshal(raw); err != nil {
			return nil, err
		}
		if err=trackOpenPiece(tx,p,item.UID,before,p.Save.Gear[i]);err!=nil{return nil,err}
		if err = economyBindGear(tx, p, item.UID, 1); err != nil {
			return nil, err
		}
	}
	if err = economyStoreJSON(p.Save.stash, "jewels", counts); err != nil {
		return nil, err
	}
	return out, nil
}

// Festival tables match the bundled local festival implementation. Currency
// from imports is playable, but rewards it creates are not verified trade loot.
var economyFestivalBall = [...]string{"25761", "25764", "25759"}
var economyFestivalFrag = [...]string{"22682", "6481", "11723"}
var economyFestivalCost = [...]int64{20, 10, 5}
var economyFestivalCardRate = [...]int{1, 2, 2}
var economyFestivalCards = [...][]int{{4210, 4259, 4227, 4217}, {4372}, {4330}}
var economyFestivalCosmetics = [...][]int{
	{5451, 5452, 5453, 5531, 18691, 19998, 20081, 400745, 410212, 5370, 18707, 18718, 19465, 20450, 31766, 400633, 400919, 5062, 5126, 20033, 5177, 2270, 18703, 5064, 19040, 5213, 5360, 5867, 5870, 31799, 31798},
	{2206, 5149, 5285, 5464, 20490, 400965, 5092, 5504, 31865},
	{5312, 5364, 5366, 5411, 19103, 20110, 400374, 5911, 410229},
}

const economyFestivalIncense = "7555"

func economyFestivalView(counts map[string]int64) map[string]any {
	balls, frags := make([]int64, 3), make([]int64, 3)
	for i := range balls {
		balls[i] = counts[economyFestivalBall[i]]
		frags[i] = counts[economyFestivalFrag[i]]
	}
	return map[string]any{"balls": balls, "frags": frags, "incense": counts[economyFestivalIncense]}
}
func economyFestival(p *tradePlayer, op string, a economyRequest, rng economyRandom) (map[string]any, error) {
	counts, err := economyCounts(p.Save.stash, "materials")
	if err != nil {
		return nil, err
	}
	if op == "gacha" && a.Ball == nil && a.Count == nil && a.Char == "" {
		return map[string]any{"gacha": economyFestivalView(counts)}, nil
	}
	if a.Ball == nil || *a.Ball < 0 || *a.Ball >= len(economyFestivalBall) {
		return nil, errEconomyBad
	}
	b := *a.Ball
	if op == "incense" {
		n, e := economyCount(a, economyBalanceCap/economyFestivalCost[b])
		if e != nil {
			return nil, e
		}
		if e = economyConsume(counts, economyFestivalFrag[b], n*economyFestivalCost[b]); e != nil {
			return nil, e
		}
		if e = economyIncrement(counts, economyFestivalIncense, n); e != nil {
			return nil, e
		}
		if e = economyStoreJSON(p.Save.stash, "materials", counts); e != nil {
			return nil, e
		}
		return economyFestivalView(counts), nil
	}
	n, e := economyCount(a, 9)
	if e != nil {
		return nil, e
	}
	if _, e = economyFindChar(p.Save, a.Char); e != nil {
		return nil, e
	}
	if e = economyConsume(counts, economyFestivalBall[b], n); e != nil {
		return nil, e
	}
	cos := map[string]json.RawMessage{}
	if raw, ok := p.Save.doc["cosmetics.v1"]; ok {
		var enc string
		if json.Unmarshal(raw, &enc) != nil || json.Unmarshal([]byte(enc), &cos) != nil || cos == nil {
			return nil, errTradeMissing
		}
	}
	var owned []int
	if raw := cos["owned"]; raw != nil && json.Unmarshal(raw, &owned) != nil {
		return nil, errTradeMissing
	}
	if owned == nil {
		owned = []int{}
	}
	set := map[int]bool{}
	for _, v := range owned {
		set[v] = true
	}
	got := []map[string]any{}
	for i := int64(0); i < n; i++ {
		roll, e := rng(100)
		if e != nil {
			return nil, e
		}
		if roll < economyFestivalCardRate[b] {
			pool := economyFestivalCards[b]
			j, e := rng(len(pool))
			if e != nil {
				return nil, e
			}
			c := pool[j]
			if p.Save.Cards[c] >= economyBalanceCap {
				return nil, errTradeMissing
			}
			p.Save.Cards[c]++
			got = append(got, map[string]any{"kind": "card", "id": c})
		} else {
			pool := economyFestivalCosmetics[b]
			j, e := rng(len(pool))
			if e != nil {
				return nil, e
			}
			item := pool[j]
			dup := set[item]
			if dup {
				if e = economyIncrement(counts, economyFestivalFrag[b], 1); e != nil {
					return nil, e
				}
			} else {
				set[item] = true
				owned = append(owned, item)
			}
			got = append(got, map[string]any{"kind": "cosmetic", "id": item, "dup": dup})
		}
	}
	if e = economyStoreJSON(cos, "owned", owned); e != nil {
		return nil, e
	}
	raw, e := json.Marshal(cos)
	if e != nil {
		return nil, e
	}
	if e = economyStoreJSON(p.Save.doc, "cosmetics.v1", string(raw)); e != nil {
		return nil, e
	}
	if e = economyStoreJSON(p.Save.stash, "materials", counts); e != nil {
		return nil, e
	}
	out := economyFestivalView(counts)
	out["got"] = got
	return out, nil
}

func economyApply(tx *sql.Tx, p *tradePlayer, op string, a economyRequest, rng economyRandom) (map[string]any, error) {
	switch op {
	case "buy":
		price, ok := economyOres[a.Ore]
		if !ok {
			return nil, errEconomyBad
		}
		n, err := economyCount(a, 10)
		if err != nil || n != 1 && n != 10 {
			return nil, errEconomyBad
		}
		counts, err := economyCounts(p.Save.stash, "materials")
		if err != nil {
			return nil, err
		}
		if err = economySpendKafra(p, price*n); err != nil {
			return nil, err
		}
		if err = economyIncrement(counts, strconv.Itoa(a.Ore), n); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true}, economyStoreJSON(p.Save.stash, "materials", counts)
	case "buyWeapon":
		c, err := economyFindChar(p.Save, a.Char)
		if err != nil {
			return nil, err
		}
		if !economyCanEquipStarter(c, a.ID) {
			return nil, errEconomyBad
		}
		if err = economySpendKafra(p, 60); err != nil {
			return nil, err
		}
		uid, e := opRandomUID()
		if e != nil {
			return nil, e
		}
		raw, e := json.Marshal(map[string]any{"uid": uid, "itemId": a.ID, "cards": []int{}, "owner": c.ID, "isNew": true})
		if e != nil {
			return nil, e
		}
		p.Save.Gear = append(p.Save.Gear, raw)
		return map[string]any{"ok": true}, nil
	case "refine":
		return economyRefine(tx, p, a, rng)
	case "jcraft", "jbreak", "jset", "junset":
		return economyJewelOps(tx, p, op, a, rng)
	case "gacha", "incense":
		return economyFestival(p, op, a, rng)
	}
	return nil, errEconomyBad
}
