package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"time"
)

//go:embed endless_local_schema.sql
var endlessLocalDDL string

const endlessBuild = "7e733d390"
const endlessEngine = 196
const endlessMaxTicks = 450000
const endlessMaxFloors = 60

type endlessRule string

func (x endlessRule) Error() string { return string(x) }
func endlessWhy(e error) string {
	var x endlessRule
	if errors.As(e, &x) {
		return string(x)
	}
	if errors.Is(e, sql.ErrNoRows) {
		return "gone"
	}
	return "unavailable"
}

type towerClaim struct {
	Wave, Cleared, BestWave int
	Points, Score           int64
	FloorBuild              *towerPreset `json:"floorBuild,omitempty"`
}
type towerPreset struct {
	Rechoose bool              `json:"rechoose,omitempty"`
	Deity    string            `json:"deity,omitempty"`
	Cards    []json.RawMessage `json:"cards,omitempty"`
}
type towerStream struct {
	Runs   []int       `json:"runs"`
	Ticks  int         `json:"ticks"`
	Checks []string    `json:"checks"`
	Picks  []int       `json:"picks"`
	Claim  *towerClaim `json:"claim,omitempty"`
}
type towerRun struct {
	ID, Owner, Lease          uint64
	Char, Mode, State, Result string
	Wave, Last, Best          int
	Seed                      uint32
	Resumed                   bool
	Snapshot                  json.RawMessage
	Preset                    json.RawMessage
	Stream                    towerStream
	UpdatedMS, AgeMS          int64
}
type towerMessage struct {
	T, Token, CharID, Build, Mode string
	Engine, Wave                  int
	Rechoose, Restore             bool
	Run                           uint64
	At, From, Cut                 int
	Runs                          []int
	Checks                        []string
	Picks                         *[]int
	Claim                         *towerClaim
}

const towerCols = "id,account_id,char_id,mode,wave,last_wave,best_at_start,seed,state,resumed,lease,snapshot,preset,stream,result,TIMESTAMPDIFF(MICROSECOND,'1970-01-01 00:00:00',updated_at) DIV 1000,TIMESTAMPDIFF(MICROSECOND,started_at,UTC_TIMESTAMP(3)) DIV 1000"

func readTowerRun(r *sql.Row) (towerRun, error) {
	var s towerRun
	var stream, snapshot, preset []byte
	e := r.Scan(&s.ID, &s.Owner, &s.Char, &s.Mode, &s.Wave, &s.Last, &s.Best, &s.Seed, &s.State, &s.Resumed, &s.Lease, &snapshot, &preset, &stream, &s.Result, &s.UpdatedMS, &s.AgeMS)
	if e == nil {
		if s.Result == towerVerifyFailed || s.Result == "verifyUnavailabl" {
			s.Result = "verifyUnavailable"
		}
		s.Snapshot, s.Preset = snapshot, preset
		e = json.Unmarshal(stream, &s.Stream)
	}
	return s, e
}
func towerByID(tx *sql.Tx, id, owner uint64) (towerRun, error) {
	return readTowerRun(tx.QueryRow("SELECT "+towerCols+" FROM endless_local_runs WHERE id=? AND account_id=? FOR UPDATE", id, owner))
}
func newTowerSeed() (uint32, error) {
	var b [4]byte
	_, e := rand.Read(b[:])
	return binary.LittleEndian.Uint32(b[:])&0x7fffffff | 1, e
}
func emptyTowerStream() towerStream {
	return towerStream{Runs: []int{}, Checks: []string{}, Picks: []int{}}
}

type towerCharacter struct {
	ID, Job, Promotion string
	Dev                bool
	MVPs               []string `json:"mvpsDefeated"`
}

var towerMVPs = [][]string{{"mastering", "golden_thief_bug"}, {"golden_thief_bug"}, {"drake"}, {"kraken", "eddga", "moonlight"}, {"eddga"}, {"moonlight"}}

