[CmdletBinding()]
param(
    [string]$BaseAddress,
    [int]$BackendPid,
    [switch]$SmokeTest
)

$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName PresentationFramework, PresentationCore, WindowsBase, System.Net.Http, System.Data
$reader = [System.Xml.XmlReader]::Create((Join-Path $PSScriptRoot 'admin-desktop.xaml'))
try { $window = [System.Windows.Markup.XamlReader]::Load($reader) }
finally { $reader.Dispose() }

$ui = @{}
foreach ($name in @('RefreshButton','VersionLabel','DbValue','BrowserValue','ReportsValue','TowerValue','ArenaValue','Tabs','ReportTab','TowerTab','ReportFilter','ReportGrid','TowerGrid','NoticeLabel','ReportDetail','ReviewedButton','DismissButton','ReopenButton','ViewButton','RetryButton',
    'ModerateReportButton','ModerationTab','AccountGrid','AccountDetail','AccountSearch','SearchAccountButton','ModerationMinutes','ModerationReason','BanButton','UnbanButton','MuteButton','UnmuteButton',
    'NoticeTab','ActiveNoticeLabel','NoticeMode','NoticeMessage','NoticeMinutes','NoticeReason','PublishNoticeButton','AuditGrid','ArenaTab','ArenaFilter','ArenaGrid','ArenaDetail','TradeModeTab','TradeModeStatus','TradeModeChoice','ApplyTradeModeButton','TradeRulesPreset','TradeRulesFields','TradeRulesStatus','TradeBalanceEnabled','TradeBalancePercent','TradeAge','TradeDaily','TradeGear0','TradeGear1','TradeGear2','TradeGear3','TradeGear4','TradeCard0','TradeCard1','TradeCard2')) {
    $ui[$name] = $window.FindName($name)
    if ($null -eq $ui[$name]) { throw "Missing desktop control: $name" }
}

function New-GridTable([string[]]$Fields) {
    $table = [System.Data.DataTable]::new()
    foreach ($field in $Fields) { [void]$table.Columns.Add($field, [string]) }
    # DataTable implements IEnumerable; don't let PowerShell enumerate its rows.
    return ,$table
}

$reportFields = @('Id','State','StateText','Reporter','Target','Reason','Created','Reviewed','ReporterId','TargetId')
$towerFields = @('Id','Mode','Wave','StateText','Attempts','Verdict','Created','HasReplay','CanRetry')
$accountFields = @('Id','Name','BanText','MuteText','Created','Banned','Muted','BanReason','MuteReason')
$auditFields = @('Id','Created','ActionText','Target','Until','Details')
$arenaFields = @('Id','Name','StateText','Details','Created','Identifier')

function Set-Grid($Grid, [System.Data.DataTable]$Table) {
    $old = $Grid.SelectedItem
    $previousId = if ($old -is [System.Data.DataRowView]) { [string]$old['Id'] } else { '' }
    $Grid.ItemsSource = $Table.DefaultView
    if ($previousId) {
        foreach ($item in $Table.DefaultView) {
            if ($item['Id'] -eq $previousId) { $Grid.SelectedItem = $item; break }
        }
    }
}

if ($SmokeTest) {
    # Windows-only, no database or secret: check real WPF layout and grid binding.
    $table = New-GridTable $reportFields
    $row = $table.NewRow()
    $row['Id'] = '42'
    $row['Reason'] = '檢舉測試'
    [void]$table.Rows.Add($row)
    Set-Grid $ui.ReportGrid $table
    $window.Show()
    $window.UpdateLayout()
    $ui.ReportGrid.SelectedIndex = 0
    if ($ui.ReportGrid.SelectedItem['Reason'] -ne '檢舉測試') { throw 'WPF binding smoke test failed' }
    foreach ($fixture in @(
        @{ Tab=$ui.ModerationTab; Grid=$ui.AccountGrid; Fields=$accountFields; Column='Name' },
        @{ Tab=$ui.NoticeTab; Grid=$ui.AuditGrid; Fields=$auditFields; Column='Details' },
        @{ Tab=$ui.ArenaTab; Grid=$ui.ArenaGrid; Fields=$arenaFields; Column='StateText' })) {
        $fixtureTable = New-GridTable $fixture.Fields
        $fixtureRow = $fixtureTable.NewRow()
        $fixtureRow['Id'] = '1'
        $fixtureRow[$fixture.Column] = '本機測試'
        [void]$fixtureTable.Rows.Add($fixtureRow)
        $ui.Tabs.SelectedItem = $fixture.Tab
        Set-Grid $fixture.Grid $fixtureTable
        $window.UpdateLayout()
        $fixture.Grid.SelectedIndex = 0
        if ($fixture.Grid.SelectedItem[$fixture.Column] -ne '本機測試') { throw 'WPF binding smoke test failed' }
    }
    $window.Close()
    Write-Output 'Windows WPF controls and grid binding passed'
    return
}

