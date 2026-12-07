package main

import (
 "crypto/sha256"
 "database/sql"
 "encoding/hex"
 "encoding/json"
 "errors"
 "net/http"
 "fmt"
 "unicode/utf8"
 "github.com/go-sql-driver/mysql"
 "strings"
 "golang.org/x/crypto/bcrypt"
)

type accountRequest struct {
 Name string `json:"name"`
 Password string `json:"password"`
 Doc map[string]json.RawMessage `json:"doc"`
 Guest string `json:"guest"`
 Patch map[string]json.RawMessage `json:"patch"`
 Rev uint64 `json:"rev"`
 Run string `json:"run"`
 Bound []string `json:"bound"`
 Answers []string `json:"answers"`
 Declined bool `json:"declined"`
}
func reply(w http.ResponseWriter,status int,v any) {
 w.Header().Set("Content-Type","application/json")
 w.Header().Set("Cache-Control","no-store")
 w.WriteHeader(status)
 json.NewEncoder(w).Encode(v)
}
func failure(w http.ResponseWriter,status int,code string){reply(w,status,map[string]string{"error":code})}
func decode(w http.ResponseWriter,r *http.Request,a *accountRequest) bool {
 if json.NewDecoder(http.MaxBytesReader(w,r.Body,4<<20)).Decode(a)!=nil {failure(w,400,"invalid");return false};return true
}
func accountRoutes(mux *http.ServeMux,db *sql.DB) {
 auth:=func(r *http.Request)(uint64,error){
  var id uint64
  token:=sha256.Sum256([]byte(r.Header.Get("x-session")))
  err:=db.QueryRowContext(r.Context(),"SELECT account_id FROM sessions WHERE token_hash=? AND expires_at>UTC_TIMESTAMP()",token[:]).Scan(&id)
  return id,err
 }
 registerRecoveryRoutes(mux,db,auth)
 type characterName struct { Char string `json:"char"`; ID string `json:"id"`; Name string `json:"name"` }
 type nameRequest struct { characterName; Guest string `json:"guest"`; Chars []characterName `json:"chars"` }
 nameHandler:=func(guest,batch bool) http.HandlerFunc {return func(w http.ResponseWriter,r *http.Request){
  var a nameRequest
  if json.NewDecoder(http.MaxBytesReader(w,r.Body,65536)).Decode(&a)!=nil {failure(w,400,"bad");return}
  var owner string
  if guest {if len(a.Guest)<32||len(a.Guest)>64 {failure(w,400,"bad");return};if _,err:=hex.DecodeString(a.Guest);err!=nil {failure(w,400,"bad");return};owner="g:"+a.Guest} else {id,err:=auth(r);if err!=nil {failure(w,401,"unauthorized");return};owner=fmt.Sprintf("a:%d",id)}
  chars:=a.Chars;if !batch {chars=[]characterName{a.characterName}}
  if len(chars)>100 {failure(w,400,"bad");return}
  tx,err:=db.BeginTx(r.Context(),nil);if err!=nil {failure(w,500,"internal");return};defer tx.Rollback()
  for _,c:=range chars {
   if c.Char=="" {c.Char=c.ID};c.Name=strings.TrimSpace(c.Name)
   if c.Char==""||len(c.Char)>128||c.Name==""||utf8.RuneCountInString(c.Name)>64 {failure(w,400,"bad");return}
   if _,err=tx.Exec("DELETE FROM character_names WHERE owner_key=? AND char_id=?",owner,c.Char);err!=nil {failure(w,500,"internal");return}
   if _,err=tx.Exec("INSERT INTO character_names(name,owner_key,char_id) VALUES(?,?,?)",c.Name,owner,c.Char);err!=nil {if me,ok:=err.(*mysql.MySQLError);ok&&me.Number==1062 {failure(w,409,"nameTaken")}else{failure(w,500,"internal")};return}
  }
  if tx.Commit()!=nil {failure(w,500,"internal");return};reply(w,200,map[string]bool{"ok":true})
 }}
 mux.HandleFunc("POST /api/name",nameHandler(false,false))
 mux.HandleFunc("POST /api/guest-name",nameHandler(true,false))
 mux.HandleFunc("POST /api/guest-names",nameHandler(true,true))
 mux.HandleFunc("POST /api/register",func(w http.ResponseWriter,r *http.Request){
  var a accountRequest;if !decode(w,r,&a){return}
  a.Name=strings.TrimSpace(a.Name)
  if len(a.Name)<3||len(a.Name)>64||len(a.Password)<8||len(a.Password)>72 {failure(w,400,"invalid");return}
  state,answerHash,err:=configuredRecovery(a.Answers,a.Declined)
  if errors.Is(err,errRecoveryBad){failure(w,400,"bad");return}
  if err!=nil {failure(w,500,"internal");return}
  hash,err:=bcrypt.GenerateFromPassword([]byte(a.Password),bcrypt.DefaultCost);if err!=nil {failure(w,500,"internal");return}
  if a.Doc==nil {a.Doc=map[string]json.RawMessage{}}
  chars,err:=prepareGuestImport(a.Doc,a.Guest);if err!=nil {failure(w,400,"invalid");return}
  doc,err:=json.Marshal(a.Doc);if err!=nil||len(doc)>tradeMaxSave {failure(w,400,"invalid");return}
  tx,err:=db.BeginTx(r.Context(),nil);if err!=nil {failure(w,500,"internal");return};defer tx.Rollback()
  res,err:=tx.Exec("INSERT INTO accounts(name,password_hash) VALUES(?,?)",a.Name,string(hash));if err!=nil {failure(w,409,"taken");return}
  id,err:=res.LastInsertId();if err!=nil {failure(w,500,"internal");return}
  if err=registerGuestNames(r.Context(),tx,id,a.Guest,chars);err!=nil {
   if errors.Is(err,errGuestNameTaken) {failure(w,409,"nameTaken")}else{failure(w,500,"internal")};return
  }
  if _,err=tx.Exec("INSERT INTO account_saves(account_id,doc) VALUES(?,?)",id,doc);err!=nil {failure(w,500,"internal");return}
  if state!="" {
   if _,err=tx.ExecContext(r.Context(),"INSERT INTO account_recovery(account_id,state,answer_hash) VALUES(?,?,?)",id,state,answerHash);err!=nil {failure(w,500,"internal");return}
  }
  result,err:=stageAccountSession(r.Context(),tx,uint64(id),a.Name)
  if err!=nil||tx.Commit()!=nil {failure(w,500,"internal");return}
  reply(w,200,result)
 })
 mux.HandleFunc("POST /api/login",func(w http.ResponseWriter,r *http.Request){
  var a accountRequest;if !decode(w,r,&a){return}
  var id uint64;var name,hash string
  err:=db.QueryRowContext(r.Context(),"SELECT id,name,password_hash FROM accounts WHERE name=?",strings.TrimSpace(a.Name)).Scan(&id,&name,&hash)
  if err!=nil||bcrypt.CompareHashAndPassword([]byte(hash),[]byte(a.Password))!=nil {failure(w,401,"wrong");return}
  state,err:=publicPolicy(r.Context(),db,id)
  if err!=nil {failure(w,503,"unavailable");return}
  if state.Banned {publicWriteBan(w,state);return}
  if state.Maintenance {failure(w,503,"maintenance");return}

  tx,err:=db.BeginTx(r.Context(),nil);if err!=nil {failure(w,500,"internal");return};defer tx.Rollback()
  // A password reset must not be followed by issuing a session from a
  // concurrently authenticated, already-replaced password.
  var currentHash string
  if err=tx.QueryRowContext(r.Context(),"SELECT password_hash FROM accounts WHERE id=? FOR UPDATE",id).Scan(&currentHash);err!=nil {failure(w,500,"internal");return}
  if currentHash!=hash {failure(w,401,"wrong");return}
  result,err:=stageAccountSession(r.Context(),tx,id,name)
  if err!=nil||tx.Commit()!=nil {failure(w,500,"internal");return}
  reply(w,200,result)
 })
 mux.HandleFunc("POST /api/enter",func(w http.ResponseWriter,r *http.Request){if _,err:=auth(r);err!=nil {failure(w,401,"unauthorized");return};reply(w,200,map[string]bool{"ok":true})})
 mux.HandleFunc("POST /api/logout",func(w http.ResponseWriter,r *http.Request){h:=sha256.Sum256([]byte(r.Header.Get("x-session")));if _,err:=db.ExecContext(r.Context(),"DELETE FROM sessions WHERE token_hash=?",h[:]);err!=nil {failure(w,500,"internal");return};reply(w,200,map[string]bool{"ok":true})})
 mux.HandleFunc("GET /api/trade-view",func(w http.ResponseWriter,r *http.Request){
  id,err:=auth(r);if err!=nil{failure(w,401,"unauthorized");return}
  _,_,view,err:=tradeReadSave(r.Context(),db,id)
  if err!=nil{failure(w,503,"unavailable");return}
  w.Header().Set("Cache-Control","no-store")
  reply(w,200,view)
 })
 mux.HandleFunc("GET /api/save",func(w http.ResponseWriter,r *http.Request){
  id,err:=auth(r);if err!=nil {failure(w,401,"unauthorized");return}
  var name string
  if db.QueryRowContext(r.Context(),"SELECT name FROM accounts WHERE id=?",id).Scan(&name)!=nil {failure(w,500,"internal");return}
  rev,doc,view,err:=tradeReadSave(r.Context(),db,id,true)
  if err!=nil {logTradeFailure("read save",err);failure(w,500,"internal");return}
  state,err:=accountRecoveryState(r.Context(),db,id)
  if err!=nil {failure(w,500,"internal");return}
  reply(w,200,map[string]any{"rev":rev,"doc":doc,"name":name,"px":1,"pending":[]any{},"trade":view,"recovery":state})
 })
 mux.HandleFunc("PUT /api/save",func(w http.ResponseWriter,r *http.Request){
  id,err:=auth(r);if err!=nil {failure(w,401,"unauthorized");return}
  var a accountRequest;if !decode(w,r,&a){return}
  tx,err:=db.BeginTx(r.Context(),nil);if err!=nil {failure(w,500,"internal");return};defer tx.Rollback()
  var rev uint64;var raw []byte
  if tx.QueryRow("SELECT rev,doc FROM account_saves WHERE account_id=? FOR UPDATE",id).Scan(&rev,&raw)!=nil {failure(w,500,"internal");return}
  if rev!=a.Rev {reply(w,409,map[string]any{"error":"conflict","rev":rev,"doc":json.RawMessage(raw)});return}
  doc:=a.Doc
  if doc==nil&&a.Patch!=nil {if json.Unmarshal(raw,&doc)!=nil||doc==nil {failure(w,500,"internal");return};for k,v:=range a.Patch {if string(v)=="null" {delete(doc,k)} else {doc[k]=v}}}
  if doc==nil {failure(w,400,"invalid");return}
  prev,e:=parseTradeSave(raw);if e!=nil {failure(w,400,"invalid");return}
  storyChanged,e:=storyValidateTransitions(prev.doc,doc,a.Run,storyAuthorizePromotion(r.Context(),tx,id,a.Run))
  if e!=nil {if errors.Is(e,errTradeMissing){failure(w,400,"invalid")}else{logTradeFailure("story promotion",e);failure(w,500,"internal")};return}
  save,e:=decodeTradeSave(doc);if e!=nil {failure(w,400,"invalid");return}
  if len(a.Bound)>512 {failure(w,400,"invalid");return}
  filtered,e:=tradeReconcileSave(tx,id,prev,&save,a.Bound)
  if e!=nil {if errors.Is(e,errTradeMissing){failure(w,400,"invalid")}else{logTradeFailure("save",e);failure(w,500,"internal")};return}
  filtered=filtered||storyChanged
  if filtered {raw,e=save.encode()}else{raw,e=json.Marshal(doc)}
  if e!=nil||len(raw)>tradeMaxSave {failure(w,400,"invalid");return}
  view,e:=loadTradeLedger(tx,id);if e!=nil{failure(w,500,"internal");return}
  if _,err=tx.Exec("UPDATE account_saves SET rev=rev+1,doc=? WHERE account_id=?",raw,id);err!=nil {failure(w,500,"internal");return}
  if tx.Commit()!=nil {failure(w,500,"internal");return}
  result:=map[string]any{"rev":rev+1,"px":1,"trade":tradePublic(save,view)}
  if filtered {result["doc"]=json.RawMessage(raw)}
  reply(w,200,result)
 })
}
