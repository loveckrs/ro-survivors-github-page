package main

import (
 "crypto/rand"
 "crypto/sha256"
 "database/sql"
 "encoding/hex"
 "encoding/json"
 "net/http"
 "fmt"
 "unicode/utf8"
 "github.com/go-sql-driver/mysql"
 "strings"
 "time"
 "golang.org/x/crypto/bcrypt"
)

type accountRequest struct {
 Name string `json:"name"`
 Password string `json:"password"`
 Doc map[string]json.RawMessage `json:"doc"`
 Patch map[string]json.RawMessage `json:"patch"`
 Rev uint64 `json:"rev"`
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
 issue:=func(w http.ResponseWriter,r *http.Request,id uint64,name string){
  var raw [32]byte
  if _,err:=rand.Read(raw[:]);err!=nil {failure(w,500,"internal");return}
  token:=hex.EncodeToString(raw[:]); hash:=sha256.Sum256([]byte(token))
  var rev uint64;var doc []byte
  if err:=db.QueryRowContext(r.Context(),"SELECT rev,doc FROM account_saves WHERE account_id=?",id).Scan(&rev,&doc);err!=nil {failure(w,500,"internal");return}
  if _,err:=db.ExecContext(r.Context(),"INSERT INTO sessions(token_hash,account_id,expires_at) VALUES(?,?,?)",hash[:],id,time.Now().UTC().Add(30*24*time.Hour));err!=nil {failure(w,500,"internal");return}
  reply(w,200,map[string]any{"id":id,"name":name,"token":token,"rev":rev,"doc":json.RawMessage(doc),"recovery":"declined"})
 }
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
  hash,err:=bcrypt.GenerateFromPassword([]byte(a.Password),bcrypt.DefaultCost);if err!=nil {failure(w,500,"internal");return}
  if a.Doc==nil {a.Doc=map[string]json.RawMessage{}}
  doc,err:=json.Marshal(a.Doc);if err!=nil {failure(w,400,"invalid");return}
  tx,err:=db.BeginTx(r.Context(),nil);if err!=nil {failure(w,500,"internal");return};defer tx.Rollback()
  res,err:=tx.Exec("INSERT INTO accounts(name,password_hash) VALUES(?,?)",a.Name,string(hash));if err!=nil {failure(w,409,"taken");return}
  id,err:=res.LastInsertId();if err!=nil {failure(w,500,"internal");return}
  if _,err=tx.Exec("INSERT INTO account_saves(account_id,doc) VALUES(?,?)",id,doc);err!=nil {failure(w,500,"internal");return}
  if tx.Commit()!=nil {failure(w,500,"internal");return};issue(w,r,uint64(id),a.Name)
 })
 mux.HandleFunc("POST /api/login",func(w http.ResponseWriter,r *http.Request){
  var a accountRequest;if !decode(w,r,&a){return}
  var id uint64;var name,hash string
  err:=db.QueryRowContext(r.Context(),"SELECT id,name,password_hash FROM accounts WHERE name=?",strings.TrimSpace(a.Name)).Scan(&id,&name,&hash)
  if err!=nil||bcrypt.CompareHashAndPassword([]byte(hash),[]byte(a.Password))!=nil {failure(w,401,"wrong");return};issue(w,r,id,name)
 })
 mux.HandleFunc("POST /api/enter",func(w http.ResponseWriter,r *http.Request){if _,err:=auth(r);err!=nil {failure(w,401,"unauthorized");return};reply(w,200,map[string]bool{"ok":true})})
 mux.HandleFunc("POST /api/logout",func(w http.ResponseWriter,r *http.Request){h:=sha256.Sum256([]byte(r.Header.Get("x-session")));if _,err:=db.ExecContext(r.Context(),"DELETE FROM sessions WHERE token_hash=?",h[:]);err!=nil {failure(w,500,"internal");return};reply(w,200,map[string]bool{"ok":true})})
 mux.HandleFunc("GET /api/save",func(w http.ResponseWriter,r *http.Request){
  id,err:=auth(r);if err!=nil {failure(w,401,"unauthorized");return}
  var rev uint64;var doc []byte;var name string
  if db.QueryRowContext(r.Context(),"SELECT s.rev,s.doc,a.name FROM account_saves s JOIN accounts a ON a.id=s.account_id WHERE a.id=?",id).Scan(&rev,&doc,&name)!=nil {failure(w,500,"internal");return}
  reply(w,200,map[string]any{"rev":rev,"doc":json.RawMessage(doc),"name":name,"px":1,"pending":[]any{}})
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
  raw,err=json.Marshal(doc);if err!=nil||len(raw)>4<<20 {failure(w,400,"invalid");return}
  if _,err=tx.Exec("UPDATE account_saves SET rev=rev+1,doc=? WHERE account_id=?",raw,id);err!=nil {failure(w,500,"internal");return}
  if tx.Commit()!=nil {failure(w,500,"internal");return};reply(w,200,map[string]any{"rev":rev+1,"px":1})
 })
}