if ($BaseAddress -notmatch '\Ahttp://127\.0\.0\.1:[1-9][0-9]{0,4}\z') { throw 'Invalid local address' }
$key = [Console]::ReadLine()
if ($key -notmatch '\A[0-9a-f]{48}\z') { throw 'The backend did not pass a desktop session key' }

$transport = [System.Net.Http.HttpClientHandler]::new()
$transport.AllowAutoRedirect = $false
$transport.UseProxy = $false
$transport.UseCookies = $false
$client = [System.Net.Http.HttpClient]::new($transport)
$client.BaseAddress = [uri]($BaseAddress + '/')
$client.Timeout = [TimeSpan]::FromSeconds(9)
$client.MaxResponseContentBufferSize = 1048576
$client.DefaultRequestHeaders.Authorization = [System.Net.Http.Headers.AuthenticationHeaderValue]::new('Bearer', $key)
[void]$client.DefaultRequestHeaders.TryAddWithoutValidation('Origin', $BaseAddress)
Remove-Variable key
if ($BackendPid -le 0) { throw 'Missing backend process' }
$backendProcess = [Diagnostics.Process]::GetProcessById($BackendPid)

$states = @{ open='待處理'; reviewed='已審閱'; dismissed='已駁回'; queued='等待中'; working='驗證中'; verified='通過'; rejected='未通過'; failed='驗證失敗'; unread='未讀'; read='已讀未領'; claimed='已領取'; deleted='已刪除' }
$noticeStates = @{ ok='正常營運'; info='公告'; warn='維護預告'; maintenance='維護中' }
$moderationActions = @{ ban='封鎖帳號'; unban='解除封鎖'; mute='禁言'; unmute='解除禁言'; notice_ok='恢復營運／清除'; notice_info='發佈公告'; notice_warn='發佈維護預告'; notice_maintenance='進入維護' }
$verdicts = @{ replay_match='重播相符'; replay_mismatch='重播與回報不符'; worker_failed='驗證器未完成'; worker_retry='等待自動重試'; admin_retry='管理員已重新排程' }
$messages = @{
    database='無法讀取資料庫，請查看後端日誌。'
    reportsUnavailable='檢舉資料表未就緒。請由資料庫管理員執行 backend/admin_schema.sql。'
    accountMissing='帳號已不存在，請重新整理。'
    bad='表單內容無效。請檢查輸入後再試。'
    conflict='狀態已變更或不符合操作條件，請重新整理。'
    tradeModeChanged='交易設定剛被更新，請重新整理後再套用。'
    tradeModeSchema='交易規則資料表尚未就緒，請由 MariaDB 管理員建立後重新整理。'
    tradeRules='交易規則欄位不完整或數字超出範圍，未套用。'
    mode='選擇的交易模式無效，未套用。'
    replayMissing='這場沒有可用的重播，或已超過保留期間。'
    viewers='已開啟兩個重播檢視器，請稍後再試。'
    viewer='無法啟動重播檢視器，請查看後端日誌。'
    key='與後端的管理連線已失效，請重新啟動後端。'
}
$script:pending = $null
$script:connected = $false
$script:refreshAgain = $false
$script:lastRefresh = [DateTime]::MinValue
$script:tradeMode = $null
$script:flashUntil = [DateTime]::MinValue

function Local-Time($Value) {
    if (-not $Value) { return '' }
    try { return ([DateTimeOffset]::Parse([string]$Value)).LocalDateTime.ToString('MM/dd HH:mm') }
    catch { return '' }
}
function Show-Notice([string]$Text, [bool]$IsError = $false) {
    $ui.NoticeLabel.Text = $Text
    if ($IsError) { $ui.NoticeLabel.Foreground = [System.Windows.Media.Brushes]::DarkRed }
    else { $ui.NoticeLabel.Foreground = [System.Windows.Media.Brushes]::MidnightBlue }
}

