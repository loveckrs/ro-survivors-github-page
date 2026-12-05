# 競技場長時間重播

單人競技場不會因遊玩超過 60 分鐘而拒收，也不會因開始距今超過一天，在開啟另一場時被清掉。伺服器仍檢查實際經過時間、合法輸入、每 30 幀的狀態雜湊、全部 40 隻頭目與原版引擎的勝利事件。只報擊殺數不會觸發單人獎品。

結算上傳後，驗證佇列及重播保存在 MariaDB；關掉瀏覽器不會取消驗證。成功時直接寄到普隆德拉郵差。上傳請求仍有 6 MiB 的技術上限，過大會回報 `413 replayTooLarge`。重播工作也有資源上限，隨證明長度延長至最多 90 分鐘，這不是遊玩時間上限。驗證器故障與超時重試最多三次；仍失敗則保留原驗證資料，不發獎；此場查詢會回報 `409 verificationFailedSaved`，不同於驗證服務未啟用。遊戲會在等待時間較長、檔案過大或保留重播待重試時提示，不會顯示成已發獎。

如排除 Chromium 或主機資源問題後需人工重試，可由 MariaDB 管理員針對受影響的單一帳號與場次，把有保存證明的 `failed` 工作重新排隊。只會再走原驗證流程：

```sql
UPDATE arena_runs
SET state='queued', attempts=0, available_at=UTC_TIMESTAMP()
WHERE account_id=? AND run_key=? AND state='failed' AND replay IS NOT NULL;
```
