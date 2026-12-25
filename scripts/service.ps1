param(
 [Parameter(Mandatory=$true)][ValidateSet('Install','Remove','Start','Stop','Status')][string]$Action,
 [string]$Config,
 [string]$Binary=(Join-Path (Split-Path -Parent $PSScriptRoot) 'dist/askbox.exe')
)
$ErrorActionPreference='Stop'
$name='Askbox'
switch ($Action) {
 'Install' {
  if (-not $Config) { throw 'Supply -Config with absolute data and notification paths.' }
  $exe=(Resolve-Path -LiteralPath $Binary).ProviderPath
  $yaml=(Resolve-Path -LiteralPath $Config).ProviderPath
  if ((Get-Service -Name $name -ErrorAction SilentlyContinue)) { throw 'Service already exists' }
  $serviceCommand='"{0}" -config "{1}"' -f $exe,$yaml
  $account=New-Object System.Management.Automation.PSCredential('NT AUTHORITY\LocalService',(New-Object System.Security.SecureString))
  New-Service -Name $name -BinaryPathName $serviceCommand -StartupType Automatic -Credential $account -Description 'Askbox support portal'
  & sc.exe failure $name reset= 86400 actions= restart/60000/restart/120000/restart/300000
  if ($LASTEXITCODE -ne 0) { throw 'Failed to configure recovery' }
 }
 'Remove' {
  Stop-Service -Name $name
  & sc.exe delete $name
  if ($LASTEXITCODE -ne 0) { throw 'Failed to remove service' }
 }
 'Start' { Start-Service -Name $name }
 'Stop' { Stop-Service -Name $name }
 'Status' { Get-Service -Name $name }
}
