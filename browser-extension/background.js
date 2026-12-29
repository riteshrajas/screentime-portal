const API_BASE = "http://127.0.0.1:8787";
const HEARTBEAT_ENDPOINT = `${API_BASE}/api/browser-heartbeat`;
const RULES_ENDPOINT = `${API_BASE}/api/rules`;
const AISLIST_ENDPOINT = `${API_BASE}/api/aislist`;
const HEARTBEAT_ALARM = "screentime-portal-heartbeat";
const HEARTBEAT_PERIOD_MINUTES = 0.5;
const RULES_POLL_INTERVAL_MS = 5000;
const RULES_MIN_REFRESH_GAP_MS = 1500;
const REQUEST_TIMEOUT_MS = 2500;
const AISLIST_TIMEOUT_MS = 10000;
const MIN_DUPLICATE_INTERVAL_MS = 4000;

const IGNORED_SCHEMES = new Set([
  "chrome:",
  "edge:",
  "comet:",
  "about:",
  "chrome-extension:",
  "moz-extension:",
  "file:",
  "devtools:",
  "view-source:",
  "data:",
  "blob:",
  "javascript:"
]);

const lastState = {
  domain: "",
  title: "",
  browser: "chrome",
  focused: false,
  sentAt: 0,
  lastAttemptAt: 0,
  connected: false
};

let cachedRules = null;
let cachedRulesSignature = "";
let rulesConnected = false;
let lastRulesFetchAt = 0;
let rulesFetchInFlight = null;
let rulesHydrated = false;

let cachedAislist = null;
let aislistHydrated = false;
let aislistFetchInFlight = null;

let inFlightPromise = null;
let pendingReason = null;

function detectBrowser() {
  try {
    const uaDataBrands = navigator.userAgentData && Array.isArray(navigator.userAgentData.brands)
      ? navigator.userAgentData.brands.map((b) => String(b.brand || "").toLowerCase()).join(" ")
      : "";
    const ua = String(navigator.userAgent || "").toLowerCase();
    const combined = `${uaDataBrands} ${ua}`;

    if (combined.includes("edg/") || combined.includes("microsoft edge")) {
      return "edge";
    }
    if (combined.includes("brave") || typeof navigator.brave !== "undefined") {
      return "brave";
    }
    if (combined.includes("opr/") || combined.includes("opera")) {
      return "opera";
    }
    if (combined.includes("vivaldi")) {
      return "vivaldi";
    }
    if (combined.includes("firefox")) {
      return "firefox";
    }
    if (combined.includes("comet") || combined.includes("perplexity")) {
      return "comet";
    }
    if (combined.includes("chrome")) {
      return "chrome";
    }
  } catch {
    // Ignore UA detection errors and return default.
  }
  return "chrome";
}

function extractDomain(rawUrl) {
  if (!rawUrl || typeof rawUrl !== "string") {
    return "";
  }
  try {
    const parsed = new URL(rawUrl);
    if (IGNORED_SCHEMES.has(parsed.protocol)) {
      return "";
    }
    if (parsed.protocol !== "http:" && parsed.protocol !== "https:") {
      return "";
    }
    const hostname = (parsed.hostname || "").trim().toLowerCase().replace(/^www\./, "");
    if (!hostname || hostname === "localhost" || hostname === "127.0.0.1" || hostname === "::1" || hostname === "[::1]") {
      return "";
    }
    return hostname;
  } catch {
    return "";
  }
}

function parseIPv4(ipStr) {
  const match = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(ipStr);
  if (!match) {
    return null;
  }
  const octets = [
    Number(match[1]),
    Number(match[2]),
    Number(match[3]),
    Number(match[4])
  ];
  for (const octet of octets) {
    if (!Number.isInteger(octet) || octet < 0 || octet > 255) {
      return null;
    }
  }
  return octets;
}

