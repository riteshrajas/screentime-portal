[CmdletBinding()]
param(
    [ValidateRange(1, 65535)]
    [int]$Port = 8787,
    [switch]$AutoUpdate,
    [switch]$NoAutoUpdate,
    [string]$Pin = ""
)

$ErrorActionPreference = "Stop"

function Resolve-ExePath {
    $candidates = @(
        (Join-Path $PSScriptRoot "ScreenTimePortal.exe"),
        (Join-Path (Split-Path $PSScriptRoot -Parent) "ScreenTimePortal.exe"),
        (Join-Path $env:ProgramFiles "ScreenTimePortal\ScreenTimePortal.exe")
    )
    foreach ($candidate in $candidates) {
        if ($candidate -and (Test-Path -LiteralPath $candidate)) {
            return (Resolve-Path -LiteralPath $candidate).Path
        }
    }
    return $null
}

$exePath = Resolve-ExePath
if (-not $exePath) {
    Write-Host ""
    Write-Host "[ERROR] Could not locate ScreenTimePortal.exe next to this script, in its parent folder, or in Program Files." -ForegroundColor Red
    exit 1
}

$argsList = @("--install", "--port", "$Port")
if ($AutoUpdate) {
    $argsList += "--auto-update=true"
} elseif ($NoAutoUpdate) {
    $argsList += "--auto-update=false"
}
if (-not [string]::IsNullOrEmpty($Pin)) {
    $escapedPin = $Pin.Replace('"', '\"')
    $argsList += @("--pin", "`"$escapedPin`"")
}

Write-Host "Running ScreenTime Portal installer ($exePath)..."
Write-Host "Approve the Windows UAC prompt if asked to install to C:\Program Files\ScreenTimePortal\."

$proc = Start-Process -FilePath $exePath -ArgumentList $argsList -Wait -PassThru
if ($proc -and $proc.ExitCode -ne 0) {
    Write-Host "[ERROR] Installer exited with code $($proc.ExitCode)." -ForegroundColor Red
    exit $proc.ExitCode
}

Write-Host "[OK] ScreenTime Portal installation finished." -ForegroundColor Green
