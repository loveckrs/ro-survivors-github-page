# 本地後端 API 接入狀態

範圍：`本地部署V1.0`，以 `d7dce47` 為盤點基準。對照遊戲前端打包檔中的 HTTP / WebSocket 呼叫與 Go 後端的路由、分支和資料庫寫入。這是原始碼盤點，不代表測過原站服務或現場部署。

## 普通單人副本掉落

已接入普隆德拉原野、普隆德拉地下水道、失事輪、柏伊亞嵐島、斐揚森林、斐揚洞穴。前端繼續使用 `/api/run` 與 `/api/op` 的原有資料格式；後端為每場發固定種子和本地掉落上限，結算時按地圖、怪物出現時間、索引及原本的亂數公式重算裝備與卡片。重送同一場只會拿到原結算，不重複增加物品。

本輪修正後的新結算沿用原版交易資格：可交易裝備首次穿戴後綁定，收到的裝備或卡片不可再次交易。既有綁定資產不追溯解綁。本地後端仍按種子、地圖、時間和索引重算掉落並防重領，但不等於有原站的完整戰鬥驗證。組隊掉落池、節慶與無盡塔實戰未切換。

服務啟動會自動建立 `op_solo_drop_runs`。若資料庫帳號無建表權限，請先在 `ro_survivors` 執行 `backend/solo_drop_schema.sql`。怪物與掉落資料可用 `tools/extract-solo-drops.cjs` 從所附的 JavaScript 資料更新。

## 上一輪接入紀錄

| 範圍 | 目前狀態 |
| --- | --- |
| 商店、鐵匠、節慶、珠寶 | 接入 `buy`、`buyWeapon`、`refine`、`gacha`、`incense`、`jcraft`、`jbreak`、`jset`、`junset`，沿用前端現有價格、成功率與節慶規則。 |
| 郵件 | 可讀取、標示已讀、領附件和刪除；附件與存檔同一筆 MariaDB 交易，不能重領。沒有新增公開發信入口。 |
| 帳號救援 | 支援原版安全問題、永久放棄救援、驗證答案及一次性重設憑證。舊帳號若已標示放棄，不會擅自重新開啟。 |
| 廣場 | 接入頻道清單、換頻、聊天訂閱和跨頻好友組隊。 |
| 劇情和副本 | 同帳號已有其他角色通過時可跳過指定劇情；稀有王按原版條件每場只判定一次。組隊投票及領取防重複已補強，但正式副本掉落仍不是原版完整表。 |
| 無盡塔與排行榜 | 已接上設定、強化、重置及讀取已驗證排行榜資料。無盡塔實戰、續戰、成績驗證及後台重播仍缺原站伺服器實作；排行榜不接受前端自報成績。 |
| 競技場獎勵與正式掉落 | 仍缺原站的戰鬥驗證與發獎規則，不能用瀏覽器自報擊殺直接發獎。 |
| 遙測 | `crash`、`visit`、`env` 現在只保存本機每日總數，無原站外部遙測或個人裝置識別。 |

缺少的原版伺服器程式不在公開的前端備份中。無驗證的獎勵不會列入可交易資產。

### 資料庫

後端啟動時自動建立新資料表。沒有 `CREATE` 權限時，由 MariaDB 管理員在 `ro_survivors` 資料庫執行 `backend/op_schema.sql`、`backend/mail_schema.sql`、`backend/recovery_schema.sql`、`backend/endless_schema.sql`、`backend/local_metrics.sql`，再重啟後端。

## 本輪修正前的盤點（歷史紀錄）

下列 HTTP 路徑未在 Go 後端註冊，會落到通用 `501 not_implemented`。已註冊的 `POST /api/op` 若收到缺少的操作，則回 `501 notImplemented`。

| 功能 | 前端使用、後端未接的項目 |
| --- | --- |
| 商店、鐵匠 | `POST /api/op`：`buy`（買礦石）、`buyWeapon`、`refine` |
| 扭蛋、活動 | `POST /api/op`：`gacha`（查詢與抽取）、`incense` |
| 珠寶 | `POST /api/op`：`jcraft`、`jbreak`、`jset`、`junset`（製作、分解、鑲嵌、拆除） |
| 其他操作 | `POST /api/op`：`mail`（領附件）、`towerReset` |
| 無盡塔、排行榜 | `GET /api/endless`、`GET /api/ladder`；`POST /api/endless/upgrade`、`/api/endless/floors/reset`、`/api/endless/skills`；另有後台用的 `GET /api/admin/endless-run/{id}` |
| 領獎、稀有掉落 | `POST /api/arena-prize`、`POST /api/rare` |
| 帳號救援 | `POST /api/questions`、`/api/questions/decline`、`/api/recover/check`、`/api/recover`；本地版登入、註冊目前把救援狀態回成 `declined` |
| 廣場頻道 | `GET /api/lobbies`；`/ws` 的 `channels`、`hop`、`chatLang` 沒有處理。後端現在只依握手網址的 `l` 選房間 |
| 跨頻邀請 | `/ws` 的 `partyInviteFar`、`partyReplyFar`、`partyJoinFar`。同頻邀請、就緒與組隊進場已有 |
| 無盡塔即時協定 | 前端在 `/ws?l=1&endless=1` 使用 `start` 和獨立的塔內訊息；本地 `/ws` 沒有這個模式，只接受廣場的 `hello` 握手 |

## 已有入口，但只接一部分

- **副本進度與獎勵**：`POST /api/run` 可登記關卡，`skip:true` 明確回 501，無法略過劇情。 `runstate`、`tick`、`loot`、`gloot`、`gview`、`gpick`、`gclaim` 已有路由與落庫，但目前獎勵是基礎裝備池；沒有照原版怪物、頭目、關卡掉落生成卡片等戰利品。 `tick` 保存回報，不等於在伺服器重演或驗證完整戰鬥。
- **郵件**：`GET /api/mail` 固定回空信箱，`POST /api/mail/read` 只回成功，`POST /api/mail/delete` 固定回找不到；沒有郵件持久化與領附件流程。
- **商人販賣**：`sell` 已實作，但只受理後端驗證來源的物品；舊存檔匯入的資產不會變成可交易餘額。
- **其他占位回應**：`POST /api/env`、`/api/crash`、`/api/visit` 只回成功，沒有相應資料處理。廣場的 `report` 目前記錄日誌，沒有完整的後台處理。
- **多人與交易**：`/ws-run` 有組隊關卡同步，不等於無盡塔協定。廣場交易已接上報價、鎖定、確認、取消、MariaDB 結算與背包同步。卡片結算可用，但目前本地副本沒有實際的卡片來源。
- **已接的基礎功能**：註冊、登入、登出、存檔、角色名稱、配裝預設、同頻組隊、好友親密度。

## 建議順序

1. 先補正式副本掉落和發放。讓現有 `loot`、`gclaim` 真正產出可用裝備與卡片，也能直接把經後端驗證的物品接進交易。
2. 再補郵件與商店、精煉。這幾項共用存檔與道具帳目，連同附件不可重領一起驗證。
3. 將無盡塔、競技場與排行榜分開做。不要用只回成功的路由替代進度、領獎或排行榜計算。
