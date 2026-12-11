# ScreenTime Portal

A lightweight, transparent Windows screen-time tracker, parental control portal, and companion browser extension built for monitoring and managing app usage (such as **Roblox**, **Minecraft**, **Discord**) and website access on a Windows PC from any phone, tablet, or laptop on your **Tailscale** network.

- **Single standalone Windows app (`ScreenTimePortal.exe`)** — double-click it right from your `Downloads` folder to install itself cleanly into `C:\Program Files\ScreenTimePortal\`, run silently in the **Windows System Tray** (zero terminal window!), and start automatically at sign-in.
- **App Time Limits & Instant Controls** — set daily time limits per app (e.g., Roblox 60m/day), get a 5-minute tray warning, enforce limits automatically, or grant **`+15m`** bonus time / **`Unlock Today`** remotely from your phone over Tailscale.
- **Website Allow/Disallow & YouTube Shorts-Only Restriction** — switch between **Blocklist** and **Allowlist** modes, block or allow specific websites, and restrict **YouTube Shorts** (`youtube.com/shorts`) & hide Shorts shelves while keeping normal YouTube (`youtube.com/watch?...`, search, channels) working.
- **Tailscale-first security** — accepts remote portal connections **only from your Tailscale network (`100.64.0.0/10` / `fd7a:115c:a1e0::/48`)** and `localhost` by default, keeping public Wi-Fi out, with optional PIN lock.
- **Wi-Fi vs. all-connections website tracking** — detects Windows Wi-Fi SSID and signal strength so you can filter website usage specifically while on Wi-Fi.
- **Built-in Auto-Updater** — optional automatic update checks & one-click installation over HTTPS or Tailscale.

---

## Quick Install on Windows (1-Click Standalone Installer)

1. Make sure [Tailscale](https://tailscale.com/download/windows) is installed and signed in on:
   - the Windows PC being managed, and
   - your phone or laptop where you want to view and manage the portal.
2. Download **`ScreenTimePortal.exe`** (or unzip `ScreenTimePortal-Windows.zip`) onto the Windows PC — even directly into your `Downloads` folder.
3. **Double-click `ScreenTimePortal.exe`**:
   - If Windows Defender SmartScreen appears, click **More info** -> **Run anyway**.
   - A setup dialog explains where it will install and asks: **"Would you like to enable automatic updates?"** — click **Yes** or **No**.
   - Approve the Windows **UAC** administrator prompt.
4. ScreenTime Portal automatically:
   - Installs into **`C:\Program Files\ScreenTimePortal\`** (including `ScreenTimePortal.exe`, `browser-extension\`, and `config.defaults.json`).
   - Registers auto-start at Windows sign-in and adds **ScreenTime Portal** to **Windows Add/Remove Programs**.
   - Adds the **`ScreenTime Portal (Tailscale Only)`** Windows Defender Firewall rule.
   - Launches silently in the **Windows System Tray** (teal clock icon — zero terminal window!).
   - **Copies your Tailscale Portal Link to the clipboard** and shows a confirmation dialog with the link.
5. **You can safely delete the downloaded `ScreenTimePortal.exe` from `Downloads`** once installation finishes — the installed app runs from `C:\Program Files\ScreenTimePortal\`.

> **Tip (Portable / Quick Preview without Installing):** Double-click `Start-ScreenTime.bat` or run `ScreenTimePortal.exe --portable` to launch in the System Tray from the current folder without modifying `Program Files` or startup entries.

---

## Managing from the Windows System Tray

Once running, look for the **teal clock icon** in the Windows System Tray (near the clock in the bottom-right taskbar; click `^` if hidden):

- **Double-click the tray icon** to open `http://localhost:8787` in your browser.
- **Right-click the tray icon** for quick actions:
  - **Open ScreenTime Portal** — opens the web dashboard locally.
  - **Copy Tailscale Portal Link** — copies your Tailscale URL (`http://100.x.y.z:8787` or MagicDNS) to the clipboard.
  - **Check for Updates...** — immediately checks your configured update feed.
  - **Status line** — shows whether the app is running in Live Tracking or Demo mode.
  - **Uninstall ScreenTime Portal...** — removes the Program Files installation, startup entry, and firewall rule.
  - **Quit** — stops the tray tracker cleanly.

