package classifier

import "testing"

func TestNormalizeApp(t *testing.T) {
	tests := []struct {
		proc      string
		title     string
		wantName  string
		wantCat   string
		wantBrows bool
	}{
		{"RobloxPlayerBeta.exe", "Roblox", "Roblox", "Gaming", false},
		{"C:\\Program Files\\Roblox\\RobloxPlayerLauncher.exe", "Roblox", "Roblox", "Gaming", false},
		{"RobloxStudioBeta.exe", "MyObby - Roblox Studio", "Roblox Studio", "Gaming", false},
		{"ApplicationFrameHost.exe", "Roblox", "Roblox", "Gaming", false},
		{"ApplicationFrameHost.exe", "Minecraft", "Minecraft", "Gaming", false},
		{"ApplicationFrameHost.exe", "Netflix", "Netflix", "Media", false},
		{"WWAHost.exe", "Cool App - Overview", "Cool App", "Other", false},
		{"chrome.exe", "YouTube - Google Chrome", "Google Chrome", "Browser", true},
		{"msedge.exe", "New Tab - Microsoft Edge", "Microsoft Edge", "Browser", true},
		{"firefox.exe", "GitHub — Mozilla Firefox", "Mozilla Firefox", "Browser", true},
		{"brave.exe", "Search - Brave", "Brave", "Browser", true},
		{"comet.exe", "YouTube - Comet", "Comet", "Browser", true},
		{"C:\\Users\\user\\AppData\\Local\\Perplexity\\Comet\\Application\\comet.exe", "Home - Roblox - Comet", "Comet", "Browser", true},
		{"Discord.exe", "#general - Discord", "Discord", "Communication", false},
		{"javaw.exe", "Minecraft 1.21.4", "Minecraft", "Gaming", false},
		{"javaw.exe", "ServerRunner", "Java", "Development", false},
		{"FortniteClient-Win64-Shipping.exe", "Fortnite", "Fortnite", "Gaming", false},
		{"Valorant-Win64-Shipping.exe", "VALORANT", "Valorant", "Gaming", false},
		{"Code.exe", "main.go - Visual Studio Code", "VS Code", "Development", false},
		{"WINWORD.EXE", "Essay.docx - Word", "Microsoft Word", "Productivity", false},
		{"EXCEL.EXE", "Budget.xlsx - Excel", "Microsoft Excel", "Productivity", false},
		{"Spotify.exe", "Spotify Free", "Spotify", "Media", false},
		{"obs64.exe", "OBS 30.0", "OBS Studio", "Media", false},
		{"vlc.exe", "movie.mp4 - VLC media player", "VLC Media Player", "Media", false},
		{"custom_app_v2.exe", "Window", "Custom App V2", "Other", false},
		{"", "", "Unknown", "Other", false},
	}

	for _, tc := range tests {
		name, cat, isBrowser := NormalizeApp(tc.proc, tc.title)
		if name != tc.wantName || cat != tc.wantCat || isBrowser != tc.wantBrows {
			t.Errorf("NormalizeApp(%q, %q) = (%q, %q, %v), want (%q, %q, %v)",
				tc.proc, tc.title, name, cat, isBrowser, tc.wantName, tc.wantCat, tc.wantBrows)
		}
	}
}

func TestSanitizeDomain(t *testing.T) {
	tests := []struct {
		raw      string
		wantDom  string
		wantName string
		wantCat  string
	}{
		{"youtube.com", "youtube.com", "YouTube", "Video"},
		{"https://www.YouTube.com:443/watch?v=abc#t=10", "youtube.com", "YouTube", "Video"},
		{"http://www.roblox.com/games/1234/blox-fruits", "roblox.com", "Roblox", "Gaming"},
		{"https://create.roblox.com/dashboard", "create.roblox.com", "Roblox", "Gaming"},
		{"https://scratch.mit.edu/projects/999/", "scratch.mit.edu", "Scratch", "Education"},
		{"docs.google.com", "docs.google.com", "Google Docs", "Productivity"},
		{"mail.google.com", "mail.google.com", "Gmail", "Communication"},
		{"example.org/hello", "example.org", "example.org", "Other"},
		{"chrome://extensions", "", "", ""},
		{"edge://settings/privacy", "", "", ""},
		{"comet://extensions", "", "", ""},
		{"about:blank", "", "", ""},
		{"moz-extension://1234-5678/popup.html", "", "", ""},
		{"chrome-extension://abcd/popup.html", "", "", ""},
		{"http://localhost:8787/", "", "", ""},
		{"http://127.0.0.1:8787", "", "", ""},
		{"newtab", "", "", ""},
		{"chrome", "", "", ""},
		{"edge", "", "", ""},
		{"extensions", "", "", ""},
		{"", "", "", ""},
	}

	for _, tc := range tests {
		dom, name, cat := SanitizeDomain(tc.raw)
		if dom != tc.wantDom || name != tc.wantName || cat != tc.wantCat {
			t.Errorf("SanitizeDomain(%q) = (%q, %q, %q), want (%q, %q, %q)",
				tc.raw, dom, name, cat, tc.wantDom, tc.wantName, tc.wantCat)
		}
	}
}

func TestExtractDomainFromTitle(t *testing.T) {
	tests := []struct {
		title    string
		wantDom  string
		wantName string
		wantCat  string
	}{
		{"(3) Blox Fruits - YouTube - Google Chrome", "youtube.com", "YouTube", "Video"},
		{"YouTube and 4 more pages - Personal - Microsoft Edge", "youtube.com", "YouTube", "Video"},
		{"Roblox - Profile 1 - Google Chrome", "roblox.com", "Roblox", "Gaming"},
		{"Algebra Homework - Google Docs - Work - Microsoft Edge", "docs.google.com", "Google Docs", "Productivity"},
		{"Inbox (5) - user@gmail.com - Gmail — Mozilla Firefox", "mail.google.com", "Gmail", "Communication"},
		{"Play Subway Surfers on Poki - Brave (Incognito)", "poki.com", "Poki", "Gaming"},
		{"Scratch - Imagine, Program, Share - Google Chrome", "scratch.mit.edu", "Scratch", "Education"},
		{"github.com/golang/go - Arc", "github.com", "GitHub", "Development"},
		{"Chess.com - Play Chess Online - Opera", "chess.com", "Chess.com", "Gaming"},
		{"ChatGPT - Google Chrome", "chatgpt.com", "ChatGPT", "AI"},
		{"Claude - Microsoft Edge [InPrivate]", "claude.ai", "Claude", "AI"},
		{"New Tab - Google Chrome", "", "", ""},
		{"Settings - Microsoft Edge", "", "", ""},
		{"Extensions - Brave", "", "", ""},
		{"Downloads - Google Chrome", "", "", ""},
		{"History - Mozilla Firefox", "", "", ""},
		{"Blox Fruits - YouTube - Comet", "youtube.com", "YouTube", "Video"},
		{"Comet", "", "", ""},
		{"Perplexity - Perplexity Comet", "perplexity.ai", "Perplexity", "AI"},
		{"Math Practice - CoolUnknownPortal - Google Chrome", "coolunknownportal", "CoolUnknownPortal", "Other"},
	}

	for _, tc := range tests {
		dom, name, cat := ExtractDomainFromTitle(tc.title)
		if dom != tc.wantDom || name != tc.wantName || cat != tc.wantCat {
			t.Errorf("ExtractDomainFromTitle(%q) = (%q, %q, %q), want (%q, %q, %q)",
				tc.title, dom, name, cat, tc.wantDom, tc.wantName, tc.wantCat)
		}
	}
}
