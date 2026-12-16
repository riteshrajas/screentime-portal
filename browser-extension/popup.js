const API_BASE = "http://127.0.0.1:8787";
const PORTAL_URL = "http://localhost:8787";
const FETCH_TIMEOUT_MS = 2200;

const statusBadgeEl = document.getElementById("status-badge");
const trackedDomainEl = document.getElementById("tracked-domain");
const currentAppEl = document.getElementById("current-app");
const wifiStatusEl = document.getElementById("wifi-status");
const lastHeartbeatEl = document.getElementById("last-heartbeat");
const shortsStatusEl = document.getElementById("shorts-status");
const aislopStatusEl = document.getElementById("aislop-status");
const websiteRulesSummaryEl = document.getElementById("website-rules-summary");
const appLimitsSummaryEl = document.getElementById("app-limits-summary");
const examinatorSummaryEl = document.getElementById("examinator-summary");
const statusNoteEl = document.getElementById("status-note");
const openPortalBtn = document.getElementById("open-portal-btn");
const refreshBtn = document.getElementById("refresh-btn");

async function fetchJson(url) {
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), FETCH_TIMEOUT_MS);
  try {
    const response = await fetch(url, {
      method: "GET",
      cache: "no-store",
      signal: controller.signal
    });
    let data = null;
    try {
      data = await response.json();
    } catch {
      data = null;
    }
    return { ok: response.ok, status: response.status, data };
  } catch {
    return { ok: false, status: 0, data: null };
  } finally {
    clearTimeout(timer);
  }
}

function sendRuntimeMessage(message) {
  return new Promise((resolve) => {
    try {
      if (typeof chrome === "undefined" || !chrome.runtime || !chrome.runtime.sendMessage) {
        resolve(null);
        return;
      }
      chrome.runtime.sendMessage(message, (response) => {
        if (chrome.runtime.lastError) {
          resolve(null);
          return;
        }
        resolve(response || null);
      });
    } catch {
      resolve(null);
    }
  });
}

function formatTimeAgo(timestampMs) {
  if (!timestampMs || typeof timestampMs !== "number") {
    return "Not sent yet";
  }
  const diffSec = Math.max(0, Math.round((Date.now() - timestampMs) / 1000));
  if (diffSec < 5) {
    return "Just now";
  }
  if (diffSec < 60) {
    return `${diffSec}s ago`;
  }
  const diffMin = Math.round(diffSec / 60);
  return `${diffMin}m ago`;
}

function setBadge(kind, label) {
  statusBadgeEl.className = `badge badge-${kind}`;
  statusBadgeEl.textContent = label;
}

function isShortsRestricted(rules) {
  if (!rules || typeof rules !== "object") {
    return false;
  }
  if (rules.block_youtube_shorts === true) {
    return true;
  }
  if (rules.block_youtube_shorts === false) {
    return false;
  }
  return (
    Array.isArray(rules.url_rules) &&
    rules.url_rules.some((r) => r && r.id === "youtube-shorts" && r.blocked === true)
  );
}

function renderRestrictionsSummary(rules) {
  if (!rules || typeof rules !== "object") {
    shortsStatusEl.className = "pill pill-neutral";
    shortsStatusEl.textContent = "Unavailable";
    if (aislopStatusEl) {
      aislopStatusEl.className = "pill pill-neutral";
      aislopStatusEl.textContent = "Unavailable";
    }
    websiteRulesSummaryEl.textContent = "--";
    appLimitsSummaryEl.textContent = "--";
    if (examinatorSummaryEl) {
      examinatorSummaryEl.className = "pill pill-neutral";
      examinatorSummaryEl.textContent = "Unavailable";
    }
    return;
  }

  const shortsRestricted = isShortsRestricted(rules);
  if (shortsRestricted) {
    shortsStatusEl.className = "pill pill-restricted";
    shortsStatusEl.textContent = "Restricted";
  } else {
    shortsStatusEl.className = "pill pill-allowed";
    shortsStatusEl.textContent = "Allowed";
  }

  if (aislopStatusEl) {
    if (rules.block_youtube_aislop === true) {
      aislopStatusEl.className = "pill pill-restricted";
      aislopStatusEl.textContent = "Hidden";
    } else {
      aislopStatusEl.className = "pill pill-allowed";
      aislopStatusEl.textContent = "Allowed";
    }
  }

  const mode = String(rules.website_mode || "blocklist").toLowerCase();
  const blockedCount = Array.isArray(rules.blocked_domains) ? rules.blocked_domains.length : 0;
  const allowedCount = Array.isArray(rules.allowed_domains) ? rules.allowed_domains.length : 0;
  const customBlockedUrls = Array.isArray(rules.url_rules)
    ? rules.url_rules.filter((r) => r && r.blocked === true && r.id !== "youtube-shorts").length
    : 0;

  if (mode === "allowlist") {
    websiteRulesSummaryEl.textContent = `Allowlist (${allowedCount} allowed)`;
  } else if (blockedCount > 0 || customBlockedUrls > 0) {
    const parts = [];
    if (blockedCount > 0) {
      parts.push(`${blockedCount} blocked ${blockedCount === 1 ? "site" : "sites"}`);
    }
    if (customBlockedUrls > 0) {
      parts.push(`${customBlockedUrls} path ${customBlockedUrls === 1 ? "rule" : "rules"}`);
    }
    websiteRulesSummaryEl.textContent = parts.join(" · ");
  } else {
    websiteRulesSummaryEl.textContent = "No blocked sites";
  }

  const limits = Array.isArray(rules.app_limits) ? rules.app_limits : [];
  const enabledLimits = limits.filter((l) => l && l.enabled);
  const exceededCount = enabledLimits.filter((l) => l.exceeded).length;
  if (enabledLimits.length === 0) {
    appLimitsSummaryEl.textContent = "None active";
  } else if (rules.enforcement_enabled === false) {
    appLimitsSummaryEl.textContent = `${enabledLimits.length} paused`;
  } else if (exceededCount > 0) {
    appLimitsSummaryEl.textContent = `${enabledLimits.length} active (${exceededCount} reached)`;
  } else {
    appLimitsSummaryEl.textContent = `${enabledLimits.length} enforced`;
  }

  if (examinatorSummaryEl) {
    const ex = rules.examinator;
    if (!ex || !ex.enabled) {
      examinatorSummaryEl.className = "pill pill-neutral";
      examinatorSummaryEl.textContent = "Off";
    } else if (ex.unlocked_today) {
      examinatorSummaryEl.className = "pill pill-allowed";
      examinatorSummaryEl.textContent = "Unlocked Today";
    } else if (ex.locked) {
      examinatorSummaryEl.className = "pill pill-restricted";
      examinatorSummaryEl.textContent = `Locked (${ex.questions_earned || 0}/${ex.max_questions_per_day || 5})`;
    } else {
      const remMins = Math.max(0, Math.ceil((Number(ex.remaining_seconds) || 0) / 60));
      examinatorSummaryEl.className = "pill pill-allowed";
      examinatorSummaryEl.textContent = `${remMins}m left (${ex.questions_earned || 0}/${ex.max_questions_per_day || 5})`;
    }
  }
}