function parseIPv6Groups(ipStr) {
  if (!ipStr || !ipStr.includes(":")) {
    return null;
  }
  const clean = ipStr.replace(/^\[|\]$/g, "").split("%")[0].toLowerCase();
  const doubleColonParts = clean.split("::");
  if (doubleColonParts.length > 2) {
    return null;
  }

  const parseSegmentList = (segText) => {
    if (!segText) {
      return [];
    }
    const parts = segText.split(":");
    const groups = [];
    for (let i = 0; i < parts.length; i++) {
      const part = parts[i];
      if (part.includes(".")) {
        if (i !== parts.length - 1) {
          return null;
        }
        const v4 = parseIPv4(part);
        if (!v4) {
          return null;
        }
        groups.push((v4[0] << 8) | v4[1], (v4[2] << 8) | v4[3]);
      } else {
        if (!/^[0-9a-f]{1,4}$/.test(part)) {
          return null;
        }
        groups.push(parseInt(part, 16));
      }
    }
    return groups;
  };

  if (doubleColonParts.length === 1) {
    const groups = parseSegmentList(clean);
    return groups && groups.length === 8 ? groups : null;
  }

  const left = parseSegmentList(doubleColonParts[0]);
  const right = parseSegmentList(doubleColonParts[1]);
  if (!left || !right) {
    return null;
  }
  const missing = 8 - (left.length + right.length);
  if (missing < 1) {
    return null;
  }
  return [...left, ...new Array(missing).fill(0), ...right];
}

function isTailscaleOrLoopbackIPv4(v4) {
  if (!v4) {
    return false;
  }
  // Loopback: 127.0.0.0/8
  if (v4[0] === 127) {
    return true;
  }
  // Tailscale CGNAT: 100.64.0.0/10 (100.64.0.0 - 100.127.255.255)
  if (v4[0] === 100 && v4[1] >= 64 && v4[1] <= 127) {
    return true;
  }
  return false;
}

function isNeverBlockedHost(hostname) {
  const clean = String(hostname || "")
    .trim()
    .toLowerCase()
    .replace(/^\[|\]$/g, "")
    .split("%")[0]
    .replace(/\.+$/, "");

  if (!clean) {
    return true;
  }
  if (clean === "localhost" || clean.endsWith(".localhost")) {
    return true;
  }
  if (clean === "ts.net" || clean.endsWith(".ts.net")) {
    return true;
  }

  const v4 = parseIPv4(clean);
  if (v4) {
    return isTailscaleOrLoopbackIPv4(v4);
  }

  const v6 = parseIPv6Groups(clean);
  if (v6) {
    // ::1 loopback
    if (
      v6[0] === 0 && v6[1] === 0 && v6[2] === 0 && v6[3] === 0 &&
      v6[4] === 0 && v6[5] === 0 && v6[6] === 0 && v6[7] === 1
    ) {
      return true;
    }
    // ::ffff:0:0/96 IPv4-mapped IPv6
    if (
      v6[0] === 0 && v6[1] === 0 && v6[2] === 0 && v6[3] === 0 &&
      v6[4] === 0 && v6[5] === 0xffff
    ) {
      const mapped = [(v6[6] >> 8) & 0xff, v6[6] & 0xff, (v6[7] >> 8) & 0xff, v6[7] & 0xff];
      return isTailscaleOrLoopbackIPv4(mapped);
    }
    // fd7a:115c:a1e0::/48 Tailscale IPv6 ULA
    if (v6[0] === 0xfd7a && v6[1] === 0x115c && v6[2] === 0xa1e0) {
      return true;
    }
  }

  return false;
}

function normalizeDomain(raw) {
  if (!raw || typeof raw !== "string") {
    return "";
  }
  let s = raw.trim().toLowerCase();
  if (!s) {
    return "";
  }
  if (s.includes("://")) {
    try {
      s = new URL(s).hostname.toLowerCase();
    } catch {
      return "";
    }
  } else {
    s = s.split("/")[0].split("?")[0].split("#")[0];
    if (!s.startsWith("[")) {
      s = s.split(":")[0];
    }
  }
  return s.replace(/^\[|\]$/g, "").replace(/\.+$/, "").replace(/^www\./, "");
}

function domainMatches(hostDomain, patternDomain) {
  if (!hostDomain || !patternDomain) {
    return false;
  }
  return hostDomain === patternDomain || hostDomain.endsWith(`.${patternDomain}`);
}

function normalizePathPrefix(prefix) {
  if (!prefix || typeof prefix !== "string") {
    return "/";
  }
  let p = prefix.trim().toLowerCase();
  if (!p) {
    return "/";
  }
  if (!p.startsWith("/")) {
    p = `/${p}`;
  }
  if (p.length > 1) {
    p = p.replace(/\/+$/, "");
  }
  return p || "/";
}

function pathMatchesPrefix(pathname, prefix) {
  const p = normalizePathPrefix(prefix);
  const currentPath = String(pathname || "/").toLowerCase() || "/";
  if (p === "/") {
    return true;
  }
  return currentPath === p || currentPath.startsWith(`${p}/`);
}