func towerUnlocked(c towerCharacter) int {
	if storySecondJob(c.Job, c.Promotion) == "" {
		return 0
	}
	n := 0
	for _, choices := range towerMVPs {
		found := false
		for _, m := range choices {
			found = found || slices.Contains(c.MVPs, m)
		}
		if !found {
			break
		}
		n += 10
	}
	return n
}
func towerSnapshot(doc map[string]json.RawMessage, save tradeSave, id string, rec endlessRecord) (json.RawMessage, towerCharacter, error) {
	var enc string
	var chars []json.RawMessage
	var c towerCharacter
	if json.Unmarshal(doc["characters.v1"], &enc) != nil || json.Unmarshal([]byte(enc), &chars) != nil {
		return nil, c, endlessRule("char")
	}
	for _, b := range chars {
		if json.Unmarshal(b, &c) != nil || c.ID != id {
			continue
		}
		if c.Dev || c.ID == "dev" {
			return nil, c, endlessRule("char")
		}
		var fields map[string]json.RawMessage
		if json.Unmarshal(b, &fields) != nil {
			return nil, c, endlessRule("char")
		}
		var equipped map[string]string
		if json.Unmarshal(fields["equipped"], &equipped) != nil {
			return nil, c, endlessRule("char")
		}
		wanted := map[string]bool{}
		for _, uid := range equipped {
			if uid != "" {
				wanted[uid] = true
			}
		}
		inv := []json.RawMessage{}
		for _, x := range save.Gear {
			p, e := pieceOf(x)
			if e == nil && wanted[p.UID] && (p.Owner == "" || p.Owner == id) {
				inv = append(inv, x)
			}
		}
		stats := map[string]int{}
		_ = json.Unmarshal(fields["stats"], &stats)
		if stats == nil {
			stats = map[string]int{}
		}
		for _, attr := range []string{"str", "agi", "vit", "int", "dex", "luk"} {
			if stats[attr] < 1 {
				stats[attr] = 1
			}
		}
		fields["stats"], _ = json.Marshal(stats)
		if len(fields["talents"]) == 0 || string(fields["talents"]) == "null" {
			fields["talents"] = json.RawMessage("{}")
		}
		fields["inventory"], _ = json.Marshal(inv)
		fields["cards"], _ = json.Marshal(save.Cards)
		fields["endless"], _ = json.Marshal(rec.Progress)
		if rec.VerifiedSet {
			c.MVPs = rec.Verified.MVPs
			fields["mvpsDefeated"], _ = json.Marshal(c.MVPs)
			fields["level"], _ = json.Marshal(rec.Verified.Level)
			if economyJobBases[c.Job] == "" {
				// Old verification records refer to the first-job level, never
				// overwrite the new independent second-job progression with it.
				c.Promotion = ""
				if rec.Verified.Promotion != nil {
					c.Promotion = *rec.Verified.Promotion
				}
				fields["promotion"], _ = json.Marshal(c.Promotion)
				fields["jobLevel"], _ = json.Marshal(rec.Verified.JobLevel)
			}
		}
		if economyJobBases[c.Job] != "" {
			s, err := storyJobRead(fields)
			if s.BaseJobLevel == 0 {
				s.BaseJobLevel = 50
			}
			if err != nil || !storyTalentsValid(fields, c.Job, s.JobLevel, s.BaseJobLevel) {
				return nil, c, endlessRule("talents")
			}
		}
		result, e := json.Marshal(fields)
		return result, c, e
	}
	return nil, c, endlessRule("char")
}
func towerStart(ctx context.Context, db *sql.DB, owner uint64, m towerMessage) (towerRun, error) {
	var s towerRun
	if m.Engine != endlessEngine || m.Build != endlessBuild {
		return s, endlessRule("old")
	}
	if m.CharID == "" || len(m.CharID) > 128 || m.CharID == "dev" || m.Wave != 1 {
		return s, endlessRule("char")
	}
	if m.Mode != "" && m.Mode != "floors" {
		return s, endlessRule("bad")
	}
	mode := "tower"
	if m.Mode == "floors" {
		mode = "floors"
	}
	tx, e := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if e != nil {
		return s, e
	}
	defer tx.Rollback()
	var raw []byte
	if e = tx.QueryRowContext(ctx, "SELECT doc FROM account_saves WHERE account_id=? FOR UPDATE", owner).Scan(&raw); e != nil {
		return s, e
	}
	if e = towerRankCanStart(tx, owner); e != nil {
		return s, e
	}
	waiting, _, e := towerRankState(ctx, tx, owner, m.CharID)
	if e != nil {
		return s, e
	}
	if waiting {
		return s, endlessRule("pending")
	}
	save, e := parseTradeSave(raw)
	if e != nil {
		return s, e
	}
	rec, e := endlessLoad(tx, owner, m.CharID, true)
	if e != nil {
		return s, e
	}
	snap, c, e := towerSnapshot(save.doc, save, m.CharID, rec)
	if e != nil {
		return s, e
	}
	if e = rankSafeSnapshot(snap); e != nil {
		return s, e
	}
	if storySecondJob(c.Job, c.Promotion) == "" {
		return s, endlessRule("job")
	}
	last := towerUnlocked(c)
	if last < 1 {
		return s, endlessRule("locked")
	}
	// The original UI closes a prior saved run when a new game starts.
	prev, e := readTowerRun(tx.QueryRow("SELECT "+towerCols+" FROM endless_local_runs WHERE account_id=? AND char_id=? AND state IN ('open','suspended') ORDER BY id DESC LIMIT 1 FOR UPDATE", owner, m.CharID))
	if e == nil {
		priorStatus, closeErr := towerSettleTx(tx, prev)
		if closeErr != nil {
			return s, closeErr
		}
		if priorStatus == "pending" {
			if closeErr = tx.Commit(); closeErr != nil {
				return s, closeErr
			}
			return s, endlessRule("pending")
		}
		rec, e = endlessLoad(tx, owner, m.CharID, true)
		if e != nil {
			return s, e
		}
		snap, _, e = towerSnapshot(save.doc, save, m.CharID, rec)
		if e != nil {
			return s, e
		}
	} else if !errors.Is(e, sql.ErrNoRows) {
		return s, e
	}
	var preset []byte
	wave := 1
	if mode == "floors" {
		wave = rec.Floors.Next
		if wave > last {
			return s, endlessRule("floorsDone")
		}
		if !m.Rechoose && wave > 1 {
			e = tx.QueryRow("SELECT floor_preset FROM endless_local_meta WHERE account_id=? AND char_id=?", owner, m.CharID).Scan(&preset)
			if e != nil && !errors.Is(e, sql.ErrNoRows) {
				return s, e
			}
		}
		if len(preset) == 0 {
			if wave > 1 || m.Rechoose {
				preset = json.RawMessage(`{"rechoose":true}`)
			} else {
				preset = json.RawMessage(`{"cards":[]}`)
			}
		}
	}
	seed, e := newTowerSeed()
	if e != nil {
		return s, e
	}
	stream, e := json.Marshal(emptyTowerStream())
	if e != nil {
		return s, e
	}
	if mode == "floors" {
		// Keep the original card choices reproducible between individual floors
		// by retaining the last floor seed for this character until reset.
		if len(preset) > 0 && wave > 1 {
			var old uint32
			if e = tx.QueryRow("SELECT seed FROM endless_local_runs WHERE account_id=? AND char_id=? AND mode='floors' AND state='saved' ORDER BY id DESC LIMIT 1", owner, m.CharID).Scan(&old); e == nil {
				seed = old
			} else if !errors.Is(e, sql.ErrNoRows) {
				return s, e
			}
		}
	}
	var p any
	if len(preset) > 0 {
		p = []byte(preset)
	}
	rr, e := tx.Exec("INSERT INTO endless_local_runs(account_id,char_id,mode,wave,last_wave,best_at_start,seed,snapshot,preset,stream) VALUES(?,?,?,?,?,?,?,?,?,?)", owner, m.CharID, mode, wave, last, rec.Progress.Best, seed, []byte(snap), p, stream)
	if e != nil {
		return s, e
	}
	id, e := rr.LastInsertId()
	if e != nil {
		return s, e
	}
	s, e = towerByID(tx, uint64(id), owner)
	if e != nil {
		return s, e
	}
	return s, tx.Commit()
}

