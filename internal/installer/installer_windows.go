//go:build windows

package installer

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"screentime-portal/internal/config"
	"screentime-portal/internal/model"
	"screentime-portal/internal/network"
)

const (
	trayWindowClass = "ScreenTimePortalTrayWnd"
	firewallRule    = "ScreenTime Portal (Tailscale Only)"
	mutexName       = "Local\\ScreenTimePortalSingleInstance"

	mbOK              = 0x00000000
	mbYesNo           = 0x00000004
	mbYesNoCancel     = 0x00000003
	mbIconQuestion    = 0x00000020
	mbIconInformation = 0x00000040
	mbIconWarning     = 0x00000030
	idYes             = 6
	idNo              = 7

	swHide       = 0
	swShowNormal = 1
	wmClose      = 0x0010

	errorAlreadyExists = 183

	createNewProcessGroup = 0x00000200
	detachedProcess       = 0x00000008
	processTerminate      = 0x0001

	gmemMoveable = 0x0002
	cfUnicode    = 13

	hkeyLocalMachine = uintptr(0x80000002)
	keyWrite         = 0x20006
	keySetValue      = 0x0002
	regSZ            = 1
	regDword         = 4
)

var (
	user32                       = syscall.NewLazyDLL("user32.dll")
	kernel32                     = syscall.NewLazyDLL("kernel32.dll")
	shell32                      = syscall.NewLazyDLL("shell32.dll")
	advapi32                     = syscall.NewLazyDLL("advapi32.dll")
	procMessageBoxW              = user32.NewProc("MessageBoxW")
	procFindWindowW              = user32.NewProc("FindWindowW")
	procPostMessageW             = user32.NewProc("PostMessageW")
	procGetWindowThreadProcessId = user32.NewProc("GetWindowThreadProcessId")
	procOpenClipboard            = user32.NewProc("OpenClipboard")
	procCloseClipboard           = user32.NewProc("CloseClipboard")
	procEmptyClipboard           = user32.NewProc("EmptyClipboard")
	procSetClipboardData         = user32.NewProc("SetClipboardData")
	procCreateMutexW             = kernel32.NewProc("CreateMutexW")
	procGlobalAlloc              = kernel32.NewProc("GlobalAlloc")
	procGlobalFree               = kernel32.NewProc("GlobalFree")
	procGlobalLock               = kernel32.NewProc("GlobalLock")
	procGlobalUnlock             = kernel32.NewProc("GlobalUnlock")
	procRtlMoveMemory            = kernel32.NewProc("RtlMoveMemory")
	procOpenProcess              = kernel32.NewProc("OpenProcess")
	procTerminateProcess         = kernel32.NewProc("TerminateProcess")
	procShellExecuteW            = shell32.NewProc("ShellExecuteW")
	procIsUserAnAdmin            = shell32.NewProc("IsUserAnAdmin")
	procRegCreateKeyExW          = advapi32.NewProc("RegCreateKeyExW")
	procRegOpenKeyExW            = advapi32.NewProc("RegOpenKeyExW")
	procRegSetValueExW           = advapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW          = advapi32.NewProc("RegDeleteValueW")
	procRegDeleteTreeW           = advapi32.NewProc("RegDeleteTreeW")
	procRegDeleteKeyW            = advapi32.NewProc("RegDeleteKeyW")
	procRegCloseKey              = advapi32.NewProc("RegCloseKey")
)

// AutoInstallFlags records CLI flags that suppress interactive auto-install.
type AutoInstallFlags struct {
	Portable    bool
	Demo        bool
	NoInstall   bool
	Install     bool
	Uninstall   bool
	ApplyUpdate bool
}

// InstallOptions configures RunInteractiveInstall.
type InstallOptions struct {
	InstallFlag   bool
	AutoUpdateSet bool
	AutoUpdate    bool
	Port          int
	UserConfigDir string
	AllowLAN      bool
}

// InstallDir returns the canonical Program Files installation directory on Windows.
func InstallDir() string {
	pf := strings.TrimSpace(os.Getenv("ProgramFiles"))
	if pf == "" {
		pf = `C:\Program Files`
	}
	return filepath.Join(pf, "ScreenTimePortal")
}

