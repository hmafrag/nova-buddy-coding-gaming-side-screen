$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
if (-not (Get-Command py -ErrorAction SilentlyContinue)) { throw 'Python 3.12 x64 required. Install with: winget install -e --id Python.Python.3.12 --scope user ; reopen PowerShell.' }
& py -3.12 --version
if ($LASTEXITCODE -ne 0) { throw 'Install Python 3.12 x64 first (see README).' }
if (-not (Test-Path '.venv\Scripts\python.exe')) {
    & py -3.12 -m venv .venv
    if ($LASTEXITCODE -ne 0) { throw 'Virtual environment creation failed.' }
}
$python = Join-Path $PSScriptRoot '.venv\Scripts\python.exe'
& $python -m pip install 'kokoro-onnx==0.4.9' 'scipy>=1.13,<2'
if ($LASTEXITCODE -ne 0) { throw 'Dependency installation failed.' }
New-Item -ItemType Directory -Force -Path models | Out-Null
$base='https://github.com/thewh1teagle/kokoro-onnx/releases/download/model-files-v1.1/'
foreach ($file in @('kokoro-v1.0.onnx','voices-v1.0.bin')) {
    $dest=Join-Path $PSScriptRoot ('models\'+$file)
    if (-not (Test-Path $dest)) {
        Write-Host ('Downloading '+$file+' (one time)')
        Invoke-WebRequest -UseBasicParsing -Uri ($base+$file) -OutFile ($dest+'.part')
        Move-Item -LiteralPath ($dest+'.part') -Destination $dest
    }
}
& $python .\voice_lab.py
if ($LASTEXITCODE -ne 0) { throw 'Voice generation failed. See output above.' }
Start-Process (Join-Path $PSScriptRoot 'samples\Voice-Lab.html')
