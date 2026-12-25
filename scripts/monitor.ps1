param(
 [Parameter(Mandatory=$true)][uri]$Origin,
 [Parameter(Mandatory=$true)][string]$Directory,
 [ValidateRange(1,3600)][int]$Seconds=60,
 [switch]$Once
)
$ErrorActionPreference='Stop'
if ($Origin.Scheme -notin 'https','http' -or $Origin.UserInfo -or $Origin.AbsolutePath -ne '/' -or $Origin.Query -or $Origin.Fragment) {throw 'Specify an HTTP(S) origin only'}
$folder=(Resolve-Path -LiteralPath $Directory).ProviderPath
$file=Join-Path $folder 'askbox-health.json'
$last=''
do {
 $state='unavailable'
 try {
  $response=Invoke-WebRequest -UseBasicParsing -TimeoutSec 8 -MaximumRedirection 0 -Uri ([uri]::new($Origin,'/healthz'))
  if ($response.StatusCode -eq 204 -and $response.Headers['X-Askbox-Health'] -eq 'ready') {$state='ready'}
 } catch { $state='unavailable' }
 if ($state -ne $last) {
  $last=$state
  $record=@{state=$state;at=[DateTime]::UtcNow.ToString('o')}
  $temp=Join-Path $folder ([guid]::NewGuid().ToString('N')+'.part')
  [IO.File]::WriteAllText($temp,($record|ConvertTo-Json -Compress),[Text.UTF8Encoding]::new($false))
  Move-Item -LiteralPath $temp -Destination $file -Force
  Write-Output $state
 }
 if ($Once) { if ($state -ne 'ready') {exit 1}; break }
 Start-Sleep -Seconds $Seconds
} while ($true)
