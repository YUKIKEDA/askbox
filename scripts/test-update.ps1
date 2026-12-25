param([Parameter(Mandatory=$true)][ValidatePattern('^check-[a-zA-Z0-9_]+$')][string]$Fixture,[string]$Binary='dist/askbox.exe')
$ErrorActionPreference='Stop'
# Local stand-ins for the service controller. Never register, start, or stop an OS service.
function Invoke-WebRequest {
 if ($scenario -eq 'unhealthy' -and $fakeService.Starts -eq 1) {return @{StatusCode=503}}
 return @{StatusCode=204;Headers=@{'X-Askbox-Health'='ready'}}
}
function Get-CimInstance { param($ClassName,$Filter) return $fakeService }
function Get-Service { param($Name) return $fakeService }
function Stop-Service { param($Name) $fakeService.Status='Stopped' }
function Start-Service {
 param($Name)
 $fakeService.Starts++
 if ($scenario -eq 'startup' -and $fakeService.Starts -eq 1) { throw 'Simulated start failure' }
 $fakeService.Status='Running'
}
function Invoke-CimMethod {
 param($InputObject,$MethodName,$Arguments)
 $fakeService.PathName=$Arguments.PathName
 return @{ ReturnValue=0 }
}
foreach ($name in 'Start-Service','Stop-Service','Get-Service','Get-CimInstance','Invoke-CimMethod') {
 if ((Get-Command $name).CommandType -ne 'Function') { throw 'No local mock' }
}
$base=Split-Path -Parent $PSScriptRoot
$fixturePath=Join-Path $base "dist/$Fixture"
if (-not (Test-Path -LiteralPath (Join-Path $fixturePath 'fixture.yaml'))) { throw 'E2E fixture required' }
$archive=Join-Path $base 'dist/Askbox-Windows.zip'
$sha=(Get-Content -LiteralPath (Join-Path $base 'dist/Askbox-Windows.sha256')).Split(' ')[0]
$dir=Join-Path $base ('dist/update-test-'+[guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $dir | Out-Null
$live=Join-Path $dir 'fixture'
Copy-Item -LiteralPath $fixturePath -Destination $live -Recurse
$config=Join-Path $dir 'service.yaml'
[IO.File]::WriteAllText($config,"data: '$live'",[Text.UTF8Encoding]::new($false))
$old='"{0}" -config "{1}"' -f (Resolve-Path -LiteralPath $Binary).ProviderPath,$config
foreach($scenario in 'startup','unhealthy','ok') {
 $simulateFailure=$scenario -ne 'ok'
 $fakeService=@{ State='Running'; Status='Running'; Starts=0; PathName=$old }
 $dest=Join-Path $dir "run-$scenario"
 try {
  & (Join-Path $PSScriptRoot 'update.ps1') -Archive $archive -ExpectedSha256 $sha -Destination $dest -Config $config -Activate -Origin http://127.0.0.1 -ReadySeconds 1
  if ($simulateFailure) { throw 'Expected rollback' }
 } catch {
  if (-not $simulateFailure -or $_.Exception.Message -notin 'Simulated start failure','Askbox health check failed') { throw }
 }
 if ($fakeService.Status -ne 'Running' -or ($fakeService.PathName -eq $old) -ne $simulateFailure) { throw 'Unexpected service state' }
 if (-not (Test-Path -LiteralPath (Join-Path $dest 'data/askbox.db'))) { throw 'No restore' }
 Write-Output "PASS simulated service controller, rollback=$simulateFailure"
}
