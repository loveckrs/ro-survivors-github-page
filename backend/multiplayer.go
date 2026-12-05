package main
import (
 "crypto/sha256"
 "database/sql"
 "encoding/json"
 "net/http"
 "sync"
 "strings"
 "time"
 "github.com/gorilla/websocket"
)
type lobbyPeer struct {
 conn *websocket.Conn
 id uint64
 name string
 profile any
 send chan any
 state map[string]any
}
func multiplayerRoutes(mux *http.ServeMux,db *sql.DB) {
 var mu sync.Mutex
 rooms:=map[string]map[*lobbyPeer]bool{}
 up:=websocket.Upgrader{HandshakeTimeout:5*time.Second}
 mux.HandleFunc("GET /ws",func(w http.ResponseWriter,r *http.Request){
  c,err:=up.Upgrade(w,r,nil);if err!=nil{return};defer c.Close()
  c.SetReadLimit(16384);c.SetReadDeadline(time.Now().Add(10*time.Second))
  var hello struct {T string `json:"t"`;Token string `json:"token"`; Name string `json:"name"`;Look json.RawMessage `json:"look"`; X float64 `json:"x"`; Y float64 `json:"y"`; F float64 `json:"f"`}
  if c.ReadJSON(&hello)!=nil||hello.T!="hello"||hello.Token=="" {return}
  h:=sha256.Sum256([]byte(hello.Token))
  p:=&lobbyPeer{conn:c,send:make(chan any,64)}
  if db.QueryRowContext(r.Context(),"SELECT a.id,a.name FROM sessions s JOIN accounts a ON a.id=s.account_id WHERE s.token_hash=? AND s.expires_at>UTC_TIMESTAMP()",h[:]).Scan(&p.id,&p.name)!=nil{return}
  var character string
  if db.QueryRowContext(r.Context(),"SELECT name FROM character_names WHERE owner_key=CONCAT('a:',?) AND name=?",p.id,hello.Name).Scan(&character)==nil {p.name=character}
  room:=r.URL.Query().Get("l");if len(room)>32{return};if room==""{room="1"}
  if hello.X < -100000 || hello.X > 100000 || hello.Y < -100000 || hello.Y > 100000 || hello.F < -100000 || hello.F > 100000 {return}
  p.state=map[string]any{"id":p.id,"name":p.name,"x":hello.X,"y":hello.Y,"f":hello.F,"look":hello.Look}
  enqueue:=func(q *lobbyPeer,v any){select{case q.send<-v:default:q.conn.Close()}}
  mu.Lock()
  if rooms[room]==nil{rooms[room]=map[*lobbyPeer]bool{}}
  players:=[]any{}
  for q:=range rooms[room]{if q.id==p.id{mu.Unlock();return};players=append(players,q.state)}
  enqueue(p,map[string]any{"t":"welcome","id":p.id,"players":players,"channel":room})
  for q:=range rooms[room]{enqueue(q,map[string]any{"t":"join","p":p.state})}
  rooms[room][p]=true
  mu.Unlock()
  defer func(){mu.Lock();defer mu.Unlock();delete(rooms[room],p);for q:=range rooms[room]{enqueue(q,map[string]any{"t":"leave","id":p.id})};if len(rooms[room])==0{delete(rooms,room)};close(p.send)}()
  go func(){ticker:=time.NewTicker(20*time.Second);defer ticker.Stop();defer c.Close();for{select{case v,ok:=<-p.send:if !ok{return};c.SetWriteDeadline(time.Now().Add(5*time.Second));if c.WriteJSON(v)!=nil{return};case <-ticker.C:if c.WriteControl(websocket.PingMessage,nil,time.Now().Add(5*time.Second))!=nil{return}}}}()
  c.SetReadDeadline(time.Now().Add(60*time.Second));c.SetPongHandler(func(string)error{return c.SetReadDeadline(time.Now().Add(60*time.Second))})
  for {
   var m map[string]any;if c.ReadJSON(&m)!=nil{return}
   t,_:=m["t"].(string)
   mu.Lock()
   var target *lobbyPeer
   for q:=range rooms[room] {if q!=p {if id,ok:=m["id"].(float64);ok&&id==float64(q.id){target=q};if name,ok:=m["to"].(string);ok&&strings.EqualFold(name,q.name){target=q}}}
   switch t {
   case "profile":p.profile=m["p"];mu.Unlock();continue
   case "inspect":if target!=nil&&target.profile!=nil {enqueue(p,map[string]any{"t":"profile","id":target.id,"p":target.profile,"name":target.name,"look":target.state["look"]})};mu.Unlock();continue
   case "whisper":
    msg,ok:=m["text"].(string);if target==nil {enqueue(p,map[string]any{"t":"whisperErr","name":m["to"]})}else if ok&&len(msg)>0&&len(msg)<=500 {enqueue(target,map[string]any{"t":"whisper","id":p.id,"name":p.name,"text":msg,"out":false});enqueue(p,map[string]any{"t":"whisper","id":target.id,"name":target.name,"text":msg,"out":true})};mu.Unlock();continue
   case "emote":for q:=range rooms[room]{enqueue(q,map[string]any{"t":"emote","id":p.id,"e":m["e"]})};mu.Unlock();continue
   }
   if t!="move"&&t!="look"&&t!="chat"{mu.Unlock();continue}
   next:=map[string]any{};for k,v:=range p.state{next[k]=v}
   out:=map[string]any{"t":t,"id":p.id,"name":p.name}
   switch t {
   case "move":for _,k:=range []string{"x","y","f"}{if v,ok:=m[k].(float64);ok&&v>=-100000&&v<=100000{next[k]=v;out[k]=v}}
   case "look":next["look"]=m["look"];out["look"]=m["look"]
   case "chat":s,ok:=m["text"].(string);ch,chOK:=m["ch"].(string);if !ok||len(s)>500||!chOK||ch==""||len(ch)>32||ch=="party"||ch=="system"||ch=="announce"||ch=="whisper"{mu.Unlock();continue};out["text"]=s;out["ch"]=ch
   }
   p.state=next
   if t=="move" {out=map[string]any{"t":"moves","m":[][]any{{p.id,next["x"],next["y"],next["f"]}}}}
   for q:=range rooms[room]{if t=="move"&&q==p{continue};enqueue(q,out)}
   mu.Unlock()
  }
 })
}
