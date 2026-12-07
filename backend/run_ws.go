package main
import (
 "context"
 "crypto/sha256"
 "database/sql"
 "encoding/json"
 "log"
 "net/http"
 "sync"
 "time"
 "github.com/gorilla/websocket"
)
type runPeer struct {id uint64; name,key string; look json.RawMessage; c *websocket.Conn; send chan any; writer []byte; checkpoint time.Time}
type runRoom struct {key string; host uint64; allowed map[uint64]bool; peers map[uint64]*runPeer; expires,endedAt time.Time; everJoined,durable,restored bool; dropPlan groupDropPlan; dropProof groupDropWitness; arena arenaGroupWitness}
type runHub struct {mu sync.Mutex; db *sql.DB; rooms map[string]*runRoom; onPresence func([]uint64); durableEnabled bool}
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
 var a struct{T,Token,Name,Party,Key,Char,RunKey,Resume string;Look json.RawMessage;Run bool}
 if c.ReadJSON(&a)!=nil||a.T!="hello"||!a.Run||a.Token==""||len(a.Look)==0{return}
 if len(a.Key)>64||len(a.Party)>128||len(a.Resume)>64{return}
 p:=&runPeer{c:c,send:make(chan any,128),look:a.Look,key:a.Key}
 hash:=sha256.Sum256([]byte(a.Token))
 if h.db.QueryRowContext(r.Context(),"SELECT a.id,a.name FROM sessions s JOIN accounts a ON a.id=s.account_id WHERE s.token_hash=? AND s.expires_at>UTC_TIMESTAMP()",hash[:]).Scan(&p.id,&p.name)!=nil{return}
 policy:=newPublicSocketPolicy(r.Context(),h.db,p.id)
 if _,ok:=policy.allowed(c);!ok{return}
 mailNotice,unsubscribeMail:=mailPushSubscribe(p.id)
 defer unsubscribeMail()
 var name string;if h.db.QueryRowContext(r.Context(),"SELECT name FROM character_names WHERE owner_key=CONCAT('a:',?) AND name=?",p.id,a.Name).Scan(&name)==nil{p.name=name}
 if h.durableEnabled&&a.Party!="" {
  h.mu.Lock();present:=h.rooms[a.Party]!=nil;h.mu.Unlock()
  if !present{_,_=h.restoreDurableParty(r.Context(),a.Party,p.id)}
 }
 h.mu.Lock();var room *runRoom
 now:=time.Now()
 eligible:=func(v *runRoom)bool{return v!=nil&&v.allowed[p.id]&&v.endedAt.IsZero()&&(len(v.peers)>0||now.Before(v.expires))}
 if a.Party!="" {
  if v:=h.rooms[a.Party];eligible(v){room=v}
 }else{
  // Old clients without a group key may only join an unambiguous room.
  for _,v:=range h.rooms{if eligible(v){if room!=nil{h.mu.Unlock();return};room=v}}
 }
 if room==nil{h.mu.Unlock();return}
 recoverWorld:=room.durable&&len(room.peers)==0&&(a.Resume!=""||room.restored)
 if room.durable {
  if a.Party!=room.key||a.Key==""{h.mu.Unlock();return}
  ctx,cancel:=context.WithTimeout(r.Context(),3*time.Second)
  p.writer,e=partyAcquireWriter(ctx,h.db,p.id,room.key,a.RunKey,a.Char,a.Key,a.Resume)
  cancel()
  if e!=nil{h.mu.Unlock();if e==errTradeMissing{c.WriteControl(websocket.CloseMessage,websocket.FormatCloseMessage(4409,"party writer unavailable"),time.Now().Add(time.Second))};return}
 }
 if old:=room.peers[p.id]; old!=nil{
  if !room.durable&&(p.key==""||p.key!=old.key){h.mu.Unlock();return}
  delete(room.peers,p.id)
  if room.durable&&p.key!=old.key{old.c.WriteControl(websocket.CloseMessage,websocket.FormatCloseMessage(4409,"party resumed elsewhere"),time.Now().Add(time.Second))}
  old.c.Close()
 }
 if room.everJoined&&len(room.peers)==0&&room.host!=p.id{
  room.host=p.id;room.dropProof.newHost();room.arena.hostChanged()
 }
 room.everJoined=true
 if recoverWorld{room.restored=true}
 mates:=[]any{};for _,q:=range room.peers{mates=append(mates,runMate(q))}
 runSend(p,map[string]any{"t":"runWelcome","me":p.id,"host":room.host,"mates":mates,"durable":room.durable,"recoverWorld":recoverWorld})
 for _,q:=range room.peers{runSend(q,map[string]any{"t":"runJoin","m":runMate(p)})};room.peers[p.id]=p
 presence:=runPresenceIDs(room)
 h.mu.Unlock()
 h.announcePresence(presence)
 defer func(){
  h.mu.Lock()
  if room.peers[p.id]!=p {close(p.send);h.mu.Unlock();return}
  delete(room.peers,p.id)
  for _,q:=range room.peers{runSend(q,map[string]any{"t":"runLeave","mid":p.id})}
  if len(room.peers)==0{if room.durable{room.expires=time.Now().Add(durablePartyTTL)}else{room.expires=time.Now().Add(groupReconnectGrace)}
  }else if room.host==p.id&&room.endedAt.IsZero(){room.dropProof.newHost();room.arena.hostChanged();for id:=range room.peers{room.host=id;break};for _,q:=range room.peers{runSend(q,map[string]any{"t":"runHost","mid":room.host})}}
  ids:=runPresenceIDs(room)
  close(p.send)
  h.mu.Unlock()
  h.announcePresence(ids)
 }()
 go func(){defer c.Close();tick:=time.NewTicker(20*time.Second);defer tick.Stop();policyTick:=time.NewTicker(3*time.Second);defer policyTick.Stop();for{select{case <-policyTick.C:if _,ok:=policy.allowed(c);!ok{return};case _,ok:=<-mailNotice:
 if !ok {mailNotice=nil;continue}
 if _,allowed:=policy.allowed(c);!allowed{return}
 c.SetWriteDeadline(time.Now().Add(5*time.Second));if c.WriteJSON(map[string]any{"t":"mail"})!=nil{return}
 case v,ok:=<-p.send:if !ok{return};c.SetWriteDeadline(time.Now().Add(5*time.Second));if c.WriteJSON(v)!=nil{return};case <-tick.C:if c.WriteControl(websocket.PingMessage,nil,time.Now().Add(5*time.Second))!=nil{return}}}}()
 c.SetReadDeadline(time.Now().Add(60*time.Second));c.SetPongHandler(func(string)error{return c.SetReadDeadline(time.Now().Add(60*time.Second))})
 for{var m struct{T,Text string;D json.RawMessage;Links any};if c.ReadJSON(&m)!=nil{return};state,allowed:=policy.allowed(c);if !allowed{return};var chatLinks []*lobbyChatLink
 if m.T=="chat"&&!state.Muted&&len(m.Text)>0&&len(m.Text)<=500 {
  chatLinks=lobbyChatResolve(r.Context(),h.db,p.id,lobbyChatRefs(m.Text,m.Links))
 }
 var arenaFinish *arenaGroupFinish;var presence []uint64;h.mu.Lock()
 if room.peers[p.id]!=p {h.mu.Unlock();return}
 if m.T=="checkpoint"{
  if len(p.writer)==0||!room.endedAt.IsZero()||time.Since(p.checkpoint)<4*time.Second||len(m.D)>durableSnapshotLimit{h.mu.Unlock();continue}
  p.checkpoint=time.Now()
  h.mu.Unlock()
  ctx,cancel:=context.WithTimeout(r.Context(),3*time.Second)
  e:=partyWriteCheckpoint(ctx,h.db,p.id,room.key,p.writer,m.D)
  cancel()
  if e==nil{h.mu.Lock();if room.peers[p.id]==p&&room.endedAt.IsZero(){room.expires=time.Now().Add(durablePartyTTL)};h.mu.Unlock()}
  if e!=nil{if e!=sql.ErrNoRows{log.Printf("party checkpoint: %v",e)};return}
  continue
 }
 if m.T=="chat"&&state.Muted {runSend(p,publicChatMuted(state));h.mu.Unlock();continue}
 if m.T=="run"{var d struct{K string;Secs *float64;Win *bool};if json.Unmarshal(m.D,&d)==nil{allowed:=false;switch d.K{case "me","skills","hits","take","help","rollPick","acts","inc":allowed=true;case "mobs","t3","cast","got","chest","bank","win","go","roll","rolled","over","bye":allowed=p.id==room.host};if allowed{
 if d.K=="over"&&d.Win!=nil&&room.endedAt.IsZero(){
  if room.durable {
   ctx,cancel:=context.WithTimeout(r.Context(),3*time.Second)
   result,err:=h.db.ExecContext(ctx,`UPDATE party_durable_rooms r JOIN party_durable_members m ON m.group_key=r.group_key
   SET r.ended_at=UTC_TIMESTAMP(6),r.expires_at=UTC_TIMESTAMP(6)+INTERVAL 24 HOUR WHERE r.group_key=? AND m.account_id=? AND m.writer=? AND r.ended_at IS NULL`,room.key,p.id,p.writer)
   cancel()
   if err!=nil{log.Printf("party terminal close: %v",err);h.mu.Unlock();return}
   if n,_:=result.RowsAffected();n!=1{h.mu.Unlock();return}
  }
  room.endedAt=time.Now();presence=runPresenceIDs(room)
 }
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
 if p.id==room.host&&room.dropPlan.stage!=""&&room.dropPlan.stage!=arenaStage&&!room.restored{
  now:=time.Now()
  switch d.K{
  case "go":room.dropProof.goSince(now,d.Secs)
  case "mobs":room.dropProof.observe(now,m.D,len(room.peers))
  case "over":if d.Win!=nil{if e:=room.dropProof.finish(h.db,room.dropPlan,room.key,p.id,now);e!=nil{log.Printf("group drop witness: %v",e)}}
  }
 }
 if d.K=="win" {ids:=make([]uint64,0,len(room.peers));for id:=range room.peers{ids=append(ids,id)};awardFriendAffinity(h.db,room.key,ids)};for _,q:=range room.peers{if q!=p{runSend(q,map[string]any{"t":"run","from":p.id,"d":m.D})}}}}}else if m.T=="chat"&&len(m.Text)>0&&len(m.Text)<=500{msg:=map[string]any{"t":"chat","ch":"party","id":p.id,"name":p.name,"text":m.Text};if len(chatLinks)>0{msg["links"]=chatLinks};for _,q:=range room.peers{runSend(q,msg)}}
 h.mu.Unlock();h.announcePresence(presence);if arenaFinish!=nil {persistGroupArena(h.db,arenaFinish)}}
}
