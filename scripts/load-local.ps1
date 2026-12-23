$path=Join-Path (Split-Path -Parent $PSScriptRoot) '.env.local'
if(!(Test-Path $path)){throw 'Missing .env.local'}
$line=Get-Content $path | Where-Object { $_ -match '^DB_PASSWORD=' } | Select-Object -First 1
if(!$line){throw 'Missing DB_PASSWORD'}
$dbPassword=$line.Substring(12)
$env:DATABASE_URL='postgres://foodflow_app:'+[Uri]::EscapeDataString($dbPassword)+'@localhost:5432/foodflow?sslmode=disable'
