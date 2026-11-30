# NOVA: permanent flash (region 0x0e only, via the proven Nova-Flash.ps1) and then
# install a new Bridge build after verifying its SHA-256. Run elevated.
# The Bridge is NOT started here, so it can be started non-elevated afterwards.
param(
  [Parameter(Mandatory)] [string] $Image,
  [Parameter(Mandatory)] [string] $Sha256,
  [Parameter(Mandatory)] [string] $NewBridge,
  [Parameter(Mandatory)] [string] $BridgeSha256,
  [string] $Bridge = 'C:\NOVA\Bridge\NOVA-Bridge.exe'
)
$log = Join-Path $PSScriptRoot 'bridge-install.log'
function Log($m) { $l = "{0} {1}" -f (Get-Date -Format s), $m; Add-Content -Path $log -Value $l; Write-Host $l }
"" | Set-Content $log
& (Join-Path $PSScriptRoot 'Nova-Flash.ps1') -Image $Image -Sha256 $Sha256 -WaitSeconds 300
$got = (Get-FileHash $NewBridge).Hash.ToLower()
if ($got -ne $BridgeSha256.ToLower()) { Log "FAIL Bridge checksum mismatch: $got"; exit 3 }
Get-Process NOVA-Bridge* -ErrorAction SilentlyContinue | Stop-Process -Force
Start-Sleep 2
Copy-Item $NewBridge $Bridge -Force
Log ("Installed Bridge {0} sha256 {1}" -f $Bridge, (Get-FileHash $Bridge).Hash.ToLower())
