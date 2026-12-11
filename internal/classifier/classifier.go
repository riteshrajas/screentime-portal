package classifier

import (
	"net"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

type appRule struct {
	canonical string
	category  string
	isBrowser bool
}

type SiteMeta struct {
	Domain      string
	DisplayName string
	Category    string
	Keywords    []string
}

var exactAppMap = map[string]appRule{
	// Roblox
	"robloxplayerbeta.exe":     {canonical: "Roblox", category: "Gaming"},
	"robloxplayerlauncher.exe": {canonical: "Roblox", category: "Gaming"},
	"roblox.exe":               {canonical: "Roblox", category: "Gaming"},
	"robloxstudiobeta.exe":     {canonical: "Roblox Studio", category: "Gaming"},
	"robloxstudio.exe":         {canonical: "Roblox Studio", category: "Gaming"},

	// Browsers
	"chrome.exe":    {canonical: "Google Chrome", category: "Browser", isBrowser: true},
	"chrome":        {canonical: "Google Chrome", category: "Browser", isBrowser: true},
	"google-chrome": {canonical: "Google Chrome", category: "Browser", isBrowser: true},
	"chromium.exe":  {canonical: "Chromium", category: "Browser", isBrowser: true},
	"chromium":      {canonical: "Chromium", category: "Browser", isBrowser: true},
	"msedge.exe":    {canonical: "Microsoft Edge", category: "Browser", isBrowser: true},
	"msedge":        {canonical: "Microsoft Edge", category: "Browser", isBrowser: true},
	"firefox.exe":   {canonical: "Mozilla Firefox", category: "Browser", isBrowser: true},
	"firefox":       {canonical: "Mozilla Firefox", category: "Browser", isBrowser: true},
	"brave.exe":     {canonical: "Brave", category: "Browser", isBrowser: true},
	"brave":         {canonical: "Brave", category: "Browser", isBrowser: true},
	"opera.exe":     {canonical: "Opera", category: "Browser", isBrowser: true},
	"opera":         {canonical: "Opera", category: "Browser", isBrowser: true},
	"vivaldi.exe":   {canonical: "Vivaldi", category: "Browser", isBrowser: true},
	"vivaldi":       {canonical: "Vivaldi", category: "Browser", isBrowser: true},
	"arc.exe":       {canonical: "Arc", category: "Browser", isBrowser: true},
	"arc":           {canonical: "Arc", category: "Browser", isBrowser: true},
	"comet.exe":     {canonical: "Comet", category: "Browser", isBrowser: true},
	"comet":         {canonical: "Comet", category: "Browser", isBrowser: true},
	"waterfox.exe":  {canonical: "Waterfox", category: "Browser", isBrowser: true},
	"waterfox":      {canonical: "Waterfox", category: "Browser", isBrowser: true},

	// Gaming
	"minecraft.exe":                     {canonical: "Minecraft", category: "Gaming"},
	"minecraftlauncher.exe":             {canonical: "Minecraft", category: "Gaming"},
	"fortniteclient-win64-shipping.exe": {canonical: "Fortnite", category: "Gaming"},
	"fortnite.exe":                      {canonical: "Fortnite", category: "Gaming"},
	"valorant-win64-shipping.exe":       {canonical: "Valorant", category: "Gaming"},
	"valorant.exe":                      {canonical: "Valorant", category: "Gaming"},
	"riotclientservices.exe":            {canonical: "Riot Client", category: "Gaming"},
	"steam.exe":                         {canonical: "Steam", category: "Gaming"},
	"steamwebhelper.exe":                {canonical: "Steam", category: "Gaming"},
	"epicgameslauncher.exe":             {canonical: "Epic Games", category: "Gaming"},
	"curseforge.exe":                    {canonical: "CurseForge", category: "Gaming"},
	"overwolf.exe":                      {canonical: "Overwolf", category: "Gaming"},
	"genshinimpact.exe":                 {canonical: "Genshin Impact", category: "Gaming"},
	"rocketleague.exe":                  {canonical: "Rocket League", category: "Gaming"},
	"among us.exe":                      {canonical: "Among Us", category: "Gaming"},
	"leagueclient.exe":                  {canonical: "League of Legends", category: "Gaming"},
	"league of legends.exe":             {canonical: "League of Legends", category: "Gaming"},
	"cs2.exe":                           {canonical: "Counter-Strike 2", category: "Gaming"},
	"gta5.exe":                          {canonical: "GTA V", category: "Gaming"},
	"xboxpcapp.exe":                     {canonical: "Xbox", category: "Gaming"},

	// Communication
	"discord.exe":       {canonical: "Discord", category: "Communication"},
	"discordptb.exe":    {canonical: "Discord", category: "Communication"},
	"discordcanary.exe": {canonical: "Discord", category: "Communication"},
	"slack.exe":         {canonical: "Slack", category: "Communication"},
	"teams.exe":         {canonical: "Microsoft Teams", category: "Communication"},
	"ms-teams.exe":      {canonical: "Microsoft Teams", category: "Communication"},
	"zoom.exe":          {canonical: "Zoom", category: "Communication"},
	"whatsapp.exe":      {canonical: "WhatsApp", category: "Communication"},
	"telegram.exe":      {canonical: "Telegram", category: "Communication"},
	"skype.exe":         {canonical: "Skype", category: "Communication"},

	// Media
	"spotify.exe":    {canonical: "Spotify", category: "Media"},
	"vlc.exe":        {canonical: "VLC Media Player", category: "Media"},
	"obs64.exe":      {canonical: "OBS Studio", category: "Media"},
	"obs32.exe":      {canonical: "OBS Studio", category: "Media"},
	"obs.exe":        {canonical: "OBS Studio", category: "Media"},
	"itunes.exe":     {canonical: "iTunes", category: "Media"},
	"applemusic.exe": {canonical: "Apple Music", category: "Media"},
	"wmplayer.exe":   {canonical: "Windows Media Player", category: "Media"},

	// Development & Productivity
	"code.exe":            {canonical: "VS Code", category: "Development"},
	"goland64.exe":        {canonical: "GoLand", category: "Development"},
	"idea64.exe":          {canonical: "IntelliJ IDEA", category: "Development"},
	"pycharm64.exe":       {canonical: "PyCharm", category: "Development"},
	"devenv.exe":          {canonical: "Visual Studio", category: "Development"},
	"windowsterminal.exe": {canonical: "Windows Terminal", category: "Development"},
	"wt.exe":              {canonical: "Windows Terminal", category: "Development"},
	"cmd.exe":             {canonical: "Command Prompt", category: "Development"},
	"powershell.exe":      {canonical: "PowerShell", category: "Development"},
	"pwsh.exe":            {canonical: "PowerShell", category: "Development"},
	"winword.exe":         {canonical: "Microsoft Word", category: "Productivity"},
	"excel.exe":           {canonical: "Microsoft Excel", category: "Productivity"},
	"powerpnt.exe":        {canonical: "Microsoft PowerPoint", category: "Productivity"},
	"onenote.exe":         {canonical: "OneNote", category: "Productivity"},
	"outlook.exe":         {canonical: "Microsoft Outlook", category: "Productivity"},
	"olk.exe":             {canonical: "Microsoft Outlook", category: "Productivity"},
	"notion.exe":          {canonical: "Notion", category: "Productivity"},
	"obsidian.exe":        {canonical: "Obsidian", category: "Productivity"},
	"notepad.exe":         {canonical: "Notepad", category: "Productivity"},
	"notepad++.exe":       {canonical: "Notepad++", category: "Productivity"},
	"acrord32.exe":        {canonical: "Adobe Acrobat", category: "Productivity"},
	"acrobat.exe":         {canonical: "Adobe Acrobat", category: "Productivity"},
	"figma.exe":           {canonical: "Figma", category: "Productivity"},

	// System & Utilities
	"explorer.exe":       {canonical: "File Explorer", category: "System"},
	"taskmgr.exe":        {canonical: "Task Manager", category: "System"},
	"systemsettings.exe": {canonical: "Windows Settings", category: "System"},
	"searchhost.exe":     {canonical: "Windows Search", category: "System"},
	"searchapp.exe":      {canonical: "Windows Search", category: "System"},
	"lockapp.exe":        {canonical: "Lock Screen", category: "System"},
	"snippingtool.exe":   {canonical: "Snipping Tool", category: "Utilities"},
	"calc.exe":           {canonical: "Calculator", category: "Utilities"},
	"calculatorapp.exe":  {canonical: "Calculator", category: "Utilities"},
}

// siteCatalog contains 70+ popular websites ordered with specific multi-word
// sub-services before general brand names (e.g., Google Docs before Google).
var siteCatalog = []SiteMeta{
	// Specific Google apps first
	{Domain: "mail.google.com", DisplayName: "Gmail", Category: "Communication", Keywords: []string{"gmail", "google mail"}},
	{Domain: "gmail.com", DisplayName: "Gmail", Category: "Communication"},
	{Domain: "docs.google.com", DisplayName: "Google Docs", Category: "Productivity", Keywords: []string{"google docs", "google sheets", "google slides"}},
	{Domain: "drive.google.com", DisplayName: "Google Drive", Category: "Productivity", Keywords: []string{"google drive"}},
	{Domain: "classroom.google.com", DisplayName: "Google Classroom", Category: "Education", Keywords: []string{"google classroom"}},
	{Domain: "calendar.google.com", DisplayName: "Google Calendar", Category: "Productivity", Keywords: []string{"google calendar"}},
	{Domain: "meet.google.com", DisplayName: "Google Meet", Category: "Communication", Keywords: []string{"google meet"}},
	{Domain: "maps.google.com", DisplayName: "Google Maps", Category: "Utilities", Keywords: []string{"google maps"}},

	// Video & Streaming
	{Domain: "youtube.com", DisplayName: "YouTube", Category: "Video", Keywords: []string{"youtube", "youtube music"}},
	{Domain: "twitch.tv", DisplayName: "Twitch", Category: "Video", Keywords: []string{"twitch"}},
	{Domain: "kick.com", DisplayName: "Kick", Category: "Video", Keywords: []string{"kick.com"}},
	{Domain: "tiktok.com", DisplayName: "TikTok", Category: "Video", Keywords: []string{"tiktok"}},
	{Domain: "netflix.com", DisplayName: "Netflix", Category: "Video", Keywords: []string{"netflix"}},
	{Domain: "disneyplus.com", DisplayName: "Disney+", Category: "Video", Keywords: []string{"disney+", "disney plus"}},
	{Domain: "hulu.com", DisplayName: "Hulu", Category: "Video", Keywords: []string{"hulu"}},
	{Domain: "primevideo.com", DisplayName: "Prime Video", Category: "Video", Keywords: []string{"prime video"}},
	{Domain: "max.com", DisplayName: "Max", Category: "Video", Keywords: []string{"hbo max"}},
	{Domain: "crunchyroll.com", DisplayName: "Crunchyroll", Category: "Video", Keywords: []string{"crunchyroll"}},
	{Domain: "vimeo.com", DisplayName: "Vimeo", Category: "Video", Keywords: []string{"vimeo"}},
	{Domain: "dailymotion.com", DisplayName: "Dailymotion", Category: "Video", Keywords: []string{"dailymotion"}},
	{Domain: "peacocktv.com", DisplayName: "Peacock", Category: "Video", Keywords: []string{"peacock"}},
	{Domain: "paramountplus.com", DisplayName: "Paramount+", Category: "Video", Keywords: []string{"paramount+"}},

	// Gaming
	{Domain: "roblox.com", DisplayName: "Roblox", Category: "Gaming", Keywords: []string{"roblox"}},
	{Domain: "poki.com", DisplayName: "Poki", Category: "Gaming", Keywords: []string{"poki"}},
	{Domain: "crazygames.com", DisplayName: "CrazyGames", Category: "Gaming", Keywords: []string{"crazygames", "crazy games"}},
	{Domain: "coolmathgames.com", DisplayName: "Coolmath Games", Category: "Gaming", Keywords: []string{"coolmath games", "coolmathgames", "cool math games"}},
	{Domain: "minecraft.net", DisplayName: "Minecraft", Category: "Gaming", Keywords: []string{"minecraft"}},
	{Domain: "steampowered.com", DisplayName: "Steam", Category: "Gaming", Keywords: []string{"steam store", "steamcommunity"}},
	{Domain: "epicgames.com", DisplayName: "Epic Games", Category: "Gaming", Keywords: []string{"epic games"}},
	{Domain: "chess.com", DisplayName: "Chess.com", Category: "Gaming", Keywords: []string{"chess.com"}},
	{Domain: "lichess.org", DisplayName: "Lichess", Category: "Gaming", Keywords: []string{"lichess"}},
	{Domain: "fandom.com", DisplayName: "Fandom", Category: "Gaming", Keywords: []string{"fandom"}},
	{Domain: "itch.io", DisplayName: "itch.io", Category: "Gaming", Keywords: []string{"itch.io"}},
	{Domain: "krunker.io", DisplayName: "Krunker", Category: "Gaming", Keywords: []string{"krunker"}},
	{Domain: "slither.io", DisplayName: "Slither.io", Category: "Gaming", Keywords: []string{"slither.io"}},
	{Domain: "agar.io", DisplayName: "Agar.io", Category: "Gaming", Keywords: []string{"agar.io"}},
	{Domain: "xbox.com", DisplayName: "Xbox", Category: "Gaming", Keywords: []string{"xbox"}},
	{Domain: "playstation.com", DisplayName: "PlayStation", Category: "Gaming", Keywords: []string{"playstation"}},
	{Domain: "nintendo.com", DisplayName: "Nintendo", Category: "Gaming", Keywords: []string{"nintendo"}},
	{Domain: "curseforge.com", DisplayName: "CurseForge", Category: "Gaming", Keywords: []string{"curseforge"}},
	{Domain: "modrinth.com", DisplayName: "Modrinth", Category: "Gaming", Keywords: []string{"modrinth"}},

	// Education & Coding
	{Domain: "scratch.mit.edu", DisplayName: "Scratch", Category: "Education", Keywords: []string{"scratch"}},
	{Domain: "khanacademy.org", DisplayName: "Khan Academy", Category: "Education", Keywords: []string{"khan academy"}},
	{Domain: "quizlet.com", DisplayName: "Quizlet", Category: "Education", Keywords: []string{"quizlet"}},
	{Domain: "duolingo.com", DisplayName: "Duolingo", Category: "Education", Keywords: []string{"duolingo"}},
	{Domain: "wikipedia.org", DisplayName: "Wikipedia", Category: "Education", Keywords: []string{"wikipedia"}},
	{Domain: "blooket.com", DisplayName: "Blooket", Category: "Education", Keywords: []string{"blooket"}},
	{Domain: "kahoot.it", DisplayName: "Kahoot!", Category: "Education", Keywords: []string{"kahoot"}},
	{Domain: "gimkit.com", DisplayName: "Gimkit", Category: "Education", Keywords: []string{"gimkit"}},
	{Domain: "ixl.com", DisplayName: "IXL", Category: "Education", Keywords: []string{"ixl"}},
	{Domain: "brainpop.com", DisplayName: "BrainPOP", Category: "Education", Keywords: []string{"brainpop"}},
	{Domain: "prodigygame.com", DisplayName: "Prodigy", Category: "Education", Keywords: []string{"prodigy"}},
	{Domain: "code.org", DisplayName: "Code.org", Category: "Education", Keywords: []string{"code.org"}},
	{Domain: "codecademy.com", DisplayName: "Codecademy", Category: "Education", Keywords: []string{"codecademy"}},

	// Social & Communication
	{Domain: "discord.com", DisplayName: "Discord", Category: "Communication", Keywords: []string{"discord"}},
	{Domain: "reddit.com", DisplayName: "Reddit", Category: "Social", Keywords: []string{"reddit"}},
	{Domain: "instagram.com", DisplayName: "Instagram", Category: "Social", Keywords: []string{"instagram"}},
	{Domain: "x.com", DisplayName: "X (Twitter)", Category: "Social", Keywords: []string{"twitter", " / x"}},
	{Domain: "twitter.com", DisplayName: "X (Twitter)", Category: "Social"},
	{Domain: "facebook.com", DisplayName: "Facebook", Category: "Social", Keywords: []string{"facebook"}},
	{Domain: "whatsapp.com", DisplayName: "WhatsApp", Category: "Communication", Keywords: []string{"whatsapp"}},
	{Domain: "snapchat.com", DisplayName: "Snapchat", Category: "Social", Keywords: []string{"snapchat"}},
	{Domain: "pinterest.com", DisplayName: "Pinterest", Category: "Social", Keywords: []string{"pinterest"}},
	{Domain: "linkedin.com", DisplayName: "LinkedIn", Category: "Social", Keywords: []string{"linkedin"}},
	{Domain: "tumblr.com", DisplayName: "Tumblr", Category: "Social", Keywords: []string{"tumblr"}},
	{Domain: "quora.com", DisplayName: "Quora", Category: "Social", Keywords: []string{"quora"}},
	{Domain: "zoom.us", DisplayName: "Zoom", Category: "Communication", Keywords: []string{"zoom meeting"}},

	// Music & Media
	{Domain: "spotify.com", DisplayName: "Spotify", Category: "Media", Keywords: []string{"spotify"}},
	{Domain: "soundcloud.com", DisplayName: "SoundCloud", Category: "Media", Keywords: []string{"soundcloud"}},
	{Domain: "music.apple.com", DisplayName: "Apple Music", Category: "Media", Keywords: []string{"apple music"}},

	// AI & Development
	{Domain: "github.com", DisplayName: "GitHub", Category: "Development", Keywords: []string{"github"}},
	{Domain: "stackoverflow.com", DisplayName: "Stack Overflow", Category: "Development", Keywords: []string{"stack overflow"}},
	{Domain: "replit.com", DisplayName: "Replit", Category: "Development", Keywords: []string{"replit"}},
	{Domain: "codepen.io", DisplayName: "CodePen", Category: "Development", Keywords: []string{"codepen"}},
	{Domain: "chatgpt.com", DisplayName: "ChatGPT", Category: "AI", Keywords: []string{"chatgpt"}},
	{Domain: "openai.com", DisplayName: "OpenAI", Category: "AI", Keywords: []string{"openai"}},
	{Domain: "claude.ai", DisplayName: "Claude", Category: "AI", Keywords: []string{"claude"}},
	{Domain: "gemini.google.com", DisplayName: "Gemini", Category: "AI", Keywords: []string{"google gemini"}},
	{Domain: "perplexity.ai", DisplayName: "Perplexity", Category: "AI", Keywords: []string{"perplexity"}},

	// Productivity & Design
	{Domain: "canva.com", DisplayName: "Canva", Category: "Productivity", Keywords: []string{"canva"}},
	{Domain: "figma.com", DisplayName: "Figma", Category: "Productivity", Keywords: []string{"figma"}},
	{Domain: "notion.so", DisplayName: "Notion", Category: "Productivity", Keywords: []string{"notion"}},

	// Shopping
	{Domain: "amazon.com", DisplayName: "Amazon", Category: "Shopping", Keywords: []string{"amazon.com", "amazon"}},
	{Domain: "ebay.com", DisplayName: "eBay", Category: "Shopping", Keywords: []string{"ebay"}},
	{Domain: "walmart.com", DisplayName: "Walmart", Category: "Shopping", Keywords: []string{"walmart"}},
	{Domain: "target.com", DisplayName: "Target", Category: "Shopping", Keywords: []string{"target.com"}},

	// News & Sports
	{Domain: "nytimes.com", DisplayName: "NY Times", Category: "News", Keywords: []string{"new york times"}},
	{Domain: "bbc.com", DisplayName: "BBC", Category: "News", Keywords: []string{"bbc news", "bbc"}},
	{Domain: "cnn.com", DisplayName: "CNN", Category: "News", Keywords: []string{"cnn"}},
	{Domain: "espn.com", DisplayName: "ESPN", Category: "Sports", Keywords: []string{"espn"}},

	// General Google & Search (checked after specific Google services)
	{Domain: "google.com", DisplayName: "Google", Category: "Search", Keywords: []string{"google search", "google"}},
	{Domain: "bing.com", DisplayName: "Bing", Category: "Search", Keywords: []string{"bing"}},
	{Domain: "duckduckgo.com", DisplayName: "DuckDuckGo", Category: "Search", Keywords: []string{"duckduckgo"}},
	{Domain: "yahoo.com", DisplayName: "Yahoo", Category: "Search", Keywords: []string{"yahoo"}},
}

var domainMetaByDomain = func() map[string]SiteMeta {
	m := make(map[string]SiteMeta, len(siteCatalog))
	for _, s := range siteCatalog {
		m[s.Domain] = s
	}
	return m
}()

var browserSuffixPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\s+[-—–]\s+(Google Chrome|Microsoft Edge|Mozilla Firefox|Brave|Opera|Vivaldi|Arc|Perplexity Comet|Comet|Waterfox|Chromium)(\s+[\[(].*[\])])?$`),
	regexp.MustCompile(`(?i)\s+[-—–]\s+(Personal|Work|Profile\s+\d+|Guest)$`),
	regexp.MustCompile(`(?i)\s+(?:[-—–]\s+)?\((InPrivate|Incognito)\)$`),
	regexp.MustCompile(`(?i)\s+(?:[-—–]\s+)?\[(InPrivate|Incognito)\]$`),
	regexp.MustCompile(`(?i)\s+and\s+\d+\s+more\s+pages?$`),
}

var leadingNotifRe = regexp.MustCompile(`^\(\d+\+?\)\s*`)

var explicitDomainRe = regexp.MustCompile(`(?i)\b(?:https?://)?(?:www\.)?([a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?(?:\.[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?)*\.(?:com|org|net|edu|gov|io|tv|gg|ai|co|uk|de|ca|au|jp|fr|me|app|dev|so|to|xyz|us|info|biz|live|game|games|club|online|site|tech|fm|ly|be|sh|page|it))\b`)

var domainLabelRe = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)

var internalHosts = map[string]bool{
	"":                      true,
	"localhost":             true,
	"localhost.localdomain": true,
	"127.0.0.1":             true,
	"::1":                   true,
	"0.0.0.0":               true,
	"chrome":                true,
	"edge":                  true,
	"brave":                 true,
	"firefox":               true,
	"opera":                 true,
	"vivaldi":               true,
	"arc":                   true,
	"comet":                 true,
	"newtab":                true,
	"new-tab":               true,
	"new-tab-page":          true,
	"extensions":            true,
	"settings":              true,
	"downloads":             true,
	"history":               true,
	"bookmarks":             true,
	"about":                 true,
	"blank":                 true,
	"startpage":             true,
}

var genericTitles = map[string]bool{
	"":                  true,
	"new tab":           true,
	"new private tab":   true,
	"new incognito tab": true,
	"inprivate":         true,
	"incognito":         true,
	"settings":          true,
	"extensions":        true,
	"downloads":         true,
	"history":           true,
	"bookmarks":         true,
	"about:blank":       true,
	"blank page":        true,
	"start page":        true,
	"untitled":          true,
	"loading...":        true,
	"google chrome":     true,
	"microsoft edge":    true,
	"mozilla firefox":   true,
	"brave":             true,
	"opera":             true,
	"vivaldi":           true,
	"arc":               true,
	"comet":             true,
	"perplexity comet":  true,
	"waterfox":          true,
}

// NormalizeApp normalizes a raw process name and window title into a canonical
// application name, category, and whether the process is a web browser.
func NormalizeApp(processName, windowTitle string) (canonicalName, category string, isBrowser bool) {
	base := extractBaseName(processName)
	lower := strings.ToLower(strings.TrimSpace(base))

	if lower == "" {
		return "Unknown", "Other", false
	}

	if lower == "applicationframehost.exe" || lower == "wwahost.exe" {
		return classifyUWPTitle(windowTitle)
	}

	if lower == "javaw.exe" || lower == "java.exe" {
		if strings.Contains(strings.ToLower(windowTitle), "minecraft") {
			return "Minecraft", "Gaming", false
		}
		return "Java", "Development", false
	}

	if rule, ok := exactAppMap[lower]; ok {
		return rule.canonical, rule.category, rule.isBrowser
	}

	// Clean fallback: strip .exe and make readable.
	clean := base
	if len(clean) > 4 && strings.EqualFold(clean[len(clean)-4:], ".exe") {
		clean = clean[:len(clean)-4]
	}
	clean = strings.ReplaceAll(clean, "_", " ")
	clean = strings.ReplaceAll(clean, "-", " ")
	clean = strings.Join(strings.Fields(clean), " ")
	if clean == "" {
		return "Unknown", "Other", false
	}
	return titleFallback(clean), "Other", false
}

func extractBaseName(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if idx := strings.LastIndexAny(p, `/\`); idx >= 0 {
		p = p[idx+1:]
	}
	return filepath.Base(p)
}

func classifyUWPTitle(windowTitle string) (string, string, bool) {
	trimmed := strings.TrimSpace(windowTitle)
	low := strings.ToLower(trimmed)

	switch {
	case strings.Contains(low, "roblox"):
		return "Roblox", "Gaming", false
	case strings.Contains(low, "minecraft"):
		return "Minecraft", "Gaming", false
	case strings.Contains(low, "netflix"):
		return "Netflix", "Media", false
	case strings.Contains(low, "disney+") || strings.Contains(low, "disney plus"):
		return "Disney+", "Media", false
	case strings.Contains(low, "spotify"):
		return "Spotify", "Media", false
	case strings.Contains(low, "youtube"):
		return "YouTube", "Media", false
	case strings.Contains(low, "xbox"):
		return "Xbox", "Gaming", false
	case strings.Contains(low, "whatsapp"):
		return "WhatsApp", "Communication", false
	case strings.Contains(low, "microsoft store"):
		return "Microsoft Store", "System", false
	case strings.Contains(low, "settings"):
		return "Windows Settings", "System", false
	case strings.Contains(low, "calculator"):
		return "Calculator", "Utilities", false
	case strings.Contains(low, "photos"):
		return "Photos", "Media", false
	case strings.Contains(low, "mail") || strings.Contains(low, "outlook"):
		return "Mail", "Communication", false
	}

	if trimmed == "" {
		return "Windows App", "Other", false
	}
	for _, sep := range []string{" - ", " — ", " | "} {
		if idx := strings.Index(trimmed, sep); idx > 0 {
			prefix := strings.TrimSpace(trimmed[:idx])
			if prefix != "" {
				return prefix, "Other", false
			}
		}
	}
	return trimmed, "Other", false
}

func titleFallback(s string) string {
	// Keep existing mixed-case names like "MyCoolApp"; only capitalize all-lowercase words.
	words := strings.Fields(s)
	for i, w := range words {
		hasUpper := false
		for _, r := range w {
			if unicode.IsUpper(r) {
				hasUpper = true
				break
			}
		}
		if !hasUpper && len(w) > 0 {
			runes := []rune(w)
			runes[0] = unicode.ToUpper(runes[0])
			words[i] = string(runes)
		}
	}
	return strings.Join(words, " ")
}

// SanitizeDomain normalizes a raw URL or domain string to a lowercase hostname
// without scheme, port, path, query, fragment, or leading "www.".
// Internal pages/hosts (chrome, edge, newtab, extensions, localhost, etc.) return empty strings.
func SanitizeDomain(raw string) (domain, displayName, category string) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", "", ""
	}
	low := strings.ToLower(s)

	// Reject internal browser/pseudo URLs immediately.
	for _, prefix := range []string{
		"chrome://",
		"edge://",
		"brave://",
		"opera://",
		"vivaldi://",
		"arc://",
		"comet://",
		"about:",
		"chrome-extension://",
		"moz-extension://",
		"extension://",
		"file://",
		"devtools://",
		"view-source:",
		"data:",
		"javascript:",
		"blob:",
	} {
		if strings.HasPrefix(low, prefix) {
			return "", "", ""
		}
	}

	// Strip scheme.
	if idx := strings.Index(low, "://"); idx >= 0 {
		low = low[idx+3:]
	}

	// Strip path, query, fragment.
	if idx := strings.IndexAny(low, "/?#"); idx >= 0 {
		low = low[:idx]
	}

	// Strip userinfo if present.
	if idx := strings.LastIndex(low, "@"); idx >= 0 {
		low = low[idx+1:]
	}

	low = strings.TrimSpace(low)
	if low == "" {
		return "", "", ""
	}

	// Strip port (handles IPv6 brackets or host:port).
	if strings.HasPrefix(low, "[") {
		if host, _, err := net.SplitHostPort(low); err == nil {
			low = host
		}
		low = strings.Trim(low, "[]")
	} else if strings.Count(low, ":") == 1 {
		if host, _, err := net.SplitHostPort(low); err == nil {
			low = host
		} else {
			idx := strings.Index(low, ":")
			low = low[:idx]
		}
	}

	low = strings.TrimSuffix(low, ".")
	low = strings.TrimPrefix(low, "www.")
	low = strings.TrimSpace(low)

	if internalHosts[low] {
		return "", "", ""
	}
	if ip := net.ParseIP(low); ip != nil {
		// Reject loopback/unspecified/raw IPs as websites unless public? Reject localhost/loopback/unspecified.
		if ip.IsLoopback() || ip.IsUnspecified() {
			return "", "", ""
		}
		return "", "", ""
	}

	// Must have at least one dot and valid DNS labels.
	if !strings.Contains(low, ".") {
		return "", "", ""
	}
	labels := strings.Split(low, ".")
	for _, lbl := range labels {
		if !domainLabelRe.MatchString(lbl) {
			return "", "", ""
		}
	}
	tld := labels[len(labels)-1]
	if len(tld) < 2 {
		return "", "", ""
	}

	displayName, category = lookupSiteMeta(low)
	return low, displayName, category
}

func lookupSiteMeta(domain string) (displayName, category string) {
	if meta, ok := domainMetaByDomain[domain]; ok {
		return meta.DisplayName, meta.Category
	}
	// Check parent domains (e.g. create.roblox.com -> roblox.com, en.wikipedia.org -> wikipedia.org).
	parts := strings.Split(domain, ".")
	for i := 1; i < len(parts)-1; i++ {
		parent := strings.Join(parts[i:], ".")
		if meta, ok := domainMetaByDomain[parent]; ok {
			return meta.DisplayName, meta.Category
		}
	}
	return domain, "Other"
}

// CleanBrowserTitle removes browser suffixes, profile labels, tab counts,
// and leading notification counters from a browser window title.
func CleanBrowserTitle(windowTitle string) string {
	s := strings.TrimSpace(windowTitle)
	if s == "" {
		return ""
	}
	s = leadingNotifRe.ReplaceAllString(s, "")

	for {
		prev := s
		for _, re := range browserSuffixPatterns {
			s = strings.TrimSpace(re.ReplaceAllString(s, ""))
		}
		if s == prev {
			break
		}
	}
	return strings.TrimSpace(s)
}

// ExtractDomainFromTitle attempts to infer the website domain, display name,
// and category from a browser window title.
func ExtractDomainFromTitle(windowTitle string) (domain, displayName, category string) {
	cleaned := CleanBrowserTitle(windowTitle)
	if cleaned == "" {
		return "", "", ""
	}
	low := strings.ToLower(cleaned)
	if genericTitles[low] {
		return "", "", ""
	}

	// 1. Explicit domain regex first (skipping email addresses like user@domain.com).
	if idxs := explicitDomainRe.FindAllStringSubmatchIndex(cleaned, -1); len(idxs) > 0 {
		for _, loc := range idxs {
			if len(loc) >= 4 && loc[2] >= 0 {
				if loc[0] > 0 && cleaned[loc[0]-1] == '@' {
					continue
				}
				d, dn, cat := SanitizeDomain(cleaned[loc[2]:loc[3]])
				if d != "" {
					return d, dn, cat
				}
			}
		}
	}

	// 2. Known site catalog keyword matching.
	for _, site := range siteCatalog {
		for _, kw := range site.Keywords {
			if matchKeyword(low, kw) {
				return site.Domain, site.DisplayName, site.Category
			}
		}
	}

	// 3. Fallback for unknown non-generic segments after last " - " / " | " / " — ".
	if seg := lastTitleSegment(cleaned); seg != "" {
		segLow := strings.ToLower(seg)
		if !genericTitles[segLow] && len(seg) >= 2 && len(seg) <= 48 {
			slug := slugifySegment(segLow)
			if slug != "" && !internalHosts[slug] {
				return slug, seg, "Other"
			}
		}
	}

	return "", "", ""
}

func matchKeyword(lowerTitle, kw string) bool {
	// Special case for " / x" in Twitter/X titles.
	if strings.HasPrefix(kw, " ") {
		return strings.Contains(lowerTitle, kw)
	}
	idx := 0
	for {
		pos := strings.Index(lowerTitle[idx:], kw)
		if pos < 0 {
			return false
		}
		start := idx + pos
		end := start + len(kw)
		leftOK := start == 0 || !isWordChar(rune(lowerTitle[start-1]))
		rightOK := end == len(lowerTitle) || !isWordChar(rune(lowerTitle[end]))
		if leftOK && rightOK {
			return true
		}
		idx = start + 1
	}
}

func isWordChar(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

func lastTitleSegment(s string) string {
	bestIdx := -1
	bestSepLen := 0
	for _, sep := range []string{" - ", " | ", " — ", " – "} {
		if idx := strings.LastIndex(s, sep); idx > bestIdx {
			bestIdx = idx
			bestSepLen = len(sep)
		}
	}
	if bestIdx < 0 {
		return ""
	}
	return strings.TrimSpace(s[bestIdx+bestSepLen:])
}

func slugifySegment(s string) string {
	var b strings.Builder
	prevDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevDash = false
		} else if !prevDash && b.Len() > 0 {
			b.WriteByte('-')
			prevDash = true
		}
	}
	return strings.Trim(b.String(), "-")
}
