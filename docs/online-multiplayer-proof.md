# 線上組隊戰鬥：獨立重播驗證設計

**狀態：設計，尚未接到正式玩法。** 目前組隊可以照原方式對戰。組隊競技場的房主／隊員確認及普通組隊掉落的出怪與機率核對，仍不是獨立戰鬥驗證。單人競技場已使用原引擎獨立重播；不能把單人的驗證結果或規則直接套給隊伍。本設計不改原版戰鬥、參與資格、獎品、掉落機率或投票規則，也不補猜原版未公開的獎品期限。

## 既有程式碼與信任邊界

- 原版前端 `build/main-B5fPZH1M.js` 的 `FU` 持有本頁的 `Is` 引擎，並經 `GG` 傳送和接收訊息。`FU.get replica`／`isHost` 決定模擬角色；`players()`、`partyScale()`、`gain()`、`expMult()` 均納入隊友。每人跑一份單人重播無法重建這些條件。
- `FU.sendMobs()` 從房主引擎分配當前權限世代的怪物 ID，發出出生、HP、位置、目標、死亡和消失。隊員的 `FU.applyMobs()` 直接採用這些資料。反向的 `FU.sendHits()` 把隊員引擎計算結果包成 `hits`，房主 `FU.onData()` 再呼叫 `Is.netHit/netCC/netKilled`；後端轉送這些訊息並不表示已驗證傷害。
- `me` 可影響隊友位置、血量、倒地、忙碌、復活及經驗值調整。`go` 經 `countFrom()/begin()` 啟動節奏，房主變更經 `hostChanged()/takeOver()/stepDown()` 重建同步狀態。`over` 或 `win` 是前端事件，不是伺服器對勝利的裁定。
- `backend/run_ws.go` 有帳號／房間驗證及權限轉發。組隊競技場的 `arena_group.go` 以及普通副本的 `group_verified_drops.go`／`reward_group_witness.go` 提供規則界限和觀測記錄，但紀錄所見的轉發結果不會變成可信戰鬥輸入。
- `party_durable.go`、`group_resume.go` 與 `tools/patch-group-resume.cjs` 處理房間及角色續玩。`POST /api/op {"op":"runstate",...}` 與既有續玩存檔仍可服務畫面與重連；用戶端提交的續玩角色／怪物狀態不得用作發獎或跳過重播的依據。

## 所需的最小新線路（提案）

1. **開場錨點**：伺服器透過已驗證隊伍與個人 `runKey` 鎖定出席名單和角色 ID，讀取各帳號正式的角色、裝備、寵物、成就／特權及原版難度、速度、關卡事件設定。保存引擎與資料清單雜湊、房間 ID、角色快照雜湊、房主世代及有版本的種子設定。必須分清原本控制戰鬥的種子與掉落種子；已存在的公開掉落種子不能替代戰鬥種子。
2. **限定用戶端輸入通道**：沿用登入後的 party WS，協商 proof v1。每人的封包只允許包含 `{epoch, seq, tick, input}`；帳號／房間從連線與租約取得，不由封包指定。內容限制為原版量化方向、技能／胸箱選擇、可合法操作的 Bank／Deity、復活或其他會改變遊戲狀態而非原版引擎自行派生的操作。技能與道具選擇由當前伺服器模擬的選單判定，不能提交獲得哪些能力、怪物位置、傷害、擊殺、掉落或血量。分段序號、單 tick 測試、有限向量範圍、去重和一份固定中立輸入規則，防止重送、補改舊幀或加速推進。
3. **權威交付線路**：伺服器按固定時間步數封存每批輸入，並由伺服器掌握原版網路事件要在哪個權限世代和 logical tick 投遞。威力、朝向、出生及死亡只從原版模擬送出。批次回條包含 `{epoch, acceptedSeq, sealedTick, checkpointID}`；它不是完成或領獎訊息。原有 WS 遊戲封包可留作權威模擬的畫面出口；在可驗證模式中，不能同時採用客戶端提交的同名戰鬥結果。
4. **續玩與遷移**：資料庫保存每個封存批次和由驗證器產生的快照；快照含引擎版本、全部角色和隊友網路狀態、RNG／待投遞事件、怪物 ID 對照、票選決定、上一個批次雜湊與世代。UI 續玩存檔分表／分來源。重連只能領取同帳號的新連線租約、讀取該權威快照及後續已封存批次。任何舊租約的輸入都被拒絕。
5. **房主變更**：伺服器按確認離線事件與固定席位順序為同一房間選定新房主並遞增世代。當 tick 被封存後，不接收舊房主通知。連到下一個權威幀時在原版模擬內呼叫相應的 `hostChanged()/takeOver()/stepDown()`，只允許新的權限世代驅動派生事件。若無法還原原版的完整換主持有狀態，只能標記該段未驗證，不能拿 UI 存檔當成可信快照。