async function refreshPopup(triggerPing = false) {
  refreshBtn.disabled = true;

  const [extensionState, rulesMsg, healthRes, directRulesRes] = await Promise.all([
    sendRuntimeMessage({
      type: triggerPing ? "SEND_HEARTBEAT" : "GET_LAST_TRACKED"
    }),
    sendRuntimeMessage({ type: "GET_RULES", force: triggerPing }),
    fetchJson(`${API_BASE}/api/health`),
    fetchJson(`${API_BASE}/api/rules`)
  ]);

  const activeRules =
    (directRulesRes.ok && directRulesRes.data) ||
    (rulesMsg && rulesMsg.rules) ||
    null;
  renderRestrictionsSummary(activeRules);

  if (!healthRes.ok || !healthRes.data || healthRes.data.ok !== true) {
    setBadge("offline", "Offline");
    trackedDomainEl.textContent = extensionState?.domain || "None";
    currentAppEl.textContent = "Tracker not running";
    wifiStatusEl.textContent = "--";
    lastHeartbeatEl.textContent = formatTimeAgo(extensionState?.sentAt);
    statusNoteEl.textContent =
      "Start ScreenTime Portal on this Windows PC to record activity and update rules.";
    refreshBtn.disabled = false;
    return;
  }

  const statusRes = await fetchJson(`${API_BASE}/api/status`);

  if (statusRes.status === 401) {
    setBadge("pin", "PIN Locked");
    trackedDomainEl.textContent = extensionState?.domain || "Active";
    currentAppEl.textContent = "PIN protected";
    wifiStatusEl.textContent = "Open portal to unlock";
    lastHeartbeatEl.textContent = formatTimeAgo(extensionState?.sentAt);
    statusNoteEl.textContent =
      "Tracker is running and enforcing your rules. Unlock the portal with your PIN to view stats.";
    refreshBtn.disabled = false;
    return;
  }

  if (statusRes.ok && statusRes.data) {
    const s = statusRes.data;
    setBadge("connected", s.demo_mode ? "Demo Active" : "Connected");

    const activeDomain = s.current_domain || extensionState?.domain || "None";
    trackedDomainEl.textContent = activeDomain;

    if (s.is_idle) {
      currentAppEl.textContent = "Idle";
    } else {
      currentAppEl.textContent = s.current_app || "Desktop";
    }

    if (s.on_wifi) {
      wifiStatusEl.textContent = s.wifi_ssid ? `Wi-Fi (${s.wifi_ssid})` : "Connected to Wi-Fi";
    } else {
      wifiStatusEl.textContent = "Not on Wi-Fi";
    }

    lastHeartbeatEl.textContent = s.extension_active
      ? "Active"
      : formatTimeAgo(extensionState?.sentAt);

    statusNoteEl.textContent =
      "Sends only the active website domain (never full URLs or keystrokes) to the local tracker.";
  } else {
    setBadge("connected", "Connected");
    trackedDomainEl.textContent = extensionState?.domain || "None";
    currentAppEl.textContent = "--";
    wifiStatusEl.textContent = "--";
    lastHeartbeatEl.textContent = formatTimeAgo(extensionState?.sentAt);
  }

  refreshBtn.disabled = false;
}

openPortalBtn.addEventListener("click", () => {
  if (typeof chrome !== "undefined" && chrome.tabs && chrome.tabs.create) {
    chrome.tabs.create({ url: PORTAL_URL });
  } else {
    window.open(PORTAL_URL, "_blank", "noopener");
  }
});

refreshBtn.addEventListener("click", () => {
  void refreshPopup(true);
});

void refreshPopup(true);
