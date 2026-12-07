package main

import (
 "crypto/sha256"
 "database/sql"
 "encoding/json"
 "errors"
 "net/http"
 "strings"
 "log"
 "time"
)

func gameRoutes(mux *http.ServeMux, db *sql.DB,runs *runHub) {
 type request struct {
  Char string `json:"char"`
  Slot json.RawMessage `json:"slot"`
  Data json.RawMessage `json:"data"`
  Name *string `json:"name"`
  Stage string `json:"stage"`
  Key string `json:"key"`
  Skip bool `json:"skip"`
  MailID int64 `json:"id"`
  Speed float64 `json:"speed"`
  Mult float64 `json:"mult"`
  Easy bool `json:"easy"`
  T3 uint8 `json:"t3"`
  SL bool `json:"sl"`
  Inc bool `json:"inc"`
  Op string `json:"op"`
  Party string `json:"party"`
 }
 type handler func(http.ResponseWriter,*http.Request,uint64,request)
 bind:=func(pattern string, h handler){
  mux.HandleFunc(pattern,func(w http.ResponseWriter,r *http.Request){
   var id uint64
   hash:=sha256.Sum256([]byte(r.Header.Get("x-session")))
   if db.QueryRowContext(r.Context(),"SELECT account_id FROM sessions WHERE token_hash=? AND expires_at>UTC_TIMESTAMP()",hash[:]).Scan(&id)!=nil {failure(w,401,"unauthorized");return}
   var a request
   if r.Method=="POST" && json.NewDecoder(http.MaxBytesReader(w,r.Body,65536)).Decode(&a)!=nil {failure(w,400,"bad");return}
   h(w,r,id,a)
  })
 }
 ok:=func(w http.ResponseWriter){reply(w,200,map[string]bool{"ok":true})}
 for _,p:=range []string{"crash","visit"} {mux.HandleFunc("POST /api/"+p,func(w http.ResponseWriter,r *http.Request){
  var payload map[string]json.RawMessage
  if json.NewDecoder(http.MaxBytesReader(w,r.Body,65536)).Decode(&payload)!=nil||payload==nil{failure(w,400,"bad");return}
  if e:=recordLocalMetric(r.Context(),db,p);e!=nil{failure(w,500,"internal");return};ok(w)
 })}
 bind("POST /api/env",func(w http.ResponseWriter,r *http.Request,id uint64,a request){if e:=recordLocalMetric(r.Context(),db,"env");e!=nil{failure(w,500,"internal");return};ok(w)})
 bind("GET /api/mail",func(w http.ResponseWriter,r *http.Request,id uint64,a request){
  v,e:=readMail(r.Context(),db,id);if e!=nil{failure(w,500,"internal");return};reply(w,200,v)
 })
 bind("POST /api/mail/read",func(w http.ResponseWriter,r *http.Request,id uint64,a request){
  if e:=mailReadAll(r.Context(),db,id);e!=nil{failure(w,500,"internal");return};ok(w)
 })
 bind("POST /api/mail/delete",func(w http.ResponseWriter,r *http.Request,id uint64,a request){
  if a.MailID<1{failure(w,400,"bad");return}
  v,e:=mailDelete(r.Context(),db,id,a.MailID);if errors.Is(e,errTradeMissing){failure(w,404,"missing");return};if e!=nil{failure(w,500,"internal");return};reply(w,200,v)
 })
 bind("GET /api/presets",func(w http.ResponseWriter,r *http.Request,id uint64,a request){
  char:=r.URL.Query().Get("char")
  if !validOpKey(char) {failure(w,400,"bad");return}
  rows,err:=db.QueryContext(r.Context(),"SELECT slot_id,data,label FROM character_presets WHERE account_id=? AND char_id=? ORDER BY slot_id",id,char)
  if err!=nil {failure(w,500,"internal");return};defer rows.Close()
  out:=make([]presetRow,0,3)
  for rows.Next() {
   var slot string;var data []byte;var label sql.NullString
   if rows.Scan(&slot,&data,&label)!=nil {failure(w,500,"internal");return}
   var name *string
   if label.Valid {name=&label.String}
   if row,ok:=presetRowFromSave(slot,data,name);ok {out=append(out,row)}
  }
  if rows.Err()!=nil {failure(w,500,"internal");return}
  reply(w,200,map[string]any{"presets":out})
 })
 bind("POST /api/presets/save",func(w http.ResponseWriter,r *http.Request,id uint64,a request){
  slot,okSlot:=presetSlot(a.Slot);if !validOpKey(a.Char)||!okSlot {failure(w,400,"bad");return}
  if len(a.Data)>4096 {failure(w,400,"tooBig");return}
  var err error
  if presetIsClear(a.Data) {
   _,err=db.ExecContext(r.Context(),"DELETE FROM character_presets WHERE account_id=? AND char_id=? AND slot_id=?",id,a.Char,slot)
  } else {
   if !presetV1(a.Data) {failure(w,400,"bad");return}
   stored,e:=json.Marshal(presetData{At:time.Now().UnixMilli(),Data:a.Data})
   if e!=nil {failure(w,400,"bad");return}
   _,err=db.ExecContext(r.Context(),"INSERT INTO character_presets(account_id,char_id,slot_id,data) VALUES(?,?,?,?) ON DUPLICATE KEY UPDATE data=VALUES(data)",id,a.Char,slot,stored)
  }
  if err!=nil {failure(w,500,"internal");return};ok(w)
 })
 bind("POST /api/presets/rename",func(w http.ResponseWriter,r *http.Request,id uint64,a request){
  slot,okSlot:=presetSlot(a.Slot);if !validOpKey(a.Char)||!okSlot {failure(w,400,"bad");return}
  if a.Name!=nil {n:=strings.TrimSpace(*a.Name);if len([]rune(n))>64 {failure(w,400,"bad");return};if n=="" {a.Name=nil}else{a.Name=&n}}
  res,err:=db.ExecContext(r.Context(),"UPDATE character_presets SET label=? WHERE account_id=? AND char_id=? AND slot_id=?",a.Name,id,a.Char,slot)
  if err!=nil {failure(w,500,"internal");return};n,_:=res.RowsAffected()
  if n==0 {var exists int;if db.QueryRowContext(r.Context(),"SELECT COUNT(*) FROM character_presets WHERE account_id=? AND char_id=? AND slot_id=?",id,a.Char,slot).Scan(&exists)!=nil||exists==0 {failure(w,404,"missing");return}}
  reply(w,200,map[string]any{"name":a.Name})
 })
 bind("POST /api/presets/forget",func(w http.ResponseWriter,r *http.Request,id uint64,a request){
  if !validOpKey(a.Char) {failure(w,400,"bad");return}
  if _,err:=db.ExecContext(r.Context(),"DELETE FROM character_presets WHERE account_id=? AND char_id=?",id,a.Char);err!=nil {failure(w,500,"internal");return};ok(w)
 })
 bind("POST /api/run",func(w http.ResponseWriter,r *http.Request,id uint64,a request){
  if a.Skip {storySkip(w,r,db,id,a.Char,a.Stage);return}
  if a.Key==""||len(a.Key)>128||strings.HasPrefix(a.Key,"skip-")||a.Stage==""||len(a.Stage)>128||len(a.Char)>128 {failure(w,400,"bad");return}
  if a.Party!="" {
   if (!a.SL&&a.Stage!=arenaStage)||!validOpKey(a.Party) {failure(w,403,"unauthorized");return}
   plan,ok:=runs.groupDropPlan(a.Party,id)
   if !ok {failure(w,403,"unauthorized");return}
   if plan.stage!=""&&plan.stage!=a.Stage {failure(w,409,"closed");return}
  }
  _,err:=db.ExecContext(r.Context(),"INSERT INTO game_runs(account_id,run_key,stage,char_id) VALUES(?,?,?,?) ON DUPLICATE KEY UPDATE run_key=VALUES(run_key)",id,a.Key,a.Stage,a.Char);if err!=nil {log.Printf("[RUN] account=%d stage=%q error=%v",id,a.Stage,err);failure(w,500,"internal");return}
  speed:=a.Speed;if a.Party!=""{speed=1}
  if err=registerOpRun(r.Context(),db,id,a.Key,a.Stage,a.Party,speed);err!=nil {log.Printf("[RUN] register op run: %v",err);failure(w,500,"internal");return}
  log.Printf("[RUN] account=%d stage=%q sl=%t accepted",id,a.Stage,a.SL)
  response:=map[string]any{"run":a.Key}
  if a.Stage==arenaStage&&a.Party!="" {
   if a.SL||a.Char==""||a.Char=="dev"||!runs.registerGroupArena(a.Party,id,a.Key) {failure(w,409,"closed");return}
  }
  if a.SL&&a.Party!="" {
   cfg,cap,enabled,err:=groupRegisterDrops(r.Context(),db,runs,id,a.Party,a.Key,a.Stage)
   if errors.Is(err,errTradeMissing){failure(w,409,"closed");return}
   if err!=nil {log.Printf("[RUN] group drop registration: %v",err);failure(w,500,"internal");return}
   if enabled {response["seed"],response["cap"]=cfg.Seed,cap}
  }
  if stage,ok:=soloDropData.Stages[a.Stage];ok&&a.SL&&a.Party=="" {
   settings:=soloSettings(a.Mult,a.Speed,a.Easy,a.Inc)
   if stage.Tier>=3 && !settings.Easy {settings.ChallengeMask=a.T3&15}
   cfg,err:=soloRegister(r.Context(),db,id,a.Key,a.Stage,settings)
   if errors.Is(err,errTradeMissing){failure(w,409,"closed");return}
   if err!=nil {log.Printf("[RUN] solo drop registration: %v",err);failure(w,500,"internal");return}
   response["seed"],response["cap"]=cfg.Seed,soloMakeCap(stage)
   if a.Stage==rareStage {
    if cfg.IncenseUsed {
     response["used"],response["inc"]=1,0
     if cfg.IncenseLeft>0 {response["inc"]=1}
     response["rev"],response["doc"]=cfg.IncenseRev,cfg.IncenseDoc
    } else if a.Inc {response["inc"]=0}
   }
  }
  if runs.durableEnabled&&a.Party!="" {
   if err:=partyBindDurable(r.Context(),db,id,a.Party,a.Key,a.Char,a.Stage);err!=nil {
    if errors.Is(err,errTradeMissing)||errors.Is(err,sql.ErrNoRows){failure(w,409,"closed");return}
    log.Printf("party durable registration: %v",err);failure(w,500,"internal");return
   }
  }
  reply(w,200,response)
 })
}
