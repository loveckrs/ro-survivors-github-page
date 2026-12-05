# 公開服無盡塔排行榜

玩家照原本方式進塔。結算後先顯示等待重播；後端另啟動無視窗的 Edge、Chrome 或 Chromium，使用伺服器的同一份遊戲前端、開場角色快照、亂數種子、操作和選卡重播，不會採信玩家直接填報的分數。每個檢查點和最終分數、樓層、塔點都相符才入帳。一般模式的通過成績進既有月榜／總榜；逐層模式保留通過的樓層、選卡與塔點，但不混入一般模式排行。舊版未驗證的個人成績不會補進榜。

- 無盡塔遊玩中收到郵件時，會沿用原版的「有新信」遊戲提示。提示不含郵件內容，也不暫停戰鬥或改動存檔；郵件仍到普隆德拉郵差領取。

## Windows 伺服器

1. Pull `本地部署V1.0` 並重啟本地後端。安裝 Microsoft Edge 或 Google Chrome；後端會自動尋找一般安裝路徑。
2. 若是自訂安裝路徑，在啟動後端的同一個 PowerShell 設定環境變數，例如：
   ```powershell
   $env:RO_TOWER_BROWSER = "C:\Program Files (x86)\Microsoft\Edge\Application\msedge.exe"
   ```
3. 後端日誌應出現「無盡塔排行榜重播驗證已啟動」。若資料庫使用者無建表權限，由 MariaDB 管理員在 `ro_survivors` 執行 `backend/endless_verify_schema.sql` 再重啟。
4. 遊戲使用原本對外網址；驗證器只在後端本機 `127.0.0.1` 臨時開啟，**不用開防火牆埠或新增對外轉發**。運行資料夾需保留完整前端素材。

驗證每次處理一場，長場次可能要等候。瀏覽器或素材缺失時不會放行未驗證成績；失敗原因可在後端日誌查看。這個驗證範圍是塔內戰鬥與結算，不是對其他遊戲模式、舊角色資料來源或所有遊戲內道具的全面驗證。

## 測試

- MariaDB：`RO_TRADE_TEST_DSN` 只指向隔離測試庫，再執行 `go test -race ./...`。
- 真正瀏覽器重播：本機有完整前端資源時，用 `RO_TOWER_TEST_BROWSER` 指定 Edge、Chrome 或 Chromium，執行 `go test -run TestTowerRankBrowserReplay -v`。測試用原版遊戲引擎重播同一批操作兩次，檢查結果吻合、改掉分數後無法驗證。
