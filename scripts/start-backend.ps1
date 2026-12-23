$ErrorActionPreference='Stop'
Set-Location (Split-Path -Parent $PSScriptRoot)
. "$PSScriptRoot/load-local.ps1"
$env:HTTP_ADDR='127.0.0.1:8080'
try { & go run ./cmd/server; if($LASTEXITCODE -ne 0){throw 'Backend failed'} } finally {Remove-Item Env:DATABASE_URL -ErrorAction SilentlyContinue; $dbPassword=$null}
