[CmdletBinding()]
param(
 [Parameter(Mandatory=$true)][string]$Archive,
 [Parameter(Mandatory=$true)][ValidatePattern('^[A-Fa-f0-9]{64}$')][string]$ExpectedSha256,
 [Parameter(Mandatory=$true)][string]$Destination,
 [string]$Config,
 [switch]$Activate
)
$ErrorActionPreference='Stop'
$archivePath=(Resolve-Path -LiteralPath $Archive).ProviderPath
if ((Get-FileHash -Algorithm SHA256 -LiteralPath $archivePath).Hash -ne $ExpectedSha256) { throw 'ZIP hash mismatch' }
if (Test-Path -LiteralPath $Destination) { throw 'A new directory is required' }
Add-Type -AssemblyName System.IO.Compression.FileSystem
$zip=[IO.Compression.ZipFile]::OpenRead($archivePath)
try {
 $bytes=0
 foreach ($entry in $zip.Entries) {
  if ($entry.FullName -match '(^[/\\]|:|(^|[/\\])\.\.([/\\]|$))') { throw 'Invalid entry' }
  $bytes+=$entry.Length
  if ($bytes -gt 256MB) { throw 'Package size limit' }
 }
} finally { $zip.Dispose() }
Expand-Archive -LiteralPath $archivePath -DestinationPath $Destination
$root=(Resolve-Path -LiteralPath $Destination).ProviderPath
$newExe=(Resolve-Path -LiteralPath (Join-Path $root 'dist/askbox.exe')).ProviderPath
& $newExe -doctor
if ($LASTEXITCODE -ne 0) { throw 'Dependency check failed' }
if (-not $Activate) { Write-Output "Staged only: $root"; return }
if (-not $Config) { throw 'Supply the active service config' }
$yaml=(Resolve-Path -LiteralPath $Config).ProviderPath
$service=Get-CimInstance -ClassName Win32_Service -Filter "Name='Askbox'"
if (-not $service -or $service.State -ne 'Running') { throw 'Expected running Askbox service' }
$oldCommand=$service.PathName
if ($oldCommand -notmatch '^"([^"]+)" -config "([^"]+)"$' -or $Matches[2] -ne $yaml) { throw 'Unexpected service command or config' }
$oldExe=$Matches[1]
if ($env:ASKBOX_DATA) { throw 'Clear ASKBOX_DATA to use the service config' }
$backup=Join-Path $root 'snapshot'
$restored=Join-Path $root 'data'
$nextConfig=Join-Path $root 'active.yaml'
$lines=Get-Content -LiteralPath $yaml -Encoding UTF8
$dataLines=@($lines | Where-Object { $_ -match '^data:\s+' })
if ($dataLines.Count -ne 1) { throw 'Expected exactly one top-level data key' }
$pathValue=$dataLines[0].Substring(5).Trim().Trim('"').Trim("'")
if (-not [IO.Path]::IsPathRooted($pathValue)) { throw 'Use absolute service paths' }
$escaped=$restored.Replace("'","''")
$updated=$lines | ForEach-Object { if ($_ -match '^data:\s+') { "data: '$escaped'" } else { $_ } }
[IO.File]::WriteAllLines($nextConfig,[string[]]$updated,[Text.UTF8Encoding]::new($false))
function Set-AskboxServiceCommand([string]$Command) {
 $result=Invoke-CimMethod -InputObject $service -MethodName Change -Arguments @{ PathName=$Command }
 if ($result.ReturnValue -ne 0) { throw "Service update failed $($result.ReturnValue)" }
}
Stop-Service -Name Askbox
try {
 & $oldExe -config $yaml -backup $backup
 if ($LASTEXITCODE -ne 0) { throw 'Backup failed' }
 & $newExe -config $nextConfig -restore $backup
 if ($LASTEXITCODE -ne 0) { throw 'Restore failed' }
 Set-AskboxServiceCommand ('"{0}" -config "{1}"' -f $newExe,$nextConfig)
 Start-Service -Name Askbox
 Start-Sleep -Seconds 5
 if ((Get-Service -Name Askbox).Status -ne 'Running') { throw 'Startup failed' }
 Write-Output "Active config: $nextConfig"
} catch {
 if ((Get-Service -Name Askbox).Status -ne 'Stopped') { Stop-Service -Name Askbox }
 Set-AskboxServiceCommand $oldCommand
 Start-Service -Name Askbox
 throw
}
