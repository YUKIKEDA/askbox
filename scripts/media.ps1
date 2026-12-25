param([string]$Folder='.local/media')
$ErrorActionPreference='Stop'
New-Item -ItemType Directory -Path $Folder -Force | Out-Null
$root=(Resolve-Path -LiteralPath $Folder).ProviderPath
Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'ocr.cjs') -Destination $root
Copy-Item -LiteralPath (Join-Path $PSScriptRoot 'media/package.json'),(Join-Path $PSScriptRoot 'media/package-lock.json') -Destination $root
& npm.cmd --prefix $root ci --ignore-scripts --no-audit --no-fund
if ($LASTEXITCODE -ne 0) { throw 'Install failed' }
New-Item -ItemType Directory -Path (Join-Path $root 'languages') -Force | Out-Null
foreach ($lang in 'eng','jpn') {
 Copy-Item -LiteralPath (Join-Path $root "node_modules/@tesseract.js-data/$lang/4.0.0_best_int/$lang.traineddata.gz") -Destination (Join-Path $root 'languages')
}
$env:ASKBOX_MEDIA=$root
Write-Output "Set ASKBOX_MEDIA=$root for the Askbox process."
