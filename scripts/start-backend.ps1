$ErrorActionPreference = 'Stop'
Set-Location (Split-Path -Parent $PSScriptRoot)
$secret = Read-Host 'foodflow_app password' -AsSecureString
$plain = [Net.NetworkCredential]::new('', $secret).Password
$env:DATABASE_URL = 'postgres://foodflow_app:' + [Uri]::EscapeDataString($plain) + '@localhost:5432/foodflow?sslmode=disable'
$env:HTTP_ADDR = '127.0.0.1:8080'
try { go run ./cmd/server } finally { Remove-Item Env:DATABASE_URL -ErrorAction SilentlyContinue; $plain = $null; $secret.Dispose() }