var towerCheckRE = regexp.MustCompile("^[0-9a-f]{8}$")

func compactTowerRuns(d []int, x, y, n int) []int {
	if a := len(d); a >= 3 && d[a-3] == x && d[a-2] == y {
		d[a-1] += n
		return d
	}
	return append(d, x, y, n)
}
func towerAppend(s *towerRun, m towerMessage) error {
	st := &s.Stream
	if m.At != st.Ticks || m.From != len(st.Checks) || len(m.Runs)%3 != 0 || len(m.Runs) > 9000 || len(m.Checks) > 1500 {
		return endlessRule("stream")
	}
	recent := st.Ticks
	for i := 0; i < len(m.Runs); i += 3 {
		x, y, n := m.Runs[i], m.Runs[i+1], m.Runs[i+2]
		if x < -1024 || x > 1024 || y < -1024 || y > 1024 || n < 1 || n > endlessMaxTicks-recent {
			return endlessRule("bad")
		}
		recent += n
	}
	// The existing front end can fast-forward up to 16x on cleared floors.
	if recent > int((s.AgeMS+5000)*16*60/1000) || recent > endlessMaxTicks || len(st.Checks)+len(m.Checks) > endlessMaxTicks/30+2 {
		return endlessRule("bad")
	}
	for _, x := range m.Checks {
		if !towerCheckRE.MatchString(x) {
			return endlessRule("bad")
		}
	}
	if m.Picks != nil {
		picks := *m.Picks
		if len(picks)%2 != 0 || len(picks) > 2*(endlessMaxFloors+3) || len(picks) < len(st.Picks) || !slices.Equal(picks[:len(st.Picks)], st.Picks) {
			return endlessRule("bad")
		}
		t := 0
		for j := 0; j < len(picks); j += 2 {
			if picks[j] < t || picks[j] > recent+1 || picks[j+1] < 0 || picks[j+1] > 8 {
				return endlessRule("bad")
			}
			t = picks[j]
		}
		st.Picks = picks
	}
	for i := 0; i < len(m.Runs); i += 3 {
		st.Runs = compactTowerRuns(st.Runs, m.Runs[i], m.Runs[i+1], m.Runs[i+2])
	}
	st.Ticks = recent
	st.Checks = append(st.Checks, m.Checks...)
	if m.Claim != nil && towerClaimOK(*s, *m.Claim) {
		st.Claim = m.Claim
	}
	return nil
}
func towerPoints(first, n int) (points int64) {
	for f := first; f < first+n; f++ {
		p := 1 + (f-1)/10
		switch f % 10 {
		case 5:
			p++
		case 0:
			p += 3
		}
		points += int64(p)
	}
	return
}
func towerClaimOK(s towerRun, c towerClaim) bool {
	if c.Cleared < 0 || c.Cleared > s.Last-s.Wave+1 || c.Wave < s.Wave || c.Wave > s.Last || c.Score < 0 || c.Score > 2_000_000_000 || c.Points != towerPoints(s.Wave, c.Cleared) {
		return false
	}
	if c.Wave != min(s.Last, s.Wave+c.Cleared) && c.Wave != max(s.Wave, s.Wave+c.Cleared-1) {
		return false
	}
	minTicks := 0
	for f := s.Wave; f < s.Wave+c.Cleared; f++ {
		if f%10 == 0 {
			minTicks += 90
		} else {
			minTicks += 3600
		}
	}
	if s.Stream.Ticks+2 < minTicks {
		return false
	}
	if c.Cleared > 0 {
		return c.BestWave == s.Wave+c.Cleared-1
	}
	return c.BestWave == 0
}
func towerUpdateStream(ctx context.Context, db *sql.DB, owner, id, lease uint64, m towerMessage) error {
	tx, e := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if e != nil {
		return e
	}
	defer tx.Rollback()
	s, e := towerByID(tx, id, owner)
	if e != nil {
		return e
	}
	if s.State != "open" || s.Lease != lease {
		return endlessRule("gone")
	}
	if e = towerAppend(&s, m); e != nil {
		return e
	}
	b, e := json.Marshal(s.Stream)
	if e != nil {
		return e
	}
	if _, e = tx.Exec("UPDATE endless_local_runs SET stream=?,updated_at=UTC_TIMESTAMP(3) WHERE id=?", b, id); e != nil {
		return e
	}
	return tx.Commit()
}