function isYoutubeHomeAllowed(rules) {
  const allowed = Array.isArray(rules.allowed_domains)
    ? rules.allowed_domains.map(normalizeDomain).filter(Boolean)
    : [];
  if (allowed.some((entry) => domainMatches("youtube.com", entry))) {
    return true;
  }
  const mode = String(rules.website_mode || "blocklist").toLowerCase();
  if (mode === "allowlist") {
    return false;
  }
  const blocked = Array.isArray(rules.blocked_domains)
    ? rules.blocked_domains.map(normalizeDomain).filter(Boolean)
    : [];
  return !blocked.some((entry) => domainMatches("youtube.com", entry));
}

function evaluateUrlAgainstRules(rawUrl, rules) {
  const allowResult = (domain = "") => ({
    blocked: false,
    domain,
    reason: "",
    rule: "",
    ruleId: "",
    home: ""
  });

  if (!rawUrl || typeof rawUrl !== "string") {
    return allowResult("");
  }

  let parsed;
  try {
    parsed = new URL(rawUrl);
  } catch {
    return allowResult("");
  }

  // 1. Never block non-http(s) or loopback/portal access.
  if (parsed.protocol !== "http:" && parsed.protocol !== "https:") {
    return allowResult("");
  }

  const domain = normalizeDomain(parsed.hostname);
  if (!domain) {
    return allowResult("");
  }

  if (!rules || typeof rules !== "object") {
    return allowResult(domain);
  }

  const pathname = parsed.pathname || "/";
  const youtubeHomeAllowed = isYoutubeHomeAllowed(rules);
  const isPortalLocal =
    (parsed.hostname === "localhost" || parsed.hostname === "127.0.0.1" || parsed.hostname === "::1" || parsed.hostname === "[::1]") ||
    (parsed.port === "8787" && isNeverBlockedHost(parsed.hostname));

  // 1b. Examinator Daily Allowance lock: block EVERY website except Examinator URL & Portal itself
  // until questions are earned or a 30-minute parent PIN override is active.
  if (!isPortalLocal && rules.examinator && rules.examinator.locked === true) {
    let examinatorHome = "";
    let examinatorHost = "";
    if (typeof rules.examinator.examinator_url === "string" && rules.examinator.examinator_url.trim()) {
      try {
        const exParsed = new URL(rules.examinator.examinator_url.trim());
        if (exParsed.protocol === "http:" || exParsed.protocol === "https:") {
          examinatorHome = exParsed.toString();
          examinatorHost = normalizeDomain(exParsed.hostname);
        }
      } catch {
        examinatorHome = "";
      }
    }
    if (examinatorHost && domainMatches(domain, examinatorHost)) {
      return allowResult(domain);
    }
    const qEarned = Number(rules.examinator.questions_earned) || 0;
    const qMax = Number(rules.examinator.max_questions_per_day) || 5;
    const earnedMin = Number(rules.examinator.earned_minutes) || 0;
    return {
      blocked: true,
      domain,
      reason:
        earnedMin === 0
          ? `Complete Examinator (${qEarned}/${qMax} questions) to unlock screen time for today, or enter the parent PIN for a 30-minute override.`
          : `Today's earned screen time from Examinator (${qEarned}/${qMax} questions) has run out. Enter the parent PIN for a 30-minute override.`,
      rule: "Examinator Allowance",
      ruleId: "examinator-lock",
      home: examinatorHome,
      returnUrl: rawUrl
    };
  }

  // Non-Examinator rules continue to leave Tailscale/loopback hosts reachable.
  if (isNeverBlockedHost(parsed.hostname)) {
    return allowResult(domain);
  }

  // 2. Check block_youtube_shorts & blocked url_rules FIRST (even if youtube.com is allowed).
  if (rules.block_youtube_shorts === true && domainMatches(domain, "youtube.com") && pathMatchesPrefix(pathname, "/shorts")) {
    return {
      blocked: true,
      domain,
      reason: "YouTube Shorts is restricted while normal YouTube stays available.",
      rule: "YouTube Shorts",
      ruleId: "youtube-shorts",
      home: youtubeHomeAllowed ? "https://www.youtube.com/" : ""
    };
  }

  if (Array.isArray(rules.url_rules)) {
    for (const rule of rules.url_rules) {
      if (!rule || rule.blocked !== true) {
        continue;
      }
      if (rule.id === "youtube-shorts" && rules.block_youtube_shorts === false) {
        continue;
      }
      const ruleDomain = normalizeDomain(rule.domain);
      if (!ruleDomain || !domainMatches(domain, ruleDomain)) {
        continue;
      }
      if (pathMatchesPrefix(pathname, rule.path_prefix)) {
        const normPrefix = normalizePathPrefix(rule.path_prefix);
        let home = "";
        if (rule.id === "youtube-shorts" || (ruleDomain === "youtube.com" && normPrefix === "/shorts")) {
          home = youtubeHomeAllowed ? "https://www.youtube.com/" : "";
        } else if (rule.id === "instagram-reels" || (ruleDomain === "instagram.com" && normPrefix === "/reels")) {
          home = "https://www.instagram.com/";
        }
        return {
          blocked: true,
          domain,
          reason: rule.label
            ? `${rule.label} is restricted by your ScreenTime Portal rules.`
            : `This section of ${domain} is restricted.`,
          rule: rule.label || rule.id || ruleDomain,
          ruleId: rule.id || "url-rule",
          home
        };
      }
    }
  }

  // 3. Check allowed_domains (exact or subdomain) -> allow.
  const allowedDomains = Array.isArray(rules.allowed_domains) ? rules.allowed_domains : [];
  for (const entry of allowedDomains) {
    const norm = normalizeDomain(entry);
    if (norm && domainMatches(domain, norm)) {
      return allowResult(domain);
    }
  }

  // 4. Allowlist blocks unlisted; blocklist blocks blocked_domains.
  const websiteMode = String(rules.website_mode || "blocklist").toLowerCase();
  if (websiteMode === "allowlist") {
    return {
      blocked: true,
      domain,
      reason: `${domain} is not in your allowed websites list.`,
      rule: "Allowlist Mode",
      ruleId: "allowlist",
      home: ""
    };
  }

  const blockedDomains = Array.isArray(rules.blocked_domains) ? rules.blocked_domains : [];
  for (const entry of blockedDomains) {
    const norm = normalizeDomain(entry);
    if (norm && domainMatches(domain, norm)) {
      return {
        blocked: true,
        domain,
        reason: `${domain} is on your disallowed websites list.`,
        rule: norm,
        ruleId: "blocked-domain",
        home: ""
      };
    }
  }

  return allowResult(domain);
}

