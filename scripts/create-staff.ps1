$ErrorActionPreference = 'Stop'

Push-Location (Split-Path -Parent $PSScriptRoot)

$names = @(
    'DATABASE_URL',
    'FOODFLOW_DEV_SEED',
    'FOODFLOW_CASHIER_PASSWORD',
    'FOODFLOW_COOK_PASSWORD',
    'FOODFLOW_WAITER_PASSWORD'
)

$previous = @{}

foreach ($name in $names) {
    $previous[$name] = [Environment]::GetEnvironmentVariable(
        $name, 'Process'
    )
}

try {
    . "$PSScriptRoot/load-local.ps1"

    $env:FOODFLOW_DEV_SEED = '1'

    $env:FOODFLOW_CASHIER_PASSWORD = 'Cashier-dev-2026!'
    $env:FOODFLOW_COOK_PASSWORD = 'Cook-dev-2026!'
    $env:FOODFLOW_WAITER_PASSWORD = 'Waiter-dev-2026!'

    & go run ./cmd/create-staff

    if ($LASTEXITCODE -ne 0) {
        throw 'Staff account creation failed'
    }

    Write-Host 'STAFF ACCOUNTS READY' -ForegroundColor Green
}
finally {
    foreach ($name in $names) {
        [Environment]::SetEnvironmentVariable(
            $name,
            $previous[$name],
            'Process'
        )
    }

    $dbPassword = $null

    Pop-Location
}