function Set-ControlState {
    $ready = $script:connected -and ($null -eq $script:pending)
    $report = $ui.ReportGrid.SelectedItem
    $hasReport = $report -is [System.Data.DataRowView]
    $ui.ReviewedButton.IsEnabled = $ready -and $hasReport -and ($report['State'] -eq 'open')
    $ui.DismissButton.IsEnabled = $ready -and $hasReport -and ($report['State'] -eq 'open')
    $ui.ReopenButton.IsEnabled = $ready -and $hasReport -and ($report['State'] -ne 'open')
    $ui.ModerateReportButton.IsEnabled = $ready -and $hasReport
    if ($hasReport) {
        $reviewedAt = if ($report['Reviewed']) { "｜處理於 " + $report['Reviewed'] } else { '' }
        $reason = if ($report['Reason']) { $report['Reason'] } else { '（未填原因）' }
        $ui.ReportDetail.Text = "檢舉帳號 $($report['ReporterId']) → $($report['TargetId'])$reviewedAt" + [Environment]::NewLine + $reason
    } else {
        $ui.ReportDetail.Text = '選擇一筆檢舉來看詳細資料。'
    }
    $tower = $ui.TowerGrid.SelectedItem
    $hasTower = $tower -is [System.Data.DataRowView]
    $ui.ViewButton.IsEnabled = $ready -and $hasTower -and ($tower['HasReplay'] -eq 'yes')
    $ui.RetryButton.IsEnabled = $ready -and $hasTower -and ($tower['CanRetry'] -eq 'yes')
    $account = $ui.AccountGrid.SelectedItem
    $hasAccount = $account -is [System.Data.DataRowView]
    $ui.BanButton.IsEnabled = $ready -and $hasAccount
    $ui.UnbanButton.IsEnabled = $ready -and $hasAccount -and ($account['Banned'] -eq 'yes')
    $ui.MuteButton.IsEnabled = $ready -and $hasAccount
    $ui.UnmuteButton.IsEnabled = $ready -and $hasAccount -and ($account['Muted'] -eq 'yes')
    $ui.AccountDetail.Text = if ($hasAccount) {
        $ban = if ($account['BanReason']) { "｜封鎖原因：$($account['BanReason'])" } else { '' }
        $mute = if ($account['MuteReason']) { "｜禁言原因：$($account['MuteReason'])" } else { '' }
        "帳號 #$($account['Id']) $($account['Name'])$ban$mute"
    } else { '選擇帳號後才可管理。' }
    $ui.ApplyTradeModeButton.IsEnabled = $ready -and $null -ne $script:tradeMode -and $script:tradeMode.ready
    $ui.TradeRulesPreset.IsEnabled = $ui.ApplyTradeModeButton.IsEnabled -and $script:tradeMode.rulesReady
    $ui.TradeRulesFields.IsEnabled = $ui.TradeRulesPreset.IsEnabled -and $ui.TradeRulesPreset.SelectedItem.Tag -eq 'custom'
    $ui.TradeRulesFields.Visibility = if ($ui.TradeRulesPreset.SelectedItem.Tag -eq 'custom') { 'Visible' } else { 'Collapsed' }
    $ui.TradeBalancePercent.IsEnabled = $ui.TradeBalanceEnabled.IsChecked -eq $true
    $ui.PublishNoticeButton.IsEnabled = $ready
    $mode = [string]$ui.NoticeMode.SelectedItem.Tag
    $ui.NoticeMessage.IsEnabled = $mode -ne 'ok'
    $ui.NoticeMinutes.IsEnabled = $mode -eq 'warn'
    $arena = $ui.ArenaGrid.SelectedItem
    $ui.ArenaDetail.Text = if ($arena -is [System.Data.DataRowView]) { [string]$arena['Identifier'] } else { '選擇一筆紀錄可查看場次或郵件編號。' }
    $ui.RefreshButton.IsEnabled = $null -eq $script:pending
}
function Start-Api([string]$Kind, [string]$Path, [bool]$Post = $false, [string]$Json = '{}') {
    if ($null -ne $script:pending) { return }
    if ($Post) {
        $content = [System.Net.Http.StringContent]::new($Json, [Text.Encoding]::UTF8, 'application/json')
        $task = $client.PostAsync('console/' + $Path, $content)
    } else {
        $content = $null
        $task = $client.GetAsync('console/' + $Path)
    }
    $script:pending = @{ Kind = $Kind; Task = $task; Content = $content }
    Set-ControlState
}
function Start-Refresh {
    if ($null -ne $script:pending) { $script:refreshAgain = $true; return }
    $script:refreshAgain = $false
    $script:lastRefresh = [DateTime]::UtcNow
    Start-Api 'status' 'status'
}
function Load-SelectedTab {
    if ($ui.Tabs.SelectedItem -eq $ui.TowerTab) { Start-Api 'tower' 'tower' }
    elseif ($ui.Tabs.SelectedItem -eq $ui.ModerationTab) { Start-Api 'accounts' ('accounts?q=' + [uri]::EscapeDataString($ui.AccountSearch.Text.Trim())) }
    elseif ($ui.Tabs.SelectedItem -eq $ui.NoticeTab) { Start-Api 'notice' 'notice' }
    elseif ($ui.Tabs.SelectedItem -eq $ui.TradeModeTab) { Start-Api 'trade-mode' 'trade-mode' }
    elseif ($ui.Tabs.SelectedItem -eq $ui.ArenaTab) {
        $mode = [string]$ui.ArenaFilter.SelectedItem.Tag
        if ($mode -notin @('solo','group','mail')) { $mode = 'solo' }
        Start-Api ('arena-' + $mode) ('arena?mode=' + $mode)
    }
    else {
        $filter = [string]$ui.ReportFilter.SelectedItem.Tag
        if ($filter -notin @('open','reviewed','dismissed','all')) { $filter = 'open' }
        Start-Api 'reports' ('reports?state=' + $filter)
    }
}
function Set-Reports($Data) {
    $table = New-GridTable $reportFields
    foreach ($entry in $Data) {
        if ($null -eq $entry) { continue }
        $r = $table.NewRow()
        $r['Id'] = [string]$entry.ID
        $r['State'] = [string]$entry.State
        $r['StateText'] = [string]$states[$r['State']]
        $r['Reporter'] = [string]$entry.Reporter
        $r['Target'] = [string]$entry.Target
        $r['Reason'] = [string]$entry.Reason
        $r['Created'] = Local-Time $entry.CreatedAt
        $r['Reviewed'] = Local-Time $entry.ReviewedAt
        $r['ReporterId'] = [string]$entry.ReporterID
        $r['TargetId'] = [string]$entry.TargetID
        [void]$table.Rows.Add($r)
    }
    Set-Grid $ui.ReportGrid $table
}
function Set-Tower($Data) {
    $table = New-GridTable $towerFields
    foreach ($entry in $Data) {
        if ($null -eq $entry) { continue }
        $r = $table.NewRow()
        $r['Id'] = [string]$entry.ID
        $r['Mode'] = if ($entry.Mode -eq 'floors') { '逐層模式' } else { '一般模式' }
        $r['Wave'] = [string]$entry.Wave
        $r['StateText'] = [string]$states[[string]$entry.State]
        $r['Attempts'] = [string]$entry.Attempts
        $r['Verdict'] = [string]$verdicts[[string]$entry.Verdict]
        $r['Created'] = Local-Time $entry.CreatedAt
        $r['HasReplay'] = if ($entry.HasReplay) { 'yes' } else { 'no' }
        $r['CanRetry'] = if ($entry.CanRetry) { 'yes' } else { 'no' }
        [void]$table.Rows.Add($r)
    }
    Set-Grid $ui.TowerGrid $table
}