Open the copied Tailscale link (`http://100.x.y.z:8787` or `http://<pc-name>.tailxxxx.ts.net:8787`) on your phone or laptop while connected to Tailscale to view stats and manage rules from anywhere.

---

## Setting App Time Limits, Website Filters & YouTube Shorts Restriction

Open your portal (`http://localhost:8787` on the PC or your Tailscale link from another device) and scroll to **Limits & Controls**:

### 1. App Time Limits
- Ensure **Enforce Limits** is toggled **ON**.
- Type or choose an app name (e.g. `Roblox`, `Minecraft`, `Discord`, `Comet`, `Google Chrome`), enter a daily limit in minutes (e.g. `60`), and click **Set Limit**.
- ScreenTime Portal shows a tray notification warning when **5 minutes** remain, and closes the app window if the daily limit is reached.
- Need flexibility? Click **`+15m`** to add bonus minutes for today or **`Unlock Today`** / **`Re-lock`** at any time — daily overrides automatically reset at midnight.

### 2. Website Allow / Disallow & YouTube Shorts-Only Restriction
1. **Load the Companion Browser Extension** in **Comet**, **Google Chrome**, or **Microsoft Edge** on the Windows PC (required for website blocking, YouTube Shorts blocking, and exact domain tracking):
   - Open **`comet://extensions`** in Comet, **`chrome://extensions`** in Chrome, or **`edge://extensions`** in Edge.
   - Enable **Developer mode** (top-right toggle).
   - Click **Load unpacked**.
   - Select **`C:\Program Files\ScreenTimePortal\browser-extension`** (or the `browser-extension` folder if running portable).
2. **Restrict YouTube Shorts (while keeping normal YouTube working):**
   - In the portal under **Website Access & Content Restrictions**, toggle **Restrict YouTube Shorts** **ON**.
   - Direct visits or SPA clicks to `youtube.com/shorts/...` (including `www.youtube.com` and `m.youtube.com`) are immediately redirected to a clean notice with a **Back to YouTube** button.
   - Shorts shelves, Shorts sidebar buttons, and channel Shorts tabs are hidden cleanly, while normal YouTube (`youtube.com/`, `youtube.com/watch?...`, search, and creator channels) stays **allowed** — even when **Allowlist** mode is enabled with `youtube.com` on the allowlist!
   - You can also toggle **Restrict Instagram Reels** or add custom domain + path-prefix rules.
3. **Allow / Disallow Websites:**
   - Choose **Blocklist** mode to disallow specific domains (e.g. `poki.com`), or **Allowlist** mode to allow only approved websites.
   - You can also click **Block** / **Allow** directly next to any site in **Most Visited Websites**.
   - `localhost`, `127.0.0.1`, `::1`, Tailscale IPs (`100.64.0.0/10`, `fd7a:115c:a1e0::/48`), and `*.ts.net` are **never** blocked so your portal always stays reachable.

Click the **ScreenTime Portal** extension icon in the browser toolbar anytime to see connection status, tracked domain, YouTube Shorts restriction state, and active website/app rules.

---

## Automatic Updates

Manage updates in the portal's **App & Auto-Updates** card (or via the System Tray's **Check for Updates...**):

- Toggle **Automatic Updates** ON or OFF.
- Set an **Update Manifest URL** (must use `https://`, or `http://` only on `localhost` / Tailscale hosts; public insecure `http://` URLs are rejected).
- Click **Save Settings**, **Check for Updates**, or **Install Update** when a newer version is available.
- Supports both simple JSON manifests (`{"version":"1.2.0","url":"https://.../ScreenTimePortal.exe","sha256":"...","notes":"..."}`) and GitHub Releases API URLs (`https://api.github.com/repos/<owner>/<repo>/releases/latest`).

