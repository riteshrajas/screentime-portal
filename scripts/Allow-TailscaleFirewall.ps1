[CmdletBinding()]
param(
    [ValidateRange(1, 65535)]
    [int]$Port = 8787
)

$ErrorActionPreference = "Stop"
$RuleName = "ScreenTime Portal (Tailscale Only)"
$TailscaleSubnet = "100.64.0.0/10"

function Test-IsAdministrator {
    $identity = [Security.Principal.WindowsIdentity]::GetCurrent()
    $principal = New-Object Security.Principal.WindowsPrincipal($identity)
    return $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
}

if (-not (Test-IsAdministrator)) {
    Write-Host ""
    Write-Host "Administrator privileges are required to update Windows Defender Firewall." -ForegroundColor Yellow
    Write-Host ""
    Write-Host "How to run this script as Administrator:" -ForegroundColor Cyan
    Write-Host "  1. Open Start, search for 'PowerShell', right-click 'Windows PowerShell', and click 'Run as administrator'."
    Write-Host "  2. Run this command:"
    Write-Host "     powershell -ExecutionPolicy Bypass -File `"$PSCommandPath`" -Port $Port"
    Write-Host ""
    exit 1
}

try {
    $existing = Get-NetFirewallRule -DisplayName $RuleName -ErrorAction SilentlyContinue
    if ($existing) {
        $existing | Remove-NetFirewallRule
    }

    New-NetFirewallRule `
        -DisplayName $RuleName `
        -Direction Inbound `
        -Action Allow `
        -Protocol TCP `
        -LocalPort $Port `
        -RemoteAddress $TailscaleSubnet `
        -Profile Any `
        -Enabled True `
        -Description "Allows inbound ScreenTime Portal web access only from Tailscale peers ($TailscaleSubnet)." | Out-Null

    Write-Host ""
    Write-Host "[OK] Firewall rule '$RuleName' created." -ForegroundColor Green
    Write-Host "     Allowed: TCP port $Port ONLY from Tailscale subnet $TailscaleSubnet"
    Write-Host "     Blocked: Public Wi-Fi and non-Tailscale LAN devices remain blocked."
    Write-Host ""
}
catch {
    Write-Host ""
    Write-Host "[ERROR] Failed to create firewall rule '$RuleName': $($_.Exception.Message)" -ForegroundColor Red
    exit 1
}
