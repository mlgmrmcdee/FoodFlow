$ErrorActionPreference='Stop'
Set-Location (Split-Path -Parent $PSScriptRoot)
. "$PSScriptRoot/load-local.ps1"
# Development-only default; never use this account in deployment.
$env:FOODFLOW_ADMIN_PASSWORD='FoodFlow-dev-2026!'
try { & go run ./cmd/create-admin; if($LASTEXITCODE -ne 0){throw 'Admin setup failed'} } finally { Remove-Item Env:FOODFLOW_ADMIN_PASSWORD,Env:DATABASE_URL -ErrorAction SilentlyContinue; $dbPassword=$null }
