package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	browserext "screentime-portal/browser-extension"
	"screentime-portal/internal/aislist"
	"screentime-portal/internal/config"
	"screentime-portal/internal/installer"
	"screentime-portal/internal/model"
	"screentime-portal/internal/network"
	"screentime-portal/internal/rules"
	"screentime-portal/internal/server"
	"screentime-portal/internal/store"
	"screentime-portal/internal/tracker"
	"screentime-portal/internal/tray"
	"screentime-portal/internal/updater"
	"screentime-portal/web"
)

const maxLogFileBytes = 2 * 1024 * 1024

func defaultDataDir() string {
	return filepath.Join(config.DefaultConfigDir(), "data")
}

func defaultDeviceName() string {
	if h, err := os.Hostname(); err == nil && strings.TrimSpace(h) != "" {
		return strings.TrimSpace(h)
	}
	return "PC"
}

func setupWindowsLogger(cfgDir string) func() {
	if runtime.GOOS != "windows" || strings.TrimSpace(cfgDir) == "" {
		return func() {}
	}
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		return func() {}
	}
	logPath := filepath.Join(cfgDir, "screentime.log")
	if info, err := os.Stat(logPath); err == nil && info.Size() >= maxLogFileBytes {
		oldPath := logPath + ".old"
		_ = os.Remove(oldPath)
		_ = os.Rename(logPath, oldPath)
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return func() {}
	}
	log.SetOutput(f)
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	return func() { _ = f.Close() }
}

