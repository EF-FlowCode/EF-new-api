[CmdletBinding()]
param(
    [Parameter(Position = 0)]
    [ValidateSet('plan', 'verify', 'prepare', 'run', 'resume', 'status', 'recover', 'cleanup', 'rollback', 'retire-rollback')]
    [string]$Action = 'plan',
    [string]$Config = '',
    [string]$Release = '',
    [string]$Baseline = '',
    [switch]$Maintenance,
    # Task plugins whose billing replay may differ, e.g. -AcceptPluginChange doubao,kling
    [string[]]$AcceptPluginChange = @()
)
$ErrorActionPreference = 'Stop'
$python = if ($env:NEW_API_PYTHON) { $env:NEW_API_PYTHON } else { 'E:\path\python\python.exe' }
$arguments = @('-X', 'utf8', (Join-Path $PSScriptRoot 'release/release.py'), $Action)
if ($Config) { $arguments += @('--config', $Config) }
if ($Release) { $arguments += @('--release', $Release) }
if ($Baseline) { $arguments += @('--baseline', $Baseline) }
if ($Maintenance) { $arguments += '--maintenance' }
if ($AcceptPluginChange.Count -gt 0) { $arguments += @('--accept-plugin-change', ($AcceptPluginChange -join ',')) }
& $python @arguments
exit $LASTEXITCODE
