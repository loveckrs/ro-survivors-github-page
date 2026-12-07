package main

import (
 "context"
 "database/sql"
 "encoding/json"
 "log"
 "net/http"
 "os"
 "os/signal"
 "os/exec"
 "runtime"
 "strings"
 "path/filepath"
 "time"

 "github.com/go-sql-driver/mysql"
)

func main() {
 password, ok := os.LookupEnv("RO_DB_PASSWORD")
 if !ok { log.Fatal("RO_DB_PASSWORD is required") }
 onlinePilot := os.Getenv("RO_ONLINE_PILOT") == "1"
 listenAddr, database := ":8080", "ro_survivors"
 if onlinePilot {
  listenAddr, database = "127.0.0.1:8081", "ro_survivors_online_test"
 }
 root, err := filepath.Abs("../ro-survivors-frontend-2026-12-02")
 if err != nil { log.Fatal(err) }
 if _, err = os.Stat(filepath.Join(root,"index.html")); err != nil { log.Fatal(err) }
 cfg := mysql.NewConfig()
 cfg.User = "ro_game"
 cfg.Passwd = password
 cfg.Net = "tcp"
 cfg.Addr = "127.0.0.1:3306"
 cfg.DBName = database
 cfg.ParseTime = true
 cfg.Timeout = 5*time.Second
 cfg.ReadTimeout = 10*time.Second
 cfg.WriteTimeout = 10*time.Second
 db, err := sql.Open("mysql",cfg.FormatDSN())
 if err != nil { log.Fatal(err) }
 defer db.Close()
 db.SetMaxOpenConns(10)
 db.SetMaxIdleConns(5)
 db.SetConnMaxLifetime(3*time.Minute)
 ctx,cancel := context.WithTimeout(context.Background(),5*time.Second)
 err = db.PingContext(ctx)
 cancel()
 if err != nil { log.Fatal("MariaDB connection failed: ",err) }
 log.Printf("MariaDB connected: %s",database)
 version := "本地版本"
 ctxVersion, cancelVersion := context.WithTimeout(context.Background(),3*time.Second)
 if b,e := exec.CommandContext(ctxVersion,"git","log","-1","--format=%cs · %h").Output(); e==nil { version="v"+strings.ReplaceAll(strings.TrimSpace(string(b)),"-",".") }
 cancelVersion()
 mux := http.NewServeMux()
 mux.HandleFunc("GET /api/version",func(w http.ResponseWriter,r *http.Request){
  w.Header().Set("Content-Type","application/json")
  w.Header().Set("Cache-Control","no-store")
  json.NewEncoder(w).Encode(map[string]string{"version":version})
 })
 if err:=opSchema(db);err!=nil {log.Fatal(err)}
 if err:=tradeSchema(db);err!=nil {log.Fatal(err)}
 if err:=tradeModeSchema(db);err!=nil {log.Printf("交易模式切換未啟用；請由 MariaDB 管理員執行 backend/trade_mode_schema.sql: %v",err)}
 if err:=mailSchema(db);err!=nil {log.Fatal(err)}
 if err:=seedOpenTradeRecovery(context.Background(),db);err!=nil {log.Printf("舊裝備與卡片開放交易初始化未完成；請確認 backend/trade_mode_schema.sql 並重啟：%v",err)}
 if err:=localMetricsSchema(db);err!=nil {log.Fatal(err)}
 if err:=recoverySchema(db);err!=nil {log.Fatal(err)}
 if err:=endlessSchema(db);err!=nil {log.Fatal(err)}
 if err:=arenaSchema(db);err!=nil {log.Fatal(err)}
 if err:=arenaGroupSchema(db);err!=nil {log.Printf("組隊競技場發獎暫停；請由 MariaDB 管理員執行 backend/arena_group_schema.sql: %v",err)}
 if err:=adminModerationSchema(db);err!=nil {log.Printf("管理處置暫停；請由 MariaDB 管理員執行 backend/admin_moderation_schema.sql: %v",err)}
 mux.HandleFunc("GET /status.json",publicNotice(db))
 runs:=newRunHub(db)
 // The browser's resume snapshot is not authoritative combat evidence.
 // Keep the recovery pilot off on public servers until party verification is ready.
 if onlinePilot {
  // Isolated trial: do not expose the incomplete replay path on the live listener.
  normalProofRoutes(mux,db)
  if err:=partyDurableSchema(db);err!=nil {
   log.Printf("組隊續戰測試未啟用；請由 MariaDB 管理員執行 backend/party_durable_schema.sql: %v",err)
  } else {
   partyDurableRoutes(mux,db,runs)
   log.Printf("組隊資料庫續戰測試已啟用；請勿用於正式發獎")
  }
 }
 accountRoutes(mux, db)
 gameRoutes(mux, db,runs)
 endlessRoutes(mux,db)
 opRoutes(mux,db,runs)
 multiplayerRoutes(mux,db,runs)
 mux.HandleFunc("/api/health",func(w http.ResponseWriter,r *http.Request){
  ctx,cancel := context.WithTimeout(r.Context(),2*time.Second)
  defer cancel()
  w.Header().Set("Content-Type","application/json")
  w.Header().Set("Cache-Control","no-store")
  ok := db.PingContext(ctx)==nil
  if !ok { w.WriteHeader(http.StatusServiceUnavailable) }
  json.NewEncoder(w).Encode(map[string]bool{"ok":ok,"database":ok})
 })
 mux.HandleFunc("/api/",func(w http.ResponseWriter,r *http.Request){
  w.Header().Set("Content-Type","application/json")
  w.WriteHeader(http.StatusNotImplemented)
  json.NewEncoder(w).Encode(map[string]string{"error":"not_implemented"})
 })
 stop,release := signal.NotifyContext(context.Background(),os.Interrupt)
 defer release()
 frontendReleaseRoutes(mux,root,stop)
 server := &http.Server{Addr:listenAddr,Handler:publicGameGate(db,mux),ReadHeaderTimeout:5*time.Second,ReadTimeout:30*time.Second,WriteTimeout:30*time.Second,IdleTimeout:60*time.Second}
 if err:=adminReportsSchema(db);err!=nil {log.Printf("玩家檢舉暫停；請由 MariaDB 管理員執行 backend/admin_schema.sql: %v",err)}
 var admin *http.Server
 if !onlinePilot && os.Getenv("RO_ADMIN_DISABLED")!="1" {
  admin,err=adminServer(db,root,version,stop,release)
  if err!=nil {
   if runtime.GOOS=="windows" && os.Getenv("RO_ADMIN_NO_OPEN")!="1" {log.Fatalf("本機管理台未能啟動，遊戲後端不會開始監聽：%v",err)}
   log.Printf("遊戲仍會啟動，但本機管理台未啟動: %v",err)
  } else {defer admin.Close()}
 }
 go maintainAdminReplayRetention(stop,db)
 if runs.durableEnabled {go maintainDurablePartyRetention(stop,db)}
 startTowerRanking(stop,db,root)
 startArenaRanking(stop,db,root)
 if onlinePilot {startNormalProof(stop,db,root)}
 if onlinePilot {
  log.Printf("測試用 HTTP listening on %s",server.Addr)
 } else {
  log.Println("HTTP listening on 0.0.0.0:8080")
 }
 if err:=serveGameUntilStopped(stop,server,server.ListenAndServe); err!=nil {
  release()
  log.Fatal(err)
 }
}
