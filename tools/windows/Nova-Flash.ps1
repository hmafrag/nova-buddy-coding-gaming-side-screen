# NOVA permanent flash of region 0x0e (System Software) through the Garmin
# preboot loader 091e:0003 (upper-left corner held at power-on). Run elevated.
# Only tools/flash_region.py writes; it refuses every region except 0x0e.
param(
  [Parameter(Mandatory)] [string] $Image,     # file name inside ~/NOVA/nuvi52-nuttx/backup
  [Parameter(Mandatory)] [string] $Sha256,
  [int] $WaitSeconds = 300,
  [string] $WslRepo = ''                       # WSL path of the nuvi52-nuttx tree (default ~/NOVA/nuvi52-nuttx)
)
$repo = if ($WslRepo) { $WslRepo } else { (wsl -e bash -lc 'cd ~/NOVA/nuvi52-nuttx && pwd').Trim() }
$ErrorActionPreference = 'Continue'
$log = Join-Path $PSScriptRoot 'flash.log'
function Log($m) { $l = "{0} {1}" -f (Get-Date -Format s), $m; Add-Content -Path $log -Value $l; Write-Host $l }
function BusId($vidpid) {
  foreach ($line in (usbipd list)) { if ($line -match '^\s*(\d+-\d+)\s+' + [regex]::Escape($vidpid)) { return $Matches[1] } }
  return $null
}
"" | Set-Content $log
if ($Image -notmatch '^[A-Za-z0-9._-]+\.bin$') { Log 'FAIL invalid image name'; exit 2 }
$got = (wsl -e bash -lc "sha256sum $repo/backup/$Image | cut -d' ' -f1").Trim()
if ($got -ne $Sha256.ToLower()) { Log "FAIL checksum mismatch: $got"; exit 3 }
Log "SHA-256 verified $got"
Get-Process NOVA-Bridge* -ErrorAction SilentlyContinue | Stop-Process -Force

# Start the flasher first; it waits for the loader to appear inside WSL.
$flash = Start-Job -ScriptBlock {
  param($img, $wait, $repo)
  wsl -u root -e bash -c "cd $repo && python3 tools/flash_region.py full backup/$img --live --confirm 'write region 0x0e' --wait $wait 2>&1"
} -ArgumentList $Image, $WaitSeconds, $repo
Log 'Flasher started. Waiting for Garmin loader 091e:0003 (hold upper-left corner, plug in USB)'

$end = (Get-Date).AddSeconds($WaitSeconds); $bus = $null
while (-not $bus -and (Get-Date) -lt $end -and $flash.State -eq 'Running') {
  $bus = BusId '091e:0003'
  if (-not $bus) { Start-Sleep -Milliseconds 300 }
}
if ($bus) {
  Log "Loader at BUSID $bus; attaching to WSL"
  usbipd bind --busid $bus --force | Out-Null
  usbipd attach --wsl --busid $bus | Out-Null
}
while ($flash.State -eq 'Running') {
  Receive-Job $flash | ForEach-Object { Log "flash: $_" }
  Start-Sleep -Milliseconds 500
}
Receive-Job $flash | ForEach-Object { Log "flash: $_" }
if ($bus) {
  usbipd detach --busid $bus 2>$null | Out-Null
  usbipd unbind --busid $bus 2>$null | Out-Null
}
Log 'Flash script finished; USB released to Windows'
