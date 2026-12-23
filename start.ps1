$ErrorActionPreference='Stop'
Set-Location $PSScriptRoot
if (!(Test-Path 'frontend/node_modules')) { Push-Location frontend; try { npm.cmd ci; if($LASTEXITCODE -ne 0){throw 'npm ci failed'} } finally { Pop-Location } }
$root=$PSScriptRoot
$backend=Join-Path $root 'scripts/start-backend.ps1'
Start-Process powershell.exe -WorkingDirectory $root -ArgumentList @('-NoExit','-ExecutionPolicy','Bypass','-File',('"'+$backend+'"'))
Start-Process powershell.exe -WorkingDirectory (Join-Path $root 'frontend') -ArgumentList @('-NoExit','-Command','npm.cmd run dev -- --host 127.0.0.1 --port 5173 --strictPort')
Write-Host 'Enter database password in backend window. Open http://127.0.0.1:5173 after both servers start. Stop both with Ctrl+C.'
