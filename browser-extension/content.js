(() => {
  const SHORTS_STYLE_ID = "screentime-hide-shorts";
  const REELS_STYLE_ID = "screentime-hide-reels";
  const AISLOP_STYLE_ID = "screentime-hide-aislop";
  const AISLOP_ATTR = "data-screentime-aislop";

  const AISLOP_CSS = `
[data-screentime-aislop="1"] {
  display: none !important;
}
`;

  const YT_CARD_SELECTOR = [
    "ytd-rich-item-renderer",
    "ytd-video-renderer",
    "ytd-grid-video-renderer",
    "ytd-compact-video-renderer",
    "ytd-playlist-renderer",
    "ytd-compact-playlist-renderer",
    "ytd-reel-item-renderer",
    "ytd-channel-renderer",
    "yt-lockup-view-model",
    "ytm-rich-item-renderer",
    "ytm-video-with-context-renderer",
    "ytm-compact-video-renderer",
    "ytm-channel-renderer"
  ].join(", ");

  const SHORTS_CSS = `
ytd-reel-shelf-renderer,
ytd-rich-shelf-renderer[is-shorts],
ytm-reel-shelf-renderer,
a[title="Shorts"],
ytd-mini-guide-entry-renderer[aria-label="Shorts"],
ytd-guide-entry-renderer:has(a[title="Shorts"]),
yt-tab-shape[tab-title="Shorts"],
grid-shelf-view-model:has(a[href^="/shorts/"]),
ytd-rich-item-renderer:has(a[href^="/shorts/"]),
ytd-video-renderer:has(a[href^="/shorts/"]),
ytm-pivot-bar-item-renderer:has(.pivot-shorts) {
  display: none !important;
}
`;

  const REELS_CSS = `
a[href="/reels/"],
a[href^="/reels/"],
a[href="/reels"] {
  display: none !important;
}
`;

  let currentRules = null;
  let aislistVersion = "";
  let aislistSet = null;
  let exemptSet = new Set();
  let scanScheduled = false;
  let domObserver = null;

  function normalizeDomain(raw) {
    if (!raw || typeof raw !== "string") {
      return "";
    }
    return raw.trim().toLowerCase().replace(/^www\./, "").replace(/\.+$/, "");
  }

  function normalizePathPrefix(prefix) {
    if (!prefix || typeof prefix !== "string") {
      return "/";
    }
    let p = prefix.trim().toLowerCase();
    if (!p.startsWith("/")) {
      p = `/${p}`;
    }
    if (p.length > 1) {
      p = p.replace(/\/+$/, "");
    }
    return p || "/";
  }

  function isYoutubeHost() {
    const host = normalizeDomain(window.location.hostname);
    return host === "youtube.com" || host.endsWith(".youtube.com");
  }

  function isInstagramHost() {
    const host = normalizeDomain(window.location.hostname);
    return host === "instagram.com" || host.endsWith(".instagram.com");
  }

  function isYoutubeShortsRestricted(rules) {
    if (!rules || typeof rules !== "object") {
      return false;
    }
    if (rules.block_youtube_shorts === true) {
      return true;
    }
    if (rules.block_youtube_shorts === false) {
      return false;
    }
    if (!Array.isArray(rules.url_rules)) {
      return false;
    }
    return rules.url_rules.some(
      (rule) =>
        rule &&
        rule.blocked === true &&
        (rule.id === "youtube-shorts" ||
          (normalizeDomain(rule.domain) === "youtube.com" &&
            normalizePathPrefix(rule.path_prefix) === "/shorts"))
    );
  }

  function isYoutubeAISlopRestricted(rules) {
    return Boolean(rules && typeof rules === "object" && rules.block_youtube_aislop === true);
  }

  function normalizeChannelIdentifier(raw) {
    if (!raw || typeof raw !== "string") {
      return "";
    }
    let s = raw.trim();
    if (!s) {
      return "";
    }
    try {
      s = decodeURIComponent(s);
    } catch {
      // Keep raw string if URI decoding fails.
    }
    s = s.trim().toLowerCase().replace(/^\/+/, "");
    if (s.startsWith("channel/")) {
      s = s.slice("channel/".length);
    }
    if (s.startsWith("@")) {
      const seg = s.split("/")[0].split("?")[0].split("#")[0];
      return seg.length > 1 ? seg : "";
    }
    if (s.startsWith("uc")) {
      const seg = s.split("/")[0].split("?")[0].split("#")[0];
      return seg.length >= 10 ? seg : "";
    }
    return "";
  }

  function rebuildExemptSet(rules) {
    const next = new Set();
    const list = rules && Array.isArray(rules.aislist_exempt_channels) ? rules.aislist_exempt_channels : [];
    for (let i = 0; i < list.length; i++) {
      const norm = normalizeChannelIdentifier(String(list[i] || ""));
      if (norm) {
        next.add(norm);
      }
    }
    exemptSet = next;
  }

  function loadAislistData(aislistData) {
    if (!aislistData || typeof aislistData.entries_text !== "string" || !aislistData.entries_text) {
      return;
    }
    const ver = String(aislistData.version || "");
    if (aislistSet && ver && ver === aislistVersion) {
      return;
    }
    const next = new Set();
    const lines = aislistData.entries_text.split("\n");
    for (let i = 0; i < lines.length; i++) {
      const line = lines[i].trim().toLowerCase();
      if (line) {
        next.add(line);
      }
    }
    aislistSet = next;
    aislistVersion = ver;
    scheduleYoutubeCardScan();
  }

  function isChannelPagePath(pathname) {
    const p = String(pathname || "/").toLowerCase();
    return p.startsWith("/@") || p.startsWith("/channel/");
  }

  function extractCardChannelIds(cardEl) {
    const ids = [];
    const links = cardEl.querySelectorAll('a[href*="/@"], a[href*="/channel/UC"], a[href*="/channel/uc"]');
    for (let i = 0; i < links.length; i++) {
      const href = links[i].getAttribute("href") || "";
      if (!href) continue;
      let path = href;
      if (href.startsWith("http://") || href.startsWith("https://")) {
        try {
          path = new URL(href).pathname;
        } catch {
          continue;
        }
      }
      const norm = normalizeChannelIdentifier(path);
      if (norm) {
        ids.push(norm);
      }
    }
    return ids;
  }

  function clearHiddenAislopCards() {
    const hidden = document.querySelectorAll(`[${AISLOP_ATTR}="1"]`);
    for (let i = 0; i < hidden.length; i++) {
      hidden[i].removeAttribute(AISLOP_ATTR);
    }
  }

  function scanYoutubeCardsNow() {
    scanScheduled = false;
    if (!isYoutubeHost() || !isYoutubeAISlopRestricted(currentRules) || !aislistSet || aislistSet.size === 0) {
      clearHiddenAislopCards();
      return;
    }
    if (isChannelPagePath(window.location.pathname)) {
      clearHiddenAislopCards();
      return;
    }

    const cards = document.querySelectorAll(YT_CARD_SELECTOR);
    for (let i = 0; i < cards.length; i++) {
      const card = cards[i];
      if (card.parentElement && card.parentElement.closest(YT_CARD_SELECTOR)) {
        if (card.hasAttribute(AISLOP_ATTR)) {
          card.removeAttribute(AISLOP_ATTR);
        }
        continue;
      }
      const ids = extractCardChannelIds(card);
      let blocked = false;
      for (let j = 0; j < ids.length; j++) {
        const id = ids[j];
        if (aislistSet.has(id) && !exemptSet.has(id)) {
          blocked = true;
          break;
        }
      }
      if (blocked) {
        if (card.getAttribute(AISLOP_ATTR) !== "1") {
          card.setAttribute(AISLOP_ATTR, "1");
        }
      } else if (card.hasAttribute(AISLOP_ATTR)) {
        card.removeAttribute(AISLOP_ATTR);
      }
    }
  }

  function scheduleYoutubeCardScan() {
    if (scanScheduled || !isYoutubeHost()) {
      return;
    }
    scanScheduled = true;
    const raf = typeof requestAnimationFrame === "function" ? requestAnimationFrame : (fn) => setTimeout(fn, 16);
    raf(scanYoutubeCardsNow);
  }

  function ensureDomObserver() {
    if (domObserver || !isYoutubeHost() || typeof MutationObserver !== "function") {
      return;
    }
    const root = document.documentElement || document.body;
    if (!root) {
      return;
    }
    domObserver = new MutationObserver(() => {
      if (isYoutubeAISlopRestricted(currentRules)) {
        scheduleYoutubeCardScan();
      }
    });
    domObserver.observe(root, { childList: true, subtree: true });
  }

  function requestAislistIfNeeded(rules) {
    if (!isYoutubeHost() || !isYoutubeAISlopRestricted(rules)) {
      return;
    }
    const targetVer = String(rules?.aislist_status?.version || "");
    if (aislistSet && (!targetVer || aislistVersion === targetVer)) {
      scheduleYoutubeCardScan();
      return;
    }
    try {
      if (typeof chrome !== "undefined" && chrome.storage && chrome.storage.local) {
        chrome.storage.local.get(["aislistData"], (result) => {
          if (!chrome.runtime?.lastError && result && result.aislistData) {
            loadAislistData(result.aislistData);
          }
          if (!aislistSet || (targetVer && aislistVersion !== targetVer)) {
            requestFreshAislist();
          }
        });
        return;
      }
    } catch {
      // Fall back to runtime message below.
    }
    requestFreshAislist();
  }

  function requestFreshAislist() {
    try {
      if (typeof chrome !== "undefined" && chrome.runtime && chrome.runtime.sendMessage) {
        chrome.runtime.sendMessage({ type: "GET_AISLIST" }, (response) => {
          if (chrome.runtime?.lastError) {
            return;
          }
          if (response && response.aislist) {
            loadAislistData(response.aislist);
          }
        });
      }
    } catch {
      // Ignore runtime messaging failures.
    }
  }

  function isInstagramReelsRestricted(rules) {
    if (!rules || typeof rules !== "object" || !Array.isArray(rules.url_rules)) {
      return false;
    }
    return rules.url_rules.some(
      (rule) =>
        rule &&
        rule.blocked === true &&
        (rule.id === "instagram-reels" ||
          (normalizeDomain(rule.domain) === "instagram.com" &&
            normalizePathPrefix(rule.path_prefix) === "/reels"))
    );
  }

  function ensureStyle(styleId, cssText) {
    if (document.getElementById(styleId)) {
      return;
    }
    const target = document.head || document.documentElement;
    if (!target) {
      return;
    }
    const styleEl = document.createElement("style");
    styleEl.id = styleId;
    styleEl.textContent = cssText;
    target.appendChild(styleEl);
  }

  function removeStyle(styleId) {
    const existing = document.getElementById(styleId);
    if (existing && existing.parentNode) {
      existing.parentNode.removeChild(existing);
    }
  }

  function pausePlayingVideos() {
    try {
      const videos = document.querySelectorAll("video");
      videos.forEach((video) => {
        try {
          video.pause();
          video.muted = true;
        } catch {
          // Ignore individual media pause failures.
        }
      });
    } catch {
      // Ignore DOM query errors.
    }
  }

  function notifyBackgroundCheckUrl() {
    try {
      if (typeof chrome !== "undefined" && chrome.runtime && chrome.runtime.sendMessage) {
        chrome.runtime.sendMessage(
          { type: "CHECK_CURRENT_URL", url: window.location.href },
          () => {
            void chrome.runtime?.lastError;
          }
        );
      }
    } catch {
      // Ignore runtime messaging failures.
    }
  }

  function applyRules(rules) {
    currentRules = rules || null;
    const path = (window.location.pathname || "/").toLowerCase();

    if (isYoutubeHost()) {
      const restrictShorts = isYoutubeShortsRestricted(currentRules);
      if (restrictShorts) {
        ensureStyle(SHORTS_STYLE_ID, SHORTS_CSS);
        if (path === "/shorts" || path.startsWith("/shorts/")) {
          pausePlayingVideos();
          notifyBackgroundCheckUrl();
        }
      } else {
        removeStyle(SHORTS_STYLE_ID);
      }

      rebuildExemptSet(currentRules);
      if (isYoutubeAISlopRestricted(currentRules)) {
        ensureStyle(AISLOP_STYLE_ID, AISLOP_CSS);
        ensureDomObserver();
        requestAislistIfNeeded(currentRules);
        scheduleYoutubeCardScan();
      } else {
        removeStyle(AISLOP_STYLE_ID);
        clearHiddenAislopCards();
      }
    }

    if (isInstagramHost()) {
      const restrictReels = isInstagramReelsRestricted(currentRules);
      if (restrictReels) {
        ensureStyle(REELS_STYLE_ID, REELS_CSS);
        if (path === "/reels" || path.startsWith("/reels/")) {
          pausePlayingVideos();
          notifyBackgroundCheckUrl();
        }
      } else {
        removeStyle(REELS_STYLE_ID);
      }
    }
  }

  function requestFreshRules() {
    try {
      if (typeof chrome !== "undefined" && chrome.runtime && chrome.runtime.sendMessage) {
        chrome.runtime.sendMessage({ type: "GET_RULES" }, (response) => {
          if (chrome.runtime?.lastError) {
            return;
          }
          if (response && response.rules) {
            applyRules(response.rules);
          }
        });
      }
    } catch {
      // Ignore runtime failures.
    }
  }

  function readCachedRules() {
    try {
      if (typeof chrome !== "undefined" && chrome.storage && chrome.storage.local) {
        chrome.storage.local.get(["cachedRules"], (result) => {
          if (!chrome.runtime?.lastError && result && result.cachedRules) {
            applyRules(result.cachedRules);
          }
        });
      }
    } catch {
      // Ignore storage failures.
    }
  }

  readCachedRules();
  requestFreshRules();

  if (typeof chrome !== "undefined" && chrome.runtime && chrome.runtime.onMessage) {
    chrome.runtime.onMessage.addListener((message) => {
      if (message && message.type === "RULES_UPDATED") {
        applyRules(message.rules || null);
      } else if (message && message.type === "AISLIST_UPDATED") {
        loadAislistData(message.aislist || null);
      }
    });
  }

  if (typeof chrome !== "undefined" && chrome.storage && chrome.storage.onChanged) {
    chrome.storage.onChanged.addListener((changes, areaName) => {
      if (areaName === "local" && changes && changes.cachedRules) {
        applyRules(changes.cachedRules.newValue || null);
      }
      if (areaName === "local" && changes && changes.aislistData) {
        loadAislistData(changes.aislistData.newValue || null);
      }
    });
  }

  const handleRouteChange = () => {
    if (currentRules) {
      applyRules(currentRules);
    }
    notifyBackgroundCheckUrl();
  };

  window.addEventListener("yt-navigate-start", handleRouteChange);
  window.addEventListener("yt-navigate-finish", handleRouteChange);
  window.addEventListener("yt-page-data-updated", handleRouteChange);
  window.addEventListener("popstate", handleRouteChange);
  document.addEventListener("DOMContentLoaded", () => {
    if (currentRules) {
      applyRules(currentRules);
    }
  });
})();