type towerUpgrade struct {
	Aspect string         `json:"aspect"`
	Effect string         `json:"effect,omitempty"`
	Rarity int            `json:"rarity"`
	Amount float64        `json:"amount"`
	Parts  []towerUpgrade `json:"parts,omitempty"`
}

func validTowerUpgrade(u towerUpgrade, part bool) bool {
	if u.Rarity < 0 || u.Rarity > 5 || u.Amount < 0 || u.Amount > 10000 {
		return false
	}
	switch u.Aspect {
	case "dmg", "cd", "count", "area", "pierce", "speed", "duration", "targets", "repeat":
		if u.Effect != "" {
			return false
		}
	case "effect":
		if !endlessSkillID.MatchString(u.Effect) {
			return false
		}
	default:
		return false
	}
	if len(u.Parts) > 6 || part && len(u.Parts) > 0 {
		return false
	}
	for _, p := range u.Parts {
		if !validTowerUpgrade(p, true) {
			return false
		}
	}
	return true
}

func sanitizeTowerPreset(p *towerPreset, maxCards int) ([]byte, error) {
	if p == nil || p.Rechoose || len(p.Cards) > maxCards || p.Deity != "" && !endlessSkillID.MatchString(p.Deity) {
		return nil, nil
	}
	out := towerPreset{Cards: []json.RawMessage{}, Deity: p.Deity}
	for _, raw := range p.Cards {
		if len(raw) > 1700 {
			return nil, nil
		}
		var c struct {
			ID      string        `json:"id"`
			Rank    int           `json:"rank"`
			IsNew   bool          `json:"isNew"`
			Rarity  int           `json:"rarity"`
			Power   *float64      `json:"power,omitempty"`
			Upgrade *towerUpgrade `json:"upgrade,omitempty"`
		}
		if json.Unmarshal(raw, &c) != nil || !endlessSkillID.MatchString(c.ID) || c.Rank < 1 || c.Rank > 100 || c.IsNew || c.Rarity < 0 || c.Rarity > 5 || c.Power != nil && (*c.Power < 0 || *c.Power > 10) {
			return nil, nil
		}
		if c.Upgrade != nil && !validTowerUpgrade(*c.Upgrade, false) {
			return nil, nil
		}
		b, e := json.Marshal(c)
		if e != nil {
			return nil, e
		}
		out.Cards = append(out.Cards, b)
	}
	return json.Marshal(out)
}

