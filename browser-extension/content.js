(() => {
  const SHORTS_STYLE_ID = "screentime-hide-shorts";
  const REELS_STYLE_ID = "screentime-hide-reels";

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
      }
    });
  }

  if (typeof chrome !== "undefined" && chrome.storage && chrome.storage.onChanged) {
    chrome.storage.onChanged.addListener((changes, areaName) => {
      if (areaName === "local" && changes && changes.cachedRules) {
        applyRules(changes.cachedRules.newValue || null);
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
  window.addEventListener("popstate", handleRouteChange);
  document.addEventListener("DOMContentLoaded", () => {
    if (currentRules) {
      applyRules(currentRules);
    }
  });
})();
