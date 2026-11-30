# NOVA RAM test: upload a firmware image to Garmin RAM through the Boot Monitor.
# Never writes flash. Run elevated (usbipd bind/unbind need admin).
# Usage: Nova-RamTest.ps1 -Image nova-v0.9.6-voiceq.bin -Sha256 <hex> [-Bridge <exe>]
param(
  [Parameter(Mandatory)] [string] $Image,      # file name inside ~/NOVA/nuvi52-nuttx/backup
  [Parameter(Mandatory)] [string] $Sha256,
  [string] $Bridge = 'C:\NOVA\Bridge\NOVA-Bridge.exe',
  [string] $NewBridge = '',                    # optional build to install over $Bridge
  [int] $WaitMonitorSeconds = 180,
  [string] $WslRepo = ''                       # WSL path of the nuvi52-nuttx tree (default ~/NOVA/nuvi52-nuttx)
)
$repo = if ($WslRepo) { $WslRepo } else { (wsl -e bash -lc 'cd ~/NOVA/nuvi52-nuttx && pwd').Trim() }
$ErrorActionPreference = 'Stop'
$log = Join-Path $PSScriptRoot 'ramtest.log'
function Log($m) { $l = "{0} {1}" -f (Get-Date -Format s), $m; Add-Content -Path $log -Value $l; Write-Host $l }
function BusId($vidpid) {
  foreach ($line in (usbipd list)) { if ($line -match '^\s*(\d+-\d+)\s+' + [regex]::Escape($vidpid)) { return $Matches[1] } }
  return $null
}
"" | Set-Content $log
trap { Log "FAIL unexpected: $_"; exit 9 }
Log "RAM test start: $Image"
if ($Image -notmatch '^[A-Za-z0-9._-]+\.bin$') { Log 'FAIL invalid image name'; exit 2 }
$got = (wsl -e bash -lc "sha256sum $repo/backup/$Image | cut -d' ' -f1").Trim()
if ($got -ne $Sha256.ToLower()) { Log "FAIL checksum mismatch: $got"; exit 3 }
Log "SHA-256 verified $got"
if (Get-Process NOVA-Bridge* -ErrorAction SilentlyContinue) { Log 'Stopping Bridge'; Get-Process NOVA-Bridge* | Stop-Process -Force; Start-Sleep 2 }
if ($NewBridge -and (Test-Path $NewBridge)) {
  Copy-Item $NewBridge $Bridge -Force
  Log ("Installed Bridge {0} sha256 {1}" -f $Bridge, (Get-FileHash $Bridge).Hash.ToLower())
}

# Send the running NuttX to the monitor; "reboot bootloader" leaves the STAY flag,
# so the Boot Monitor cancels its autoboot without a screen touch.
$bus = BusId '1209:0001'
if (-not $bus) {
  $dev = Get-CimInstance Win32_PnPEntity | Where-Object { $_.DeviceID -match 'VID_1209&PID_0002&MI_00' -and $_.Name -match '\((COM\d+)\)' }
  if ($dev) {
    $port = [regex]::Match($dev.Name, 'COM\d+').Value
    Log "Sending 'reboot bootloader' on $port"
    try {
      $p = New-Object System.IO.Ports.SerialPort $port,115200,'None',8,'One'; $p.DtrEnable = $true; $p.Open()
      Start-Sleep -Milliseconds 300; $p.Write("`nreboot bootloader`n"); Start-Sleep -Milliseconds 500; $p.Close()
    } catch { Log "WARN serial reboot failed: $_" }
  }
}
Log "Waiting for Boot Monitor 1209:0001"
$end = (Get-Date).AddSeconds($WaitMonitorSeconds)
while (-not $bus -and (Get-Date) -lt $end) {
  $bus = BusId '1209:0001'
  if (-not $bus) { Start-Sleep -Milliseconds 500 }
}
if (-not $bus) { Log 'FAIL Boot Monitor not found'; exit 4 }
Log "Boot Monitor at BUSID $bus"
try {
  usbipd bind --busid $bus --force | Out-Null
  usbipd attach --wsl --busid $bus | Out-Null
  Start-Sleep 2
  $ls = wsl -e bash -lc 'lsusb -d 1209:0001'
  Log "WSL: $ls"
  if (-not $ls) { throw 'device not visible in WSL' }
  # USB access needs root inside WSL (formerly "sudo python3 tools/nuvimon.py run ...").
  $out = wsl -u root -e bash -c "cd $repo && python3 tools/nuvimon.py run backup/$Image --seconds 12 2>&1"
  $out | ForEach-Object { Log "nuvimon: $_" }
  if (-not ($out -match 'CRC|ok|running|home')) { Log 'WARN nuvimon output did not confirm execution' }
} catch { Log "FAIL upload: $_" }
finally {
  try { usbipd detach --busid $bus 2>$null | Out-Null } catch {}
  try { usbipd unbind --busid $bus 2>$null | Out-Null } catch {}
  try { usbipd unbind --hardware-id 1209:0002 2>$null | Out-Null } catch {}
  Log 'Released USB to Windows'
}
Log 'Waiting for NOVA runtime COM port (1209:0002)'
$end = (Get-Date).AddSeconds(60); $com = $null
while (-not $com -and (Get-Date) -lt $end) {
  pnputil /scan-devices | Out-Null
  $d = Get-CimInstance Win32_PnPEntity | Where-Object { $_.DeviceID -match 'VID_1209&PID_0002&MI_00' -and $_.Name -match '\((COM\d+)\)' }
  if ($d) { $com = [regex]::Match($d.Name, 'COM\d+').Value } else { Start-Sleep 2 }
}
if (-not $com) { Log 'FAIL runtime COM port not found'; exit 5 }
Log "Runtime on $com"
Start-Sleep 3
if (Test-Path $Bridge) { Start-Process -FilePath $Bridge -WorkingDirectory (Split-Path $Bridge); Log "Started $Bridge" }
Log 'RAM test upload finished'