function Set-Accounts($Data) {
    $table = New-GridTable $accountFields
    foreach ($entry in $Data) {
        if ($null -eq $entry) { continue }
        $r = $table.NewRow()
        $r['Id'] = [string]$entry.ID
        $r['Name'] = [string]$entry.Name
        $r['BanText'] = if (-not $entry.Banned) { '—' } elseif ($entry.BanUntil) { Local-Time $entry.BanUntil } else { '永久' }
        $r['MuteText'] = if (-not $entry.Muted) { '—' } elseif ($entry.MuteUntil) { Local-Time $entry.MuteUntil } else { '永久' }
        $r['Banned'] = if ($entry.Banned) { 'yes' } else { 'no' }
        $r['Muted'] = if ($entry.Muted) { 'yes' } else { 'no' }
        $r['BanReason'] = [string]$entry.BanReason
        $r['MuteReason'] = [string]$entry.MuteReason
        $r['Created'] = Local-Time $entry.CreatedAt
        [void]$table.Rows.Add($r)
    }
    Set-Grid $ui.AccountGrid $table
}

function Set-ModerationAudit($Data) {
    $table = New-GridTable $auditFields
    foreach ($entry in $Data) {
        if ($null -eq $entry) { continue }
        $r = $table.NewRow()
        $r['Id'] = [string]$entry.ID
        $r['Created'] = Local-Time $entry.CreatedAt
        $r['ActionText'] = [string]$moderationActions[[string]$entry.Action]
        $r['Target'] = if ($entry.AccountID) { "$($entry.AccountName) #$($entry.AccountID)" } else { '全服' }
        $r['Until'] = if ($entry.ExpiresAt) { Local-Time $entry.ExpiresAt } elseif ($entry.Action -in @('ban','mute')) { '永久' } else { '' }
        $r['Details'] = if ($entry.Message) { "$($entry.Reason)｜$($entry.Message)" } else { [string]$entry.Reason }
        [void]$table.Rows.Add($r)
    }
    Set-Grid $ui.AuditGrid $table
}

