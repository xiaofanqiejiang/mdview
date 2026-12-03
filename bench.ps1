# 启动 mdview（-bench 模式）打开文档，读取进程私有工作集（任务管理器"内存"列的口径）：
# phase1 = 显示出来之后，phase2 = 自动从头滚到尾之后（没有 phase2 时只测 phase1）。
param(
  [string]$Doc = (Join-Path $PSScriptRoot 'testdata\sample.md'),
  [string[]]$Extra = @(),
  [int]$Settle = 3
)

$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
Remove-Item phase*.txt -ErrorAction SilentlyContinue

function Get-PrivateMB($procId) {
  $p = Get-CimInstance Win32_PerfFormattedData_PerfProc_Process | Where-Object IDProcess -eq $procId
  [Math]::Round($p.WorkingSetPrivate / 1MB, 1)
}

function Wait-Phase($n, $seconds) {
  $deadline = (Get-Date).AddSeconds($seconds)
  while (-not (Test-Path "phase$n.txt")) {
    if ((Get-Date) -gt $deadline) { return $null }
    Start-Sleep -Milliseconds 200
  }
  Get-Content "phase$n.txt" -Raw
}

$appArgs = @('-bench') + $Extra + @("`"$Doc`"")
$proc = Start-Process .\mdview.exe -ArgumentList $appArgs -PassThru
try {
  $info1 = Wait-Phase 1 60
  if ($null -eq $info1) { throw '等待 phase1 超时' }
  Start-Sleep -Seconds $Settle
  $shown = Get-PrivateMB $proc.Id
  $info2 = Wait-Phase 2 600
  $scrolled = $null
  if ($info2) { Start-Sleep -Seconds $Settle; $scrolled = Get-PrivateMB $proc.Id }
  [pscustomobject]@{ ShownMB = $shown; ScrolledMB = $scrolled; Phase1 = $info1; Phase2 = $info2 }
} finally {
  Stop-Process -Id $proc.Id -Force -ErrorAction SilentlyContinue
  Remove-Item phase*.txt -ErrorAction SilentlyContinue
}
