package installer

import "testing"

func TestIsInstalledInProgramFiles(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{`C:\Program Files\ScreenTimePortal\ScreenTimePortal.exe`, true},
		{`c:\program files\screentimeportal\screentimeportal.exe`, true},
		{`C:/Program Files/ScreenTimePortal/ScreenTimePortal.exe`, true},
		{`C:\Program Files (x86)\ScreenTimePortal\ScreenTimePortal.exe`, true},
		{`C:\Users\Alex\Downloads\ScreenTimePortal.exe`, false},
		{`D:\Portable\ScreenTimePortal.exe`, false},
		{`/tmp/screentime-portal-v2`, false},
		{``, false},
	}
	for _, tc := range tests {
		if got := IsInstalledInProgramFiles(tc.path); got != tc.want {
			t.Errorf("IsInstalledInProgramFiles(%q) = %v, want %v", tc.path, got, tc.want)
		}
	}
}

func TestShouldAutoInstall(t *testing.T) {
	downloadsExe := `C:\Users\Alex\Downloads\ScreenTimePortal.exe`
	installedExe := `C:\Program Files\ScreenTimePortal\ScreenTimePortal.exe`

	if !shouldAutoInstallForOS("windows", downloadsExe, AutoInstallFlags{}) {
		t.Fatalf("expected true when launching from Downloads on Windows with no flags")
	}
	if shouldAutoInstallForOS("windows", installedExe, AutoInstallFlags{}) {
		t.Fatalf("expected false when already running from Program Files")
	}
	if shouldAutoInstallForOS("linux", downloadsExe, AutoInstallFlags{}) {
		t.Fatalf("expected false on non-Windows OS")
	}

	suppressCases := []AutoInstallFlags{
		{Portable: true},
		{Demo: true},
		{NoInstall: true},
		{Install: true},
		{Uninstall: true},
		{ApplyUpdate: true},
	}
	for i, flags := range suppressCases {
		if shouldAutoInstallForOS("windows", downloadsExe, flags) {
			t.Errorf("case %d: expected false when suppression flag set (%+v)", i, flags)
		}
	}
}