## 原版引擎重播循環（草案）

不要把原引擎的多名玩家放入共享 `W` 與 `runCtx` 的同一個頁面模組。理想夾具由 2–4 個獨立 Chromium 頁面／Context 載入同一份原版 bundle。每頁起動同場 `Zi/Is`，停掉自主 ticker，接入不對外的 `FU/GG` 測試／驗證適配器。模擬包保留原版 schema；只從同一場其他可信 context 的 `FU.send*` 傳入 `FU.onData()`。所有頁面都要先確認載入完成；恢復前先復原完整狀態，再從已封存的最後一個 tick 重放。

```text
run = freeze(authoritative roster, original settings, build and seeds)
peers = start_isolated_original_engines(run)
for tick = checkpoint.tick + 1 ... until terminal:
    append_then_seal(authenticated inputs for tick, clock/control decisions)
    apply elected host change at tick boundary, if logged
    deliver previous sealed original-engine messages in canonical order
    for seat in fixed roster order:
        activate original runCtx for that seat
        apply legitimate raw input and pending dropdown/choice at valid phase
        advance Is.STEP and FU.update in the demonstrated original ordering
        append original generated packets as (epoch, tick, phase, seat, seq)
    route only generated packets at agreed phase of the next tick
    verify per-engine states + pending event stream; checkpoint periodically
    if original host game reports terminal:
        derive result from authoritative original state and end the round
commit terminal result keyed by (group, build, terminal state digest)
```

原版多人忙碌、掉線與異步畫面回呼何時暫停 tick，`FU.update` 與 `Is.tick` 的相位，以及「下一 tick」能否維持原本網路語意，必須由對照測試確定，而不是把上面偽碼當作規則。若自由執行的舊用戶端無法吻合，驗證模式需明確協商共同 tick 調度；不得事後從房主交來的最終畫面倒推輸入。可利用現有 `localReplayBrowser` 的私有連接入口與隔離機制，但目前單人 job 傳回一次結果，不是多引擎逐 tick 協調器。

## 交易、發獎與驗證畫面

- 競技場的伺服器結算須同時看到真正通關事件和所有 40 種合資格頭目。依原流程保持帳號級獎品一次，對符合資格者在一筆交易內寫入發獎憑證與不可交易的郵件。廣播通知必須在 commit 後。舊發放的收據與物品不重寫。
- 普通副本：從模擬實際死亡事件與原版掉落計票輸出推導擊殺次數、掉落索引和發現值、必要的稀有事件、候選物品、品質及其他掉落欄位；不能把舊 `loot/gloot` request body 的宣稱當成權威資料。保留需求／貪婪／放棄投票和既有領取流程；交易來源帳本只接受已正式結算的物品。
- 驗證工作排隊或資源不足不等於未通關、更不意味通過；用 `pending / verified / mismatch / unavailable` 區別。服務還未支援的房間不得顯示「已獨立驗證」。不要悄悄將現有玩家的舊場次標成新模式，亦不要新加超時即勝利或增發獎品的備援。
- 版本升級前保留既有玩法與發獎行為；建議先對受控測試場旁路核對，不寫任何背包、排行榜或郵件。達標後以新協定能力開啟，明確區分歷史見證和獨立驗證結果。

## 啟用前的最低驗收

| 情境 | 必須證明 |
| --- | --- |
| 2 人、4 人同場實際通關 | 每種大小以原版兩個以上隔離頁面跑完 40 隻頭目；再以空白 context 重放同一批合法輸入，逐段雜湊、死亡事件、最後勝利與敵人一致 |
| 發送來源截斷 | 偽造或刪除造成勝利的 `mobs/hits/win/over/me` 後，驗證器不讀取它們為輸入，不能改變 authoritative outcome；假輸入格式、未登入、跨房間或舊租約被拒 |
| 原版玩法相位 | 暫停選牌、倒地復活、掉落與胸箱、難度變化、不同種子及按鍵序列皆可重播，不漏原版事件；若還未支援的行為被觸發，不生成假驗證結果 |
| 重新連線／換主／重啟 | 看守租約與世代一致；重啟從權威快照恢復，相同後續輸入給予完全相同勝利和掉落；過期輸入或竄改續玩快照不能改變結果 |
| 普通副本 | 驗證完整擊殺、頭目群組、稀有事件、掉落欄位及既有分配；零實際擊殺加偽造上報不能增加裝備或卡片 |
| 結算競爭與運作成本 | 同一場多次重送不會多寄或多領；不同場對同一帳號競爭也只寄一次競技場獎品；工作中斷後可安全重試，資源不足沒有發獎捷徑 |

現有單人 Chromium 夾具可證明原本戰鬥引擎能重播單人 40 頭目通關；旁路記錄 `FU.sendMobs()` 能驗證封包形狀。這兩者都沒有啟動可信的第二個角色引擎，不是組隊端到端驗證。