function Set-ArenaHistory($Data, [string]$Mode) {
    $table = New-GridTable $arenaFields
    foreach ($entry in $Data) {
        if ($null -eq $entry) { continue }
        $r = $table.NewRow()
        $r['Id'] = "$Mode/$($entry.AccountID)/$($entry.ID)"
        $r['Created'] = Local-Time $entry.CreatedAt
        if ($Mode -eq 'group') {
            $r['Name'] = "$($entry.Name) #$($entry.HostID)"
            $r['StateText'] = if (-not $entry.Cleared) { '未符合通關條件' } elseif ($entry.Confirmed -ge 2 -and $entry.HostConfirmed) { '已相互確認' } else { '等待隊員確認' }
            $r['Details'] = "資格 $($entry.Eligible) 人，已確認 $($entry.Confirmed) 人"
            $r['Identifier'] = "組隊場次：$($entry.ID)"
        } else {
            $r['Name'] = "$($entry.Name) #$($entry.AccountID)"
            $r['StateText'] = [string]$states[[string]$entry.State]
            if ($Mode -eq 'mail') {
                $source = switch ([string]$entry.Mode) { 'solo' { '單人' }; 'group' { '組隊' }; default { '未分類' } }
                $claimed = if ($entry.ClaimedAt) { "｜領取：$(Local-Time $entry.ClaimedAt)" } else { '' }
                $r['Details'] = "郵件 #$($entry.ID)｜來源：$source$claimed"
                $r['Identifier'] = "獎勵郵件：#$($entry.ID)｜場次：$($entry.RunKey)"
            } else {
                $r['Details'] = "角色 ID：$($entry.Character)｜驗證 $($entry.Attempts) 次"
                $r['Identifier'] = "單人場次：$($entry.ID)"
            }
        }
        [void]$table.Rows.Add($r)
    }
    Set-Grid $ui.ArenaGrid $table
}

function Confirm-AdminChange([string]$Text) {
    return [System.Windows.MessageBox]::Show($window, $Text, '確認管理操作', [System.Windows.MessageBoxButton]::YesNo,
        [System.Windows.MessageBoxImage]::Warning, [System.Windows.MessageBoxResult]::No) -eq [System.Windows.MessageBoxResult]::Yes
}
function Invoke-AccountManagement([string]$Action) {
    if ($null -ne $script:pending) { return }
    $row = $ui.AccountGrid.SelectedItem
    if ($row -isnot [System.Data.DataRowView] -or $row['Id'] -notmatch '\A[1-9][0-9]*\z') { return }
    $why = $ui.ModerationReason.Text.Trim()
    $minutes = 0
    if (-not $why) { Show-Notice '請先填寫操作原因。' $true; return }
    if ($Action -in @('ban','mute') -and (-not [int]::TryParse($ui.ModerationMinutes.Text, [ref]$minutes) -or $minutes -lt 0 -or $minutes -gt 525600)) {
        Show-Notice '期限須為 0 到 525600 分鐘；0 代表永久。' $true
        return
    }
    $summary = if ($Action -in @('ban','mute')) { if ($minutes -eq 0) { '（永久）' } else { "（$minutes 分鐘）" } } else { '' }
    if (-not (Confirm-AdminChange "確定要對帳號 #$($row['Id']) $($row['Name']) 執行「$($moderationActions[$Action])」$summary？")) { return }
    $json = @{ reason = $why; minutes = $minutes } | ConvertTo-Json -Compress
    Start-Api 'sanction' ("accounts/{0}/{1}" -f $row['Id'], $Action) $true $json
}

function Invoke-NoticeUpdate {
    if ($null -ne $script:pending) { return }
    $mode = [string]$ui.NoticeMode.SelectedItem.Tag
    if ($mode -notin @('ok','info','warn','maintenance')) { return }
    $why = $ui.NoticeReason.Text.Trim()
    $msg = if ($mode -eq 'ok') { '' } else { $ui.NoticeMessage.Text.Trim() }
    if (-not $why -or ($mode -ne 'ok' -and -not $msg)) { Show-Notice '請填寫操作原因，發佈公告時也要填寫公告內容。' $true; return }
    $minutes = 0
    $at = 0
    if ($mode -eq 'warn') {
        if (-not [int]::TryParse($ui.NoticeMinutes.Text, [ref]$minutes) -or $minutes -lt 1 -or $minutes -gt 43200) {
            Show-Notice '維護預告須填寫倒數，範圍為 1 到 43200 分鐘。' $true
            return
        }
        $at = [DateTimeOffset]::UtcNow.AddMinutes($minutes).ToUnixTimeMilliseconds()
    }
    $impact = if ($mode -eq 'maintenance') { '：暫停新入場，已開始的玩家仍可完成並儲存進度' } else { '' }
    if (-not (Confirm-AdminChange "確定要將全服狀態設為「$($noticeStates[$mode])」$impact？")) { return }
    $json = @{ state = $mode; message = $msg; reason = $why; at = $at } | ConvertTo-Json -Compress
    Start-Api 'set-notice' 'notice' $true $json
}

