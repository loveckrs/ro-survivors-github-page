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
 "strconv"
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
}
func multiplayerRoutes(mux *http.ServeMux,db *sql.DB,runs *runHub) {
 mux.HandleFunc("GET /ws-run",runs.serve)
 var mu sync.Mutex
 rooms:=map[string]map[*lobbyPeer]bool{}
  requests:=map[uint64]map[uint64]bool{}
  parties:=map[*lobbyPeer]*lobbyPeer{}
  invites:=map[*lobbyPeer]*lobbyPeer{}
  type readyCheck struct {trip map[string]any; ready map[*lobbyPeer]bool; members map[*lobbyPeer]bool; expires time.Time}
  checks:=map[*lobbyPeer]*readyCheck{}
  tradeInvites:=map[*lobbyPeer]*lobbyPeer{}
  trades:=map[*lobbyPeer]*lobbyPeer{}
  tradeSides:=map[*lobbyPeer]*tradeSide{}
  reports:=map[[2]uint64]time.Time{}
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
  friendView:=func(q *lobbyPeer){
   list:=[]any{};asks:=[]string{}
   if err:=decayFriendAffinity(db,q.id);err!=nil{log.Printf("friend affinity decay: %v",err)}
   rows,err:=db.Query("SELECT IF(user_id=?,friend_id,user_id),IF(user_id=?,friend_name,user_name),affinity FROM friends WHERE user_id=? OR friend_id=?",q.id,q.id,q.id,q.id)
   if err!=nil {log.Printf("friend list: %v",err);return}
   defer rows.Close()
   for rows.Next(){var id uint64;var name string;var aff int;if err:=rows.Scan(&id,&name,&aff);err!=nil{log.Printf("friend scan: %v",err);return};ch:=0;for k,rs:=range rooms {for v:=range rs {if v.id==id {ch,_=strconv.Atoi(k);name=v.name}}};list=append(list,map[string]any{"name":name,"id":id,"on":ch,"aff":aff})}
   if err:=rows.Err();err!=nil{log.Printf("friend rows: %v",err);return}
   for _,members:=range rooms {for v:=range members {if requests[q.id][v.id] {asks=append(asks,v.name)}}}
   enqueue(q,map[string]any{"t":"friends","list":list,"asks":asks})
  }
  partyView:=func(leader *lobbyPeer){
   members:=[]any{};for q,l:=range parties {if l!=leader {continue};look:=map[string]any{};if raw,ok:=q.state["look"].(json.RawMessage);ok {json.Unmarshal(raw,&look)} else if v,ok:=q.state["look"].(map[string]any);ok {look=v};job:=look["job"];if job==nil {job="swordsman"};gender:=look["gender"];if gender==nil {gender="male"};ch,_:=strconv.Atoi(room);members=append(members,map[string]any{"mid":q.id,"id":q.id,"name":q.name,"job":job,"gender":gender,"promotion":look["promotion"],"level":1,"gs":0,"online":true,"channel":ch})}
   for q,l:=range parties {if l==leader {enqueue(q,map[string]any{"t":"party","p":map[string]any{"leader":leader.id,"me":q.id,"members":members}})}}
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
  tradeErr:=func(q *lobbyPeer,e error){enqueue(q,map[string]any{"t":"tradeEnd","why":tradeWhy(e,q.id)})}
  tradeChecks:=func(a,b uint64)error{ctx,cancel:=context.WithTimeout(context.Background(),3*time.Second);defer cancel();return tradeAccountChecks(ctx,db,a,b)}
  tradeState:=func(q,v *lobbyPeer){
   a,b:=tradeSides[q],tradeSides[v]
   enqueue(q,map[string]any{"t":"tradeState","me":map[string]bool{"lock":a.Lock,"ok":a.OK},"them":map[string]bool{"lock":b.Lock,"ok":b.OK},"mv":float64(a.Quote.Value)/10,"tv":float64(b.Quote.Value)/10,"v":a.Pair.Version,"tid":a.Pair.Key})
  }
  leaveParty:=func(q *lobbyPeer){l:=parties[q];if l==nil{return};endCheck(l,"gone",q.name);delete(parties,q);enqueue(q,map[string]any{"t":"party","p":nil});var next *lobbyPeer;count:=0;for v,k:=range parties {if k==l {next=v;count++}};if count<=1 {if next!=nil {delete(parties,next);enqueue(next,map[string]any{"t":"party","p":nil})};return};if l==q {for v,k:=range parties {if k==l {parties[v]=next}};l=next};partyView(l)}
  mu.Lock()
  if rooms[room]==nil{rooms[room]=map[*lobbyPeer]bool{}}
  players:=[]any{}
  for q:=range rooms[room]{if q.id==p.id{mu.Unlock();return};players=append(players,q.state)}
  enqueue(p,map[string]any{"t":"welcome","id":p.id,"players":players,"channel":room})
  for q:=range rooms[room]{enqueue(q,map[string]any{"t":"join","p":p.state})}
  rooms[room][p]=true
  if _,err:=db.Exec("UPDATE friends SET user_name=IF(user_id=?, ?, user_name), friend_name=IF(friend_id=?, ?, friend_name) WHERE user_id=? OR friend_id=?",p.id,p.name,p.id,p.name,p.id,p.id);err!=nil{log.Printf("friend name update: %v",err)}
  for _,rs:=range rooms {for q:=range rs {friendView(q)}}
  mu.Unlock()
  defer func(){mu.Lock();defer mu.Unlock();endTrade(p,"gone");leaveParty(p);delete(invites,p);for q,v:=range invites {if v==p {delete(invites,q)}};delete(rooms[room],p);delete(requests,p.id);for _,pending:=range requests {delete(pending,p.id)};for _,rs:=range rooms {for q:=range rs {friendView(q)}};for q:=range rooms[room]{enqueue(q,map[string]any{"t":"leave","id":p.id})};if len(rooms[room])==0{delete(rooms,room)};close(p.send)}()
  go func(){ticker:=time.NewTicker(20*time.Second);defer ticker.Stop();defer c.Close();for{select{case v,ok:=<-p.send:if !ok{return};c.SetWriteDeadline(time.Now().Add(5*time.Second));if c.WriteJSON(v)!=nil{return};case <-ticker.C:if c.WriteControl(websocket.PingMessage,nil,time.Now().Add(5*time.Second))!=nil{return}}}}()
  c.SetReadDeadline(time.Now().Add(60*time.Second));c.SetPongHandler(func(string)error{return c.SetReadDeadline(time.Now().Add(60*time.Second))})
  for {
   var m map[string]any;if c.ReadJSON(&m)!=nil{return}
   t,_:=m["t"].(string)
   mu.Lock()
   var target *lobbyPeer
   for q:=range rooms[room] {if q!=p {if id,ok:=m["id"].(float64);ok&&id==float64(q.id){target=q};if name,ok:=m["to"].(string);ok&&strings.EqualFold(name,q.name){target=q}}}
   if t=="friendAdd"||t=="friendReply"||t=="friendRemove" {name,_:=m["name"].(string);for _,rs:=range rooms {for q:=range rs {if q!=p&&strings.EqualFold(q.name,name){target=q}}}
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
   case "report":ok:=false;if target!=nil {key:=[2]uint64{p.id,target.id};if time.Since(reports[key])>time.Hour {why,_:=m["why"].(string);if len(why)<=128 {log.Printf("player report reporter=%d target=%d reason=%q",p.id,target.id,why);reports[key]=time.Now();ok=true}}};enqueue(p,map[string]any{"t":"reported","ok":ok});mu.Unlock();continue
   case "partyInvite":if target!=nil&&parties[target]==nil&&(parties[p]==nil||parties[p]==p){count:=0;for _,l:=range parties {if l==p {count++}};if count<4 {invites[target]=p;enqueue(target,map[string]any{"t":"partyAsk","id":p.id,"name":p.name})}};mu.Unlock();continue
   case "partyReply":l:=invites[p];delete(invites,p);if l!=nil&&m["ok"]==true&&parties[p]==nil&&rooms[room][l]&&(parties[l]==nil||parties[l]==l){count:=0;for _,v:=range parties {if v==l {count++}};if count<4 {parties[l]=l;parties[p]=l;partyView(l)}};mu.Unlock();continue
   case "partyLeave":leaveParty(p);mu.Unlock();continue
   case "partyKick","partyLead":if parties[p]==p {mid,_:=m["mid"].(float64);for q,l:=range parties {if q!=p&&l==p&&float64(q.id)==mid {if t=="partyKick"{leaveParty(q)}else{for v,k:=range parties {if k==p {parties[v]=q}};partyView(q)};break}}};mu.Unlock();continue
   case "partyGo":
    trip,ok:=m["trip"].(map[string]any);stage,_:=trip["stage"].(string)
    if parties[p]==p&&ok&&stage!=""&&len(stage)<=128&&checks[p]==nil {
     ck:=&readyCheck{trip:trip,ready:map[*lobbyPeer]bool{p:true},members:map[*lobbyPeer]bool{},expires:time.Now().Add(30*time.Second)}
     for q,l:=range parties {if l==p {ck.members[q]=true}}
     if len(ck.members)>1 {checks[p]=ck;for q:=range ck.members {enqueue(q,map[string]any{"t":"partyCheck","trip":trip,"ready":[]uint64{p.id}})}
      time.AfterFunc(30*time.Second,func(){mu.Lock();defer mu.Unlock();if checks[p]==ck {endCheck(p,"timeout","")}})
     }
    };mu.Unlock();continue
   case "partyReady":
    l:=parties[p];if ck:=checks[l];ck!=nil&&ck.members[p] {if m["ok"]!=true {endCheck(l,"declined",p.name)}else if time.Now().After(ck.expires){endCheck(l,"timeout","")}else{ck.ready[p]=true;ids:=[]uint64{};for q:=range ck.ready {ids=append(ids,q.id)};for q:=range ck.members {enqueue(q,map[string]any{"t":"partyCheck","trip":ck.trip,"ready":ids})};if len(ck.ready)==len(ck.members){var key [16]byte;if _,err:=rand.Read(key[:]);err!=nil {endCheck(l,"full","")}else{gk:=hex.EncodeToString(key[:]);ids:=map[uint64]bool{};for q:=range ck.members {ids[q.id]=true};if runs.create(gk,l.id,ids){ck.trip["gk"]=gk;delete(checks,l);for q:=range ck.members {enqueue(q,map[string]any{"t":"partyStart","trip":ck.trip})}}else{endCheck(l,"full","")}}}}};mu.Unlock();continue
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
        pair:=&tradePair{Key:key}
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
       quotes,_,_,e:=tradePreview(db,p.id,v.id,[2]tradeOfferData{offer,b.Offer},false)
       if e!=nil{logTradeFailure("quote",e);endTrade(p,tradeWhy(e,p.id));mu.Unlock();continue}
       a.Offer=quotes[0].Offer;a.Quote=quotes[0];b.Quote=quotes[1]
       a.Pair.Version++;a.Lock=false;b.Lock=false;a.OK=false;b.OK=false
       enqueue(v,map[string]any{"t":"tradeOffer","o":a.Offer,"free":a.Quote.Free})
      }
     case "tradeLock":
      if !b.Lock||tradeBalanced(a.Quote.Value,b.Quote.Value){a.Lock=true}
     case "tradeConfirm":
      if a.Lock&&b.Lock&&tradeBalanced(a.Quote.Value,b.Quote.Value){a.OK=true}
      if a.OK&&b.OK{
       current,e:=commitTrade(db,a.Pair.Key,p.id,v.id,[2]tradeOfferData{a.Offer,b.Offer},[2]int64{a.Quote.Value,b.Quote.Value})
       clearTrade(p,v)
       if e!=nil{logTradeFailure("settlement",e);tradeErr(p,e);tradeErr(v,e)
       }else{enqueue(p,map[string]any{"t":"tradeDone","give":current[0].Offer,"get":current[1].Offer});enqueue(v,map[string]any{"t":"tradeDone","give":current[1].Offer,"get":current[0].Offer})}
       mu.Unlock();continue
      }
     }
     tradeState(p,v);tradeState(v,p)
    };mu.Unlock();continue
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
   case "chat":s,ok:=m["text"].(string);ch,chOK:=m["ch"].(string);if !ok||len(s)>500||!chOK||ch==""||len(ch)>32||(ch=="party"&&parties[p]==nil)||ch=="system"||ch=="announce"||ch=="whisper"{mu.Unlock();continue};out["text"]=s;out["ch"]=ch
   }
   p.state=next
   if t=="move" {out=map[string]any{"t":"moves","m":[][]any{{p.id,next["x"],next["y"],next["f"]}}}}
   for q:=range rooms[room]{if t=="move"&&q==p{continue};if t=="chat"&&out["ch"]=="party"&&parties[q]!=parties[p]{continue};enqueue(q,out)}
   mu.Unlock()
  }
 })
}
