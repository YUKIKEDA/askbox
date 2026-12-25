param([switch]$E2E, [switch]$Install, [string]$Output='dist/askbox.exe')
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
function Invoke-CheckedTool {
    param([string]$Program, [string[]]$Arguments)
    & $Program @Arguments
    if ($LASTEXITCODE -ne 0) { throw "$Program failed ($LASTEXITCODE)" }
}
$oldCgo = $env:CGO_ENABLED
Push-Location $root
try {
    if ($Install) { Invoke-CheckedTool npm.cmd @('--prefix','web','ci','--ignore-scripts') }
    Invoke-CheckedTool npm.cmd @('--prefix','web','run','check','--','--fail-on-warnings')
    Invoke-CheckedTool npm.cmd @('--prefix','web','run','lint')
    Invoke-CheckedTool npm.cmd @('--prefix','web','run','format:check')
    Invoke-CheckedTool npm.cmd @('--prefix','web','test')
    Invoke-CheckedTool npm.cmd @('--prefix','web','run','build')
    $env:CGO_ENABLED = '0'
    $changed = & gofmt -s -l cmd internal web/assets.go
    if ($changed -or $LASTEXITCODE -ne 0) { throw "gofmt required: $changed" }
    Invoke-CheckedTool go @('test','-cover','./...')
    Invoke-CheckedTool go @('vet','./...')
    Invoke-CheckedTool golangci-lint @('run','./...')
    Invoke-CheckedTool go @('build','-trimpath','-o',$Output,'./cmd/askbox')
    if ($E2E) {
        $prev = $env:ASKBOX_E2E_BINARY
        try {
            $env:ASKBOX_E2E_BINARY = (Resolve-Path -LiteralPath $Output).ProviderPath
            Invoke-CheckedTool node @('web/e2e.mjs')
        } finally { $env:ASKBOX_E2E_BINARY = $prev }
    }
} finally {
    $env:CGO_ENABLED = $oldCgo
    Pop-Location
}
