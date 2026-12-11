[CmdletBinding()]
param()

$ErrorActionPreference = "Stop"

function Resolve-ExePath {
    $candidates = @(
        (Join-Path $env:ProgramFiles "ScreenTimePortal\ScreenTimePortal.exe"),
        (Join-Path $PSScriptRoot "ScreenTimePortal.exe"),
        (Join-Path (Split-Path $PSScriptRoot -Parent) "ScreenTimePortal.exe")
    )
    foreach ($candidate in $candidates) {
        if ($candidate -and (Test-Path -LiteralPath $candidate)) {
            return (Resolve-Path -LiteralPath $candidate).Path
        }
    }
    return $null
}

Write-Host ""
Write-Host "Uninstalling ScreenTime Portal..."

$exePath = Resolve-ExePath
if ($exePath) {
    $proc = Start-Process -FilePath $exePath -ArgumentList "--uninstall" -Wait -PassThru
    if ($proc -and $proc.ExitCode -ne 0) {
        Write-Host "[WARN] Uninstaller exited with code $($proc.ExitCode)." -ForegroundColor Yellow
        exit $proc.ExitCode
    }
} else {
    Write-Host "[WARN] Could not locate ScreenTimePortal.exe; checking legacy scheduled task only." -ForegroundColor Yellow
}

# Clean up any legacy Wave 1 Scheduled Task if present.
try {
    $existingTask = Get-ScheduledTask -TaskName "ScreenTimePortal" -ErrorAction SilentlyContinue
    if ($existingTask) {
        Stop-ScheduledTask -TaskName "ScreenTimePortal" -ErrorAction SilentlyContinue
        Unregister-ScheduledTask -TaskName "ScreenTimePortal" -Confirm:$false
        Write-Host "[OK] Removed legacy Scheduled Task 'ScreenTimePortal'." -ForegroundColor Green
    }
} catch {
    # Ignore if ScheduledTask module is unavailable or requires elevation.
}

Write-Host "[OK] Uninstall complete." -ForegroundColor Green