function Invoke-SelectedReport([string]$State) {
    $row = $ui.ReportGrid.SelectedItem
    if ($row -is [System.Data.DataRowView] -and $row['Id'] -match '\A[1-9][0-9]*\z') {
        Start-Api 'review' ("reports/{0}/{1}" -f $row['Id'], $State) $true
    }
}
function Invoke-SelectedTower([string]$Action) {
    $row = $ui.TowerGrid.SelectedItem
    if ($row -is [System.Data.DataRowView] -and $row['Id'] -match '\A[1-9][0-9]*\z') {
        Start-Api $Action ("tower/{0}/{1}" -f $row['Id'], $Action) $true
    }
}

$ui.RefreshButton.Add_Click({ Start-Refresh })
$ui.Tabs.Add_SelectionChanged({ if ($_.Source -eq $ui.Tabs) { Start-Refresh } })
$ui.ReportFilter.Add_SelectionChanged({ Start-Refresh })
$ui.ReportGrid.Add_SelectionChanged({ Set-ControlState })
$ui.TowerGrid.Add_SelectionChanged({ Set-ControlState })
$ui.ReviewedButton.Add_Click({ Invoke-SelectedReport 'reviewed' })
$ui.DismissButton.Add_Click({ Invoke-SelectedReport 'dismissed' })
$ui.ReopenButton.Add_Click({ Invoke-SelectedReport 'open' })
$ui.ViewButton.Add_Click({ Invoke-SelectedTower 'view' })
$ui.RetryButton.Add_Click({ Invoke-SelectedTower 'retry' })
$ui.SearchAccountButton.Add_Click({ Start-Refresh })
$ui.AccountSearch.Add_KeyDown({ if ($_.Key -eq 'Enter') { Start-Refresh } })
$ui.AccountGrid.Add_SelectionChanged({ Set-ControlState })
$ui.ArenaGrid.Add_SelectionChanged({ Set-ControlState })
$ui.ArenaFilter.Add_SelectionChanged({ if ($ui.Tabs.SelectedItem -eq $ui.ArenaTab) { Start-Refresh } })
$ui.ModerateReportButton.Add_Click({
    $row = $ui.ReportGrid.SelectedItem
    if ($row -is [System.Data.DataRowView]) {
        $ui.AccountSearch.Text = [string]$row['TargetId']
        $ui.Tabs.SelectedItem = $ui.ModerationTab
    }
})
$ui.BanButton.Add_Click({ Invoke-AccountManagement 'ban' })
$ui.UnbanButton.Add_Click({ Invoke-AccountManagement 'unban' })
$ui.MuteButton.Add_Click({ Invoke-AccountManagement 'mute' })
$ui.UnmuteButton.Add_Click({ Invoke-AccountManagement 'unmute' })
$ui.NoticeMode.Add_SelectionChanged({ Set-ControlState })
$ui.PublishNoticeButton.Add_Click({ Invoke-NoticeUpdate })
function Read-TradeNumber([string]$Name, [int]$Min, [int]$Max) {
    $n = 0
    if (-not [int]::TryParse($ui[$Name].Text, [ref]$n) -or $n -lt $Min -or $n -gt $Max) { throw "請輸入 $Min 到 $Max 的整數。" }
    return $n
}
$ui.TradeRulesPreset.Add_SelectionChanged({ Set-ControlState })
$ui.TradeBalanceEnabled.Add_Checked({ Set-ControlState })
$ui.TradeBalanceEnabled.Add_Unchecked({ Set-ControlState })
$ui.ApplyTradeModeButton.Add_Click({
    if ($null -eq $script:tradeMode -or -not $script:tradeMode.ready) { return }
    $payload = @{ mode=[string]$ui.TradeModeChoice.SelectedItem.Tag; generation=[uint64]$script:tradeMode.generation }
    if ($script:tradeMode.rulesReady) {
        $previous = $script:tradeMode.rules
        $preset = [string]$ui.TradeRulesPreset.SelectedItem.Tag
        $rules = @{
            preset=$preset; minAgeDays=[int]$previous.minAgeDays; dailyLimit=[int]$previous.dailyLimit
            balanceEnabled=[bool]$previous.balanceEnabled; balancePercent=[int]$previous.balancePercent
            gear=@($previous.gear); cards=@($previous.cards)
        }
        if ($preset -eq 'custom') {
            try {
                $rules.minAgeDays = Read-TradeNumber 'TradeAge' 0 3650
                $rules.dailyLimit = Read-TradeNumber 'TradeDaily' 1 1000
                $rules.balanceEnabled = $ui.TradeBalanceEnabled.IsChecked -eq $true
                $rules.balancePercent = Read-TradeNumber 'TradeBalancePercent' 0 100
                $rules.gear = @(0..4 | ForEach-Object { Read-TradeNumber "TradeGear$_" 0 30 })
                $rules.cards = @(0..2 | ForEach-Object { Read-TradeNumber "TradeCard$_" 0 30 })
            } catch { Show-Notice $_.Exception.Message; return }
        }
        $payload.rules = $rules
    }
    if ($null -ne $script:pending) { Show-Notice '正在讀取控制台資料，請稍後再套用。' $true; return }
    # WPF's confirmation dialog runs a nested dispatcher. Do not let an
    # automatic refresh take the API slot while the administrator confirms.
    $timer.Stop()
    try {
        if ([System.Windows.MessageBox]::Show($window, '確定套用交易設定？有變更時，進行中的交易會取消，已成交的不受影響。', '交易設定', 'YesNo', 'Question') -ne 'Yes') { return }
        Start-Api 'set-trade-mode' 'trade-mode' $true ($payload | ConvertTo-Json -Depth 4 -Compress)
        Show-Notice '正在儲存交易設定…'
    } catch {
        Show-Notice ("交易設定未送出：$($_.Exception.Message)") $true
    } finally {
        $timer.Start()
    }
})

