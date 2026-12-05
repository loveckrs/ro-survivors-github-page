package main

import (
 "context"
 "crypto/rand"
 "crypto/sha256"
 "database/sql"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "io"
 "net/http"
 "sort"
 "strconv"
 "time"
)

type opRequest struct {
 Op string `json:"op"`
 Char string `json:"char"`
 MailID int64 `json:"id"`
 UIDs []string `json:"uids"`
 Cards [][]int `json:"cards"`
 Key string `json:"key"`
 GS int `json:"gs"`
 GK string `json:"gk"`
 RK json.RawMessage `json:"rk"`
 Picks map[string]string `json:"picks"`
 Kills json.RawMessage `json:"kills"`
 Secs float64 `json:"secs"`
 Disc float64 `json:"disc"`
 DR json.RawMessage `json:"dr"`
 PT json.RawMessage `json:"pt"`
 MH float64 `json:"mh"`
 SK json.RawMessage `json:"sk"`
}
type opMember struct {
 ID uint64
 Name string
 Index int
 Done bool
 Claimed bool
 Picks map[string]string
}
type opDrop struct {
 Kind string `json:"kind"`
 Ref int `json:"ref"`
 Quality int `json:"quality"`
 Need bool `json:"need"`
}
type opRoll struct {
 Win int `json:"win"`
 R [][]any `json:"r"`
}
type opGroupResult struct { Results []*opRoll `json:"results"` }
type opGrant struct {
 Gear []map[string]any `json:"gear"`
 Cards []int `json:"cards"`
 Eggs []int `json:"eggs"`
 normalProgress *normalProgressClaim
 Materials map[int]int64 `json:"materials,omitempty"`
 Balls []int `json:"balls,omitempty"`
 Jewels map[string]int64 `json:"jewels,omitempty"`
 Bound bool `json:"-"`
}
func emptyGrant() opGrant {return opGrant{Gear:[]map[string]any{},Cards:[]int{},Eggs:[]int{}}}
func validOpKey(s string) bool {return len(s)>0&&len(s)<=128}
func opFail(w http.ResponseWriter,code string,status int){failure(w,status,code)}
func opSchema(db *sql.DB) error {
 schemas:=[]string{
  "CREATE TABLE IF NOT EXISTS op_runs (account_id BIGINT UNSIGNED NOT NULL,run_key VARCHAR(128) NOT NULL,stage VARCHAR(128) NOT NULL,group_key VARCHAR(128) NULL,started_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,last_tick TIMESTAMP NULL,progress JSON NULL,finished TINYINT(1) NOT NULL DEFAULT 0,PRIMARY KEY(account_id,run_key),INDEX(group_key),FOREIGN KEY(account_id) REFERENCES accounts(id) ON DELETE CASCADE) ENGINE=InnoDB",
  "CREATE TABLE IF NOT EXISTS op_groups (group_key VARCHAR(128) PRIMARY KEY,created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,deadline DATETIME NOT NULL,result JSON NULL) ENGINE=InnoDB",
  "CREATE TABLE IF NOT EXISTS op_group_members (group_key VARCHAR(128) NOT NULL,account_id BIGINT UNSIGNED NOT NULL,member_index INT NOT NULL,member_name VARCHAR(128) NOT NULL,done TINYINT(1) NOT NULL DEFAULT 0,claimed TINYINT(1) NOT NULL DEFAULT 0,picks JSON NOT NULL,PRIMARY KEY(group_key,account_id),UNIQUE KEY(group_key,member_index),FOREIGN KEY(group_key) REFERENCES op_groups(group_key) ON DELETE CASCADE,FOREIGN KEY(account_id) REFERENCES accounts(id) ON DELETE CASCADE) ENGINE=InnoDB",
  "CREATE TABLE IF NOT EXISTS op_claims (account_id BIGINT UNSIGNED NOT NULL,run_key VARCHAR(128) NOT NULL,granted JSON NOT NULL,PRIMARY KEY(account_id,run_key),FOREIGN KEY(account_id) REFERENCES accounts(id) ON DELETE CASCADE) ENGINE=InnoDB",
  rareRollTable, groupReceiptTable, groupBallotTable, soloDropDDL, groupDropRunTable, groupDropBallotTable, soloFestivalIncenseDDL, groupFestivalClaimTable, groupDropMemberTable,
 }
 tables:=[]string{"op_runs","op_groups","op_group_members","op_claims","op_rare_rolls","op_group_receipts","op_group_ballots","op_solo_drop_runs","op_group_drop_runs","op_group_drop_items","op_solo_festival_incense","op_group_festival_claims","op_group_drop_members"}
 for i,stmt:=range schemas {
  var count int
  if err:=db.QueryRow("SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE() AND table_name=?",tables[i]).Scan(&count);err!=nil{return err}
  if count!=0{continue}
  if _,err:=db.Exec(stmt);err!=nil{return fmt.Errorf("建立副本資料表 %s 失敗: %w",tables[i],err)}
 }
 return nil
}
// /api/run only registers a group run after validating membership of the room.
func registerOpRun(ctx context.Context,db *sql.DB,id uint64,key,stage,group string,speeds ...float64) error {
 tx,err:=db.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 _,err=tx.ExecContext(ctx,"INSERT INTO op_runs(account_id,run_key,stage,group_key) VALUES(?,?,?,?) ON DUPLICATE KEY UPDATE run_key=run_key",id,key,stage,nullableGroup(group))
 if err!=nil{return err}
 if stage==rareStage {
  speed:=1.0;if len(speeds)>0{speed=speeds[0]}
  _,err=tx.ExecContext(ctx,"INSERT IGNORE INTO op_rare_rolls(account_id,run_key,after_seconds) SELECT account_id,run_key,? FROM op_runs WHERE account_id=? AND run_key=? AND stage=?",rareWaitSeconds(speed),id,key,rareStage)
  if err!=nil{return err}
 }
 return tx.Commit()
}
func nullableGroup(g string) any {if g==""{return nil};return g}
func opRoutes(mux *http.ServeMux,db *sql.DB,runs *runHub){
 mux.HandleFunc("POST /api/rare",func(w http.ResponseWriter,r *http.Request){rareRoute(w,r,db)})
 mux.HandleFunc("POST /api/op",func(w http.ResponseWriter,r *http.Request){
  var id uint64
  token:=sha256.Sum256([]byte(r.Header.Get("x-session")))
  if err:=db.QueryRowContext(r.Context(),"SELECT account_id FROM sessions WHERE token_hash=? AND expires_at>UTC_TIMESTAMP()",token[:]).Scan(&id);err!=nil {opFail(w,"unauthorized",401);return}
  var envelope struct{Op string `json:"op"`}
  raw,readErr:=io.ReadAll(http.MaxBytesReader(w,r.Body,128<<10))
  if readErr!=nil||json.Unmarshal(raw,&envelope)!=nil||envelope.Op=="" {opFail(w,"bad",400);return}
  if economyOp(w,r,db,id,envelope.Op,raw){return}
  var req opRequest
  if json.Unmarshal(raw,&req)!=nil {opFail(w,"bad",400);return}
  switch req.Op {
  case "mail":mailClaim(w,r,db,id,req.MailID)
  case "towerReset":endlessResetUpgrades(w,r,db,id,req.Char)
  case "sell":
   out,err:=tradeSell(r.Context(),db,id,req.UIDs,req.Cards);if errors.Is(err,errTradeMissing){opFail(w,"missing",400);return};if err!=nil{logTradeFailure("merchant",err);opFail(w,"internal",500);return};reply(w,200,out)
  case "runstate":if req.GK!="" {opGroupResume(w,r,db,runs,id,req)} else {opRunState(w,r,db,id,req)}
  case "tick":opTick(w,r,db,id,req)
  case "loot":if req.GS==1 {opGroupFestivalLoot(w,r,db,runs,id,req)} else {opSoloLoot(w,r,db,id,req)}
  case "gloot":opGroupLoot(w,r,db,runs,id,req)
  case "gview":opGroupView(w,r,db,id,req.GK)
  case "gpick":opGroupPick(w,r,db,id,req)
  case "gclaim":opGroupClaim(w,r,db,id,req.GK)
  default:
   opFail(w,"notImplemented",501)
  }
 })
}
func opRunState(w http.ResponseWriter,r *http.Request,db *sql.DB,id uint64,a opRequest){
 if !validOpKey(a.Key){opFail(w,"bad",400);return}
 var done bool
 err:=db.QueryRowContext(r.Context(),"SELECT finished FROM op_runs WHERE account_id=? AND run_key=?",id,a.Key).Scan(&done)
 if errors.Is(err,sql.ErrNoRows){opFail(w,"missing",404);return}
 if err!=nil{opFail(w,"internal",500);return}
 state:="open";if done {state="ended"}
 reply(w,200,map[string]any{"s":state})
}
func opTick(w http.ResponseWriter,r *http.Request,db *sql.DB,id uint64,a opRequest){
 var v struct {Key string `json:"key"`; Kills json.RawMessage `json:"kills"`; Secs float64 `json:"secs"`; Disc float64 `json:"disc"`; DR json.RawMessage `json:"dr"`; MH float64 `json:"mh"`; SK json.RawMessage `json:"sk"`}
 if json.Unmarshal(a.RK,&v)!=nil||!validOpKey(v.Key)||v.Secs<0||v.Secs>86400||v.Disc<0||v.Disc>100000{opFail(w,"bad",400);return}
 progress,_:=json.Marshal(v)
 res,err:=db.ExecContext(r.Context(),"UPDATE op_runs SET last_tick=UTC_TIMESTAMP(),progress=? WHERE account_id=? AND run_key=? AND finished=0",progress,id,v.Key)
 if err!=nil{opFail(w,"internal",500);return}
 n,_:=res.RowsAffected();if n==0{opFail(w,"missing",404);return}
 reply(w,200,map[string]bool{"ok":true})
}
func opStats(a opRequest) json.RawMessage {
 v,_:=json.Marshal(map[string]any{"kills":a.Kills,"secs":a.Secs,"disc":a.Disc,"dr":a.DR,"pt":a.PT,"mh":a.MH,"sk":a.SK})
 return v
}
func opValidStats(a opRequest) bool {return validOpKey(a.Key)&&a.Secs>=0&&a.Secs<=86400&&a.Disc>=0&&a.Disc<=100000&&len(a.Kills)<32768&&len(a.DR)<65536&&len(a.SK)<4096}
func opRandomUID() (string,error) {
 b:=make([]byte,12);if _,err:=rand.Read(b);err!=nil{return "",err};return hex.EncodeToString(b),nil
}
var opBasicPool=[]int{2302,2402,2502,2102,2201}
func opRewardItem(key string,index int) int {
 sum:=sha256.Sum256([]byte(fmt.Sprintf("%s:%d",key,index)))
 return opBasicPool[int(sum[0])%len(opBasicPool)]
}
func opOneGear(key string,index int) (opGrant,error) {
 g:=emptyGrant();uid,err:=opRandomUID();if err!=nil{return g,err}
 // Equipment IDs are selected from the verified low-tier armor pool in the bundled game data.
 g.Gear=append(g.Gear,map[string]any{"uid":tradePrefix+uid,"itemId":opRewardItem(key,index),"quality":0,"cards":[]any{}})
 return g,nil
}
func opApplyGrant(tx *sql.Tx,id uint64,g opGrant)(uint64,json.RawMessage,error){
 var rev uint64;var raw []byte
 if err:=tx.QueryRow("SELECT rev,doc FROM account_saves WHERE account_id=? FOR UPDATE",id).Scan(&rev,&raw);err!=nil{return 0,nil,err}
 var doc map[string]json.RawMessage
 if err:=json.Unmarshal(raw,&doc);err!=nil{return 0,nil,err}
 var stash map[string]any
 var encoded string
 if b:=doc["account.v1"];len(b)>0 {if err:=json.Unmarshal(b,&encoded);err!=nil{return 0,nil,err};if err:=json.Unmarshal([]byte(encoded),&stash);err!=nil{return 0,nil,err}}
 if stash==nil{stash=map[string]any{"inventory":[]any{},"cards":map[string]any{},"kafra":0,"materials":map[string]any{},"unlocks":[]any{}}}
 inventory,_:=stash["inventory"].([]any)
 if inventory==nil{inventory=[]any{}}
 for _,piece:=range g.Gear{inventory=append(inventory,piece)}
 stash["inventory"]=inventory
 cards,ok:=stash["cards"].(map[string]any);if !ok{cards=map[string]any{}}
 for _,card:=range g.Cards{key:=strconv.Itoa(card);n,_:=cards[key].(float64);cards[key]=n+1}
 stash["cards"]=cards
 if len(g.Materials)>0 {
  delta:=make(map[string]int64,len(g.Materials))
  for id,q:=range g.Materials {if id<1{return 0,nil,errTradeMissing};delta[strconv.Itoa(id)]=q}
  if err:=opMergeGrantedCounts(stash,"materials",delta);err!=nil{return 0,nil,err}
 }
 if len(g.Jewels)>0 {
  for key:=range g.Jewels {if _,ok:=economyParseJewel(key);!ok{return 0,nil,errTradeMissing}}
  if err:=opMergeGrantedCounts(stash,"jewels",g.Jewels);err!=nil{return 0,nil,err}
 }
 b,err:=json.Marshal(stash);if err!=nil{return 0,nil,err}
 doc["account.v1"],err=json.Marshal(string(b));if err!=nil{return 0,nil,err}
 if err:=rewardApplyEggs(doc,g.Eggs,time.Now());err!=nil{return 0,nil,err}
 if g.normalProgress!=nil {if err:=g.normalProgress.apply(doc);err!=nil{return 0,nil,err}}
 raw,err=json.Marshal(doc);if err!=nil||len(raw)>4<<20{return 0,nil,fmt.Errorf("save too large")}
 if _,err=tx.Exec("UPDATE account_saves SET rev=rev+1,doc=? WHERE account_id=?",raw,id);err!=nil{return 0,nil,err}
 return rev+1,raw,nil
}
func opMergeGrantedCounts(stash map[string]any,key string,delta map[string]int64) error {
 counts:=map[string]int64{}
 if v:=stash[key];v!=nil {
  raw,err:=json.Marshal(v)
  if err!=nil||json.Unmarshal(raw,&counts)!=nil||counts==nil{return errTradeMissing}
 }
 for k,n:=range delta {
  if !validTradeAmount(counts[k])||n<1||!validTradeAmount(n)||!validTradeAmount(counts[k]+n){return errTradeMissing}
  counts[k]+=n
 }
 stash[key]=counts
 return nil
}
func opAnnotateFestivalBalls(g *opGrant) {
 g.Balls=nil
 for index,item:=range []int{25761,25764,25759} {
  for j:=int64(0);j<min(g.Materials[item],32);j++ {g.Balls=append(g.Balls,index)}
 }
}
func opClaim(tx *sql.Tx,id uint64,key string,g opGrant,group *string)(uint64,json.RawMessage,opGrant,error){
 var previous []byte
 err:=tx.QueryRow("SELECT granted FROM op_claims WHERE account_id=? AND run_key=? FOR UPDATE",id,key).Scan(&previous)
 if err==nil{
  var result opGrant
  if e:=json.Unmarshal(previous,&result);e!=nil{return 0,nil,g,e}
  var rev uint64;var doc []byte
  e:=tx.QueryRow("SELECT rev,doc FROM account_saves WHERE account_id=?",id).Scan(&rev,&doc)
  return rev,doc,result,e
 }
 if !errors.Is(err,sql.ErrNoRows){return 0,nil,g,err}
 if len(g.Eggs)>0 {
  owned,e:=rewardOwnedPets(tx,id,true);if e!=nil{return 0,nil,g,e}
  g.Eggs=rewardFilterOwnedEggs(g.Eggs,owned)
 }
 opAnnotateFestivalBalls(&g)
 b,_:=json.Marshal(g)
 if _,err=tx.Exec("INSERT INTO op_claims(account_id,run_key,granted) VALUES(?,?,?)",id,key,b);err!=nil{return 0,nil,g,err}
 rev,doc,err:=opApplyGrant(tx,id,g)
 if err==nil {err=recordTradeGrant(tx,id,g,group)}
 return rev,doc,g,err
}
func opSoloLoot(w http.ResponseWriter,r *http.Request,db *sql.DB,id uint64,a opRequest){
 if !opValidStats(a){opFail(w,"bad",400);return}
 tx,err:=db.BeginTx(r.Context(),nil);if err!=nil{opFail(w,"internal",500);return};defer tx.Rollback()
 var stage string;var group sql.NullString;var done bool;var elapsed int
 err=tx.QueryRow("SELECT stage,group_key,finished,TIMESTAMPDIFF(SECOND,started_at,CURRENT_TIMESTAMP()) FROM op_runs WHERE account_id=? AND run_key=? FOR UPDATE",id,a.Key).Scan(&stage,&group,&done,&elapsed)
 if err!=nil{opFail(w,"missing",404);return}
 if group.Valid||stage==arenaStage {opFail(w,"bad",400);return}
 g:=emptyGrant()
 if !done {
  var normalProgress *normalProgressClaim
  a,normalProgress,err=normalVerifiedSettlement(tx,id,a)
  if errors.Is(err,normalReplayBusy){opFail(w,"verificationBusy",429);return}
  if err!=nil{opFail(w,"internal",500);return}
  var seeded bool
  g,seeded,err=soloMaybeGrant(tx,id,stage,elapsed,a)
  if errors.Is(err,errTradeMissing){opFail(w,"bad",400);return}
  if err!=nil{opFail(w,"internal",500);return}
  g.normalProgress=normalProgress
  // Preserve settlement for pre-upgrade sessions and unsupported modes.
  if !seeded&&a.Secs>=10&&elapsed>=10 {g,err=opOneGear(a.Key,0);if err!=nil{opFail(w,"internal",500);return};g.Bound=true}
  if _,err=tx.Exec("UPDATE op_runs SET finished=1,progress=? WHERE account_id=? AND run_key=?",opStats(a),id,a.Key);err!=nil{opFail(w,"internal",500);return}
 }
 rev,doc,granted,err:=opClaim(tx,id,a.Key,g,nil);if err!=nil{opFail(w,"internal",500);return}
 if err=tx.Commit();err!=nil{opFail(w,"internal",500);return}
 view:=tradeViewAfterGrant(r.Context(),db,id,rev)
 reply(w,200,map[string]any{"rev":rev,"doc":json.RawMessage(doc),"granted":granted,"trade":view,"again":done})
}
func opGroupLoot(w http.ResponseWriter,r *http.Request,db *sql.DB,runs *runHub,id uint64,a opRequest){
 if !opValidStats(a){opFail(w,"bad",400);return}
 var gk string
 err:=db.QueryRowContext(r.Context(),"SELECT COALESCE(group_key,'') FROM op_runs WHERE account_id=? AND run_key=?",id,a.Key).Scan(&gk)
 if err!=nil||gk==""{opFail(w,"missing",404);return}
 if err=opEnsureGroup(r.Context(),db,runs,gk);err!=nil{opFail(w,"missing",404);return}
 tx,err:=db.BeginTx(r.Context(),nil);if err!=nil{opFail(w,"internal",500);return};defer tx.Rollback()
 members,_,result,err:=opReadGroup(tx,gk,id)
 if err!=nil{opFail(w,"missing",404);return}
 if err=groupRecordProgress(tx,r.Context(),gk,id,a,members,result);err!=nil {
  if errors.Is(err,errTradeMissing){opFail(w,"missing",404);return}
  opFail(w,"internal",500);return
 }
 if err=tx.Commit();err!=nil{opFail(w,"internal",500);return}
 opGroupView(w,r,db,id,gk)
}
func opEnsureGroup(ctx context.Context,db *sql.DB,runs *runHub,gk string) error {
 var exists int
 err:=db.QueryRowContext(ctx,"SELECT 1 FROM op_groups WHERE group_key=?",gk).Scan(&exists)
 if err==nil{return nil};if !errors.Is(err,sql.ErrNoRows){return err}
 members:=runs.members(gk)
 if len(members)==0{return fmt.Errorf("group not active")}
 tx,err:=db.BeginTx(ctx,nil);if err!=nil{return err};defer tx.Rollback()
 if _,err=tx.Exec("INSERT IGNORE INTO op_groups(group_key,deadline) VALUES(?,DATE_ADD(UTC_TIMESTAMP(), INTERVAL 60 SECOND))",gk);err!=nil{return err}
 ids:=make([]uint64,0,len(members));for id:=range members {ids=append(ids,id)}
 sort.Slice(ids,func(i,j int)bool{return ids[i]<ids[j]})
 for idx,id:=range ids{
  var name string
  if err=tx.QueryRow("SELECT name FROM accounts WHERE id=?",id).Scan(&name);err!=nil{return err}
  if _,err=tx.Exec("INSERT IGNORE INTO op_group_members(group_key,account_id,member_index,member_name,picks) VALUES(?,?,?,?,?)",gk,id,idx,name,"{}");err!=nil{return err}
 }
 return tx.Commit()
}
func opReadGroup(tx *sql.Tx,gk string,viewer uint64)([]opMember,time.Time,json.RawMessage,error){
 var deadline time.Time;var result []byte
 err:=tx.QueryRow("SELECT deadline,result FROM op_groups WHERE group_key=? FOR UPDATE",gk).Scan(&deadline,&result);if err!=nil{return nil,deadline,nil,err}
 rows,err:=tx.Query("SELECT account_id,member_index,member_name,done,claimed,picks FROM op_group_members WHERE group_key=? ORDER BY member_index",gk)
 if err!=nil{return nil,deadline,nil,err}
 var members []opMember
 for rows.Next(){var m opMember;var picks []byte
  if err=rows.Scan(&m.ID,&m.Index,&m.Name,&m.Done,&m.Claimed,&picks);err!=nil{break}
  if err=json.Unmarshal(picks,&m.Picks);err!=nil{break};members=append(members,m)
 }
 if err==nil{err=rows.Err()};rows.Close()
 if err!=nil{return nil,deadline,nil,err}
 authorized:=false;for _,m:=range members{if m.ID==viewer{authorized=true}}
 if !authorized{return nil,deadline,nil,sql.ErrNoRows}
 return members,deadline,result,nil
}
func opResolve(gk string,members []opMember,dropCount int) []*opRoll {
 result:=make([]*opRoll,dropCount)
 for i:=0;i<dropCount;i++{
  best,rank,roll:=-1,0,-1
  rr:=make([][]any,0,len(members))
  for _,m:=range members {
   choice:=m.Picks[strconv.Itoa(i)];if choice==""{choice="pass"}
   priority:=0;if choice=="greed"{priority=1}else if choice=="need"{priority=2}
   hash:=sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%d",gk,i,m.ID)))
   number:=int(hash[0])%100+1
   rr=append(rr,[]any{m.Index,choice,number})
   if m.Done&&(priority>rank||(priority==rank&&priority>0&&number>roll)){best=m.Index;rank=priority;roll=number}
  }
  result[i]=&opRoll{Win:best,R:rr}
 }
 return result
}
func opGroupView(w http.ResponseWriter,r *http.Request,db *sql.DB,id uint64,gk string){
 if !validOpKey(gk){opFail(w,"bad",400);return}
 tx,err:=db.BeginTx(r.Context(),nil);if err!=nil{opFail(w,"internal",500);return};defer tx.Rollback()
 members,deadline,rawResult,err:=opReadGroup(tx,gk,id)
 if err!=nil{opFail(w,"missing",404);return}
 ready:=len(rawResult)>0
 if !ready {
  if ready,deadline,err=groupBallot(tx,gk,deadline,members);err!=nil{opFail(w,"internal",500);return}
 }
 expired:=!time.Now().UTC().Before(deadline)
 drops:=[]opDrop{}
 var items []groupDropItem
 if ready {
  legacyResult:=-1
  if len(rawResult)>0 {
   var resolved []*opRoll
   if err=json.Unmarshal(rawResult,&resolved);err!=nil{opFail(w,"internal",500);return}
   legacyResult=len(resolved)
  }
  items,err=groupFrozenDrops(tx,gk,legacyResult)
  if err!=nil{opFail(w,"internal",500);return}
  drops=groupDropViews(items)
 }
 if ready&&len(rawResult)==0&&(expired||groupAllPicked(members,len(drops))){
  rolls:=groupResolveRewardItems(gk,members,items)
  rawResult,err=json.Marshal(rolls);if err!=nil{opFail(w,"internal",500);return}
  if _,err=tx.Exec("UPDATE op_groups SET result=? WHERE group_key=? AND result IS NULL",rawResult,gk);err!=nil{opFail(w,"internal",500);return}
 }
 if err=tx.Commit();err!=nil{opFail(w,"internal",500);return}
 people:=make([]map[string]any,0,len(members));picks:=make([]map[string]string,len(members))
 myNeeds:=2
 for _,m:=range members{
  people=append(people,map[string]any{"idx":m.Index,"name":m.Name,"me":m.ID==id,"done":m.Done})
  picks[m.Index]=m.Picks
  if m.ID==id{for _,choice:=range m.Picks{if choice=="need"{myNeeds--}}}
 }
 if myNeeds<0{myNeeds=0}
 var result any
 if len(rawResult)>0{json.Unmarshal(rawResult,&result)}
 left:=deadline.Sub(time.Now().UTC()).Milliseconds();if left<0||len(rawResult)>0{left=0}
 reply(w,200,map[string]any{"view":map[string]any{"members":people,"picks":picks,"drops":drops,"needsLeft":myNeeds,"ready":ready,"left":left,"result":result}})
}
func opGroupPick(w http.ResponseWriter,r *http.Request,db *sql.DB,id uint64,a opRequest){
 if !validOpKey(a.GK)||len(a.Picks)==0||len(a.Picks)>128{opFail(w,"bad",400);return}
 tx,err:=db.BeginTx(r.Context(),nil);if err!=nil{opFail(w,"internal",500);return};defer tx.Rollback()
 members,deadline,result,err:=opReadGroup(tx,a.GK,id)
 if err!=nil{opFail(w,"missing",404);return}
 if len(result)>0{opFail(w,"closed",409);return}
 ready,closes,err:=groupBallot(tx,a.GK,deadline,members)
 if err!=nil{opFail(w,"internal",500);return}
 if !ready{opFail(w,"wait",425);return}
 if !time.Now().UTC().Before(closes){opFail(w,"closed",409);return}
 current:=map[string]string{}
 ownDone:=false
 for _,m:=range members{
  if m.ID==id{ownDone=m.Done;if m.Picks!=nil{current=m.Picks};break}
 }
 if !ownDone{opFail(w,"wait",425);return}
 items,err:=groupFrozenDrops(tx,a.GK,-1);if err!=nil{opFail(w,"internal",500);return}
 drops:=groupDropViews(items)
 for k,v:=range a.Picks{
  idx,err:=strconv.Atoi(k)
  if err!=nil||idx<0||idx>=len(drops)||k!=strconv.Itoa(idx)||(v!="need"&&v!="greed"&&v!="pass"){opFail(w,"bad",400);return}
  if (v=="need"&&!drops[idx].Need)||(current[k]!=""&&current[k]!=v){opFail(w,"bad",400);return}
  current[k]=v
 }
 needCount:=0;for _,v:=range current{if v=="need"{needCount++}}
 if needCount>2{opFail(w,"bad",400);return}
 b,_:=json.Marshal(current)
 if _,err=tx.Exec("UPDATE op_group_members SET picks=? WHERE group_key=? AND account_id=?",b,a.GK,id);err!=nil{opFail(w,"internal",500);return}
 if err=tx.Commit();err!=nil{opFail(w,"internal",500);return}
 opGroupView(w,r,db,id,a.GK)
}
func opGroupClaim(w http.ResponseWriter,r *http.Request,db *sql.DB,id uint64,gk string){
 if !validOpKey(gk){opFail(w,"bad",400);return}
 tx,err:=db.BeginTx(r.Context(),nil);if err!=nil{opFail(w,"internal",500);return};defer tx.Rollback()
 members,_,rawResult,err:=opReadGroup(tx,gk,id)
 if err!=nil{opFail(w,"missing",404);return}
 if len(rawResult)==0{opFail(w,"wait",425);return}
 var rolls []*opRoll
 if json.Unmarshal(rawResult,&rolls)!=nil{opFail(w,"internal",500);return}
 var own opMember
 for _,m:=range members{if m.ID==id{own=m;break}}
 if own.ID==0{opFail(w,"unauthorized",403);return}
 runKey,again,err:=groupReceipt(tx,gk,own)
 if err!=nil{opFail(w,"missing",404);return}
 var rev uint64
 var doc json.RawMessage
 var grant opGrant
 if again {
  rev,doc,grant,err=readClaimedGroup(tx,id,runKey)
 }else{
  items,e:=groupFrozenDrops(tx,gk,len(rolls));if e!=nil{opFail(w,"internal",500);return}
  g,e:=groupWonGrant(items,rolls,own.Index,gk);if e!=nil{opFail(w,"internal",500);return}
  rev,doc,grant,err=opClaim(tx,id,runKey,g,&gk)
  if err==nil{_,err=tx.Exec("INSERT INTO op_group_receipts(group_key,account_id,run_key) VALUES(?,?,?)",gk,id,runKey)}
  if err==nil{_,err=tx.Exec("UPDATE op_group_members SET claimed=1 WHERE group_key=? AND account_id=?",gk,id)}
 }
 if err!=nil{opFail(w,"internal",500);return}
 if err=tx.Commit();err!=nil{opFail(w,"internal",500);return}
 view:=tradeViewAfterGrant(r.Context(),db,id,rev)
 reply(w,200,map[string]any{"rev":rev,"doc":json.RawMessage(doc),"granted":grant,"trade":view,"again":again,"view":map[string]any{"result":rolls}})
}
