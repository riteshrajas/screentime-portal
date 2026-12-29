const PORTAL_URL = "http://localhost:8787";
const PIN_UNLOCK_ENDPOINT = "http://127.0.0.1:8787/api/examinator/pin-unlock";

const headingEl = document.getElementById("blocked-heading");
const reasonEl = document.getElementById("blocked-reason");
const domainEl = document.getElementById("blocked-domain");
const ruleEl = document.getElementById("blocked-rule");
const pinUnlockBox = document.getElementById("pin-unlock-box");
const pinUnlockForm = document.getElementById("pin-unlock-form");
const pinInput = document.getElementById("pin-input");
const pinSubmitBtn = document.getElementById("pin-submit-btn");
const pinFeedback = document.getElementById("pin-feedback");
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
  const ruleId = (params.get("rule_id") || "").trim();
  const homeUrl = sanitizeSafeHttpUrl(params.get("home") || "");
  const returnUrl = sanitizeSafeHttpUrl(params.get("return") || "");

  if (pinUnlockBox && pinUnlockForm && pinInput && pinSubmitBtn && pinFeedback) {
    const isExaminatorLock = ruleId === "examinator-lock" || rule.toLowerCase().includes("examinator");
    pinUnlockBox.hidden = !isExaminatorLock;
    if (isExaminatorLock) {
      pinUnlockForm.addEventListener("submit", async (event) => {
        event.preventDefault();
        const pin = String(pinInput.value || "").trim();
        if (!pin) {
          pinFeedback.className = "pin-feedback";
          pinFeedback.textContent = "Enter the parent PIN first.";
          return;
        }
        pinSubmitBtn.disabled = true;
        pinFeedback.className = "pin-feedback";
        pinFeedback.textContent = "Checking PIN...";
        try {
          const resp = await fetch(PIN_UNLOCK_ENDPOINT, {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ pin, minutes: 30 })
          });
          const data = await resp.json().catch(() => ({}));
          if (!resp.ok) {
            pinFeedback.className = "pin-feedback";
            pinFeedback.textContent = data.error || "PIN rejected.";
            pinSubmitBtn.disabled = false;
            return;
          }
          pinFeedback.className = "pin-feedback is-ok";
          pinFeedback.textContent = "Unlocked for 30 minutes. Redirecting...";
          if (typeof chrome !== "undefined" && chrome.runtime && chrome.runtime.sendMessage) {
            await new Promise((resolve) => {
              chrome.runtime.sendMessage({ type: "GET_RULES", force: true }, () => {
                void chrome.runtime?.lastError;
                resolve();
              });
            });
          }
          const dest = returnUrl || homeUrl || PORTAL_URL;
          window.location.assign(dest);
        } catch {
          pinFeedback.className = "pin-feedback";
          pinFeedback.textContent = "Could not reach ScreenTime Portal on 127.0.0.1:8787.";
          pinSubmitBtn.disabled = false;
        }
      });
    }
  }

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