$timer = [System.Windows.Threading.DispatcherTimer]::new()
$timer.Interval = [TimeSpan]::FromMilliseconds(150)
$timer.Add_Tick({
    if ($backendProcess.HasExited) { $timer.Stop(); $window.Close(); return }
    if ($null -eq $script:pending) {
        if ($script:refreshAgain -or ([DateTime]::UtcNow - $script:lastRefresh).TotalSeconds -ge 12) { Start-Refresh }
        return
    }
    if (-not $script:pending.Task.IsCompleted) { return }
    $job = $script:pending
    $script:pending = $null
    $response = $null
    try {
        $response = $job.Task.GetAwaiter().GetResult()
        $raw = $response.Content.ReadAsStringAsync().GetAwaiter().GetResult()
        $data = ConvertFrom-Json -InputObject $raw
        if (-not $response.IsSuccessStatusCode) {
            if ($job.Kind -eq 'status' -or [int]$response.StatusCode -eq 401) {
                $script:connected = $false
                $ui.DbValue.Text = '未連線'
            }
            $errorText = $messages[[string]$data.error]
            if (-not $errorText) { $errorText = "後端回覆錯誤（HTTP $([int]$response.StatusCode)）。" }
            if ($job.Kind -eq 'set-trade-mode') {
                $errorText = "交易設定未套用：$errorText"
                $script:flashUntil = [DateTime]::UtcNow.AddSeconds(8)
            }
            Show-Notice $errorText $true
        } else {
            switch ($job.Kind) {
                'status' {
                    $script:connected = $true
                    $ui.VersionLabel.Text = "{0}  ｜  本機連線  ｜  啟動於 {1}" -f $data.version, (Local-Time $data.startedAt)
                    $ui.DbValue.Text = '已連線'
                    $ui.BrowserValue.Text = if ($data.browser) { '已偵測' } else { '未偵測' }
                    $ui.ReportsValue.Text = if ($null -ne $data.metrics.openReports) { [string]$data.metrics.openReports } else { '未就緒' }
                    $ui.TowerValue.Text = if ($null -ne $data.metrics.towerQueue) { [string]$data.metrics.towerQueue } else { '未就緒' }
                    $ui.ArenaValue.Text = if ($null -ne $data.metrics.arenaQueue) { [string]$data.metrics.arenaQueue } else { '未就緒' }
                    Load-SelectedTab
                }
                'reports' {
                    Set-Reports $data
                    if ([DateTime]::UtcNow -gt $script:flashUntil) { Show-Notice '本機管理台已連線。關閉桌面視窗會一併停止遊戲伺服器。' }
                }
                'tower' {
                    Set-Tower $data
                    if ([DateTime]::UtcNow -gt $script:flashUntil) { Show-Notice '本機管理台已連線。只有播放原版重播時會開啟瀏覽器。' }
                }
                'accounts' { Set-Accounts $data }
                'notice' {
                    $when = if ($data.at) { '｜預定：' + [DateTimeOffset]::FromUnixTimeMilliseconds([int64]$data.at).LocalDateTime.ToString('MM/dd HH:mm') } else { '' }
                    $msg = if ($data.message) { '｜' + [string]$data.message } else { '' }
                    $ui.ActiveNoticeLabel.Text = "目前狀態：$($noticeStates[[string]$data.state])$when$msg"
                    Start-Api 'audit' 'audit'
                }
                'audit' { Set-ModerationAudit $data }
                { $_ -eq 'trade-mode' -or $_ -eq 'set-trade-mode' } {
                    $changed = $null -eq $script:tradeMode -or $script:tradeMode.generation -ne $data.generation
                    $script:tradeMode = $data
                    if ($changed -or $job.Kind -eq 'set-trade-mode') {
                        $ui.TradeModeChoice.SelectedIndex = if ($data.mode -eq 'open') { 1 } else { 0 }
                        $rules = $data.rules
                        $ui.TradeRulesPreset.SelectedIndex = if ($rules.preset -eq 'custom') { 1 } else { 0 }
                        $ui.TradeAge.Text = [string]$rules.minAgeDays
                        $ui.TradeDaily.Text = [string]$rules.dailyLimit
                        $ui.TradeBalancePercent.Text = [string]$rules.balancePercent
                        $ui.TradeBalanceEnabled.IsChecked = [bool]$rules.balanceEnabled
                        for ($i=0; $i -lt 5; $i++) { $ui["TradeGear$i"].Text = [string]$rules.gear[$i] }
                        for ($i=0; $i -lt 3; $i++) { $ui["TradeCard$i"].Text = [string]$rules.cards[$i] }
                    }
                    $ui.TradeRulesStatus.Text = if (-not $data.rulesReady) { '使用原廠規則。請以 MariaDB 管理員執行最新版 trade_mode_schema.sql 後重新整理控制台。' } elseif ($data.rules.preset -eq 'custom') { '目前使用自訂規則。' } else { '目前使用原廠：3 天、每日 5 次、價差 10%，原版親密度門檻。' }
                    $ui.TradeModeStatus.Text = if (-not $data.ready) { '未啟用：請由 MariaDB 管理員執行 trade_mode_schema.sql。' } elseif ($data.mode -eq 'open') { '目前模式：開放交易' } else { '目前模式：原版交易' }
                    if ($job.Kind -eq 'set-trade-mode') { Show-Notice '交易設定已套用。'; $script:flashUntil = [DateTime]::UtcNow.AddSeconds(5) }
                }
                'arena-solo' { Set-ArenaHistory $data 'solo' }
                'arena-group' { Set-ArenaHistory $data 'group' }
                'arena-mail' { Set-ArenaHistory $data 'mail' }
                'sanction' { $ui.ModerationReason.Clear(); Show-Notice '操作已生效並記入稽核。'; $script:flashUntil = [DateTime]::UtcNow.AddSeconds(5); Start-Refresh }
                'set-notice' { $ui.NoticeReason.Clear(); Show-Notice '伺服器狀態已更新並記入稽核。'; $script:flashUntil = [DateTime]::UtcNow.AddSeconds(5); Start-Refresh }
                'review' { Show-Notice '已更新檢舉狀態。'; $script:flashUntil = [DateTime]::UtcNow.AddSeconds(5); Start-Refresh }
                'retry' { Show-Notice '已重新排入無盡塔驗證。'; $script:flashUntil = [DateTime]::UtcNow.AddSeconds(5); Start-Refresh }
                'view' {
                    $url = [string]$data.url
                    if ($url -notmatch '\Ahttp://127\.0\.0\.1:[1-9][0-9]{0,4}/\?demo=[1-9][0-9]*&roAdminDemo=[0-9a-f]{48}&mute\z') { throw 'Invalid local replay address' }
                    Start-Process -FilePath $url
                    Show-Notice '已在瀏覽器開啟原版遊戲重播。'
                }
            }
        }
    } catch {
        if ($job.Kind -eq 'view') {
            Show-Notice '無法開啟原版重播。請確認預設瀏覽器可用。' $true
        } else {
            if ($job.Kind -eq 'status') { $script:connected = $false; $ui.DbValue.Text = '未連線' }
            Show-Notice '未能完成請求。請確認後端仍在執行，再按重新整理。' $true
        }
    } finally {
        if ($response) { $response.Dispose() }
        if ($job.Content) { $job.Content.Dispose() }
        Set-ControlState
    }
})

try {
    $timer.Start()
    Start-Refresh
    [void]$window.ShowDialog()
} finally {
    $timer.Stop()
    $client.Dispose()
    $backendProcess.Dispose()
}
