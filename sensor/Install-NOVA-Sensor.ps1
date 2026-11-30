param([string]$LibraryDirectory = 'C:\NOVA-Firmware\LibreHardwareMonitor')
$ErrorActionPreference = 'Stop'
$principal = New-Object Security.Principal.WindowsPrincipal([Security.Principal.WindowsIdentity]::GetCurrent())
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) { throw 'Run this installer once in an elevated Windows PowerShell.' }
if ([IntPtr]::Size -ne 8) { throw 'Use 64-bit Windows PowerShell.' }
$dest = Join-Path $env:ProgramFiles 'NOVA Sensor'
$task = 'NOVA Sensor'
# Use a dedicated, protected folder, not a user-writable source as the task executable.
if (Test-Path -LiteralPath $dest) { throw "Existing installation at $dest. Run Uninstall-NOVA-Sensor.ps1 first, then retry." }
$lib = Join-Path $LibraryDirectory 'LibreHardwareMonitorLib.dll'
if (-not (Test-Path -LiteralPath $lib -PathType Leaf)) {
    $found = @(Get-ChildItem -LiteralPath $LibraryDirectory -Recurse -File -Filter LibreHardwareMonitorLib.dll)
    if ($found.Count -ne 1) { throw 'Specify the folder containing the official .NET Framework 4.7.2 LibreHardwareMonitorLib.dll with -LibraryDirectory.' }
    $LibraryDirectory = $found[0].DirectoryName
    $lib = $found[0].FullName
}
$csc = Join-Path $env:WINDIR 'Microsoft.NET\Framework64\v4.0.30319\csc.exe'
if (-not (Test-Path -LiteralPath $csc)) { throw 'Windows .NET Framework C# compiler is unavailable.' }
if (Get-ScheduledTask -TaskName $task -ErrorAction SilentlyContinue) { throw 'NOVA Sensor task already exists; uninstall it before updating.' }
Write-Host "Using existing library from $LibraryDirectory"
Write-Host 'Only use the official LibreHardwareMonitor .NET Framework 4.7.2 release.'
New-Item -ItemType Directory -Path $dest | Out-Null
# Explicit ACL: administrators and SYSTEM full control, users read/execute only.
$acl = New-Object System.Security.AccessControl.DirectorySecurity
$acl.SetAccessRuleProtection($true,$false)
foreach ($entry in @(@('S-1-5-18','FullControl'),@('S-1-5-32-544','FullControl'),@('S-1-5-32-545','ReadAndExecute'))) {
    $sid = New-Object Security.Principal.SecurityIdentifier($entry[0])
    $rule = New-Object Security.AccessControl.FileSystemAccessRule($sid,$entry[1],'ContainerInherit,ObjectInherit','None','Allow')
    $acl.AddAccessRule($rule)
}
Set-Acl -LiteralPath $dest -AclObject $acl
try {
    # Copy official library and its sibling runtime dependencies; do not copy the GUI executable.
    Get-ChildItem -LiteralPath $LibraryDirectory -File | Where-Object { $_.Extension -in '.dll','.sys' -or $_.Name -match '^(LICENSE|COPYING|NOTICE)' } | ForEach-Object { Copy-Item -LiteralPath $_.FullName -Destination $dest }
    $src = Join-Path $PSScriptRoot 'NOVA-Sensor.cs'
    $exe = Join-Path $dest 'NOVA-Sensor.exe'
    & $csc /nologo /target:winexe /platform:x64 /optimize+ "/out:$exe" $src
    if ($LASTEXITCODE -ne 0 -or -not (Test-Path -LiteralPath $exe)) { throw 'NOVA Sensor compiler failed.' }
    # Retain binding redirects from the official Framework distribution, if present.
    $cfg = Get-ChildItem -LiteralPath $LibraryDirectory -File -Filter '*.exe.config' | Where-Object { $_.Name -like 'LibreHardwareMonitor*.exe.config' } | Select-Object -First 1
    if ($cfg) { Copy-Item -LiteralPath $cfg.FullName -Destination "$exe.config" }
    $action = New-ScheduledTaskAction -Execute $exe -WorkingDirectory $dest
    $trigger = New-ScheduledTaskTrigger -AtStartup
    $settings = New-ScheduledTaskSettingsSet -ExecutionTimeLimit ([TimeSpan]::Zero) -MultipleInstances IgnoreNew -RestartCount 3 -RestartInterval (New-TimeSpan -Minutes 1) -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries
    $p = New-ScheduledTaskPrincipal -UserId 'SYSTEM' -LogonType ServiceAccount -RunLevel Highest
    Register-ScheduledTask -TaskName $task -Action $action -Trigger $trigger -Settings $settings -Principal $p -Description 'NOVA local read-only temperature sampler; no network listener.' | Out-Null
    Start-ScheduledTask -TaskName $task
    Write-Host 'NOVA Sensor installed; waiting for its first reading...'
    $sample = Join-Path $dest 'readings.json'
    for ($i=0; $i -lt 15; $i++) { if (Test-Path -LiteralPath $sample) { break }; Start-Sleep -Seconds 1 }
    if (Test-Path -LiteralPath $sample) { Get-Content -LiteralPath $sample } else { Write-Warning "No reading yet. Inspect $dest\sensor.log and the scheduled task status." }
    Write-Host 'No HTTP server is installed. Close the original LibreHardwareMonitor GUI before testing the new Bridge.'
} catch { Write-Warning 'Installation did not complete. Run the provided uninstaller before retrying.'; throw }
