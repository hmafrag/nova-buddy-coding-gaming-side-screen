# Take a screenshot of the running NOVA through its USB console (firmware 'snap' command).
# The Bridge owns the COM port: exit it from the tray first, start it again afterwards.
# Decode in WSL/Linux with the port's tool:  python3 tools/nuvisnap.py snap.log snap.png
# Usage: Nova-Snap.ps1 [-Out snap.log] [-Port COM15] [-Before 'home event claude thinking']
param(
  [string] $Out = (Join-Path (Get-Location) 'snap.log'),
  [string] $Port = '',
  [string[]] $Before = @()      # optional shell commands to run first (e.g. to set a face)
)
$ErrorActionPreference = 'Stop'
if (-not $Port) {
  $d = Get-CimInstance Win32_PnPEntity | Where-Object { $_.DeviceID -match 'VID_1209&PID_0002&MI_00' -and $_.Name -match '\((COM\d+)\)' }
  if (-not $d) { throw 'NOVA runtime (USB 1209:0002) not found' }
  $Port = [regex]::Match($d.Name, 'COM\d+').Value
}
$sp = New-Object System.IO.Ports.SerialPort $Port, 115200
$sp.DtrEnable = $true; $sp.Open()
try {
  $sp.Write("`r`n"); Start-Sleep -Milliseconds 500; $null = $sp.ReadExisting()
  foreach ($c in $Before) { $sp.Write("$c`r`n"); Start-Sleep -Milliseconds 1500; $null = $sp.ReadExisting() }
  $sp.Write("snap`r`n")
  $buf = New-Object System.Text.StringBuilder; $end = (Get-Date).AddSeconds(60)
  while ((Get-Date) -lt $end -and -not $buf.ToString().Contains('SNAPEND')) {
    Start-Sleep -Milliseconds 150; [void]$buf.Append($sp.ReadExisting())
  }
  [IO.File]::WriteAllText($Out, $buf.ToString().Replace("`r", ''))
  "saved $Out ($($buf.Length) chars, complete=$($buf.ToString().Contains('SNAPEND')))"
} finally { $sp.Close() }
