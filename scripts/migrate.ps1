$ErrorActionPreference = 'Stop'
Set-Location (Split-Path -Parent $PSScriptRoot)
$secret=Read-Host 'foodflow_app password' -AsSecureString
$old=$env:PGPASSWORD
$temp=[IO.Path]::GetTempFileName()
try {
 $env:PGPASSWORD=[Net.NetworkCredential]::new('', $secret).Password
 $lines=@('BEGIN;', 'SELECT pg_advisory_xact_lock(73183001);', 'CREATE TABLE IF NOT EXISTS schema_migrations (version text PRIMARY KEY, checksum text NOT NULL, applied_at timestamptz NOT NULL DEFAULT now());')
 foreach($f in (Get-ChildItem migrations -Filter '*.sql' | Sort-Object Name)) {
  if($f.Name -notmatch '^[0-9]+_[a-z0-9_]+\.sql$'){throw 'Invalid migration filename'}
  $v=$f.Name; $sha=[Security.Cryptography.SHA256]::Create(); try { $hash=[BitConverter]::ToString($sha.ComputeHash([Text.Encoding]::UTF8.GetBytes(([IO.File]::ReadAllText($f.FullName) -replace "`r`n","`n")))).Replace("-","") } finally { $sha.Dispose() }
  $lines += "SELECT EXISTS(SELECT 1 FROM schema_migrations WHERE version='$v' AND checksum <> '$hash') AS mismatch \gset"
  $lines += '\if :mismatch'
  $lines += "SELECT 1/0;"
  $lines += '\endif'
  $lines += "SELECT NOT EXISTS(SELECT 1 FROM schema_migrations WHERE version='$v') AS pending \gset"
  $lines += '\if :pending'
  $lines += [IO.File]::ReadAllText($f.FullName)
  $lines += "INSERT INTO schema_migrations(version,checksum) VALUES ('$v','$hash');"
  $lines += '\endif'
 }
 $lines += 'COMMIT;'
 $lines += 'SELECT version, applied_at FROM schema_migrations ORDER BY version;'
 $lines += "SELECT tablename FROM pg_tables WHERE schemaname='public' ORDER BY tablename;"
 [IO.File]::WriteAllLines($temp,[string[]]$lines,[Text.UTF8Encoding]::new($false))
 & psql -X -w -h localhost -p 5432 -U foodflow_app -d foodflow -v ON_ERROR_STOP=1 -f $temp
 if($LASTEXITCODE -ne 0){throw 'Migration failed. Check PostgreSQL output.'}
} finally { $env:PGPASSWORD=$old; $secret.Dispose(); Remove-Item -LiteralPath $temp -Force }