// Called only after the server replay has matched the append-only stream.
func towerApplyProgressTx(tx *sql.Tx, s towerRun, c *towerClaim) error {
	rec, e := endlessLoad(tx, s.Owner, s.Char, true)
	if e != nil {
		return e
	}
	rec.Progress.Best = max(rec.Progress.Best, c.BestWave)
	if c.Cleared > 0 {
		rec.Progress.Reached = max(rec.Progress.Reached, min(s.Last, c.BestWave+1))
	}
	rec.Progress.Earned += towerPoints(s.Wave, c.Cleared)
	var preset []byte
	replace := s.Mode == "floors" && c.Cleared > 0 && s.Wave == rec.Floors.Next
	if replace {
		rec.Floors.Next = s.Wave + c.Cleared
		preset, e = sanitizeTowerPreset(c.FloorBuild, rec.Floors.Next-1)
		if e != nil {
			return e
		}
		if len(preset) > 0 {
			var p towerPreset
			if e = json.Unmarshal(preset, &p); e != nil {
				return e
			}
			rec.Floors.Cards = len(p.Cards)
		} else {
			rec.Floors.Cards = 0
		}
	}
	if e = endlessStore(tx, s.Owner, s.Char, rec); e != nil {
		return e
	}
	if _, e = tx.Exec("UPDATE endless_progress SET earned=?,reached=?,best=? WHERE account_id=? AND char_id=?", rec.Progress.Earned, rec.Progress.Reached, rec.Progress.Best, s.Owner, s.Char); e != nil {
		return e
	}
	var p any
	if len(preset) > 0 {
		p = preset
	}
	score := int64(0)
	if s.Mode == "tower" {
		score = c.Score
	}
	if _, e = tx.Exec("INSERT INTO endless_local_meta(account_id,char_id,best_score,floor_preset) VALUES(?,?,?,?) ON DUPLICATE KEY UPDATE best_score=GREATEST(best_score,VALUES(best_score)),floor_preset=IF(?,VALUES(floor_preset),floor_preset)", s.Owner, s.Char, score, p, replace); e != nil {
		return e
	}
	return nil
}
func towerSettleTx(tx *sql.Tx, s towerRun) (string, error) {
	if s.State == "saved" {
		return s.Result, nil
	}
	status := "empty"
	if c := s.Stream.Claim; c != nil && s.Stream.Ticks > 0 && towerClaimOK(s, *c) && (c.Score > 0 || c.Cleared > 0) {
		if e := queueTowerVerification(tx, s); e != nil {
			return "", e
		}
		status = "pending"
	}
	_, e := tx.Exec("UPDATE endless_local_runs SET state='saved',result=?,snapshot='{}',preset=NULL,stream='{}',updated_at=UTC_TIMESTAMP(3) WHERE id=?", status, s.ID)
	return status, e
}
func towerFinish(ctx context.Context, db *sql.DB, owner, id, lease uint64, m towerMessage) (string, error) {
	tx, e := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if e != nil {
		return "", e
	}
	defer tx.Rollback()
	var rev uint64
	if e = tx.QueryRow("SELECT rev FROM account_saves WHERE account_id=? FOR UPDATE", owner).Scan(&rev); e != nil {
		return "", e
	}
	s, e := towerByID(tx, id, owner)
	if e != nil {
		return "", e
	}
	if s.State == "saved" {
		return s.Result, tx.Commit()
	}
	if s.State != "open" || s.Lease != lease {
		return "", endlessRule("gone")
	}
	if m.Claim != nil && towerClaimOK(s, *m.Claim) {
		s.Stream.Claim = m.Claim
	}
	status, e := towerSettleTx(tx, s)
	if e != nil {
		return "", e
	}
	return status, tx.Commit()
}
func towerTrim(st towerStream, cut int) towerStream {
	st.Ticks = cut
	runs := []int{}
	left := cut
	for i := 0; i+2 < len(st.Runs) && left > 0; i += 3 {
		n := min(left, st.Runs[i+2])
		runs = append(runs, st.Runs[i], st.Runs[i+1], n)
		left -= n
	}
	st.Runs = runs
	st.Checks = st.Checks[:min(len(st.Checks), cut/30)]
	i := 0
	for ; i+1 < len(st.Picks) && st.Picks[i] <= cut; i += 2 {
	}
	st.Picks = st.Picks[:i]
	return st
}
func towerSuspend(ctx context.Context, db *sql.DB, owner, id, lease uint64, m towerMessage) error {
	tx, e := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if e != nil {
		return e
	}
	defer tx.Rollback()
	s, e := towerByID(tx, id, owner)
	if e != nil {
		return e
	}
	if s.Lease != lease || s.State != "open" || s.Resumed || s.Mode != "tower" {
		return endlessRule("gone")
	}
	if m.Cut < 0 || m.Cut > s.Stream.Ticks+1 {
		return endlessRule("bad")
	}
	if m.Claim != nil && towerClaimOK(s, *m.Claim) {
		s.Stream.Claim = m.Claim
	}
	s.Stream = towerTrim(s.Stream, min(m.Cut, s.Stream.Ticks))
	raw, e := json.Marshal(s.Stream)
	if e != nil {
		return e
	}
	if _, e = tx.Exec("UPDATE endless_local_runs SET state='suspended',stream=?,updated_at=UTC_TIMESTAMP(3) WHERE id=?", raw, id); e != nil {
		return e
	}
	return tx.Commit()
}
func towerResume(ctx context.Context, db *sql.DB, owner uint64, m towerMessage) (towerRun, error) {
	tx, e := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if e != nil {
		return towerRun{}, e
	}
	defer tx.Rollback()
	s, e := towerByID(tx, m.Run, owner)
	if e != nil {
		return s, e
	}
	if s.State == "saved" {
		return s, tx.Commit()
	}
	since := time.Since(time.UnixMilli(s.UpdatedMS))
	if s.State == "suspended" {
		if !m.Restore || s.Resumed || since > 7*24*time.Hour {
			return s, endlessRule("gone")
		}
		s.Resumed = true
	} else {
		if since > 11*time.Minute || m.Restore && !s.Resumed {
			return s, endlessRule("gone")
		}
	}
	s.Lease++
	s.State = "open"
	if _, e = tx.Exec("UPDATE endless_local_runs SET state='open',resumed=?,lease=?,updated_at=UTC_TIMESTAMP(3) WHERE id=?", s.Resumed, s.Lease, s.ID); e != nil {
		return s, e
	}
	return s, tx.Commit()
}
func towerReadMeta(ctx context.Context, tx *sql.Tx, owner uint64, char string, rec *endlessRecord) error {
	var score int64
	e := tx.QueryRowContext(ctx, "SELECT best_score FROM endless_local_meta WHERE account_id=? AND char_id=?", owner, char).Scan(&score)
	if e != nil && !errors.Is(e, sql.ErrNoRows) {
		return e
	}
	rec.BestScore = max(rec.BestScore, score)
	s, e := readTowerRun(tx.QueryRow("SELECT "+towerCols+" FROM endless_local_runs WHERE account_id=? AND char_id=? AND state='suspended' AND updated_at>=UTC_TIMESTAMP()-INTERVAL 7 DAY ORDER BY id DESC LIMIT 1", owner, char))
	if errors.Is(e, sql.ErrNoRows) {
		return nil
	}
	if e != nil {
		return e
	}
	wave, score := s.Wave, int64(0)
	if s.Stream.Claim != nil {
		wave, score = s.Stream.Claim.Wave, s.Stream.Claim.Score
	}
	rec.Suspended = map[string]any{"run": s.ID, "wave": wave, "score": score, "saved": s.UpdatedMS}
	return nil
}