function rulesSignature(rules) {
  if (!rules || typeof rules !== "object") {
    return "";
  }
  return JSON.stringify({
    enforcement_enabled: Boolean(rules.enforcement_enabled),
    website_mode: String(rules.website_mode || "blocklist"),
    blocked_domains: Array.isArray(rules.blocked_domains) ? rules.blocked_domains : [],
    allowed_domains: Array.isArray(rules.allowed_domains) ? rules.allowed_domains : [],
    block_youtube_shorts: Boolean(rules.block_youtube_shorts),
    block_youtube_aislop: Boolean(rules.block_youtube_aislop),
    aislist_exempt_channels: Array.isArray(rules.aislist_exempt_channels) ? rules.aislist_exempt_channels : [],
    aislist_version: rules.aislist_status ? String(rules.aislist_status.version || "") : "",
    url_rules: Array.isArray(rules.url_rules) ? rules.url_rules : [],
    examinator: rules.examinator
      ? {
          enabled: Boolean(rules.examinator.enabled),
          locked: Boolean(rules.examinator.locked),
          examinator_url: String(rules.examinator.examinator_url || ""),
          questions_earned: Number(rules.examinator.questions_earned) || 0,
          earned_minutes: Number(rules.examinator.earned_minutes) || 0,
          temp_unlock_until: String(rules.examinator.temp_unlock_until || "")
        }
      : null
  });
}

function persistStateSafely(snapshot) {
  try {
    if (typeof chrome !== "undefined" && chrome.storage && chrome.storage.local) {
      chrome.storage.local.set({ lastTracked: snapshot }, () => {
        void chrome.runtime?.lastError;
      });
    }
  } catch {
    // Ignore storage errors outside extension context.
  }
}

function persistRulesSafely(rules) {
  try {
    if (typeof chrome !== "undefined" && chrome.storage && chrome.storage.local) {
      chrome.storage.local.set({ cachedRules: rules }, () => {
        void chrome.runtime?.lastError;
      });
    }
  } catch {
    // Ignore storage errors outside extension context.
  }
}