// InstalledExePath returns the canonical installed executable path.
func InstalledExePath() string {
	return filepath.Join(InstallDir(), "ScreenTimePortal.exe")
}

// IsInstalledInProgramFiles reports whether exePath resides inside ScreenTimePortal's Program Files directory.
func IsInstalledInProgramFiles(exePath string) bool {
	return isPathInProgramFiles(exePath, InstallDir())
}

// ShouldAutoInstall reports whether launching exePath with flags should enter interactive installation.
func ShouldAutoInstall(exePath string, flags AutoInstallFlags) bool {
	return shouldAutoInstallForOS("windows", exePath, flags)
}

func isPathInProgramFiles(exePath, installDir string) bool {
	normExe := normalizeWindowsPath(exePath)
	if normExe == "" {
		return false
	}
	lastSlash := strings.LastIndexByte(normExe, '/')
	if lastSlash <= 0 {
		return false
	}
	exeDir := normExe[:lastSlash]

	candidates := []string{
		"c:/program files/screentimeportal",
		"c:/program files (x86)/screentimeportal",
	}
	if normInstall := normalizeWindowsPath(installDir); normInstall != "" {
		candidates = append(candidates, normInstall)
	}
	for _, cand := range candidates {
		if exeDir == cand || strings.HasPrefix(exeDir, cand+"/") {
			return true
		}
	}
	return false
}

func shouldAutoInstallForOS(goos, exePath string, flags AutoInstallFlags) bool {
	if goos != "windows" {
		return false
	}
	if flags.Portable || flags.Demo || flags.NoInstall || flags.Install || flags.Uninstall || flags.ApplyUpdate {
		return false
	}
	if isPathInProgramFiles(exePath, InstallDir()) {
		return false
	}
	return true
}

