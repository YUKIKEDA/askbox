# Only run on an isolated GitHub-hosted Windows VM, never a workstation.
$ErrorActionPreference='Stop'
if ($env:GITHUB_ACTIONS -ne 'true' -or $env:RUNNER_ENVIRONMENT -ne 'github-hosted' -or $env:RUNNER_OS -ne 'Windows') { throw 'Hosted Windows runner required' }
if (Get-Service Askbox -ErrorAction SilentlyContinue) { throw 'Existing service' }
$root=Join-Path $env:ProgramData ('AskboxTest-'+[guid]::NewGuid().ToString('N'))
$data=Join-Path $root 'data'
New-Item -ItemType Directory -Path $data | Out-Null
$exe=Join-Path $root 'askbox.exe'
Copy-Item -LiteralPath dist/askbox.exe -Destination $exe
$yaml=Join-Path $root 'service.yaml'
$origin='http://127.0.0.1:19387'
Set-Content -LiteralPath $yaml -Value "listen: '127.0.0.1:19387'`ndata: '$data'" -Encoding utf8NoBOM
# Disposable VM and synthetic data only. Allow LocalService to use the restored database as well.
& icacls.exe $root /grant '*S-1-5-19:(OI)(CI)M'
if ($LASTEXITCODE -ne 0) {throw 'Test ACL setup failed'}
function Assert-AskboxReady {
 for ($attempt=0;$attempt -lt 45;$attempt++) {
  try {
   $response=Invoke-WebRequest "$origin/healthz" -TimeoutSec 2
   if ($response.StatusCode -eq 204 -and $response.Headers['X-Askbox-Health'] -eq 'ready') {return}
  } catch {Write-Verbose 'Starting'}
  Start-Sleep 1
 }
 throw 'Service not ready'
}
./scripts/package.ps1
$sha=(Get-FileHash dist/Askbox-Windows.zip).Hash
./scripts/service.ps1 -Action Install -Binary $exe -Config $yaml
try {
 ./scripts/service.ps1 -Action Start
 Assert-AskboxReady
 $svc=Get-CimInstance Win32_Service -Filter "Name='Askbox'"
 if ($svc.StartMode -ne 'Auto' -or $svc.StartName -notmatch 'LocalService$' -or $svc.ProcessId -le 0 -or (Get-Process -Id $svc.ProcessId).Path -ne $exe) {throw 'Unexpected service configuration'}
 Stop-Process -Id $svc.ProcessId -Force
 Start-Sleep 62
 Assert-AskboxReady
 # Inject only the failed readiness signal. The service, DB, update and rollback are real.
 $trial=Join-Path $root 'failed'
 & {
  function Invoke-WebRequest {
   $current=Get-CimInstance Win32_Service -Filter "Name='Askbox'"
   if ($current.PathName.Contains($trial)) {return @{StatusCode=503}}
   Microsoft.PowerShell.Utility\Invoke-WebRequest -Uri "$origin/healthz" -TimeoutSec 3
  }
  try {
   ./scripts/update.ps1 -Archive dist/Askbox-Windows.zip -ExpectedSha256 $sha -Destination $trial -Config $yaml -Origin $origin -Activate -ReadySeconds 10
   throw 'Expected rollback'
  } catch {
   if ($_.Exception.Message -ne 'Askbox health check failed') {throw}
  }
 }
 if ((Get-CimInstance Win32_Service -Filter "Name='Askbox'").PathName -ne $svc.PathName) {throw 'Old service not restored'}
 Assert-AskboxReady
 ./scripts/update.ps1 -Archive dist/Askbox-Windows.zip -ExpectedSha256 $sha -Destination (Join-Path $root 'next') -Config $yaml -Origin $origin -Activate
 Assert-AskboxReady
 ./scripts/service.ps1 -Action Stop
 ./scripts/service.ps1 -Action Start
 Assert-AskboxReady
} finally {
 ./scripts/service.ps1 -Action Remove
}