function hydrateRulesFromStorage() {
  if (rulesHydrated) {
    return Promise.resolve(cachedRules);
  }
  rulesHydrated = true;
  return new Promise((resolve) => {
    try {
      if (typeof chrome === "undefined" || !chrome.storage || !chrome.storage.local) {
        resolve(cachedRules);
        return;
      }
      chrome.storage.local.get(["cachedRules"], (result) => {
        if (!chrome.runtime?.lastError && result && result.cachedRules && !cachedRules) {
          cachedRules = result.cachedRules;
          cachedRulesSignature = rulesSignature(cachedRules);
        }
        resolve(cachedRules);
      });
    } catch {
      resolve(cachedRules);
    }
  });
}

function persistAislistSafely(data) {
  try {
    if (typeof chrome !== "undefined" && chrome.storage && chrome.storage.local) {
      chrome.storage.local.set({ aislistData: data }, () => {
        void chrome.runtime?.lastError;
      });
    }
  } catch {
    // Ignore storage errors outside extension context.
  }
}

function hydrateAislistFromStorage() {
  if (aislistHydrated) {
    return Promise.resolve(cachedAislist);
  }
  aislistHydrated = true;
  return new Promise((resolve) => {
    try {
      if (typeof chrome === "undefined" || !chrome.storage || !chrome.storage.local) {
        resolve(cachedAislist);
        return;
      }
      chrome.storage.local.get(["aislistData"], (result) => {
        if (!chrome.runtime?.lastError && result && result.aislistData && !cachedAislist) {
          cachedAislist = result.aislistData;
        }
        resolve(cachedAislist);
      });
    } catch {
      resolve(cachedAislist);
    }
  });
}

async function broadcastAislistToTabs(data) {
  if (typeof chrome === "undefined" || !chrome.tabs) {
    return;
  }
  try {
    const tabs = await chrome.tabs.query({});
    for (const tab of tabs) {
      if (!tab || typeof tab.id !== "number" || !tab.url) {
        continue;
      }
      if (!tab.url.startsWith("http://") && !tab.url.startsWith("https://")) {
        continue;
      }
      try {
        chrome.tabs.sendMessage(tab.id, { type: "AISLIST_UPDATED", aislist: data }, () => {
          void chrome.runtime?.lastError;
        });
      } catch {
        // Ignore tabs without active content scripts.
      }
    }
  } catch {
    // Ignore tab broadcast errors.
  }
}

async function syncAiSListIfNeeded(rules) {
  if (!rules || rules.block_youtube_aislop !== true) {
    return cachedAislist;
  }
  await hydrateAislistFromStorage();
  const targetVersion = String(rules.aislist_status?.version || "");
  if (
    cachedAislist &&
    typeof cachedAislist.entries_text === "string" &&
    cachedAislist.entries_text.length > 0 &&
    (!targetVersion || cachedAislist.version === targetVersion)
  ) {
    return cachedAislist;
  }
  if (aislistFetchInFlight) {
    return aislistFetchInFlight;
  }

  aislistFetchInFlight = (async () => {
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), AISLIST_TIMEOUT_MS);
    try {
      const headers = {};
      if (cachedAislist && cachedAislist.version && cachedAislist.entries_text) {
        headers["If-None-Match"] = `"${cachedAislist.version}"`;
      }
      const response = await fetch(AISLIST_ENDPOINT, {
        method: "GET",
        cache: "no-store",
        headers,
        signal: controller.signal
      });
      if (response.status === 304) {
        return cachedAislist;
      }
      if (!response.ok) {
        return cachedAislist;
      }
      const payload = await response.json();
      if (payload && typeof payload.entries_text === "string" && payload.entries_text.length > 0) {
        cachedAislist = {
          version: String(payload.version || ""),
          channel_count: Number(payload.channel_count) || 0,
          source: String(payload.source || ""),
          entries_text: payload.entries_text
        };
        persistAislistSafely(cachedAislist);
        await broadcastAislistToTabs(cachedAislist);
      }
      return cachedAislist;
    } catch {
      return cachedAislist;
    } finally {
      clearTimeout(timer);
      aislistFetchInFlight = null;
    }
  })();

  return aislistFetchInFlight;
}