func main() {
	port := flag.Int("port", 8787, "HTTP listen port")
	dataDir := flag.String("data-dir", defaultDataDir(), "Directory for daily JSON data files")
	pollInterval := flag.Duration("poll-interval", time.Second, "Active window polling interval")
	idleSeconds := flag.Int("idle-seconds", 120, "Seconds of inactivity before marking user idle")
	allowLAN := flag.Bool("allow-lan", false, "Allow private LAN IPs in addition to Tailscale and loopback")
	pin := flag.String("pin", os.Getenv("SCREENTIME_PIN"), "Optional portal PIN (defaults to SCREENTIME_PIN env)")
	demo := flag.Bool("demo", false, "Seed demo screen-time data and simulate live activity on non-Windows hosts")
	deviceName := flag.String("device-name", defaultDeviceName(), "Device display name")

	installFlag := flag.Bool("install", false, "Install ScreenTime Portal to Program Files (Windows)")
	uninstallFlag := flag.Bool("uninstall", false, "Uninstall ScreenTime Portal from Program Files (Windows)")
	portableFlag := flag.Bool("portable", false, "Run directly in portable mode without installing")
	noInstallFlag := flag.Bool("no-install", false, "Skip automatic interactive installation prompt")
	autoUpdateFlag := flag.Bool("auto-update", false, "Enable automatic updates during installation or runtime")
	userConfigDir := flag.String("user-config-dir", "", "Target user configuration directory (used across UAC elevation)")
	applyUpdateTarget := flag.String("apply-update", "", "Internal elevated update helper target executable path")

	flag.Parse()

	visited := make(map[string]bool)
	flag.Visit(func(f *flag.Flag) {
		visited[f.Name] = true
	})

	cfgDir := strings.TrimSpace(*userConfigDir)
	if cfgDir == "" {
		cfgDir = config.DefaultConfigDir()
	}
	closeLog := setupWindowsLogger(cfgDir)
	defer closeLog()

	exePath, _ := os.Executable()
	if exePath == "" {
		exePath = os.Args[0]
	}
	exeDir := filepath.Dir(exePath)
	if exeDir == "" {
		exeDir = "."
	}

	if strings.TrimSpace(*applyUpdateTarget) != "" {
		targetExe := strings.TrimSpace(*applyUpdateTarget)
		if err := updater.ApplyUpdateFromHelper(exePath, targetExe); err != nil {
			log.Fatalf("apply-update failed: %v", err)
		}
		if targetDir := filepath.Dir(targetExe); targetDir != "" {
			_ = installer.ExtractExtensionFS(browserext.FS, filepath.Join(targetDir, "browser-extension"))
		}
		return
	}

	if *uninstallFlag {
		if err := installer.RunUninstall(); err != nil {
			log.Fatalf("uninstall failed: %v", err)
		}
		return
	}

	autoFlags := installer.AutoInstallFlags{
		Portable:    *portableFlag,
		Demo:        *demo,
		NoInstall:   *noInstallFlag,
		Install:     *installFlag,
		Uninstall:   *uninstallFlag,
		ApplyUpdate: strings.TrimSpace(*applyUpdateTarget) != "",
	}
	if *installFlag || installer.ShouldAutoInstall(exePath, autoFlags) {
		if err := installer.RunInteractiveInstall(installer.InstallOptions{
			InstallFlag:   *installFlag,
			AutoUpdateSet: visited["auto-update"],
			AutoUpdate:    *autoUpdateFlag,
			Port:          *port,
			UserConfigDir: cfgDir,
			AllowLAN:      *allowLAN,
		}, browserext.FS); err != nil {
			log.Fatalf("install failed: %v", err)
		}
		return
	}

	updater.CleanupOldBinary()

	settings, cfgErr := config.Load(exeDir, cfgDir)
	if cfgErr != nil {
		log.Printf("warning: failed to load config: %v", cfgErr)
	}
	if !visited["port"] && settings.Port > 0 {
		*port = settings.Port
	}
	if !visited["allow-lan"] {
		*allowLAN = settings.AllowLAN
	}
	if visited["auto-update"] {
		settings.AutoUpdate = *autoUpdateFlag
	}
	settings.Port = *port
	settings.AllowLAN = *allowLAN

	if *port < 1 || *port > 65535 {
		log.Fatalf("invalid --port %d (must be 1..65535)", *port)
	}
	if *pollInterval < 250*time.Millisecond {
		*pollInterval = 250 * time.Millisecond
	}
	if *idleSeconds < 5 {
		*idleSeconds = 5
	}

	if !*demo {
		releaseMutex, alreadyRunning, err := installer.AcquireSingleInstanceMutex()
		if err == nil && alreadyRunning {
			_ = installer.OpenBrowser(fmt.Sprintf("http://localhost:%d", *port))
			return
		}
		if releaseMutex != nil {
			defer releaseMutex()
		}
	}

	st, err := store.New(*dataDir, *deviceName)
	if err != nil {
		log.Fatalf("failed to initialize data store: %v", err)
	}

	if *demo {
		if err := st.SeedDemoData(time.Now(), *deviceName); err != nil {
			log.Printf("warning: failed to seed demo data: %v", err)
		}
	}

	rm, err := rules.NewManager(filepath.Join(*dataDir, "rules.json"))
	if err != nil {
		log.Fatalf("failed to initialize rules manager: %v", err)
	}

	aisMgr, err := aislist.NewManager(*dataDir)
	if err != nil {
		log.Fatalf("failed to initialize aislist manager: %v", err)
	}

	installedInPF := installer.IsInstalledInProgramFiles(exePath)
	installDir := exeDir
	if installedInPF {
		installDir = installer.InstallDir()
	}

	netInfo := network.DetectTailscale(*port)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var trTray *tray.Tray
	notifier := func(title, message string) {
		if trTray != nil {
			trTray.ShowNotification(title, message)
		}
	}

	upd := updater.New(model.Version, settings, exePath, func() {
		stop()
	}, notifier)

	tr := tracker.New(tracker.Config{
		DeviceName:              *deviceName,
		PollInterval:            *pollInterval,
		IdleThreshold:           time.Duration(*idleSeconds) * time.Second,
		DemoMode:                *demo,
		Port:                    *port,
		AllowLAN:                *allowLAN,
		PinProtected:            *pin != "",
		InstallDir:              installDir,
		InstalledInProgramFiles: installedInPF,
		AutoUpdate:              settings.AutoUpdate,
		Rules:                   rm,
		Notifier:                notifier,
	}, st, netInfo)

	trTray = tray.New(tray.Callbacks{
		OnOpenPortal: func() {
			_ = installer.OpenBrowser(fmt.Sprintf("http://localhost:%d", *port))
		},
		OnCopyTailscale: func() {
			stSnap := tr.Status(time.Now())
			chosen := fmt.Sprintf("http://localhost:%d", *port)
			for _, u := range stSnap.PortalURLs {
				if !strings.Contains(u, "://localhost:") && !strings.Contains(u, "://127.0.0.1:") {
					chosen = u
					break
				}
			}
			_ = installer.CopyToClipboard(chosen)
			notifier("Portal Link Copied", chosen)
		},
		OnCheckUpdate: func() {
			stUpd := upd.CheckNow(ctx)
			if stUpd.UpdateAvailable {
				notifier("Update Available", fmt.Sprintf("v%s is available. Open the portal to install.", stUpd.LatestVersion))
			} else {
				notifier("ScreenTime Portal", stUpd.Message)
			}
		},
		OnUninstall: func() {
			_ = installer.RunUninstall()
		},
		OnQuit: func() {
			stop()
		},
		ModeLabel: func() string {
			loc := "Portable"
			if installedInPF {
				loc = "Program Files"
			}
			return fmt.Sprintf("v%s · %s", model.Version, loc)
		},
	})

	go tr.Start(ctx)
	go upd.StartLoop(ctx)
	go aisMgr.StartLoop(ctx, rm.IsYouTubeAISlopEnabled)

	srv := server.New(server.Config{
		Port:                    *port,
		AllowLAN:                *allowLAN,
		PIN:                     *pin,
		DeviceName:              *deviceName,
		InstallDir:              installDir,
		InstalledInProgramFiles: installedInPF,
		ConfigDir:               cfgDir,
		Settings:                settings,
		Rules:                   rm,
		AISList:                 aisMgr,
		Updater:                 upd,
	}, st, tr, web.FS)

	addr := fmt.Sprintf(":%d", *port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		log.Fatalf("failed to listen on %s: %v", addr, err)
	}

	httpSrv := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	printBanner(*port, *deviceName, *dataDir, installDir, *allowLAN, *pin != "", *demo, settings.AutoUpdate, netInfo)

	go func() {
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("HTTP server error: %v", err)
			stop()
		}
	}()

	if err := trTray.Run(ctx); err != nil {
		log.Printf("tray exited: %v", err)
	}
	stop()

	log.Println("Shutting down Screentime Portal...")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutdownCtx)
	if err := st.Flush(); err != nil {
		log.Printf("warning: flush on shutdown failed: %v", err)
	}
}