---

## Uninstalling

Choose whichever method is easiest:
1. **Windows Settings -> Apps -> Installed apps** (Add/Remove Programs) -> **ScreenTime Portal** -> **Uninstall**.
2. Right-click the System Tray icon -> **Uninstall ScreenTime Portal...**.
3. Run from PowerShell or Command Prompt:
   ```powershell
   powershell -ExecutionPolicy Bypass -File .\Uninstall-AutoStart.ps1
   ```
   or `"C:\Program Files\ScreenTimePortal\ScreenTimePortal.exe" --uninstall`.

Your daily JSON history files in `%LOCALAPPDATA%\ScreenTimePortal\` are preserved unless you delete that folder manually.

---

## CLI Flags & PowerShell Scripts

You can launch `ScreenTimePortal.exe` (or `Start-ScreenTime.bat`) with optional flags:

| Flag | Default | Description |
| :--- | :--- | :--- |
| `--port` | `8787` | HTTP port for the local and Tailscale portal |
| `--pin` | `""` | Require a PIN to view/edit dashboard & rules remotely (also reads `SCREENTIME_PIN`) |
| `--allow-lan` | `false` | Also allow devices on the same local Wi-Fi/LAN subnet (off by default) |
| `--demo` | `false` | Seed realistic sample data and simulate live activity (skips installer prompt & app closing) |
| `--portable` | `false` | Run in tray mode from the current folder without triggering the Program Files installer |
| `--no-install` | `false` | Alias to skip the interactive Program Files installer prompt |
| `--install` | `false` | Perform installation to `C:\Program Files\ScreenTimePortal\` directly (used by UAC/scripts) |
| `--uninstall` | `false` | Uninstall Program Files copy, startup entry, Add/Remove entry, and firewall rule |
| `--auto-update` | `false` | Enable/disable automatic updates during `--install` (`--auto-update=true` / `false`) |
| `--data-dir` | `%LOCALAPPDATA%\ScreenTimePortal\data` | Directory where daily `YYYY-MM-DD.json` history files are stored |
| `--poll-interval` | `1s` | Active window sampling interval |
| `--idle-seconds` | `120` | Seconds of no keyboard/mouse input before marking the session idle |
| `--device-name` | Hostname | Override the device display name shown in the portal |

Examples:
```bat
Start-ScreenTime.bat --pin 1234
Start-ScreenTime.bat --port 9000 --demo
powershell -ExecutionPolicy Bypass -File .\Install-AutoStart.ps1 -Port 8787 -AutoUpdate
```

---

## Transparency & Privacy

- **What is recorded:** Active foreground application name (e.g. `Roblox`, `Minecraft`, `Discord`), active website hostname/domain (e.g. `youtube.com`), idle duration, and whether Windows is on Wi-Fi (SSID + signal strength).
- **What is NOT recorded:** No keystrokes, no passwords, no screenshots, no webcam/microphone, and no full page contents. The browser extension checks paths locally only against your active rules (e.g. `/shorts`) and sends **hostname only** in heartbeats to `127.0.0.1:8787`.
- **Where data lives:** Stored locally as plain JSON files (`YYYY-MM-DD.json`, `rules.json`, `config.json`, `screentime.log`) in `%LOCALAPPDATA%\ScreenTimePortal\` — nothing is uploaded to any third-party server.
- **Who can access the portal:** Only `localhost` (`127.0.0.1` / `::1`) and your Tailscale network (`100.64.0.0/10` / `fd7a:115c:a1e0::/48`) by default, with optional PIN protection (`--pin`).

---

## Building the Windows Bundle from Source

From Linux/macOS with Go 1.24+ and Python 3 installed:

```bash
chmod +x scripts/package-windows.sh
./scripts/package-windows.sh
```

This cross-compiles the standalone Windows GUI binary `dist/ScreenTimePortal.exe` (`CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags="-s -w -H=windowsgui"`) and packages `dist/ScreenTimePortal-Windows.zip`.
