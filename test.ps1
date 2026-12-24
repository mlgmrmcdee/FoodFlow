$ErrorActionPreference='Stop'
Set-Location $PSScriptRoot
function Run($exe,$argv){& $exe @argv;if($LASTEXITCODE -ne 0){throw "$exe failed: $LASTEXITCODE"}}
Write-Host '[1] Git secret exclusion'
Run git @('check-ignore','-q','.env.local')
if(& git ls-files -- .env.local){throw 'Local secret tracked'}
# Required integration configuration
. "$PSScriptRoot/scripts/load-local.ps1"
if (!$env:DATABASE_URL) { throw 'DATABASE_URL missing' }
Write-Host '[2] Go vet and tests'
Run go @('vet','./cmd/...','./internal/...')
$results = & go test -count=1 -v ./cmd/... ./internal/...
$testExit = $LASTEXITCODE
$results | Write-Host

if ($testExit -ne 0) {
    throw 'Go tests failed'
}

foreach ($required in @('TestAuthIntegration','TestMenuIntegration','TestOrderIntegration','TestStaffOrderIntegration','TestStaffSeedIntegration')) {
    if (($results -join "`n") -notmatch ("(?m)^--- PASS: " + $required + " \(")) {
        throw "Required test did not pass: $required"
    }
}
Write-Host '[3] Frontend build and lint'
Push-Location frontend
try{Run npm.cmd @('run','build');Run npm.cmd @('run','lint');Run npm.cmd @('test')}finally{Pop-Location}
Write-Host '[4] Migration repeatability'
Run powershell.exe @('-NoProfile','-ExecutionPolicy','Bypass','-File','scripts/migrate.ps1')
Run powershell.exe @('-NoProfile','-ExecutionPolicy','Bypass','-File','scripts/migrate.ps1')
Write-Host '[5] Database constraints'
. "$PSScriptRoot/scripts/load-local.ps1"
$old=$env:PGPASSWORD
try{
$env:PGPASSWORD=$dbPassword
$sql=@"
BEGIN;
DO `$`$
DECLARE c bigint;
BEGIN
 IF (SELECT count(*) FROM roles WHERE code IN ('admin','cashier','cook','waiter')) <> 4 THEN RAISE EXCEPTION 'Missing roles'; END IF;
 IF (SELECT count(*) FROM information_schema.tables WHERE table_schema='public' AND table_name IN ('roles','users','sessions','categories','products','dining_tables','orders','order_items','order_status_history','payments','settings','audit_log','schema_migrations')) <> 13 THEN RAISE EXCEPTION 'Missing tables'; END IF;
 INSERT INTO categories(name) VALUES ('test-'||gen_random_uuid()) RETURNING id INTO c;
 BEGIN INSERT INTO products(category_id,name,price_minor) VALUES(c,'negative',-1); RAISE EXCEPTION 'Negative price accepted'; EXCEPTION WHEN check_violation THEN NULL; END;
 BEGIN INSERT INTO products(category_id,name,price_minor) VALUES(-1,'orphan',100); RAISE EXCEPTION 'Orphan accepted'; EXCEPTION WHEN foreign_key_violation THEN NULL; END;
 BEGIN INSERT INTO sessions(token_hash,expires_at) VALUES(decode('00','hex'),now()+interval '1 hour'); RAISE EXCEPTION 'Invalid token accepted'; EXCEPTION WHEN check_violation THEN NULL; END;
 RAISE NOTICE 'Schema and constraint tests passed';
END;
`$`$;
ROLLBACK;
"@
$sql | & psql -X -w -h localhost -p 5432 -U foodflow_app -d foodflow -v ON_ERROR_STOP=1
if($LASTEXITCODE -ne 0){throw 'Database tests failed'}
}finally{$env:PGPASSWORD=$old;Remove-Item Env:DATABASE_URL -ErrorAction SilentlyContinue;$dbPassword=$null}
Write-Host 'ALL TESTS PASSED' -ForegroundColor Green





