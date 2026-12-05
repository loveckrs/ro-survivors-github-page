package main

import (
 "database/sql"
 "log"
 "sort"
)

// Apply only the days beyond the three-day grace period, once per UTC day.
const affinityDecaySQL = "UPDATE friends SET affinity=GREATEST(0,affinity-GREATEST(0,DATEDIFF(UTC_DATE(),GREATEST(DATE_ADD(last_affinity_day,INTERVAL 3 DAY),COALESCE(affinity_decay_day,last_affinity_day))))), affinity_decay_day=UTC_DATE() WHERE last_affinity_day IS NOT NULL AND (affinity_decay_day IS NULL OR affinity_decay_day<UTC_DATE())"

func decayFriendAffinity(db *sql.DB,id uint64) error {
 _,err:=db.Exec(affinityDecaySQL+" AND (user_id=? OR friend_id=?)",id,id)
 return err
}

// The existing run protocol sends win from the current host when the MVP falls.
// Only connected participants with a registered run in this group qualify.
func awardFriendAffinity(db *sql.DB,group string,ids []uint64) {
 sort.Slice(ids,func(i,j int)bool{return ids[i]<ids[j]})
 tx,err:=db.Begin();if err!=nil{log.Printf("friend affinity begin: %v",err);return};defer tx.Rollback()
 for i,a:=range ids {for _,b:=range ids[i+1:] {
  var count int
  err=tx.QueryRow("SELECT COUNT(DISTINCT account_id) FROM op_runs WHERE group_key=? AND account_id IN (?,?) AND finished=0",group,a,b).Scan(&count)
  if err!=nil{log.Printf("friend affinity eligibility: %v",err);return}
  if count!=2{continue}
  if _,err=tx.Exec(affinityDecaySQL+" AND user_id=? AND friend_id=?",a,b);err!=nil{log.Printf("friend affinity decay: %v",err);return}
  if _,err=tx.Exec("UPDATE friends SET affinity=LEAST(30,affinity+1),last_affinity_day=UTC_DATE(),affinity_decay_day=UTC_DATE() WHERE user_id=? AND friend_id=? AND (last_affinity_day IS NULL OR last_affinity_day<UTC_DATE())",a,b);err!=nil{log.Printf("friend affinity award: %v",err);return}
 }}
 if err=tx.Commit();err!=nil{log.Printf("friend affinity commit: %v",err)}
}
