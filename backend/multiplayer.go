package main
import (
 "crypto/sha256"
 "context"
 "crypto/rand"
 "encoding/hex"
 "database/sql"
 "encoding/json"
 "net/http"
 "sync"
 "log"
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
 room lobbyRoom
 key string
 langChat map[string]bool
 lastHop time.Time
 runGroup string
 lobbyClosed bool
 chatOnly bool
}
func multiplayerRoutes(mux *http.ServeMux,db *sql.DB,runs *runHub) {
 mux.HandleFunc("GET /ws-run",runs.serve)
 var mu sync.Mutex
 rooms:=map[lobbyRoom]map[*lobbyPeer]bool{}
 active:=map[uint64]*lobbyPeer{}
 type farInvite struct { from uint64; name string; world int; expires time.Time }
 farInvites:=map[uint64]farInvite{}
 mux.HandleFunc("GET /api/lobbies",func(w http.ResponseWriter,r *http.Request){
  mu.Lock();list:=lobbyList(rooms);mu.Unlock()
  reply(w,200,map[string]any{"lobbies":list})
 })
  requests:=map[uint64]map[uint64]bool{}
  parties:=map[*lobbyPeer]*lobbyPeer{}
  detached:=map[uint64]*lobbyPeer{}
  partyView:=func(leader *lobbyPeer){
   if leader==nil{return}
   members:=lobbyPartyMembers(parties,active,leader,runs)
   for q,l:=range parties {
    if l==leader&&active[q.id]==q {lobbySend(q,map[string]any{"t":"party","p":map[string]any{"leader":leader.id,"me":q.id,"gk":q.runGroup,"members":members}})}
   }
  }
  runs.onPresence=func(ids []uint64){
   mu.Lock();defer mu.Unlock()
   seen:=map[*lobbyPeer]bool{}
   for _,id:=range ids{
    q:=active[id];if q==nil{q=detached[id]}
    if l:=parties[q];l!=nil&&!seen[l]{seen[l]=true;partyView(l)}
   }
  }
  invites:=map[*lobbyPeer]*lobbyPeer{}
  type readyCheck struct {trip map[string]any; ready map[*lobbyPeer]bool; members map[*lobbyPeer]bool; expires time.Time}
  checks:=map[*lobbyPeer]*readyCheck{}
  tradeInvites:=map[*lobbyPeer]*lobbyPeer{}
  trades:=map[*lobbyPeer]*lobbyPeer{}
  tradeSides:=map[*lobbyPeer]*tradeSide{}
 up:=websocket.Upgrader{HandshakeTimeout:5*time.Second}
 mux.HandleFunc("GET /ws",func(w http.ResponseWriter,r *http.Request){
  if r.URL.Query().Get("endless")=="1"{endlessSocket(w,r,db);return}
  world,ok:=parseLobbyWorld(r.URL.Query().Get("l"));if !ok{failure(w,400,"bad");return}
  c,err:=up.Upgrade(w,r,nil);if err!=nil{return};defer c.Close()
  c.SetReadLimit(16384);c.SetReadDeadline(time.Now().Add(10*time.Second))
  var hello struct {
   T string `json:"t"`;Token string `json:"token"`;Name string `json:"name"`;Look json.RawMessage `json:"look"`
   X float64 `json:"x"`;Y float64 `json:"y"`;F float64 `json:"f"`;Key string `json:"key"`;ChatLang []string `json:"chl"`;BattleChat bool `json:"battleChat"`;BattleChannel int `json:"battleChannel"`;Run bool `json:"run"`;Char string `json:"char"`
  }
  if c.ReadJSON(&hello)!=nil||hello.T!="hello"||hello.Token==""||hello.Run{return}
  h:=sha256.Sum256([]byte(hello.Token))
  p:=&lobbyPeer{conn:c,send:make(chan any,64),langChat:map[string]bool{},chatOnly:hello.BattleChat}
  if len(hello.Key)<=64 {p.key=hello.Key}
  for _,ch:=range hello.ChatLang{if localeLobbyChat(ch){p.langChat[ch]=true}}
  if db.QueryRowContext(r.Context(),"SELECT a.id,a.name FROM sessions s JOIN accounts a ON a.id=s.account_id WHERE s.token_hash=? AND s.expires_at>UTC_TIMESTAMP()",h[:]).Scan(&p.id,&p.name)!=nil{return}
  policy:=newPublicSocketPolicy(r.Context(),db,p.id)
  if _,ok:=policy.allowed(c);!ok{return}
  mailNotice,unsubscribeMail:=mailPushSubscribe(p.id)
  defer unsubscribeMail()
  tradeModeNotice,unsubscribeTradeMode:=subscribeTradeMode()
  defer unsubscribeTradeMode()
  var character string
  if db.QueryRowContext(r.Context(),"SELECT name FROM character_names WHERE owner_key=CONCAT('a:',?) AND name=?",p.id,hello.Name).Scan(&character)==nil {p.name=character}
  if hello.X < -100000 || hello.X > 100000 || hello.Y < -100000 || hello.Y > 100000 || hello.F < -100000 || hello.F > 100000 {return}
  p.state=map[string]any{"id":p.id,"name":p.name,"x":hello.X,"y":hello.Y,"f":hello.F,"look":hello.Look}
  var saved durableParty
  if runs.durableEnabled&&validOpKey(hello.Char){
   if group:=findDurableRoom(r.Context(),db,p.id,hello.Char);group!=""{saved,_=runs.restoreDurableParty(r.Context(),group,p.id)}
  }
  enqueue:=lobbySend
  friendView:=func(q *lobbyPeer){
   list:=[]any{};asks:=[]string{}
   if err:=decayFriendAffinity(db,q.id);err!=nil{log.Printf("friend affinity decay: %v",err)}
   rows,err:=db.Query("SELECT IF(user_id=?,friend_id,user_id),IF(user_id=?,friend_name,user_name),affinity FROM friends WHERE user_id=? OR friend_id=?",q.id,q.id,q.id,q.id)
   if err!=nil {log.Printf("friend list: %v",err);return}
   defer rows.Close()
   for rows.Next(){
    var id uint64;var name string;var aff int
    if err:=rows.Scan(&id,&name,&aff);err!=nil{log.Printf("friend scan: %v",err);return}
    row:=map[string]any{"name":name,"id":id,"on":0,"aff":aff}
    if v:=active[id];v!=nil {
     row["name"]=v.name;row["on"]=v.room.channel
     if v.room.world!=q.room.world{row["lb"]=v.room.world}
     if parties[v]!=nil{row["party"]=true}
    }
    list=append(list,row)
   }
   if err:=rows.Err();err!=nil{log.Printf("friend rows: %v",err);return}
   for _,v:=range active {if requests[q.id][v.id] {asks=append(asks,v.name)}}
   enqueue(q,map[string]any{"t":"friends","list":list,"asks":asks})
  }
  endCheck:=func(l *lobbyPeer,why,name string){if ck:=checks[l];ck!=nil {delete(checks,l);for q:=range ck.members {enqueue(q,map[string]any{"t":"partyCheckEnd","why":why,"name":name})}}}
  clearTrade:=func(q,v *lobbyPeer){delete(trades,q);delete(trades,v);delete(tradeSides,q);delete(tradeSides,v)}
  endTrade:=func(q *lobbyPeer,why string){
   if v:=trades[q];v!=nil {clearTrade(q,v);enqueue(q,map[string]any{"t":"tradeEnd","why":why});enqueue(v,map[string]any{"t":"tradeEnd","why":why})}
   if sender:=tradeInvites[q];sender!=nil{delete(tradeInvites,q);enqueue(sender,map[string]any{"t":"tradeEnd","why":why})}
   for v,k:=range tradeInvites {if k==q {delete(tradeInvites,v);enqueue(v,map[string]any{"t":"tradeEnd","why":why})}}
  }
  tradeBusy:=func(id uint64)bool{
   for q:=range trades{if q.id==id{return true}}
   for q,v:=range tradeInvites{if q.id==id||v.id==id{return true}}
   return false
  }
  tradeErr:=func(q *lobbyPeer,e error){msg:=map[string]any{"t":"tradeEnd","why":tradeWhy(e,q.id)};if d,ok:=e.(tradeRequirementDenial);ok{msg["required"]=d.required};enqueue(q,msg)}
  tradeChecks:=func(a,b uint64)error{ctx,cancel:=context.WithTimeout(context.Background(),3*time.Second);defer cancel();return tradeAccountChecks(ctx,db,a,b)}
  tradeState:=func(q,v *lobbyPeer){
   a,b:=tradeSides[q],tradeSides[v]
   enqueue(q,map[string]any{"t":"tradeState","me":map[string]bool{"lock":a.Lock,"ok":a.OK},"them":map[string]bool{"lock":b.Lock,"ok":b.OK},"mv":float64(a.Quote.Value)/10,"tv":float64(b.Quote.Value)/10,"v":a.Pair.Version,"tid":a.Pair.Key})
  }
  leaveParty:=func(q *lobbyPeer){
   l:=parties[q];if l==nil{return}
   endCheck(l,"gone",q.name);delete(parties,q);q.runGroup=""
   if detached[q.id]==q{delete(detached,q.id)}
   enqueue(q,map[string]any{"t":"party","p":nil})
   var next *lobbyPeer;count:=0
   for v,k:=range parties {if k==l {if next==nil||active[v.id]==v&&active[next.id]!=next{next=v};count++}}
   if count<=1 {
    if next!=nil{delete(parties,next);next.runGroup="";if detached[next.id]==next{delete(detached,next.id)};enqueue(next,map[string]any{"t":"party","p":nil})}
    return
   }
   if l==q {for v,k:=range parties {if k==l {parties[v]=next}};l=next}
   partyView(l)
  }
  refreshFriends:=func(){for _,q:=range active{friendView(q)}}
  var scheduleDetached func(*lobbyPeer)
  scheduleDetached=func(q *lobbyPeer){
   time.AfterFunc(groupReconnectGrace,func(){
    mu.Lock();defer mu.Unlock()
    if detached[q.id]!=q{return}
    if runs.presence(q.runGroup).keep{scheduleDetached(q);return}
    delete(detached,q.id);leaveParty(q);refreshFriends()
   })
  }
  replacePartyPeer:=func(old,next *lobbyPeer) {
   leader:=parties[old];if leader==nil{return}
   endCheck(leader,"gone",old.name)
   delete(parties,old)
   if leader==old {
    leader=next
    for v,k:=range parties{if k==old{parties[v]=next}}
   }
   parties[next]=leader;next.runGroup=old.runGroup;next.profile=old.profile
   if detached[old.id]==old{delete(detached,old.id)}
  }
  enterChannel:=func(q *lobbyPeer,dest lobbyRoom){
   q.room=dest
   if rooms[dest]==nil{rooms[dest]=map[*lobbyPeer]bool{}}
   players:=[]any{}
   for v:=range rooms[dest]{players=append(players,v.state);enqueue(v,map[string]any{"t":"join","p":q.state})}
   rooms[dest][q]=true
   enqueue(q,map[string]any{"t":"welcome","id":q.id,"players":players,"channel":dest.channel})
  }
  exitChannel:=func(q *lobbyPeer){
   if !rooms[q.room][q]{return}
   delete(rooms[q.room],q)
   for v:=range rooms[q.room]{enqueue(v,map[string]any{"t":"leave","id":q.id})}
   if len(rooms[q.room])==0{delete(rooms,q.room)}
  }
  partyErr:=func(q *lobbyPeer,why,name string){enqueue(q,map[string]any{"t":"partyErr","why":why,"name":name})}
  partyJoin:=func(q,l *lobbyPeer)string{
   if q==nil||l==nil||q==l||q.chatOnly||l.chatOnly||q.room.world!=l.room.world{return "gone"}
   if parties[q]!=nil||parties[l]!=nil&&parties[l]!=l{return "busy"}
   n:=0;for _,v:=range parties{if v==l{n++}}
   if n>=4{return "full"}
   endCheck(l,"gone",q.name)
   parties[l]=l;parties[q]=l;partyView(l);refreshFriends()
   return ""
  }
  mu.Lock()
  old:=active[p.id]
  // The same tab opens the destination socket immediately when changing worlds.
  // Do not allow a different tab or session to take over an existing connection.
  if old!=nil&&(p.key==""||p.key!=old.key){mu.Unlock();return}
  ch:=firstLobbyChannel(rooms,world)
  if p.chatOnly {
   // Battle chat listens to the original plaza channel without occupying a map slot.
   ch=1
   if hello.BattleChannel>=1&&hello.BattleChannel<=lobbyChannelCount {ch=hello.BattleChannel}
   if old!=nil&&old.room.world==world {ch=old.room.channel}
  }
  if ch==0{
   mu.Unlock()
   c.WriteControl(websocket.CloseMessage,websocket.FormatCloseMessage(lobbyFullClose,"lobby full"),time.Now().Add(time.Second))
   return
  }
  if old!=nil{
   // Remove stale routing immediately; its deferred handler closes its queue.
   endTrade(old,"gone")
   if old.room.world==world&&strings.EqualFold(old.name,p.name){replacePartyPeer(old,p)}else{leaveParty(old)}
   exitChannel(old);old.conn.Close()
  }else if former:=detached[p.id];former!=nil&&p.key!=""&&(p.key==former.key||saved.Key!=""&&saved.Key==former.runGroup)&&former.room.world==world&&strings.EqualFold(former.name,p.name)&&runs.presence(former.runGroup).keep {
   replacePartyPeer(former,p)
  }
  active[p.id]=p
  if p.chatOnly {
   p.room=lobbyRoom{world,ch}
   enqueue(p,map[string]any{"t":"welcome","id":p.id,"channel":ch})
  }else{enterChannel(p,lobbyRoom{world,ch})}
  if saved.Key!=""&&p.key!=""&&parties[p]==nil {
   mapped:=map[uint64]*lobbyPeer{};safe:=true
   for _,m:=range saved.Members{
    if m.ID==p.id&&m.World!=world{safe=false;break}
    q:=active[m.ID];if q==nil{q=detached[m.ID]}
    if q!=nil&&q!=p&&(q.runGroup!=saved.Key&&(q.runGroup!=""||parties[q]!=nil)||!strings.EqualFold(q.name,m.Name)){safe=false;break}
    if q==nil {q=&lobbyPeer{id:m.ID,name:m.Name,room:lobbyRoom{m.World,m.Channel},lobbyClosed:true,state:map[string]any{"look":m.Look}};_ = json.Unmarshal(m.Profile,&q.profile)}
    mapped[m.ID]=q
   }
   if leader:=mapped[saved.Leader];safe&&leader!=nil&&mapped[p.id]==p {
    for _,q:=range mapped{parties[q]=leader;q.runGroup=saved.Key;if active[q.id]!=q&&detached[q.id]!=q{detached[q.id]=q;scheduleDetached(q)}}
   }
  }
  partyView(parties[p])
  if _,err:=db.Exec("UPDATE friends SET user_name=IF(user_id=?, ?, user_name), friend_name=IF(friend_id=?, ?, friend_name) WHERE user_id=? OR friend_id=?",p.id,p.name,p.id,p.name,p.id,p.id);err!=nil{log.Printf("friend name update: %v",err)}
  refreshFriends()
  mu.Unlock()
  defer func(){
   mu.Lock();defer mu.Unlock()
   endTrade(p,"gone");delete(invites,p)
   for q,v:=range invites {if v==p {delete(invites,q)}}
   exitChannel(p)
   if active[p.id]==p{
    delete(active,p.id)
    delete(requests,p.id)
    for _,pending:=range requests {delete(pending,p.id)}
    if p.key!=""&&parties[p]!=nil&&runs.presence(p.runGroup).keep {
     detached[p.id]=p;scheduleDetached(p);partyView(parties[p])
    }else{leaveParty(p)}
   }
   refreshFriends()
   p.lobbyClosed=true
   close(p.send)
  }()
  go func(){
   ticker:=time.NewTicker(20*time.Second);defer ticker.Stop()
   policyTick:=time.NewTicker(3*time.Second);defer policyTick.Stop()
   defer c.Close()
   for{select{
   case v,ok:=<-p.send:if !ok{return};c.SetWriteDeadline(time.Now().Add(5*time.Second));if c.WriteJSON(v)!=nil{return}
   case _,ok:=<-mailNotice:
    if !ok {mailNotice=nil;continue}
    if _,allowed:=policy.allowed(c);!allowed{return}
    c.SetWriteDeadline(time.Now().Add(5*time.Second));if c.WriteJSON(map[string]any{"t":"mail"})!=nil{return}
   case revision:=<-tradeModeNotice:
    mu.Lock()
    if side:=tradeSides[p];side!=nil&&side.Pair.Rules<revision{endTrade(p,"rulesChanged")}
    mu.Unlock()
    c.SetWriteDeadline(time.Now().Add(5*time.Second));if c.WriteJSON(map[string]any{"t":"tradeMode","generation":revision})!=nil{return}
   case <-policyTick.C:if _,ok:=policy.allowed(c);!ok{return}
   case <-ticker.C:if c.WriteControl(websocket.PingMessage,nil,time.Now().Add(5*time.Second))!=nil{return}
   }}
  }()
  c.SetReadDeadline(time.Now().Add(60*time.Second));c.SetPongHandler(func(string)error{return c.SetReadDeadline(time.Now().Add(60*time.Second))})
  for {
   var m map[string]any;if c.ReadJSON(&m)!=nil{return}
   t,_:=m["t"].(string)
   state,allowed:=policy.allowed(c);if !allowed{return}
   if p.chatOnly&&t!="chat"&&t!="whisper"&&t!="chatLang"{continue}
   if state.Muted&&(t=="chat"||t=="whisper"||t=="tradeChat") {
    mu.Lock()
    if active[p.id]==p {enqueue(p,publicChatMuted(state))}
    mu.Unlock()
    continue
   }
   var chatLinks []*lobbyChatLink
   if t=="chat"||t=="whisper" {
    if message,ok:=m["text"].(string);ok&&len(message)>0&&len(message)<=500 {
     // Read the sender's save outside the shared lobby lock.
     chatLinks=lobbyChatResolve(r.Context(),db,p.id,lobbyChatRefs(message,m["links"]))
    }
   }
   mu.Lock()
   if active[p.id]!=p{mu.Unlock();return}
   var target *lobbyPeer
   for q:=range rooms[p.room] {if q!=p {if id,ok:=m["id"].(float64);ok&&id==float64(q.id){target=q};if name,ok:=m["to"].(string);ok&&strings.EqualFold(name,q.name){target=q}}}
   if t=="friendAdd"||t=="friendReply"||t=="friendRemove" {name,_:=m["name"].(string);target=findLobbyPlayer(active,p.id,name)
    note:=func(what string){enqueue(p,map[string]any{"t":"friendNote","what":what,"name":name})}
    if t=="friendRemove" {
     var err error
     var result sql.Result
     if target!=nil {result,err=db.Exec("DELETE FROM friends WHERE user_id=LEAST(?,?) AND friend_id=GREATEST(?,?)",p.id,target.id,p.id,target.id)}else{result,err=db.Exec("DELETE FROM friends WHERE (user_id=? AND friend_name=?) OR (friend_id=? AND user_name=?)",p.id,name,p.id,name)}
     if err!=nil {log.Printf("friend remove: %v",err);note("notFound")}else if n,e:=result.RowsAffected();e==nil&&n>0 {note("removed")}else{note("notFound")}
    }else if target==nil {note("notFound")}else {
     if requests[target.id]==nil {requests[target.id]=map[uint64]bool{}}
     switch t {
     case "friendAdd":
      var exists int
      err:=db.QueryRow("SELECT COUNT(*) FROM friends WHERE user_id=LEAST(?,?) AND friend_id=GREATEST(?,?)",p.id,target.id,p.id,target.id).Scan(&exists)
      if err!=nil {log.Printf("friend add: %v",err);note("notFound")}else if exists>0 {note("already")}else if requests[target.id][p.id]||len(requests[target.id])>=50 {note("pending")}else {requests[target.id][p.id]=true;note("sent");enqueue(target,map[string]any{"t":"friendAsk","name":p.name})}
     case "friendReply":
      if requests[p.id][target.id] {
       if m["ok"]==true {
        lo,hi:=p,target;if lo.id>hi.id {lo,hi=hi,lo}
        if _,err:=db.Exec("INSERT INTO friends (user_id,friend_id,user_name,friend_name) VALUES (?,?,?,?) ON DUPLICATE KEY UPDATE user_name=VALUES(user_name),friend_name=VALUES(friend_name)",lo.id,hi.id,lo.name,hi.name);err!=nil{log.Printf("friend accept: %v",err);note("notFound")}else{delete(requests[p.id],target.id);delete(requests[target.id],p.id);note("added");enqueue(target,map[string]any{"t":"friendNote","what":"added","name":p.name})}
       }else{delete(requests[p.id],target.id)}
      }
     }
    }
    friendView(p);if target!=nil {friendView(target)}
    mu.Unlock();continue
   }
   switch t {
   case "channels":
    enqueue(p,map[string]any{"t":"channels","c":lobbyChannelRoster(rooms,p.room.world),"me":p.room.channel})
    mu.Unlock();continue
   case "hop":
    ch,ok:=readLobbyChannel(m["n"])
    if !ok||ch==p.room.channel{mu.Unlock();continue}
    dest:=lobbyRoom{p.room.world,ch}
    if len(rooms[dest])>=lobbyChannelCapacity(ch){
     enqueue(p,map[string]any{"t":"hopErr","e":"full"})
    }else if time.Since(p.lastHop)<2*time.Second{
     enqueue(p,map[string]any{"t":"hopErr","e":"fast"})
    }else{
     p.lastHop=time.Now()
     endTrade(p,"gone")
     exitChannel(p);enterChannel(p,dest)
     if l:=parties[p];l!=nil{partyView(l)}
     refreshFriends()
    }
    mu.Unlock();continue
   case "chatLang":
    ch,_:=m["ch"].(string);on,ok:=m["on"].(bool)
    if ok&&localeLobbyChat(ch){p.langChat[ch]=on}
    mu.Unlock();continue
   case "partyInviteFar":
    name,_:=m["name"].(string);q:=findLobbyPlayer(active,p.id,name)
    switch {
    case q==nil||q.chatOnly:
     partyErr(p,"gone",name)
    case parties[q]!=nil||parties[p]!=nil&&parties[p]!=p||time.Now().Before(farInvites[q.id].expires)||invites[q]!=nil:
     partyErr(p,"busy",q.name)
    default:
     n:=0;for _,l:=range parties{if l==p{n++}}
     if n>=4{partyErr(p,"full",q.name);break}
     var friend bool
     if e:=db.QueryRow("SELECT EXISTS(SELECT 1 FROM friends WHERE user_id=LEAST(?,?) AND friend_id=GREATEST(?,?))",p.id,q.id,p.id,q.id).Scan(&friend);e!=nil||!friend{partyErr(p,"gone",q.name);break}
     req:=farInvite{from:p.id,name:p.name,world:p.room.world,expires:time.Now().Add(30*time.Second)}
     farInvites[q.id]=req
     enqueue(q,map[string]any{"t":"partyAskFar","name":req.name,"lb":req.world})
     to:=q.id
     time.AfterFunc(time.Until(req.expires),func(){
      mu.Lock();defer mu.Unlock()
      if cur:=farInvites[to];cur==req{
       delete(farInvites,to)
       if l:=active[req.from];l!=nil{partyErr(l,"timeout",q.name)}
       if v:=active[to];v!=nil{partyErr(v,"timeout",req.name)}
      }
     })
    }
    mu.Unlock();continue
   case "partyReplyFar","partyJoinFar":
    req,ok:=farInvites[p.id];name,_:=m["name"].(string)
    if !ok||!strings.EqualFold(name,req.name)||!time.Now().Before(req.expires){
     partyErr(p,"timeout",name);mu.Unlock();continue
    }
    l:=active[req.from]
    if t=="partyReplyFar"&&m["ok"]!=true{
     delete(farInvites,p.id)
     if l!=nil{partyErr(l,"declined",p.name)}
    }else if l==nil||l.room.world!=req.world{
     delete(farInvites,p.id);partyErr(p,"gone",name)
    }else if p.room.world==req.world{
     delete(farInvites,p.id)
     if why:=partyJoin(p,l);why!=""{partyErr(p,why,name);partyErr(l,why,p.name)}
    }else if t=="partyJoinFar"{
     partyErr(p,"gone",name)
    }
    mu.Unlock();continue
   case "report":
    why,_:=m["why"].(string)
    if target==nil {enqueue(p,map[string]any{"t":"reported","ok":false});mu.Unlock();continue}
    targetID, targetName, reporterName := target.id, target.name, p.name
    mu.Unlock()
    ctx,cancel:=context.WithTimeout(r.Context(),3*time.Second)
    ok,err:=storePlayerReport(ctx,db,p.id,targetID,reporterName,targetName,why)
    cancel()
    if err!=nil {log.Printf("player report storage: %v",err)}
    mu.Lock()
    if active[p.id]==p {enqueue(p,map[string]any{"t":"reported","ok":ok&&err==nil})}
    mu.Unlock()
    continue
   case "partyInvite":if target!=nil&&parties[target]==nil&&(parties[p]==nil||parties[p]==p){count:=0;for _,l:=range parties {if l==p {count++}};if count<4 {invites[target]=p;enqueue(target,map[string]any{"t":"partyAsk","id":p.id,"name":p.name})}};mu.Unlock();continue
   case "partyReply":
    l:=invites[p];delete(invites,p)
    if l!=nil&&active[l.id]==l{
     if m["ok"]==true {
      if why:=partyJoin(p,l);why!=""{partyErr(p,why,l.name);partyErr(l,why,p.name)}
     }else{partyErr(l,"declined",p.name)}
    }
    mu.Unlock();continue
   case "partyLeave":leaveParty(p);refreshFriends();mu.Unlock();continue
   case "partyKick","partyLead":if parties[p]==p {mid,_:=m["mid"].(float64);for q,l:=range parties {if q!=p&&l==p&&float64(q.id)==mid {if t=="partyKick"{leaveParty(q)}else{for v,k:=range parties {if k==p {parties[v]=q}};partyView(q)};break}}};mu.Unlock();continue
   case "partyGo":
    trip,ok:=m["trip"].(map[string]any);stage,_:=trip["stage"].(string)
    if parties[p]==p&&ok&&stage!=""&&len(stage)<=128&&checks[p]==nil {
     ck:=&readyCheck{trip:trip,ready:map[*lobbyPeer]bool{p:true},members:map[*lobbyPeer]bool{},expires:time.Now().Add(30*time.Second)}
     blocked:=false
     for q,l:=range parties {if l==p {if active[q.id]!=q||q.chatOnly||runs.presence(q.runGroup).live[q.id]{partyErr(p,"busy",q.name);blocked=true;break};ck.members[q]=true}}
     if blocked{mu.Unlock();continue}
     if len(ck.members)>1 {checks[p]=ck;for q:=range ck.members {enqueue(q,map[string]any{"t":"partyCheck","trip":trip,"ready":[]uint64{p.id}})}
      time.AfterFunc(30*time.Second,func(){mu.Lock();defer mu.Unlock();if checks[p]==ck {endCheck(p,"timeout","")}})
     }
    };mu.Unlock();continue
   case "partyReady":
    l:=parties[p];if ck:=checks[l];ck!=nil&&ck.members[p] {if m["ok"]!=true {endCheck(l,"declined",p.name)}else if time.Now().After(ck.expires){endCheck(l,"timeout","")}else{ck.ready[p]=true;ids:=[]uint64{};for q:=range ck.ready {ids=append(ids,q.id)};for q:=range ck.members {enqueue(q,map[string]any{"t":"partyCheck","trip":ck.trip,"ready":ids})};if len(ck.ready)==len(ck.members){var key [16]byte;if _,err:=rand.Read(key[:]);err!=nil {endCheck(l,"full","")}else{gk:=hex.EncodeToString(key[:]);ids:=map[uint64]bool{};for q:=range ck.members {ids[q.id]=true};if startLobbyParty(r.Context(),runs,gk,l.id,ids,ck.trip,ck.members){trip:=map[string]any{};for k,v:=range ck.trip{trip[k]=v};trip["gk"]=gk;delete(checks,l);for q:=range ck.members {q.runGroup=gk;enqueue(q,map[string]any{"t":"partyStart","trip":trip})}}else{endCheck(l,"full","")}}}}};mu.Unlock();continue
   case "tradeReq":
    if want,ok:=m["id"].(float64);ok&&want==float64(p.id){tradeErr(p,tradeDenial{"same",p.id})
    }else if target==nil{tradeErr(p,tradeDenial{"gone",0})
    }else if tradeBusy(p.id)||tradeBusy(target.id){tradeErr(p,tradeDenial{"busy",0})
    }else if e:=tradeChecks(p.id,target.id);e!=nil{logTradeFailure("request",e);tradeErr(p,e)
    }else{
     tradeInvites[target]=p;enqueue(target,map[string]any{"t":"tradeAsk","id":p.id,"name":p.name});v:=target
     time.AfterFunc(30*time.Second,func(){mu.Lock();defer mu.Unlock();if tradeInvites[v]==p {delete(tradeInvites,v);tradeErr(p,tradeDenial{"timeout",0});tradeErr(v,tradeDenial{"timeout",0})}})
    };mu.Unlock();continue
   case "tradeReply":
    if v:=tradeInvites[p];v!=nil&&v==target{
     delete(tradeInvites,p)
     if m["ok"]!=true{tradeErr(v,tradeDenial{"declined",0})
     }else if e:=tradeChecks(p.id,v.id);e!=nil{logTradeFailure("accept",e);tradeErr(p,e);tradeErr(v,e)
     }else{
      key,e:=opRandomUID()
      if e==nil{
       _,allow,aff,e2:=tradePreview(db,p.id,v.id,[2]tradeOfferData{},true);e=e2
       if e==nil{
        rules,_:=allow[0]["generation"].(uint64);settings,_:=allow[0]["rules"].(tradeRules);pair:=&tradePair{Key:key,Rules:rules,Settings:settings}
        for i,q:=range []*lobbyPeer{p,v}{
         other:=[]*lobbyPeer{v,p}[i];trades[q]=other;tradeSides[q]=&tradeSide{Offer:emptyTradeOffer(),Pair:pair}
         enqueue(q,map[string]any{"t":"tradeOpen","name":other.name,"aff":aff,"allow":allow[i],"v":pair.Version,"tid":pair.Key})
        }
        time.AfterFunc(5*time.Minute,func(){mu.Lock();defer mu.Unlock();if a:=tradeSides[p];a!=nil&&a.Pair==pair{endTrade(p,"timeout")}})
       }
      }
      if e!=nil{logTradeFailure("open",e);tradeErr(p,e);tradeErr(v,e)}
     }
    };mu.Unlock();continue
   case "tradeChat":
    if tid,ok:=m["tid"].(string);ok&&(tradeSides[p]==nil||tradeSides[p].Pair.Key!=tid){mu.Unlock();continue}
    if v:=trades[p];v!=nil {if msg,ok:=m["text"].(string);ok&&len(msg)<=500 {for _,q:=range []*lobbyPeer{p,v}{enqueue(q,map[string]any{"t":"tradeChat","id":p.id,"name":p.name,"text":msg})}}};mu.Unlock();continue
   case "tradeCancel":
    if tid,ok:=m["tid"].(string);ok&&(tradeSides[p]==nil||tradeSides[p].Pair.Key!=tid){mu.Unlock();continue}
    endTrade(p,"cancel");mu.Unlock();continue
   case "tradeOffer","tradeLock","tradeConfirm":
    if tid,ok:=m["tid"].(string);ok&&(tradeSides[p]==nil||tradeSides[p].Pair.Key!=tid){mu.Unlock();continue}
    if v:=trades[p];v!=nil{
     a,b:=tradeSides[p],tradeSides[v]
     if a==nil||b==nil||a.Pair!=b.Pair{endTrade(p,"unavailable");mu.Unlock();continue}
     if version,ok:=m["v"].(float64);t!="tradeOffer"&&ok&&version!=float64(a.Pair.Version){tradeState(p,v);mu.Unlock();continue}
     switch t {
     case "tradeOffer":
      if !a.Lock{
       offer,ok:=parseTradeOffer(m["o"]);if !ok{endTrade(p,"missing");mu.Unlock();continue}
       quotes,_,_,e:=tradePreview(db,p.id,v.id,[2]tradeOfferData{offer,b.Offer},false,a.Pair.Rules)
       if e!=nil{logTradeFailure("quote",e);endTrade(p,tradeWhy(e,p.id));mu.Unlock();continue}
       a.Offer=quotes[0].Offer;a.Quote=quotes[0];b.Quote=quotes[1]
       a.Pair.Version++;a.Lock=false;b.Lock=false;a.OK=false;b.OK=false
       enqueue(v,map[string]any{"t":"tradeOffer","o":a.Offer,"free":a.Quote.Free})
      }
     case "tradeLock":
      if !b.Lock||a.Pair.Settings.balanced(a.Quote.Value,b.Quote.Value){a.Lock=true}
     case "tradeConfirm":
      if a.Lock&&b.Lock&&a.Pair.Settings.balanced(a.Quote.Value,b.Quote.Value){a.OK=true}
      if a.OK&&b.OK{
       current,e:=commitTrade(db,a.Pair.Key,p.id,v.id,[2]tradeOfferData{a.Offer,b.Offer},[2]int64{a.Quote.Value,b.Quote.Value},a.Pair.Rules)
       clearTrade(p,v)
       if e!=nil{logTradeFailure("settlement",e);tradeErr(p,e);tradeErr(v,e)
       }else{enqueue(p,map[string]any{"t":"tradeDone","give":current[0].Offer,"get":current[1].Offer});enqueue(v,map[string]any{"t":"tradeDone","give":current[1].Offer,"get":current[0].Offer})}
       mu.Unlock();continue
      }
     }
     tradeState(p,v);tradeState(v,p)
    };mu.Unlock();continue
   case "profile":p.profile=m["p"];partyView(parties[p]);mu.Unlock();continue
   case "inspect":if target!=nil&&target.profile!=nil {enqueue(p,map[string]any{"t":"profile","id":target.id,"p":target.profile,"name":target.name,"look":target.state["look"]})};mu.Unlock();continue
   case "whisper":
    to,_:=m["to"].(string);target=findLobbyPlayer(active,p.id,to)
    msg,ok:=m["text"].(string)
    if target==nil {enqueue(p,map[string]any{"t":"whisperErr","name":m["to"]})}else if ok&&len(msg)>0&&len(msg)<=500 {
     incoming:=map[string]any{"t":"whisper","id":p.id,"name":p.name,"text":msg,"out":false,"c":p.room.channel}
     echo:=map[string]any{"t":"whisper","id":target.id,"name":target.name,"text":msg,"out":true,"c":target.room.channel}
     if len(chatLinks)>0 {incoming["links"]=chatLinks;echo["links"]=chatLinks}
     enqueue(target,incoming);enqueue(p,echo)
    }
    mu.Unlock();continue
   case "emote":for q:=range rooms[p.room]{enqueue(q,map[string]any{"t":"emote","id":p.id,"e":m["e"]})};mu.Unlock();continue
   }
   if t!="move"&&t!="look"&&t!="chat"{mu.Unlock();continue}
   next:=map[string]any{};for k,v:=range p.state{next[k]=v}
   out:=map[string]any{"t":t,"id":p.id,"name":p.name}
   switch t {
   case "move":for _,k:=range []string{"x","y","f"}{if v,ok:=m[k].(float64);ok&&v>=-100000&&v<=100000{next[k]=v;out[k]=v}}
   case "look":next["look"]=m["look"];out["look"]=m["look"]
   case "chat":
    s,ok:=m["text"].(string);ch,_:=m["ch"].(string)
    if !ok||len(s)>500||len(strings.TrimSpace(s))==0||
       (ch!="local"&&ch!="general"&&ch!="trade"&&ch!="party"&&!localeLobbyChat(ch))||
       (ch=="party"&&(p.chatOnly||parties[p]==nil)){mu.Unlock();continue}
    out["text"]=s;out["ch"]=ch;out["c"]=p.room.channel
    if len(chatLinks)>0 {out["links"]=chatLinks}
   }
   p.state=next
   if t=="move" {out=map[string]any{"t":"moves","m":[][]any{{p.id,next["x"],next["y"],next["f"]}}}}
   if t=="chat"{
    ch:=out["ch"].(string)
    for _,q:=range active{
     if q.room.world!=p.room.world{continue}
     switch{
     case ch=="party"&&(q.chatOnly||parties[q]!=parties[p]):continue
     case ch=="local"&&q.room!=p.room:continue
     case localeLobbyChat(ch)&&q!=p&&!q.langChat[ch]:continue
     }
     enqueue(q,out)
    }
   }else{for q:=range rooms[p.room]{if t=="move"&&q==p{continue};enqueue(q,out)}}
   mu.Unlock()
  }
 })
}
