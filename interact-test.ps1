# 交互冒烟测试：打开样例的副本，发送滚轮、翻页、切换主题的消息，再修改文件触发自动重新载入，
# 检查进程一直存活，最后截图。
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
Add-Type -AssemblyName System.Drawing
Add-Type @'
using System;
using System.Runtime.InteropServices;
public static class Msg {
  [DllImport("user32.dll")] public static extern bool PostMessageW(IntPtr h, uint m, IntPtr w, IntPtr l);
  [DllImport("user32.dll")] public static extern bool PrintWindow(IntPtr h, IntPtr hdc, uint flags);
  [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
}
'@
[Msg]::SetProcessDPIAware() | Out-Null
$tmp = Join-Path $env:TEMP "mdview-test-$(Get-Random)"
New-Item -ItemType Directory $tmp | Out-Null
Copy-Item testdata\* $tmp -Recurse
$doc = Join-Path $tmp 'sample.md'

$p = Start-Process .\mdview.exe -ArgumentList "`"$doc`"" -PassThru
try {
  Start-Sleep -Seconds 2
  $p.Refresh(); $h = $p.MainWindowHandle
  $wheelDown = [IntPtr]([int64](([uint32]((-120) -band 0xFFFF)) -shl 16))
  for ($i = 0; $i -lt 15; $i++) { [Msg]::PostMessageW($h, 0x020A, $wheelDown, [IntPtr]0) | Out-Null; Start-Sleep -Milliseconds 40 }
  foreach ($vk in 0x22, 0x22, 0x21, 0x54, 0x54, 0x23, 0x24, 0x28, 0x28) {   # PgDn PgDn PgUp T T End Home Down Down
    [Msg]::PostMessageW($h, 0x0100, [IntPtr]$vk, [IntPtr]0) | Out-Null; Start-Sleep -Milliseconds 150
  }
  Start-Sleep -Seconds 1
  if ($p.HasExited) { throw "按键和滚轮之后进程退出了，退出码 $($p.ExitCode)" }

  # 修改文件：开头插入一段，看是否自动重新载入。
  $s = Get-Content $doc -Raw -Encoding UTF8
  Set-Content $doc ("# 自动刷新成功`n`n这一段是测试脚本在文件打开后写进去的。`n`n" + $s) -Encoding UTF8 -NoNewline
  Start-Sleep -Seconds 2
  foreach ($vk in 0x24) { [Msg]::PostMessageW($h, 0x0100, [IntPtr]$vk, [IntPtr]0) | Out-Null }
  Start-Sleep -Milliseconds 600
  if ($p.HasExited) { throw "重新载入之后进程退出了" }

  $bmp = New-Object System.Drawing.Bitmap 1400, 1000
  $g = [System.Drawing.Graphics]::FromImage($bmp)
  $hdc = $g.GetHdc(); [Msg]::PrintWindow($h, $hdc, 2) | Out-Null; $g.ReleaseHdc($hdc)
  New-Item -ItemType Directory -Force .shots | Out-Null
  $bmp.Save((Join-Path $PSScriptRoot '.shots\reload.png'), [System.Drawing.Imaging.ImageFormat]::Png)
  $g.Dispose(); $bmp.Dispose()
  "存活：是；截图：.shots\reload.png"
} finally {
  Stop-Process -Id $p.Id -Force -ErrorAction SilentlyContinue
  Remove-Item $tmp -Recurse -Force -ErrorAction SilentlyContinue
}