function buildBlockedPageUrl(evalResult) {
  const base = chrome.runtime.getURL("blocked.html");
  const params = new URLSearchParams();
  if (evalResult.domain) {
    params.set("domain", evalResult.domain);
  }
  if (evalResult.reason) {
    params.set("reason", evalResult.reason);
  }
  if (evalResult.rule) {
    params.set("rule", evalResult.rule);
  }
  if (evalResult.ruleId) {
    params.set("rule_id", evalResult.ruleId);
  }
  if (evalResult.home) {
    params.set("home", evalResult.home);
  }
  if (evalResult.returnUrl) {
    params.set("return", evalResult.returnUrl);
  }
  return `${base}?${params.toString()}`;
}

async function enforceUrlOnTab(tabId, rawUrl) {
  if (typeof chrome === "undefined" || !chrome.tabs || !chrome.runtime) {
    return false;
  }
  if (typeof tabId !== "number" || tabId < 0 || !rawUrl) {
    return false;
  }
  await hydrateRulesFromStorage();
  if (!cachedRules) {
    return false;
  }
  const result = evaluateUrlAgainstRules(rawUrl, cachedRules);
  if (!result.blocked) {
    return false;
  }
  const blockedUrl = buildBlockedPageUrl(result);
  if (rawUrl.startsWith(chrome.runtime.getURL("blocked.html"))) {
    return false;
  }
  try {
    await chrome.tabs.update(tabId, { url: blockedUrl });
    return true;
  } catch {
    return false;
  }
}

async function enforceAllOpenTabs() {
  if (typeof chrome === "undefined" || !chrome.tabs || !cachedRules) {
    return;
  }
  try {
    const tabs = await chrome.tabs.query({});
    for (const tab of tabs) {
      if (tab && typeof tab.id === "number" && tab.url) {
        await enforceUrlOnTab(tab.id, tab.url);
      }
    }
  } catch {
    // Ignore tab query errors.
  }
}

async function broadcastRulesToTabs(rules) {
  if (typeof chrome === "undefined" || !chrome.tabs) {
    return;
  }
  try {
    const tabs = await chrome.tabs.query({});
    for (const tab of tabs) {
      if (!tab || typeof tab.id !== "number" || !tab.url) {
        continue;
      }
      if (!tab.url.startsWith("http://") && !tab.url.startsWith("https://")) {
        continue;
      }
      try {
        chrome.tabs.sendMessage(tab.id, { type: "RULES_UPDATED", rules }, () => {
          void chrome.runtime?.lastError;
        });
      } catch {
        // Ignore tabs without active content scripts.
      }
    }
  } catch {
    // Ignore tab broadcast errors.
  }
}

async function fetchRules(force = false) {
  await hydrateRulesFromStorage();
  const now = Date.now();
  if (!force && now - lastRulesFetchAt < RULES_MIN_REFRESH_GAP_MS) {
    return { rules: cachedRules, connected: rulesConnected };
  }
  if (rulesFetchInFlight) {
    return rulesFetchInFlight;
  }

  lastRulesFetchAt = now;
  rulesFetchInFlight = (async () => {
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);
    try {
      const response = await fetch(RULES_ENDPOINT, {
        method: "GET",
        cache: "no-store",
        signal: controller.signal
      });
      if (!response.ok) {
        rulesConnected = false;
        return { rules: cachedRules, connected: false };
      }
      const nextRules = await response.json();
      rulesConnected = true;
      const nextSig = rulesSignature(nextRules);
      const changed = nextSig !== cachedRulesSignature;
      cachedRules = nextRules;
      cachedRulesSignature = nextSig;
      persistRulesSafely(nextRules);

      if (changed) {
        await broadcastRulesToTabs(nextRules);
        await enforceAllOpenTabs();
      }
      if (nextRules && nextRules.block_youtube_aislop === true) {
        void syncAiSListIfNeeded(nextRules);
      }
      return { rules: cachedRules, connected: true };
    } catch {
      rulesConnected = false;
      return { rules: cachedRules, connected: false };
    } finally {
      clearTimeout(timer);
      rulesFetchInFlight = null;
    }
  })();

  return rulesFetchInFlight;
}

