package main
import (
 "crypto/sha256"
 "database/sql"
 "encoding/json"
 "log"
 "net/http"
 "sync"
 "time"
 "github.com/gorilla/websocket"
)
type runPeer struct {id uint64; name string; look json.RawMessage; c *websocket.Conn; send chan any}
type runRoom struct {key string; host uint64; allowed map[uint64]bool; peers map[uint64]*runPeer; expires time.Time; dropPlan groupDropPlan; dropProof groupDropWitness; arena arenaGroupWitness}
type runHub struct {mu sync.Mutex; db *sql.DB; rooms map[string]*runRoom}
func newRunHub(db *sql.DB)*runHub{return &runHub{db:db,rooms:map[string]*runRoom{}}}
func(h *runHub)members(key string)map[uint64]bool{
 h.mu.Lock();defer h.mu.Unlock()
 result:=map[uint64]bool{}
 if room:=h.rooms[key];room!=nil {for id,allowed:=range room.allowed {if allowed {result[id]=true}}}
 return result
}
func(h *runHub)groupDropPlan(key string,id uint64)(groupDropPlan,bool){
 h.mu.Lock();defer h.mu.Unlock()
 r:=h.rooms[key]
 if r==nil||!r.allowed[id]||len(r.peers)==0&&time.Now().After(r.expires){return groupDropPlan{},false}
 return r.dropPlan,true
}
func(h *runHub)create(key string,host uint64,ids map[uint64]bool,trips ...map[string]any)bool{
 h.mu.Lock();defer h.mu.Unlock()
 for k,r:=range h.rooms {if len(r.peers)==0&&time.Now().After(r.expires){delete(h.rooms,k)}}
 if len(h.rooms)>=256{return false}
 var plan groupDropPlan
 if len(trips)>0{plan=makeGroupDropPlan(trips[0])}
 h.rooms[key]=&runRoom{key:key,host:host,allowed:ids,peers:map[uint64]*runPeer{},expires:time.Now().Add(5*time.Minute),dropPlan:plan};return true
}
func runSend(p *runPeer,v any){select{case p.send<-v:default:p.c.Close()}}
func runMate(p *runPeer)map[string]any{return map[string]any{"mid":p.id,"name":p.name,"look":p.look}}
func(h *runHub)serve(w http.ResponseWriter,r *http.Request){
 up:=websocket.Upgrader{HandshakeTimeout:5*time.Second};c,e:=up.Upgrade(w,r,nil);if e!=nil{return};defer c.Close()
 c.SetReadLimit(512*1024);c.SetReadDeadline(time.Now().Add(10*time.Second))
 var a struct{T,Token,Name string;Look json.RawMessage;Run bool}
 if c.ReadJSON(&a)!=nil||a.T!="hello"||!a.Run||a.Token==""||len(a.Look)==0{return}
 p:=&runPeer{c:c,send:make(chan any,128),look:a.Look}
 hash:=sha256.Sum256([]byte(a.Token))
 if h.db.QueryRowContext(r.Context(),"SELECT a.id,a.name FROM sessions s JOIN accounts a ON a.id=s.account_id WHERE s.token_hash=? AND s.expires_at>UTC_TIMESTAMP()",hash[:]).Scan(&p.id,&p.name)!=nil{return}
 var name string;if h.db.QueryRowContext(r.Context(),"SELECT name FROM character_names WHERE owner_key=CONCAT('a:',?) AND name=?",p.id,a.Name).Scan(&name)==nil{p.name=name}
 h.mu.Lock();var room *runRoom
 for _,v:=range h.rooms {if v.allowed[p.id]&&(len(v.peers)>0||time.Now().Before(v.expires))&&(room==nil||v.expires.After(room.expires)){room=v}}
 if room==nil||room.peers[p.id]!=nil{h.mu.Unlock();return}
 mates:=[]any{};for _,q:=range room.peers{mates=append(mates,runMate(q))}
 runSend(p,map[string]any{"t":"runWelcome","me":p.id,"host":room.host,"mates":mates})
 for _,q:=range room.peers{runSend(q,map[string]any{"t":"runJoin","m":runMate(p)})};room.peers[p.id]=p;h.mu.Unlock()
 defer func(){h.mu.Lock();defer h.mu.Unlock();delete(room.peers,p.id);for _,q:=range room.peers{runSend(q,map[string]any{"t":"runLeave","mid":p.id})};if len(room.peers)==0{room.expires=time.Now().Add(time.Minute)}else if room.host==p.id{room.dropProof.newHost();room.arena.hostChanged();for id:=range room.peers{room.host=id;break};for _,q:=range room.peers{runSend(q,map[string]any{"t":"runHost","mid":room.host})}};close(p.send)}()
 go func(){defer c.Close();tick:=time.NewTicker(20*time.Second);defer tick.Stop();for{select{case v,ok:=<-p.send:if !ok{return};c.SetWriteDeadline(time.Now().Add(5*time.Second));if c.WriteJSON(v)!=nil{return};case <-tick.C:if c.WriteControl(websocket.PingMessage,nil,time.Now().Add(5*time.Second))!=nil{return}}}}()
 c.SetReadDeadline(time.Now().Add(60*time.Second));c.SetPongHandler(func(string)error{return c.SetReadDeadline(time.Now().Add(60*time.Second))})
 for{var m struct{T,Text string;D json.RawMessage};if c.ReadJSON(&m)!=nil{return};var arenaFinish *arenaGroupFinish;h.mu.Lock()
 if m.T=="run"{var d struct{K string;Secs *float64;Win *bool};if json.Unmarshal(m.D,&d)==nil{allowed:=false;switch d.K{case "me","skills","hits","take","help","rollPick","acts","inc":allowed=true;case "mobs","t3","cast","got","chest","bank","win","go","roll","rolled","over","bye":allowed=p.id==room.host};if allowed{
 if room.dropPlan.stage==arenaStage {
  now:=time.Now()
  if d.K=="me" {room.arena.playedAt(p.id,now)}
  if p.id==room.host {
   switch d.K{
   case "go":room.arena.goSince(now,d.Secs)
   case "mobs":room.arena.observe(now,m.D)
   case "over":if d.Win!=nil {arenaFinish=room.arena.finish(room.key,p.id,now,room.peers,*d.Win)}
   }
  }
 }
 if p.id==room.host&&room.dropPlan.stage!=""&&room.dropPlan.stage!=arenaStage{
  now:=time.Now()
  switch d.K{
  case "go":room.dropProof.goSince(now,d.Secs)
  case "mobs":room.dropProof.observe(now,m.D,len(room.peers))
  case "over":if d.Win!=nil{if e:=room.dropProof.finish(h.db,room.dropPlan,room.key,p.id,now);e!=nil{log.Printf("group drop witness: %v",e)}}
  }
 }
 if d.K=="win" {ids:=make([]uint64,0,len(room.peers));for id:=range room.peers{ids=append(ids,id)};awardFriendAffinity(h.db,room.key,ids)};for _,q:=range room.peers{if q!=p{runSend(q,map[string]any{"t":"run","from":p.id,"d":m.D})}}}}}else if m.T=="chat"&&len(m.Text)>0&&len(m.Text)<=500{for _,q:=range room.peers{runSend(q,map[string]any{"t":"chat","ch":"party","name":p.name,"text":m.Text})}}
 h.mu.Unlock();if arenaFinish!=nil {persistGroupArena(h.db,arenaFinish)}}
}