func normalizeWindowsPath(p string) string {
	s := strings.TrimSpace(p)
	if s == "" {
		return ""
	}
	s = strings.ReplaceAll(s, `\`, `/`)
	for strings.Contains(s, "//") {
		s = strings.ReplaceAll(s, "//", "/")
	}
	s = strings.TrimSuffix(s, "/")
	return strings.ToLower(s)
}

// AcquireSingleInstanceMutex ensures only one tray instance runs at a time per user session.
func AcquireSingleInstanceMutex() (release func(), alreadyRunning bool, err error) {
	namePtr, _ := syscall.UTF16PtrFromString(mutexName)
	h, _, callErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(namePtr)))
	if h == 0 {
		return func() {}, false, fmt.Errorf("CreateMutexW failed: %v", callErr)
	}
	if errno, ok := callErr.(syscall.Errno); ok && errno == errorAlreadyExists {
		_ = syscall.CloseHandle(syscall.Handle(h))
		return nil, true, nil
	}
	return func() {
		_ = syscall.CloseHandle(syscall.Handle(h))
	}, false, nil
}

// OpenBrowser opens url in the user's default browser.
func OpenBrowser(url string) error {
	verbPtr, _ := syscall.UTF16PtrFromString("open")
	urlPtr, _ := syscall.UTF16PtrFromString(url)
	ret, _, callErr := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verbPtr)), uintptr(unsafe.Pointer(urlPtr)), 0, 0, uintptr(swShowNormal))
	if ret <= 32 {
		return fmt.Errorf("ShellExecuteW open failed (%d: %v)", ret, callErr)
	}
	return nil
}

// CopyToClipboard writes text to the Windows clipboard as Unicode text.
func CopyToClipboard(text string) error {
	utf16, err := syscall.UTF16FromString(text)
	if err != nil {
		return err
	}
	byteLen := uintptr(len(utf16) * 2)

	var opened bool
	for i := 0; i < 5; i++ {
		ret, _, _ := procOpenClipboard.Call(0)
		if ret != 0 {
			opened = true
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if !opened {
		return fmt.Errorf("unable to open Windows clipboard")
	}
	defer procCloseClipboard.Call()

	procEmptyClipboard.Call()
	hMem, _, _ := procGlobalAlloc.Call(gmemMoveable, byteLen)
	if hMem == 0 {
		return fmt.Errorf("GlobalAlloc failed")
	}
	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("GlobalLock failed")
	}
	procRtlMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&utf16[0])), byteLen)
	procGlobalUnlock.Call(hMem)

	setRet, _, _ := procSetClipboardData.Call(cfUnicode, hMem)
	if setRet == 0 {
		procGlobalFree.Call(hMem)
		return fmt.Errorf("SetClipboardData failed")
	}
	return nil
}

// RunInteractiveInstall installs ScreenTime Portal to C:\Program Files\ScreenTimePortal,
// extracts the browser extension, configures auto-start + firewall + uninstall entry,
// starts the installed app detached, and displays the Tailscale portal link.
func RunInteractiveInstall(opts InstallOptions, extFS fs.FS) error {
	port := opts.Port
	if port < 1 || port > 65535 {
		port = 8787
	}
	autoUpdate := opts.AutoUpdate
	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("resolve current executable: %w", err)
	}

	if !opts.InstallFlag {
		prompt := "Install ScreenTime Portal v" + model.Version + "?\n\n" +
			"This will:\n" +
			"• Install to C:\\Program Files\\ScreenTimePortal\n" +
			"• Run silently in the Windows System Tray (no terminal window)\n" +
			"• Start automatically when you sign in to Windows\n" +
			"• Configure Windows Firewall for Tailscale access\n\n" +
			"Would you like to enable automatic updates?\n" +
			"(Yes = Install with Auto-Updates ON, No = Install with Auto-Updates OFF, Cancel = Exit)"

		choice := messageBox(prompt, "Install ScreenTime Portal", mbYesNoCancel|mbIconQuestion)
		switch choice {
		case idYes:
			autoUpdate = true
		case idNo:
			autoUpdate = false
		default:
			return nil
		}
	}

	userCfgDir := strings.TrimSpace(opts.UserConfigDir)
	if userCfgDir == "" {
		userCfgDir = config.DefaultConfigDir()
	}

	if !isUserAdmin() {
		args := fmt.Sprintf(`--install --auto-update=%t --port=%d --allow-lan=%t --user-config-dir="%s"`,
			autoUpdate, port, opts.AllowLAN, userCfgDir)
		if err := shellExecuteRunAs(exePath, args); err != nil {
			messageBox(
				"Installation was cancelled because administrator permission is required to install to Program Files.\n\n"+
					"You can run without installing using portable mode:\nScreenTimePortal.exe --portable",
				"ScreenTime Portal",
				mbOK|mbIconInformation,
			)
			return nil
		}
		return nil
	}

	// Admin installation phase:
	closeRunningTray(2500 * time.Millisecond)

	installDir := InstallDir()
	if err := os.MkdirAll(installDir, 0o755); err != nil {
		messageBox(fmt.Sprintf("Failed to create install folder:\n%v", err), "ScreenTime Portal Install Error", mbOK|mbIconWarning)
		return err
	}

	targetExe := InstalledExePath()
	if !strings.EqualFold(filepath.Clean(exePath), filepath.Clean(targetExe)) {
		if err := installBinaryAtomic(exePath, targetExe); err != nil {
			messageBox(fmt.Sprintf("Failed to copy ScreenTimePortal.exe:\n%v", err), "ScreenTime Portal Install Error", mbOK|mbIconWarning)
			return err
		}
	}

	if extFS != nil {
		extDir := filepath.Join(installDir, "browser-extension")
		if err := ExtractExtensionFS(extFS, extDir); err != nil {
			messageBox(fmt.Sprintf("Warning: failed to extract browser extension:\n%v", err), "ScreenTime Portal", mbOK|mbIconWarning)
		}
	}

	defSettings := config.DefaultSettings()
	defSettings.AutoUpdate = autoUpdate
	defSettings.Port = port
	defSettings.AllowLAN = opts.AllowLAN
	if err := config.WriteDefaults(installDir, defSettings); err != nil {
		return fmt.Errorf("write config.defaults.json: %w", err)
	}

	if userCfgDir != "" {
		userCfg, _ := config.Load(installDir, userCfgDir)
		userCfg.AutoUpdate = autoUpdate
		userCfg.Port = port
		userCfg.AllowLAN = opts.AllowLAN
		_ = config.Save(userCfgDir, userCfg)
	}

	if err := writeRegistryInstallEntries(installDir, targetExe); err != nil {
		return fmt.Errorf("write registry entries: %w", err)
	}

	configureFirewallRule(port)

	if err := launchDetached(targetExe, nil); err != nil {
		messageBox(fmt.Sprintf("Installed to %s, but failed to start automatically:\n%v", installDir, err), "ScreenTime Portal", mbOK|mbIconWarning)
		return err
	}

	time.Sleep(1500 * time.Millisecond)
	netInfo := network.DetectTailscale(port)
	primaryURL := pickPrimaryURL(netInfo, port)
	_ = CopyToClipboard(primaryURL)

	autoMsg := "OFF (manual check in portal)"
	if autoUpdate {
		autoMsg = "ON"
	}
	confirmMsg := fmt.Sprintf(
		"ScreenTime Portal v%s is installed and running in your System Tray!\n\n"+
			"Portal Link (copied to clipboard):\n%s\n\n"+
			"Install Folder: %s\n"+
			"Browser Extension: %s\\browser-extension\n"+
			"Auto-Updates: %s\n\n"+
			"You can safely delete the downloaded installer file.",
		model.Version, primaryURL, installDir, installDir, autoMsg,
	)
	messageBox(confirmMsg, "ScreenTime Portal Installed", mbOK|mbIconInformation)
	return nil
}

// RunUninstall stops ScreenTime Portal, removes auto-start, firewall rule,
// uninstall registration, and Program Files installation directory.
func RunUninstall() error {
	exePath, _ := os.Executable()
	if !isUserAdmin() {
		if err := shellExecuteRunAs(exePath, "--uninstall"); err != nil {
			messageBox("Administrator permission is required to uninstall ScreenTime Portal from Program Files.", "ScreenTime Portal Uninstall", mbOK|mbIconInformation)
			return nil
		}
		return nil
	}

	choice := messageBox(
		"Uninstall ScreenTime Portal from this PC?\n\n"+
			"This stops the background tray app and removes Program Files installation, auto-start, and the Tailscale firewall rule.",
		"Uninstall ScreenTime Portal",
		mbYesNo|mbIconQuestion,
	)
	if choice != idYes {
		return nil
	}

	closeOrKillRunningTray(3 * time.Second)
	removeRegistryInstallEntries()
	removeFirewallRule()

	installDir := InstallDir()
	if IsInstalledInProgramFiles(exePath) {
		// Clean non-locked extension/config files immediately and schedule directory removal after exit.
		_ = os.RemoveAll(filepath.Join(installDir, "browser-extension"))
		_ = os.Remove(config.DefaultsFilePath(installDir))
		_ = os.Remove(InstalledExePath() + ".old")
		scheduleDirRemovalAfterExit(installDir)
	} else {
		_ = os.RemoveAll(installDir)
	}

	messageBox("ScreenTime Portal has been uninstalled.", "Uninstall Complete", mbOK|mbIconInformation)
	return nil
}

func isUserAdmin() bool {
	ret, _, _ := procIsUserAnAdmin.Call()
	return ret != 0
}

func shellExecuteRunAs(exePath, args string) error {
	verbPtr, _ := syscall.UTF16PtrFromString("runas")
	filePtr, _ := syscall.UTF16PtrFromString(exePath)
	argsPtr, _ := syscall.UTF16PtrFromString(args)
	ret, _, callErr := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(filePtr)),
		uintptr(unsafe.Pointer(argsPtr)),
		0,
		uintptr(swHide),
	)
	if ret <= 32 {
		return fmt.Errorf("UAC rejected or failed (%d: %v)", ret, callErr)
	}
	return nil
}

func messageBox(text, title string, flags uint32) int {
	textPtr, _ := syscall.UTF16PtrFromString(text)
	titlePtr, _ := syscall.UTF16PtrFromString(title)
	ret, _, _ := procMessageBoxW.Call(0, uintptr(unsafe.Pointer(textPtr)), uintptr(unsafe.Pointer(titlePtr)), uintptr(flags))
	return int(ret)
}

func closeRunningTray(timeout time.Duration) {
	classPtr, _ := syscall.UTF16PtrFromString(trayWindowClass)
	deadline := time.Now().Add(timeout)
	for {
		hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(classPtr)), 0)
		if hwnd == 0 {
			return
		}
		procPostMessageW.Call(hwnd, wmClose, 0, 0)
		if time.Now().After(deadline) {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func closeOrKillRunningTray(timeout time.Duration) {
	closeRunningTray(timeout)
	classPtr, _ := syscall.UTF16PtrFromString(trayWindowClass)
	hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(classPtr)), 0)
	if hwnd == 0 {
		return
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 || int(pid) == os.Getpid() {
		return
	}
	h, _, _ := procOpenProcess.Call(uintptr(processTerminate), 0, uintptr(pid))
	if h != 0 {
		procTerminateProcess.Call(h, 0)
		_ = syscall.CloseHandle(syscall.Handle(h))
		time.Sleep(300 * time.Millisecond)
	}
}

func installBinaryAtomic(srcExe, dstExe string) error {
	oldExe := dstExe + ".old"
	_ = os.Remove(oldExe)

	deadline := time.Now().Add(2 * time.Second)
	for {
		if _, err := os.Stat(dstExe); os.IsNotExist(err) {
			break
		}
		if err := os.Rename(dstExe, oldExe); err == nil {
			break
		} else if time.Now().After(deadline) {
			return err
		}
		time.Sleep(150 * time.Millisecond)
	}

	in, err := os.Open(srcExe)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp, err := os.CreateTemp(filepath.Dir(dstExe), "ScreenTimePortal.exe.*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := io.Copy(tmp, in); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dstExe); err != nil {
		return err
	}
	cleanup = false
	_ = os.Remove(oldExe)
	return nil
}

// ExtractExtensionFS extracts the embedded browser-extension files into destDir.
func ExtractExtensionFS(extFS fs.FS, destDir string) error {
	if extFS == nil {
		return nil
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}
	return fs.WalkDir(extFS, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(destDir, filepath.FromSlash(p)), 0o755)
		}
		if strings.HasSuffix(strings.ToLower(p), ".go") {
			return nil
		}
		data, err := fs.ReadFile(extFS, p)
		if err != nil {
			return err
		}
		target := filepath.Join(destDir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
}

func writeRegistryInstallEntries(installDir, targetExe string) error {
	runKey := `SOFTWARE\Microsoft\Windows\CurrentVersion\Run`
	if err := regSetSZ(hkeyLocalMachine, runKey, "ScreenTimePortal", fmt.Sprintf(`"%s"`, targetExe)); err != nil {
		return err
	}

	uninstallKey := `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\ScreenTimePortal`
	if err := regSetSZ(hkeyLocalMachine, uninstallKey, "DisplayName", "ScreenTime Portal"); err != nil {
		return err
	}
	_ = regSetSZ(hkeyLocalMachine, uninstallKey, "DisplayVersion", model.Version)
	_ = regSetSZ(hkeyLocalMachine, uninstallKey, "Publisher", "ScreenTime Portal")
	_ = regSetSZ(hkeyLocalMachine, uninstallKey, "InstallLocation", installDir)
	_ = regSetSZ(hkeyLocalMachine, uninstallKey, "DisplayIcon", targetExe)
	_ = regSetSZ(hkeyLocalMachine, uninstallKey, "UninstallString", fmt.Sprintf(`"%s" --uninstall`, targetExe))
	_ = regSetDWORD(hkeyLocalMachine, uninstallKey, "NoModify", 1)
	_ = regSetDWORD(hkeyLocalMachine, uninstallKey, "NoRepair", 1)
	return nil
}

func removeRegistryInstallEntries() {
	runKeyPtr, _ := syscall.UTF16PtrFromString(`SOFTWARE\Microsoft\Windows\CurrentVersion\Run`)
	var hRun uintptr
	if r, _, _ := procRegOpenKeyExW.Call(hkeyLocalMachine, uintptr(unsafe.Pointer(runKeyPtr)), 0, keySetValue, uintptr(unsafe.Pointer(&hRun))); r == 0 {
		valPtr, _ := syscall.UTF16PtrFromString("ScreenTimePortal")
		procRegDeleteValueW.Call(hRun, uintptr(unsafe.Pointer(valPtr)))
		procRegCloseKey.Call(hRun)
	}

	uninstPtr, _ := syscall.UTF16PtrFromString(`SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\ScreenTimePortal`)
	if r, _, _ := procRegDeleteTreeW.Call(hkeyLocalMachine, uintptr(unsafe.Pointer(uninstPtr))); r != 0 {
		procRegDeleteKeyW.Call(hkeyLocalMachine, uintptr(unsafe.Pointer(uninstPtr)))
	}
}

func regSetSZ(root uintptr, subkey, name, val string) error {
	subPtr, _ := syscall.UTF16PtrFromString(subkey)
	var hKey uintptr
	r, _, _ := procRegCreateKeyExW.Call(root, uintptr(unsafe.Pointer(subPtr)), 0, 0, 0, keyWrite, 0, uintptr(unsafe.Pointer(&hKey)), 0)
	if r != 0 {
		return fmt.Errorf("RegCreateKeyExW(%s) failed: %d", subkey, r)
	}
	defer procRegCloseKey.Call(hKey)

	namePtr, _ := syscall.UTF16PtrFromString(name)
	utf16Val, err := syscall.UTF16FromString(val)
	if err != nil {
		return err
	}
	r2, _, _ := procRegSetValueExW.Call(
		hKey,
		uintptr(unsafe.Pointer(namePtr)),
		0,
		regSZ,
		uintptr(unsafe.Pointer(&utf16Val[0])),
		uintptr(len(utf16Val)*2),
	)
	if r2 != 0 {
		return fmt.Errorf("RegSetValueExW(%s) failed: %d", name, r2)
	}
	return nil
}

func regSetDWORD(root uintptr, subkey, name string, val uint32) error {
	subPtr, _ := syscall.UTF16PtrFromString(subkey)
	var hKey uintptr
	r, _, _ := procRegCreateKeyExW.Call(root, uintptr(unsafe.Pointer(subPtr)), 0, 0, 0, keyWrite, 0, uintptr(unsafe.Pointer(&hKey)), 0)
	if r != 0 {
		return fmt.Errorf("RegCreateKeyExW(%s) failed: %d", subkey, r)
	}
	defer procRegCloseKey.Call(hKey)

	namePtr, _ := syscall.UTF16PtrFromString(name)
	v := val
	r2, _, _ := procRegSetValueExW.Call(
		hKey,
		uintptr(unsafe.Pointer(namePtr)),
		0,
		regDword,
		uintptr(unsafe.Pointer(&v)),
		4,
	)
	if r2 != 0 {
		return fmt.Errorf("RegSetValueExW(%s) failed: %d", name, r2)
	}
	return nil
}

func configureFirewallRule(port int) {
	removeFirewallRule()
	cmd := exec.Command(
		"netsh", "advfirewall", "firewall", "add", "rule",
		"name="+firewallRule,
		"dir=in",
		"action=allow",
		"protocol=TCP",
		fmt.Sprintf("localport=%d", port),
		"remoteip=100.64.0.0/10,fd7a:115c:a1e0::/48",
		"profile=any",
	)
	network.HideWindow(cmd)
	_ = cmd.Run()
}

func removeFirewallRule() {
	cmd := exec.Command("netsh", "advfirewall", "firewall", "delete", "rule", "name="+firewallRule)
	network.HideWindow(cmd)
	_ = cmd.Run()
}

func launchDetached(exePath string, args []string) error {
	cmd := exec.Command(exePath, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNewProcessGroup | detachedProcess,
	}
	return cmd.Start()
}

func scheduleDirRemovalAfterExit(dir string) {
	cmdStr := fmt.Sprintf(`timeout /t 2 /nobreak >nul & rmdir /s /q "%s"`, dir)
	cmd := exec.Command("cmd.exe", "/c", cmdStr)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNewProcessGroup | detachedProcess,
	}
	_ = cmd.Start()
}

func pickPrimaryURL(info network.TailscaleInfo, port int) string {
	for _, u := range info.PortalURLs {
		if !strings.Contains(u, "://localhost:") && !strings.Contains(u, "://127.0.0.1:") {
			return u
		}
	}
	if len(info.PortalURLs) > 0 {
		return info.PortalURLs[0]
	}
	return fmt.Sprintf("http://localhost:%d", port)
}
