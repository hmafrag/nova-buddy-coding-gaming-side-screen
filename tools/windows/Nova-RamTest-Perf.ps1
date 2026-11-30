# NOVA v0.9.8: RAM test (never writes flash) followed by a frame-time measurement.
# Run elevated. Uses the proven NOVA096 RAM test, then asks the Garmin for
# "home visual perf" while the Bridge is briefly stopped, and restarts the Bridge.
param(
  [Parameter(Mandatory)] [string] $Image,
  [Parameter(Mandatory)] [string] $Sha256,
  [string] $Bridge = 'C:\NOVA\Bridge\NOVA-Bridge.exe',
  [string] $NewBridge = ''                     # optional Bridge build installed over $Bridge
)
$log = Join-Path $PSScriptRoot 'perf.log'
function Log($m) { $l = "{0} {1}" -f (Get-Date -Format s), $m; Add-Content -Path $log -Value $l; Write-Host $l }
"" | Set-Content $log
& (Join-Path $PSScriptRoot 'Nova-RamTest.ps1') -Image $Image -Sha256 $Sha256 -Bridge $Bridge -NewBridge $NewBridge
Log "RAM test script returned; letting NOVA run 25 s before measuring"
Start-Sleep 25
Get-Process NOVA-Bridge* -ErrorAction SilentlyContinue | Stop-Process -Force
Start-Sleep 2
try {
  $d = Get-CimInstance Win32_PnPEntity | Where-Object { $_.DeviceID -match 'VID_1209&PID_0002&MI_00' -and $_.Name -match '\((COM\d+)\)' }
  $port = [regex]::Match($d.Name, 'COM\d+').Value
  $p = New-Object System.IO.Ports.SerialPort $port,115200,'None',8,'One'
  $p.DtrEnable = $true; $p.ReadTimeout = 500; $p.Open()
  Start-Sleep -Milliseconds 800; $p.Write("`r`n"); Start-Sleep -Milliseconds 500; $null = $p.ReadExisting()
  $p.Write("home visual perf`r`n"); Start-Sleep 1; $null = $p.ReadExisting()   # reset counters
  Start-Sleep 8
  $p.Write("home visual perf`r`n"); Start-Sleep -Milliseconds 1200; $o = $p.ReadExisting()
  $p.Write("home voice queue`r`n"); Start-Sleep -Milliseconds 800; $o += $p.ReadExisting()
  $p.Close()
  ($o -split "`n") | Where-Object { $_ -match 'NOVA (PERF|DYN)' } | ForEach-Object { Log $_.Trim() }
} catch { Log "FAIL serial: $_" }
Start-Process $Bridge
Log "Bridge restarted; perf measurement finished"
