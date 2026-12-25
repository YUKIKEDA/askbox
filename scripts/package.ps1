param([string]$Binary='dist/askbox.exe')
$ErrorActionPreference='Stop'
Push-Location (Split-Path -Parent $PSScriptRoot)
try {
 $stage=Join-Path 'dist' ('package-'+[guid]::NewGuid().ToString('N'))
 foreach($folder in 'dist','scripts','manual/docs','design/examples'){
  New-Item -ItemType Directory -Path (Join-Path $stage $folder) -Force | Out-Null
 }
 Copy-Item -LiteralPath $Binary -Destination (Join-Path $stage 'dist/askbox.exe')
 Copy-Item -LiteralPath 'scripts/service.ps1','scripts/local.ps1','scripts/update.ps1','scripts/teams-flow.py','scripts/monitor.ps1' -Destination (Join-Path $stage 'scripts')
 Copy-Item -LiteralPath 'config.local.example.yaml','README.md' -Destination $stage
 Copy-Item -LiteralPath 'scripts/ocr.cjs','scripts/media.ps1','scripts/media' -Destination (Join-Path $stage 'scripts') -Recurse
 Copy-Item manual/docs/* -Destination (Join-Path $stage 'manual/docs')
 Copy-Item design/examples/*.json -Destination (Join-Path $stage 'design/examples')
 Copy-Item -LiteralPath 'design/eval-results.csv' -Destination (Join-Path $stage 'design')
 Copy-Item design/*.md -Destination (Join-Path $stage 'design')
 Copy-Item -LiteralPath 'design/decisions' -Destination (Join-Path $stage 'design') -Recurse
 Copy-Item -LiteralPath 'GLOSSARY.md' -Destination $stage
 Compress-Archive -Path (Join-Path $stage '*') -DestinationPath dist/Askbox-Windows.zip -Force
 $digest=(Get-FileHash -Algorithm SHA256 -LiteralPath dist/Askbox-Windows.zip).Hash
 Set-Content -LiteralPath dist/Askbox-Windows.sha256 -Value "$digest  Askbox-Windows.zip" -Encoding Ascii
} finally { Pop-Location }