async function getActiveWindowAndTab() {
  try {
    const win = await chrome.windows.getLastFocused({
      populate: true,
      windowTypes: ["normal"]
    });
    if (win && Array.isArray(win.tabs)) {
      const activeTab = win.tabs.find((t) => t && t.active) || null;
      if (activeTab) {
        return { win, tab: activeTab };
      }
    }
    if (win && typeof win.id === "number") {
      const tabs = await chrome.tabs.query({ active: true, windowId: win.id });
      if (tabs && tabs.length > 0) {
        return { win, tab: tabs[0] };
      }
    }
  } catch {
    // Fallback below if no normal window is focused or available.
  }

  try {
    const tabs = await chrome.tabs.query({ active: true, lastFocusedWindow: true });
    if (tabs && tabs.length > 0) {
      let win = null;
      try {
        if (typeof tabs[0].windowId === "number") {
          win = await chrome.windows.get(tabs[0].windowId);
        }
      } catch {
        win = null;
      }
      return { win, tab: tabs[0] };
    }
  } catch {
    // Ignore query failures.
  }

  return { win: null, tab: null };
}

async function sendHeartbeat(reason = "event", force = false) {
  const { win, tab } = await getActiveWindowAndTab();
  if (!tab) {
    return lastState;
  }

  if (typeof tab.id === "number" && tab.url) {
    const redirected = await enforceUrlOnTab(tab.id, tab.url);
    if (redirected) {
      return lastState;
    }
  }

  const domain = extractDomain(tab.url);
  if (!domain) {
    lastState.domain = "";
    lastState.title = "";
    lastState.focused = Boolean(win && win.focused);
    lastState.lastAttemptAt = Date.now();
    persistStateSafely({ ...lastState });
    return lastState;
  }

  const browser = detectBrowser();
  const title = typeof tab.title === "string" ? tab.title : "";
  const focused = Boolean(win && win.focused);
  const now = Date.now();

  const unchanged =
    domain === lastState.domain &&
    title === lastState.title &&
    focused === lastState.focused;

  if (!force && reason !== "alarm" && unchanged && now - lastState.lastAttemptAt < MIN_DUPLICATE_INTERVAL_MS) {
    return lastState;
  }

  lastState.domain = domain;
  lastState.title = title;
  lastState.browser = browser;
  lastState.focused = focused;
  lastState.lastAttemptAt = now;

  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), REQUEST_TIMEOUT_MS);

  try {
    const response = await fetch(HEARTBEAT_ENDPOINT, {
      method: "POST",
      headers: {
        "Content-Type": "application/json"
      },
      body: JSON.stringify({
        domain,
        title,
        browser,
        focused,
        extension_version:
          typeof chrome !== "undefined" && chrome.runtime && chrome.runtime.getManifest
            ? String(chrome.runtime.getManifest().version || "")
            : ""
      }),
      signal: controller.signal
    });

    if (response.ok) {
      lastState.connected = true;
      lastState.sentAt = Date.now();
    } else {
      lastState.connected = false;
    }
  } catch {
    // Desktop tracker may not be running; fail silently.
    lastState.connected = false;
  } finally {
    clearTimeout(timer);
    persistStateSafely({ ...lastState });
  }

  return lastState;
}

function scheduleHeartbeat(reason = "event", force = false) {
  if (inFlightPromise) {
    pendingReason = { reason, force: Boolean(pendingReason?.force || force) };
    return inFlightPromise;
  }

  inFlightPromise = sendHeartbeat(reason, force).finally(() => {
    inFlightPromise = null;
    if (pendingReason) {
      const next = pendingReason;
      pendingReason = null;
      void scheduleHeartbeat(next.reason, next.force);
    }
  });

  return inFlightPromise;
}

function ensureAlarm() {
  try {
    chrome.alarms.get(HEARTBEAT_ALARM, (existing) => {
      if (chrome.runtime?.lastError) {
        return;
      }
      if (!existing || existing.periodInMinutes !== HEARTBEAT_PERIOD_MINUTES) {
        chrome.alarms.create(HEARTBEAT_ALARM, {
          delayInMinutes: HEARTBEAT_PERIOD_MINUTES,
          periodInMinutes: HEARTBEAT_PERIOD_MINUTES
        });
      }
    });
  } catch {
    // Ignore alarm registration failures in non-extension contexts.
  }
}

