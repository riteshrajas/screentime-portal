const PORTAL_URL = "http://localhost:8787";

const headingEl = document.getElementById("blocked-heading");
const reasonEl = document.getElementById("blocked-reason");
const domainEl = document.getElementById("blocked-domain");
const ruleEl = document.getElementById("blocked-rule");
const homeBtn = document.getElementById("home-btn");
const backBtn = document.getElementById("back-btn");
const portalBtn = document.getElementById("portal-btn");

function sanitizeSafeHttpUrl(rawUrl) {
  if (!rawUrl || typeof rawUrl !== "string") {
    return "";
  }
  try {
    const parsed = new URL(rawUrl);
    if (parsed.protocol === "https:" || parsed.protocol === "http:") {
      return parsed.toString();
    }
  } catch {
    return "";
  }
  return "";
}

function initBlockedNotice() {
  const params = new URLSearchParams(window.location.search);
  const domain = (params.get("domain") || "").trim();
  const reason = (params.get("reason") || "").trim();
  const rule = (params.get("rule") || "").trim();
  const homeUrl = sanitizeSafeHttpUrl(params.get("home") || "");

  if (rule.toLowerCase().includes("shorts")) {
    headingEl.textContent = "YouTube Shorts is restricted";
  } else if (rule.toLowerCase().includes("reels")) {
    headingEl.textContent = "Instagram Reels is restricted";
  } else if (rule.toLowerCase().includes("examinator")) {
    headingEl.textContent = "Screen time is locked";
  } else if (domain) {
    headingEl.textContent = `${domain} is restricted`;
  } else {
    headingEl.textContent = "This page is restricted";
  }

  domainEl.textContent = domain || "Restricted site";
  ruleEl.textContent = rule || "Website rule";
  reasonEl.textContent =
    reason || "Access to this page is blocked by your current ScreenTime Portal rules.";

  if (homeUrl) {
    let isYoutubeHome = false;
    let isInstagramHome = false;
    try {
      const host = new URL(homeUrl).hostname.toLowerCase();
      isYoutubeHome = host === "youtube.com" || host.endsWith(".youtube.com");
      isInstagramHome = host === "instagram.com" || host.endsWith(".instagram.com");
    } catch {
      isYoutubeHome = false;
    }

    if (isYoutubeHome) {
      homeBtn.textContent = "Back to YouTube";
      homeBtn.hidden = false;
    } else if (isInstagramHome) {
      homeBtn.textContent = "Back to Instagram";
      homeBtn.hidden = false;
    } else if (rule.toLowerCase().includes("examinator")) {
      homeBtn.textContent = "Open Examinator";
      homeBtn.hidden = false;
    }

    if (!homeBtn.hidden) {
      homeBtn.addEventListener("click", () => {
        window.location.assign(homeUrl);
      });
    }
  }

  backBtn.addEventListener("click", () => {
    if (window.history.length > 1) {
      window.history.back();
    } else if (homeUrl && !homeBtn.hidden) {
      window.location.assign(homeUrl);
    } else {
      window.close();
    }
  });

  portalBtn.addEventListener("click", () => {
    if (typeof chrome !== "undefined" && chrome.tabs && chrome.tabs.create) {
      chrome.tabs.create({ url: PORTAL_URL });
    } else {
      window.open(PORTAL_URL, "_blank", "noopener");
    }
  });
}

initBlockedNotice();
