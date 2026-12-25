param([string]$Listen = '127.0.0.1:8080')
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$keys = 'ASKBOX_LISTEN','ASKBOX_DATA','ASKBOX_NOTIFICATIONS','ASKBOX_CERT','ASKBOX_KEY'
$previous = @{}
foreach ($key in $keys) { $previous[$key] = [Environment]::GetEnvironmentVariable($key) }
Push-Location $root
try {
    if ($Listen -notmatch '^127\.0\.0\.1:\d+$') { throw 'Loopback only' }
    $env:ASKBOX_LISTEN = $Listen
    $env:ASKBOX_DATA = Join-Path $root '.local/data'
    $env:ASKBOX_NOTIFICATIONS = Join-Path $root '.local/events'
    $env:ASKBOX_CERT = $null
    $env:ASKBOX_KEY = $null
    New-Item -ItemType Directory -Force -Path $env:ASKBOX_NOTIFICATIONS | Out-Null
    & ./dist/askbox.exe
    if ($LASTEXITCODE -ne 0) { throw "Askbox stopped ($LASTEXITCODE)" }
} finally {
    foreach ($key in $keys) { [Environment]::SetEnvironmentVariable($key,$previous[$key]) }
    Pop-Location
}