func printBanner(port int, deviceName, dataDir, installDir string, allowLAN, pinEnabled, demo, autoUpdate bool, netInfo network.TailscaleInfo) {
	mode := "Live Tracking"
	if demo {
		mode = "Demo Mode"
	}
	netSecurity := "Tailscale + Loopback only"
	if allowLAN {
		netSecurity = "Tailscale + LAN + Loopback"
	}
	pinMode := "Disabled (Tailscale-protected)"
	if pinEnabled {
		pinMode = "Enabled (HMAC cookie)"
	}

	fmt.Println("============================================================")
	fmt.Printf("  Screentime Portal v%s (%s)\n", model.Version, mode)
	fmt.Println("============================================================")
	fmt.Printf("  Device:     %s\n", deviceName)
	fmt.Printf("  Local URL:  http://localhost:%d\n", port)
	if netInfo.Online {
		if netInfo.IP != "" {
			fmt.Printf("  Tailscale:  http://%s:%d\n", netInfo.IP, port)
		}
		if netInfo.DNS != "" {
			fmt.Printf("  MagicDNS:   http://%s:%d\n", netInfo.DNS, port)
		}
	} else {
		fmt.Println("  Tailscale:  Offline / not detected (local loopback active)")
	}
	fmt.Printf("  Access:     %s\n", netSecurity)
	fmt.Printf("  PIN Auth:   %s\n", pinMode)
	fmt.Printf("  AutoUpdate: %v\n", autoUpdate)
	fmt.Printf("  InstallDir: %s\n", installDir)
	fmt.Printf("  Data Dir:   %s\n", dataDir)
	fmt.Println("============================================================")
}
