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
foreach ($name in @('RefreshButton','VersionLabel','DbValue','BrowserValue','ReportsValue','TowerValue','ArenaValue','Tabs','ReportTab','TowerTab','ReportFilter','ReportGrid','TowerGrid','NoticeLabel','ReportDetail','ReviewedButton','DismissButton','ReopenButton','ViewButton','RetryButton')) {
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

$states = @{ open='待處理'; reviewed='已審閱'; dismissed='已駁回'; queued='等待中'; working='驗證中'; verified='通過'; rejected='未通過'; failed='驗證失敗' }
$verdicts = @{ replay_match='重播相符'; replay_mismatch='重播與回報不符'; worker_failed='驗證器未完成'; worker_retry='等待自動重試'; admin_retry='管理員已重新排程' }
$messages = @{
    database='無法讀取資料庫，請查看後端日誌。'
    reportsUnavailable='檢舉資料表未就緒。請由資料庫管理員執行 backend/admin_schema.sql。'
    conflict='狀態已變更或不符合操作條件，請重新整理。'
    replayMissing='這場沒有可用的重播，或已超過保留期間。'
    viewers='已開啟兩個重播檢視器，請稍後再試。'
    viewer='無法啟動重播檢視器，請查看後端日誌。'
    key='與後端的管理連線已失效，請重新啟動後端。'
}
$script:pending = $null
$script:connected = $false
$script:refreshAgain = $false
$script:lastRefresh = [DateTime]::MinValue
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
    $ui.RefreshButton.IsEnabled = $null -eq $script:pending
}
function Start-Api([string]$Kind, [string]$Path, [bool]$Post = $false) {
    if ($null -ne $script:pending) { return }
    if ($Post) {
        $content = [System.Net.Http.StringContent]::new('{}', [Text.Encoding]::UTF8, 'application/json')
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
                    if ([DateTime]::UtcNow -gt $script:flashUntil) { Show-Notice '本機管理台已連線。關閉桌面視窗不會停止遊戲伺服器。' }
                }
                'tower' {
                    Set-Tower $data
                    if ([DateTime]::UtcNow -gt $script:flashUntil) { Show-Notice '本機管理台已連線。只有播放原版重播時會開啟瀏覽器。' }
                }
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
