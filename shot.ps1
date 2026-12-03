# 启动 mdview 打开文档，等显示后截取窗口画面保存为 PNG，然后关闭。用于检查排版效果。
param(
  [string]$Doc = (Join-Path $PSScriptRoot 'testdata\sample.md'),
  [string]$Out = (Join-Path $PSScriptRoot '.shots\shot.png'),
  [string[]]$Extra = @(),
  [int]$Wait = 2
)

$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
Add-Type -AssemblyName System.Drawing
Add-Type @'
using System;
using System.Runtime.InteropServices;
public static class ShotWin {
  [StructLayout(LayoutKind.Sequential)] public struct RECT { public int L, T, R, B; }
  [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out RECT r);
  [DllImport("user32.dll")] public static extern bool SetForegroundWindow(IntPtr h);
  [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h, IntPtr hdc, uint flags);
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
}
'@
[ShotWin]::SetProcessDPIAware() | Out-Null
Remove-Item phase*.txt -ErrorAction SilentlyContinue
New-Item -ItemType Directory -Force (Split-Path $Out) | Out-Null

$appArgs = @('-bench', '-noscroll') + $Extra + @("`"$Doc`"")
$proc = Start-Process .\mdview.exe -ArgumentList $appArgs -PassThru
try {
  $deadline = (Get-Date).AddSeconds(30)
  while (-not (Test-Path phase1.txt) -and (Get-Date) -lt $deadline) { Start-Sleep -Milliseconds 200 }
  Start-Sleep -Seconds $Wait
  $proc.Refresh()
  $h = $proc.MainWindowHandle
  $r = New-Object ShotWin+RECT
  [ShotWin]::GetWindowRect($h, [ref]$r) | Out-Null
  $bmp = New-Object System.Drawing.Bitmap ($r.R - $r.L), ($r.B - $r.T)
  $g = [System.Drawing.Graphics]::FromImage($bmp)
  $hdc = $g.GetHdc()
  [ShotWin]::PrintWindow($h, $hdc, 2) | Out-Null  # PW_RENDERFULLCONTENT
  $g.ReleaseHdc($hdc)
  $bmp.Save($Out, [System.Drawing.Imaging.ImageFormat]::Png)
  $g.Dispose(); $bmp.Dispose()
  "saved $Out"
} finally {
  Stop-Process -Id $proc.Id -Force -ErrorAction SilentlyContinue
  Remove-Item phase*.txt -ErrorAction SilentlyContinue
}