if (typeof chrome !== "undefined" && chrome.runtime && chrome.runtime.id) {
  void hydrateRulesFromStorage().then(() => fetchRules(true));

  setInterval(() => {
    void fetchRules(false);
  }, RULES_POLL_INTERVAL_MS);

  chrome.runtime.onInstalled.addListener(() => {
    ensureAlarm();
    void fetchRules(true);
    void scheduleHeartbeat("installed", true);
  });

  chrome.runtime.onStartup.addListener(() => {
    ensureAlarm();
    void fetchRules(true);
    void scheduleHeartbeat("startup", true);
  });

  chrome.runtime.onMessage.addListener((message, sender, sendResponse) => {
    if (!message || typeof message !== "object") {
      return false;
    }
    if (message.type === "GET_LAST_TRACKED") {
      sendResponse({ ...lastState });
      return false;
    }
    if (message.type === "SEND_HEARTBEAT") {
      Promise.all([scheduleHeartbeat("popup", true), fetchRules(true)])
        .then(([state]) => sendResponse({ ...state }))
        .catch(() => sendResponse({ ...lastState }));
      return true;
    }
    if (message.type === "GET_RULES") {
      fetchRules(Boolean(message.force))
        .then((res) => sendResponse({ rules: res.rules, connected: res.connected }))
        .catch(() => sendResponse({ rules: cachedRules, connected: rulesConnected }));
      return true;
    }
    if (message.type === "GET_AISLIST") {
      (async () => {
        await hydrateRulesFromStorage();
        await hydrateAislistFromStorage();
        if (cachedRules && cachedRules.block_youtube_aislop === true) {
          await syncAiSListIfNeeded(cachedRules);
        }
        sendResponse({ aislist: cachedAislist });
      })().catch(() => {
        sendResponse({ aislist: cachedAislist });
      });
      return true;
    }
    if (message.type === "CHECK_CURRENT_URL") {
      (async () => {
        await hydrateRulesFromStorage();
        if (!cachedRules) {
          await fetchRules(true);
        }
        const targetUrl = message.url || sender?.tab?.url || "";
        const evalResult = evaluateUrlAgainstRules(targetUrl, cachedRules);
        if (evalResult.blocked && sender?.tab && typeof sender.tab.id === "number") {
          await enforceUrlOnTab(sender.tab.id, targetUrl);
        }
        sendResponse({ ...evalResult, rules: cachedRules });
      })().catch(() => {
        sendResponse({ blocked: false, rules: cachedRules });
      });
      return true;
    }
    return false;
  });
}

if (typeof chrome !== "undefined" && chrome.webNavigation && chrome.runtime && chrome.runtime.id) {
  chrome.webNavigation.onCommitted.addListener((details) => {
    if (!details || details.frameId !== 0) {
      return;
    }
    void enforceUrlOnTab(details.tabId, details.url);
    void fetchRules(false);
  });

  chrome.webNavigation.onHistoryStateUpdated.addListener((details) => {
    if (!details || details.frameId !== 0) {
      return;
    }
    void enforceUrlOnTab(details.tabId, details.url);
    void fetchRules(false);
  });
}

if (typeof chrome !== "undefined" && chrome.tabs && chrome.runtime && chrome.runtime.id) {
  chrome.tabs.onActivated.addListener((activeInfo) => {
    ensureAlarm();
    void fetchRules(false);
    if (activeInfo && typeof activeInfo.tabId === "number") {
      chrome.tabs.get(activeInfo.tabId, (tab) => {
        if (!chrome.runtime?.lastError && tab && tab.url) {
          void enforceUrlOnTab(tab.id, tab.url);
        }
      });
    }
    void scheduleHeartbeat("tab-activated", true);
  });

  chrome.tabs.onUpdated.addListener((tabId, changeInfo, tab) => {
    const candidateUrl = changeInfo.url || (tab && tab.url) || "";
    if (candidateUrl && (changeInfo.url || changeInfo.status === "loading")) {
      void enforceUrlOnTab(tabId, candidateUrl);
    }
    if (!tab || !tab.active) {
      return;
    }
    if (changeInfo.url || changeInfo.title || changeInfo.status === "complete") {
      void scheduleHeartbeat("tab-updated", false);
    }
  });
}

if (typeof chrome !== "undefined" && chrome.windows && chrome.runtime && chrome.runtime.id) {
  chrome.windows.onFocusChanged.addListener(() => {
    ensureAlarm();
    void fetchRules(false);
    void scheduleHeartbeat("window-focus", true);
  });
}

if (typeof chrome !== "undefined" && chrome.alarms && chrome.runtime && chrome.runtime.id) {
  ensureAlarm();
  chrome.alarms.onAlarm.addListener((alarm) => {
    if (alarm && alarm.name === HEARTBEAT_ALARM) {
      void fetchRules(true);
      void scheduleHeartbeat("alarm", true);
    }
  });
}

if (typeof module !== "undefined" && module.exports) {
  module.exports = {
    extractDomain,
    evaluateUrlAgainstRules
  };
}
