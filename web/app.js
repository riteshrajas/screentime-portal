(function () {
  'use strict';

  const SVG_NS = 'http://www.w3.org/2000/svg';
  const THEME_STORAGE_KEY = 'screentime-theme';
  const AUTO_REFRESH_MS = 5000;

  const state = {
    pinRequired: false,
    authenticated: true,
    pinOpen: false,
    dates: [],
    todayDate: '',
    selectedDate: '',
    wifiOnly: true,
    appCategory: 'All',
    status: null,
    summary: null,
    rules: null,
    settings: null,
    updateUrlDirty: false,
    examinatorDirty: false,
    datalistSignature: '',
    fallbackAllCount: 0,
    isFetching: false,
    loadSeq: 0,
    refreshTimer: null,
    selectedHour: null,
  };

  const els = {
    deviceBadge: document.getElementById('device-badge'),
    demoBadge: document.getElementById('demo-badge'),
    liveDot: document.getElementById('live-dot'),
    liveTickerText: document.getElementById('live-ticker-text'),

    btnPrevDay: document.getElementById('btn-prev-day'),
    dateSelect: document.getElementById('date-select'),
    btnNextDay: document.getElementById('btn-next-day'),
    btnToday: document.getElementById('btn-today'),
    btnExportCsv: document.getElementById('btn-export-csv'),
    btnRefresh: document.getElementById('btn-refresh'),
    btnThemeToggle: document.getElementById('btn-theme-toggle'),
    btnLock: document.getElementById('btn-lock'),

    errorBanner: document.getElementById('error-banner'),
    errorBannerText: document.getElementById('error-banner-text'),
    btnRetryBanner: document.getElementById('btn-retry-banner'),

    kpiWifiPctBadge: document.getElementById('kpi-wifi-pct-badge'),
    kpiTotalTime: document.getElementById('kpi-total-time'),
    kpiTotalSub: document.getElementById('kpi-total-sub'),

    kpiTopAppCat: document.getElementById('kpi-top-app-cat'),
    kpiTopAppName: document.getElementById('kpi-top-app-name'),
    kpiTopAppSub: document.getElementById('kpi-top-app-sub'),

    kpiTopSiteDomain: document.getElementById('kpi-top-site-domain'),
    kpiTopSiteName: document.getElementById('kpi-top-site-name'),
    kpiTopSiteSub: document.getElementById('kpi-top-site-sub'),

    kpiTailscaleBadge: document.getElementById('kpi-tailscale-badge'),
    kpiWifiStatus: document.getElementById('kpi-wifi-status'),
    kpiTrackingSub: document.getElementById('kpi-tracking-sub'),

    appsSubtitle: document.getElementById('apps-subtitle'),
    appsCount: document.getElementById('apps-count'),
    appCategoryTabs: document.getElementById('app-category-tabs'),
    appsList: document.getElementById('apps-list'),

    websitesSubtitle: document.getElementById('websites-subtitle'),
    toggleWifiOnly: document.getElementById('toggle-wifi-only'),
    extensionTip: document.getElementById('extension-tip'),
    websitesFallbackBanner: document.getElementById('websites-fallback-banner'),
    websitesList: document.getElementById('websites-list'),

    appLimitsSubtitle: document.getElementById('app-limits-subtitle'),
    toggleEnforcement: document.getElementById('toggle-enforcement'),
    appLimitForm: document.getElementById('app-limit-form'),
    inputLimitApp: document.getElementById('input-limit-app'),
    trackedAppsDatalist: document.getElementById('tracked-apps-datalist'),
    inputLimitMinutes: document.getElementById('input-limit-minutes'),
    btnAddAppLimit: document.getElementById('btn-add-app-limit'),
    appLimitError: document.getElementById('app-limit-error'),
    appLimitsList: document.getElementById('app-limits-list'),

    examinatorStatePill: document.getElementById('examinator-state-pill'),
    examinatorSubtitle: document.getElementById('examinator-subtitle'),
    toggleExaminatorEnabled: document.getElementById('toggle-examinator-enabled'),
    examinatorQuestionsText: document.getElementById('examinator-questions-text'),
    examinatorEarnedText: document.getElementById('examinator-earned-text'),
    examinatorUsedText: document.getElementById('examinator-used-text'),
    examinatorRemainingText: document.getElementById('examinator-remaining-text'),
    examinatorProgressFill: document.getElementById('examinator-progress-fill'),
    examinatorTomorrowBanner: document.getElementById('examinator-tomorrow-banner'),
    examinatorTomorrowText: document.getElementById('examinator-tomorrow-text'),
    btnExaminatorResetTomorrow: document.getElementById('btn-examinator-reset-tomorrow'),
    btnExaminatorAddQ: document.getElementById('btn-examinator-add-q'),
    btnExaminatorBonus30: document.getElementById('btn-examinator-bonus-30'),
    btnExaminatorUnlock30: document.getElementById('btn-examinator-unlock-30'),
    btnExaminatorUnlock: document.getElementById('btn-examinator-unlock'),
    btnExaminatorReset: document.getElementById('btn-examinator-reset'),
    examinatorLastPing: document.getElementById('examinator-last-ping'),
    examinatorConfigForm: document.getElementById('examinator-config-form'),
    inputExaminatorMaxQ: document.getElementById('input-examinator-max-q'),
    inputExaminatorMinsPerQ: document.getElementById('input-examinator-mins-per-q'),
    inputExaminatorMaxMins: document.getElementById('input-examinator-max-mins'),
    inputExaminatorReminder: document.getElementById('input-examinator-reminder'),
    selectExaminatorLockAction: document.getElementById('select-examinator-lock-action'),
    inputExaminatorUrl: document.getElementById('input-examinator-url'),
    inputExaminatorExempt: document.getElementById('input-examinator-exempt'),
    inputExaminatorSecret: document.getElementById('input-examinator-secret'),
    btnSaveExaminator: document.getElementById('btn-save-examinator'),
    btnClearExaminatorSecret: document.getElementById('btn-clear-examinator-secret'),
    examinatorFeedback: document.getElementById('examinator-feedback'),
    btnCopyExaminatorEndpoint: document.getElementById('btn-copy-examinator-endpoint'),
    examinatorEndpointCode: document.getElementById('examinator-endpoint-code'),

    rulesExtHint: document.getElementById('rules-ext-hint'),
    rulesExtHintText: document.getElementById('rules-ext-hint-text'),
    toggleYoutubeShorts: document.getElementById('toggle-youtube-shorts'),
    toggleInstagramReels: document.getElementById('toggle-instagram-reels'),
    toggleYoutubeAislop: document.getElementById('toggle-youtube-aislop'),
    aislistDetails: document.getElementById('aislist-details'),
    aislistStatusText: document.getElementById('aislist-status-text'),
    btnRefreshAislist: document.getElementById('btn-refresh-aislist'),
    aislistExemptForm: document.getElementById('aislist-exempt-form'),
    inputAislistExempt: document.getElementById('input-aislist-exempt'),
    btnAddAislistExempt: document.getElementById('btn-add-aislist-exempt'),
    aislistExemptList: document.getElementById('aislist-exempt-list'),
    pathRuleForm: document.getElementById('path-rule-form'),
    inputPathLabel: document.getElementById('input-path-label'),
    inputPathDomain: document.getElementById('input-path-domain'),
    inputPathPrefix: document.getElementById('input-path-prefix'),
    btnAddPathRule: document.getElementById('btn-add-path-rule'),
    urlRulesList: document.getElementById('url-rules-list'),
    websiteModeHint: document.getElementById('website-mode-hint'),
    toggleWebsiteMode: document.getElementById('toggle-website-mode'),
    websiteRuleForm: document.getElementById('website-rule-form'),
    inputSiteDomain: document.getElementById('input-site-domain'),
    btnBlockSite: document.getElementById('btn-block-site'),
    btnAllowSite: document.getElementById('btn-allow-site'),
    rulesError: document.getElementById('rules-error'),
    blockedDomainsCount: document.getElementById('blocked-domains-count'),
    blockedDomainsList: document.getElementById('blocked-domains-list'),
    allowedDomainsCount: document.getElementById('allowed-domains-count'),
    allowedDomainsList: document.getElementById('allowed-domains-list'),

    timelineSubtitle: document.getElementById('timeline-subtitle'),
    hourlyChartWrap: document.getElementById('hourly-chart-wrap'),
    hourlyChartSvg: document.getElementById('hourly-chart-svg'),
    chartTooltip: document.getElementById('chart-tooltip'),

    sessionsCount: document.getElementById('sessions-count'),
    sessionsList: document.getElementById('sessions-list'),

    tailscaleSubtitle: document.getElementById('tailscale-subtitle'),
    tailscaleStatePill: document.getElementById('tailscale-state-pill'),
    portalUrlsList: document.getElementById('portal-urls-list'),
    tailscaleNote: document.getElementById('tailscale-note'),

    settingsVersion: document.getElementById('settings-version'),
    updateStatusBadge: document.getElementById('update-status-badge'),
    settingsInstallPath: document.getElementById('settings-install-path'),
    updateStatusText: document.getElementById('update-status-text'),
    settingsForm: document.getElementById('settings-form'),
    toggleAutoUpdate: document.getElementById('toggle-auto-update'),
    inputUpdateUrl: document.getElementById('input-update-url'),
    btnSaveSettings: document.getElementById('btn-save-settings'),
    btnCheckUpdate: document.getElementById('btn-check-update'),
    btnApplyUpdate: document.getElementById('btn-apply-update'),
    settingsFeedback: document.getElementById('settings-feedback'),
    updateReleaseNotes: document.getElementById('update-release-notes'),

    pinModal: document.getElementById('pin-modal'),
    pinForm: document.getElementById('pin-form'),
    pinInput: document.getElementById('pin-input'),
    pinError: document.getElementById('pin-error'),
    pinSubmit: document.getElementById('pin-submit'),
  };

  /* ---------------- Utilities ---------------- */

  function localTodayISO() {
    const d = new Date();
    const y = d.getFullYear();
    const m = String(d.getMonth() + 1).padStart(2, '0');
    const day = String(d.getDate()).padStart(2, '0');
    return y + '-' + m + '-' + day;
  }

  function formatDateOptionLabel(dateStr, todayStr) {
    if (!dateStr) return '';
    const parts = dateStr.split('-');
    if (parts.length !== 3) return dateStr;
    const d = new Date(Number(parts[0]), Number(parts[1]) - 1, Number(parts[2]));
    const formatted = Number.isNaN(d.getTime())
      ? dateStr
      : d.toLocaleDateString(undefined, { month: 'short', day: 'numeric', year: 'numeric' });

    if (dateStr === todayStr) {
      return 'Today · ' + formatted;
    }
    if (todayStr) {
      const tParts = todayStr.split('-');
      if (tParts.length === 3) {
        const yest = new Date(Number(tParts[0]), Number(tParts[1]) - 1, Number(tParts[2]) - 1);
        const yStr =
          yest.getFullYear() +
          '-' +
          String(yest.getMonth() + 1).padStart(2, '0') +
          '-' +
          String(yest.getDate()).padStart(2, '0');
        if (dateStr === yStr) {
          return 'Yesterday · ' + formatted;
        }
      }
    }
    return formatted;
  }

  function formatDurationHM(seconds) {
    const secs = Math.max(0, Math.round(Number(seconds) || 0));
    if (secs === 0) return '0m';
    if (secs < 60) return secs + 's';
    const totalMins = Math.round(secs / 60);
    const hours = Math.floor(totalMins / 60);
    const mins = totalMins % 60;
    if (hours === 0) return mins + 'm';
    return mins > 0 ? hours + 'h ' + mins + 'm' : hours + 'h';
  }

  function formatDurationMS(seconds) {
    const secs = Math.max(0, Math.round(Number(seconds) || 0));
    if (secs < 60) return secs + 's';
    const totalMins = Math.floor(secs / 60);
    const remSecs = secs % 60;
    if (totalMins < 60) {
      return totalMins + 'm ' + remSecs + 's';
    }
    const hours = Math.floor(totalMins / 60);
    const mins = totalMins % 60;
    return hours + 'h ' + mins + 'm ' + remSecs + 's';
  }

  function formatMinutesNumber(seconds, apiMinutes) {
    if (typeof apiMinutes === 'number' && !Number.isNaN(apiMinutes)) {
      if (apiMinutes === 0) return '0';
      if (apiMinutes < 10) return String(Math.round(apiMinutes * 10) / 10);
      return String(Math.round(apiMinutes));
    }
    const secs = Math.max(0, Number(seconds) || 0);
    const mins = secs / 60;
    if (mins === 0) return '0';
    if (mins < 10) return String(Math.round(mins * 10) / 10);
    return String(Math.round(mins));
  }

  function formatAppDurationFull(seconds, apiMinutes) {
    const secs = Math.max(0, Number(seconds) || 0);
    if (secs === 0) return '0 min';
    if (secs < 60) return Math.round(secs) + 's';
    const minsStr = formatMinutesNumber(secs, apiMinutes) + ' min';
    if (secs < 3600) {
      return minsStr;
    }
    return formatDurationHM(secs) + ' · ' + minsStr;
  }

  function formatVisits(visits) {
    const n = Math.max(0, Math.round(Number(visits) || 0));
    return n === 1 ? '1 visit' : n + ' visits';
  }

  function formatSharePct(pct) {
    const val = Math.max(0, Number(pct) || 0);
    return val.toFixed(1) + '%';
  }

  function formatTimeRange(startIso, endIso) {
    const opts = { hour: 'numeric', minute: '2-digit' };
    const startDate = startIso ? new Date(startIso) : null;
    const endDate = endIso ? new Date(endIso) : null;
    const startValid = startDate && !Number.isNaN(startDate.getTime());
    const endValid = endDate && !Number.isNaN(endDate.getTime());

    if (startValid && endValid) {
      return startDate.toLocaleTimeString([], opts) + ' – ' + endDate.toLocaleTimeString([], opts);
    }
    if (startValid) return startDate.toLocaleTimeString([], opts);
    if (endValid) return endDate.toLocaleTimeString([], opts);
    return 'Recent';
  }

  function formatHourShort(hour) {
    const h = ((hour % 24) + 24) % 24;
    if (h === 0) return '12a';
    if (h < 12) return h + 'a';
    if (h === 12) return '12p';
    return (h - 12) + 'p';
  }

  function formatHourRangeLabel(hour) {
    return formatHourShort(hour) + ' – ' + formatHourShort((hour + 1) % 24);
  }

  function formatChartMins(secs) {
    const m = Math.max(0, Number(secs) || 0) / 60;
    if (m === 0) return '0 min';
    if (m < 1) return Math.round(secs) + 's';
    if (m < 10) return (Math.round(m * 10) / 10) + ' min';
    return Math.round(m) + ' min';
  }

  function normalizeCategoryBucket(category) {
    const raw = String(category || '').trim().toLowerCase();
    if (raw === 'gaming' || raw === 'game' || raw === 'games') return 'Gaming';
    if (raw === 'browser' || raw === 'web browser' || raw === 'browsers') return 'Browser';
    if (raw === 'social' || raw === 'communication' || raw === 'messaging' || raw === 'chat') return 'Social';
    if (
      raw === 'media' ||
      raw === 'video' ||
      raw === 'music' ||
      raw === 'streaming' ||
      raw === 'entertainment'
    ) {
      return 'Media';
    }
    if (
      raw === 'productivity' ||
      raw === 'education' ||
      raw === 'development' ||
      raw === 'work' ||
      raw === 'utilities' ||
      raw === 'ai'
    ) {
      return 'Productivity';
    }
    return 'Other';
  }

  function categoryToneClass(category) {
    const bucket = normalizeCategoryBucket(category);
    switch (bucket) {
      case 'Gaming':
        return 'tone-gaming';
      case 'Browser':
        return 'tone-browser';
      case 'Media':
        return 'tone-media';
      case 'Productivity':
        return 'tone-productivity';
      case 'Social':
        return 'tone-social';
      default:
        return 'tone-other';
    }
  }

  function buildMonogram(label) {
    const clean = String(label || '').trim();
    if (!clean) return '?';
    const words = clean.split(/[\s._-]+/).filter(Boolean);
    if (words.length >= 2) {
      return (words[0][0] + words[1][0]).toUpperCase();
    }
    return clean.slice(0, 2).toUpperCase();
  }

  function sanitizeHttpUrl(url) {
    try {
      const parsed = new URL(String(url || '').trim());
      if (parsed.protocol === 'http:' || parsed.protocol === 'https:') {
        return parsed.toString();
      }
    } catch (e) {
      return '';
    }
    return '';
  }

  function classifyPortalUrl(url, status) {
    const lower = String(url || '').toLowerCase();
    const tsIp = status && status.tailscale_ip ? String(status.tailscale_ip).toLowerCase() : '';
    const tsDns = status && status.tailscale_dns ? String(status.tailscale_dns).toLowerCase() : '';

    if (
      (tsDns && lower.includes(tsDns)) ||
      lower.includes('.ts.net')
    ) {
      return 'MagicDNS';
    }
    if (
      (tsIp && lower.includes(tsIp)) ||
      /https?:\/\/100\.\d+\.\d+\.\d+/.test(lower) ||
      lower.includes('[fd7a:')
    ) {
      return 'Tailscale IP';
    }
    if (lower.includes('localhost') || lower.includes('127.0.0.1')) {
      return 'This PC (Local)';
    }
    return 'LAN / Network';
  }

  function createEl(tag, className, text) {
    const el = document.createElement(tag);
    if (className) el.className = className;
    if (text !== undefined && text !== null) el.textContent = String(text);
    return el;
  }

  function clearChildren(node) {
    while (node.firstChild) {
      node.removeChild(node.firstChild);
    }
  }

  function isViewingToday() {
    return Boolean(state.selectedDate && state.todayDate && state.selectedDate === state.todayDate);
  }

  async function copyText(text) {
    if (navigator.clipboard && typeof navigator.clipboard.writeText === 'function') {
      try {
        await navigator.clipboard.writeText(text);
        return true;
      } catch (e) {
        // Fallback for non-HTTPS origins (e.g., http://100.x.y.z:8787)
      }
    }
    const ta = document.createElement('textarea');
    ta.value = text;
    ta.setAttribute('readonly', '');
    ta.style.position = 'fixed';
    ta.style.top = '-9999px';
    ta.style.left = '-9999px';
    document.body.appendChild(ta);
    ta.select();
    let ok = false;
    try {
      ok = document.execCommand('copy');
    } catch (e) {
      ok = false;
    }
    document.body.removeChild(ta);
    return ok;
  }

  /* ---------------- Theme ---------------- */

  function getTheme() {
    return document.documentElement.getAttribute('data-theme') === 'dark' ? 'dark' : 'light';
  }

  function applyTheme(theme) {
    const next = theme === 'dark' ? 'dark' : 'light';
    document.documentElement.setAttribute('data-theme', next);
    if (els.btnThemeToggle) {
      els.btnThemeToggle.setAttribute('aria-pressed', next === 'dark' ? 'true' : 'false');
      els.btnThemeToggle.title = next === 'dark' ? 'Switch to light mode' : 'Switch to dark mode';
    }
    try {
      localStorage.setItem(THEME_STORAGE_KEY, next);
    } catch (e) {
      // Ignore storage failures
    }
  }

  /* ---------------- API & Auth ---------------- */

  class AuthRequiredError extends Error {
    constructor() {
      super('Authentication required');
      this.name = 'AuthRequiredError';
    }
  }

  async function apiJson(url, options) {
    const res = await fetch(url, {
      credentials: 'same-origin',
      ...options,
      headers: {
        Accept: 'application/json',
        ...(options && options.headers ? options.headers : {}),
      },
    });

    if (res.status === 401) {
      throw new AuthRequiredError();
    }

    let data = null;
    const contentType = res.headers.get('content-type') || '';
    if (contentType.includes('application/json')) {
      data = await res.json();
    } else {
      const txt = await res.text();
      try {
        data = JSON.parse(txt);
      } catch (e) {
        data = { message: txt };
      }
    }

    if (!res.ok) {
      const msg = (data && data.error) || 'Request failed (' + res.status + ')';
      throw new Error(msg);
    }

    return data;
  }

  async function apiPostJson(url, payload) {
    return apiJson(url, {
      method: 'POST',
      headers: {
        'Content-Type': 'application/json',
      },
      body: JSON.stringify(payload || {}),
    });
  }

  function normalizeDomainKey(raw) {
    let d = String(raw || '').trim().toLowerCase();
    d = d.replace(/^https?:\/\//, '');
    d = d.split('/')[0].split('?')[0].split('#')[0].split(':')[0];
    d = d.replace(/^www\./, '');
    return d;
  }

  function domainMatchesList(domain, list) {
    const needle = normalizeDomainKey(domain);
    if (!needle || !Array.isArray(list)) return false;
    for (let i = 0; i < list.length; i++) {
      const item = normalizeDomainKey(list[i]);
      if (!item) continue;
      if (needle === item || needle.endsWith('.' + item)) {
        return true;
      }
    }
    return false;
  }

  function formatVersionLabel(ver) {
    const raw = String(ver || '').trim();
    if (!raw) return 'v1.2.1';
    return raw.charAt(0).toLowerCase() === 'v' ? raw : 'v' + raw;
  }

  function formatTimestampShort(isoStr) {
    if (!isoStr || String(isoStr).indexOf('0001-01-01') === 0) return '';
    const d = new Date(isoStr);
    if (Number.isNaN(d.getTime()) || d.getFullYear() < 2000) return '';
    return d.toLocaleString(undefined, {
      month: 'short',
      day: 'numeric',
      hour: 'numeric',
      minute: '2-digit',
    });
  }

  function showInlineMessage(el, msg, isError) {
    if (!el) return;
    el.textContent = msg;
    el.className = 'inline-feedback ' + (isError ? 'is-error' : 'is-success');
    el.hidden = false;
  }

  function clearInlineMessage(el) {
    if (!el) return;
    el.textContent = '';
    el.hidden = true;
  }

  function showPinModal(message) {
    state.pinOpen = true;
    state.authenticated = false;
    els.pinModal.hidden = false;
    document.body.classList.add('modal-open');
    if (message) {
      els.pinError.textContent = message;
      els.pinError.hidden = false;
    } else {
      els.pinError.textContent = '';
      els.pinError.hidden = true;
    }
    els.pinInput.value = '';
    setTimeout(function () {
      els.pinInput.focus();
    }, 30);
    updateLockButtonVisibility();
  }

  function hidePinModal() {
    state.pinOpen = false;
    els.pinModal.hidden = true;
    document.body.classList.remove('modal-open');
    els.pinError.textContent = '';
    els.pinError.hidden = true;
    els.pinInput.value = '';
    updateLockButtonVisibility();
  }

  function updateLockButtonVisibility() {
    const pinProtected = Boolean(
      state.pinRequired || (state.status && state.status.pin_protected)
    );
    els.btnLock.hidden = !(pinProtected && state.authenticated && !state.pinOpen);
  }

  function showErrorBanner(msg) {
    els.errorBannerText.textContent = msg;
    els.errorBanner.hidden = false;
  }

  function hideErrorBanner() {
    els.errorBanner.hidden = true;
  }

  /* ---------------- Data Loading ---------------- */

  async function fetchAllSiteCount(date, fallbackHint) {
    try {
      const allSummary = await apiJson(
        '/api/summary?date=' + encodeURIComponent(date) + '&wifi_only=0'
      );
      const allSites = Array.isArray(allSummary && allSummary.websites)
        ? allSummary.websites
        : [];
      return allSites.length;
    } catch (e) {
      if (e instanceof AuthRequiredError) throw e;
      return fallbackHint ? 1 : 0;
    }
  }

  async function loadDashboardData(opts) {
    const options = opts || {};
    if (state.pinOpen) return;

    const seq = ++state.loadSeq;
    state.isFetching = true;

    if (options.spinRefresh) {
      els.btnRefresh.classList.add('is-spinning');
    }

    try {
      const fetchSettings = !options.silent || Boolean(options.includeSettings) || !state.settings;
      const settled = await Promise.allSettled([
        apiJson('/api/status'),
        apiJson('/api/days'),
        apiJson('/api/rules'),
        fetchSettings ? apiJson('/api/settings') : Promise.resolve(state.settings),
      ]);

      if (seq !== state.loadSeq) return;

      for (let i = 0; i < settled.length; i++) {
        if (settled[i].status === 'rejected' && settled[i].reason instanceof AuthRequiredError) {
          throw settled[i].reason;
        }
      }

      if (settled[0].status === 'rejected') {
        throw settled[0].reason;
      }
      if (settled[1].status === 'rejected') {
        throw settled[1].reason;
      }

      const statusData = settled[0].value;
      const daysData = settled[1].value;

      state.status = statusData;
      const dates = Array.isArray(daysData && daysData.dates) ? daysData.dates : [];
      state.dates = dates;
      state.todayDate = dates.length > 0 ? dates[0] : localTodayISO();

      if (!state.selectedDate || (dates.length > 0 && !dates.includes(state.selectedDate))) {
        state.selectedDate = state.todayDate;
      }

      if (statusData && typeof statusData.pin_protected === 'boolean') {
        state.pinRequired = statusData.pin_protected;
      }

      if (settled[2].status === 'fulfilled' && settled[2].value) {
        state.rules = settled[2].value;
      }
      if (settled[3].status === 'fulfilled' && settled[3].value) {
        state.settings = settled[3].value;
      }

      const wifiParam = state.wifiOnly ? '1' : '0';
      const summaryUrl =
        '/api/summary?date=' +
        encodeURIComponent(state.selectedDate) +
        '&wifi_only=' +
        wifiParam;

      const summaryData = await apiJson(summaryUrl);
      if (seq !== state.loadSeq) return;

      let fallbackAllCount = 0;
      const sites = Array.isArray(summaryData && summaryData.websites) ? summaryData.websites : [];
      if (state.wifiOnly && sites.length === 0) {
        fallbackAllCount = await fetchAllSiteCount(
          state.selectedDate,
          Boolean(summaryData && summaryData.top_website)
        );
        if (seq !== state.loadSeq) return;
      }

      state.summary = summaryData;
      state.fallbackAllCount = fallbackAllCount;
      state.authenticated = true;

      hideErrorBanner();
      renderAll();
    } catch (err) {
      if (err instanceof AuthRequiredError) {
        state.pinRequired = true;
        showPinModal('');
      } else if (!options.silent || !state.summary) {
        showErrorBanner(err && err.message ? err.message : 'Unable to refresh portal data.');
      }
    } finally {
      if (seq === state.loadSeq) {
        state.isFetching = false;
      }
      els.btnRefresh.classList.remove('is-spinning');
    }
  }

  async function loadSummaryOnly() {
    if (state.pinOpen) return;
    const seq = ++state.loadSeq;
    state.isFetching = true;
    els.appsList.classList.add('is-loading');
    els.websitesList.classList.add('is-loading');

    try {
      const wifiParam = state.wifiOnly ? '1' : '0';
      const summaryUrl =
        '/api/summary?date=' +
        encodeURIComponent(state.selectedDate) +
        '&wifi_only=' +
        wifiParam;

      const summaryData = await apiJson(summaryUrl);
      if (seq !== state.loadSeq) return;

      let fallbackAllCount = 0;
      const sites = Array.isArray(summaryData && summaryData.websites) ? summaryData.websites : [];
      if (state.wifiOnly && sites.length === 0) {
        fallbackAllCount = await fetchAllSiteCount(
          state.selectedDate,
          Boolean(summaryData && summaryData.top_website)
        );
        if (seq !== state.loadSeq) return;
      }

      state.summary = summaryData;
      state.fallbackAllCount = fallbackAllCount;
      hideErrorBanner();
      renderSummarySections();
      renderDateControls();
    } catch (err) {
      if (err instanceof AuthRequiredError) {
        state.pinRequired = true;
        showPinModal('');
      } else {
        showErrorBanner(err && err.message ? err.message : 'Failed to load daily summary.');
      }
    } finally {
      if (seq === state.loadSeq) {
        state.isFetching = false;
      }
      els.appsList.classList.remove('is-loading');
      els.websitesList.classList.remove('is-loading');
    }
  }

  /* ---------------- Rendering ---------------- */

  function renderAll() {
    renderHeader();
    renderDateControls();
    renderSummarySections();
    renderLimitsAndRulesSection();
    renderTailscaleCard();
    renderSettingsCard();
    updateLockButtonVisibility();
  }

  function renderSummarySections() {
    renderKPIs();
    renderAppsList();
    renderWebsitesList();
    renderHourlyChart();
    renderRecentSessions();
  }

  function renderHeader() {
    const s = state.status;
    if (!s) return;

    const osLabel = s.os ? ' · ' + s.os : '';
    els.deviceBadge.textContent = (s.device_name || 'This PC') + osLabel;
    els.demoBadge.hidden = !s.demo_mode;

    if (!s.tracking_active) {
      els.liveDot.className = 'status-dot is-muted';
      els.liveTickerText.textContent = 'Tracking paused';
    } else if (s.is_idle) {
      els.liveDot.className = 'status-dot is-idle';
      const idleSecs = Math.max(0, Math.round(Number(s.idle_seconds) || 0));
      const idleStr = idleSecs < 60 ? idleSecs + 's' : Math.round(idleSecs / 60) + 'm';
      els.liveTickerText.textContent = 'Idle for ' + idleStr;
    } else {
      els.liveDot.className = 'status-dot is-active';
      const appText = s.current_app || 'Active';
      const domainPart = s.current_domain ? ' (' + s.current_domain + ')' : '';
      const wifiPart = s.on_wifi
        ? 'Wi-Fi: ' + (s.wifi_ssid || 'Connected')
        : 'Offline / Wired';
      els.liveTickerText.textContent = 'Now active: ' + appText + domainPart + ' · ' + wifiPart;
    }
  }

  function renderDateControls() {
    const dates = state.dates.length > 0 ? state.dates : [state.selectedDate || localTodayISO()];
    const currentIdx = dates.indexOf(state.selectedDate);

    clearChildren(els.dateSelect);
    for (let i = 0; i < dates.length; i++) {
      const opt = document.createElement('option');
      opt.value = dates[i];
      opt.textContent = formatDateOptionLabel(dates[i], state.todayDate);
      if (dates[i] === state.selectedDate) {
        opt.selected = true;
      }
      els.dateSelect.appendChild(opt);
    }

    // Dates array is newest-first: prev day moves older (index + 1), next day moves newer (index - 1)
    els.btnPrevDay.disabled = currentIdx === -1 || currentIdx >= dates.length - 1;
    els.btnNextDay.disabled = currentIdx <= 0;
    els.btnToday.disabled = isViewingToday();
  }

  function renderKPIs() {
    const sum = state.summary;
    const st = state.status;

    if (!sum) {
      els.kpiTotalTime.textContent = '—';
      els.kpiTotalSub.textContent = 'No data available yet';
      els.kpiWifiPctBadge.textContent = '—';
      return;
    }

    // 1. Total Screen Time
    const totalSecs = Math.max(0, Number(sum.total_seconds) || 0);
    const wifiSecs = Math.max(0, Number(sum.wifi_seconds) || 0);
    const wifiPctExact = totalSecs > 0 ? (wifiSecs / totalSecs) * 100 : 0;
    const wifiPctRound = Math.round(wifiPctExact);

    els.kpiTotalTime.textContent = formatDurationHM(totalSecs);
    els.kpiWifiPctBadge.textContent = totalSecs > 0 ? wifiPctRound + '% Wi-Fi' : '0% Wi-Fi';
    const totalMinNum = formatMinutesNumber(totalSecs, sum.total_minutes);
    els.kpiTotalSub.textContent =
      totalSecs > 0
        ? totalMinNum + ' min · ' + wifiPctExact.toFixed(1) + '% on Wi-Fi'
        : 'No screen activity recorded yet';

    // 2. Most Used App
    if (sum.top_app) {
      const app = sum.top_app;
      els.kpiTopAppName.textContent = app.name || 'Unknown';
      els.kpiTopAppCat.textContent = app.category || 'Other';
      els.kpiTopAppCat.className = 'category-pill ' + categoryToneClass(app.category);
      const appMins = formatMinutesNumber(app.seconds, app.minutes);
      els.kpiTopAppSub.textContent =
        appMins + ' min · ' + formatSharePct(app.share_pct) + ' of screen time';
    } else {
      els.kpiTopAppName.textContent = 'None yet';
      els.kpiTopAppCat.textContent = '';
      els.kpiTopAppCat.className = 'category-pill is-hidden';
      els.kpiTopAppSub.textContent = 'No app usage recorded';
    }

    // 3. Top Website on Wi-Fi
    if (sum.top_wifi_website) {
      const site = sum.top_wifi_website;
      els.kpiTopSiteName.textContent = site.display_name || site.domain;
      els.kpiTopSiteDomain.textContent = site.domain || '';
      const siteWifiMins = formatMinutesNumber(site.wifi_seconds, site.wifi_minutes);
      els.kpiTopSiteSub.textContent =
        siteWifiMins + ' min on Wi-Fi · ' + formatVisits(site.visits);
    } else {
      els.kpiTopSiteName.textContent = 'None yet';
      els.kpiTopSiteDomain.textContent = '';
      if (sum.top_website) {
        els.kpiTopSiteSub.textContent =
          (sum.top_website.display_name || sum.top_website.domain) + ' visited off Wi-Fi';
      } else {
        els.kpiTopSiteSub.textContent = 'No Wi-Fi website visits yet';
      }
    }

    // 4. Connection & Tracking Status
    if (st) {
      if (st.on_wifi) {
        const ssid = st.wifi_ssid || 'Wi-Fi';
        const sig = typeof st.wifi_signal_pct === 'number' && st.wifi_signal_pct > 0
          ? ' · ' + Math.round(st.wifi_signal_pct) + '%'
          : '';
        els.kpiWifiStatus.textContent = ssid + sig;
      } else {
        els.kpiWifiStatus.textContent = 'Not on Wi-Fi';
      }

      const trackingSource = st.extension_active
        ? 'Extension Active'
        : 'Built-in Title Detection';
      els.kpiTrackingSub.textContent = trackingSource;

      if (st.tailscale_online) {
        els.kpiTailscaleBadge.textContent = 'Tailscale On';
        els.kpiTailscaleBadge.className = 'kpi-badge-soft is-emerald';
      } else {
        els.kpiTailscaleBadge.textContent = 'Tailscale Off';
        els.kpiTailscaleBadge.className = 'kpi-badge-soft is-amber';
      }
    } else {
      els.kpiWifiStatus.textContent = '—';
      els.kpiTrackingSub.textContent = 'Status unavailable';
      els.kpiTailscaleBadge.textContent = 'Tailscale';
      els.kpiTailscaleBadge.className = 'kpi-badge-soft';
    }
  }

  function renderAppsList() {
    const sum = state.summary;
    const apps = Array.isArray(sum && sum.apps) ? sum.apps : [];

    // Update tab active styles
    const tabBtns = els.appCategoryTabs.querySelectorAll('.cat-tab');
    for (let i = 0; i < tabBtns.length; i++) {
      const btn = tabBtns[i];
      const active = btn.getAttribute('data-category') === state.appCategory;
      btn.classList.toggle('is-active', active);
      btn.setAttribute('aria-selected', active ? 'true' : 'false');
    }

    const filtered = state.appCategory === 'All'
      ? apps
      : apps.filter(function (app) {
          return normalizeCategoryBucket(app.category) === state.appCategory;
        });

    els.appsCount.textContent =
      filtered.length === 1 ? '1 app' : filtered.length + ' apps';
    els.appsSubtitle.textContent =
      state.appCategory === 'All'
        ? 'Ranked by active focus time'
        : state.appCategory + ' apps by active focus time';

    clearChildren(els.appsList);

    if (apps.length === 0) {
      const empty = createEl('div', 'empty-state');
      empty.appendChild(createEl('p', '', 'No app activity recorded for this day yet.'));
      els.appsList.appendChild(empty);
      return;
    }

    if (filtered.length === 0) {
      const empty = createEl('div', 'empty-state');
      empty.appendChild(
        createEl('p', '', 'No ' + state.appCategory + ' apps recorded on this date.')
      );
      const resetBtn = createEl('button', 'btn-subtle', 'Show All Apps');
      resetBtn.type = 'button';
      resetBtn.addEventListener('click', function () {
        state.appCategory = 'All';
        renderAppsList();
      });
      empty.appendChild(resetBtn);
      els.appsList.appendChild(empty);
      return;
    }

    const limitsByApp = new Map();
    if (state.rules && Array.isArray(state.rules.app_limits)) {
      for (let i = 0; i < state.rules.app_limits.length; i++) {
        const lim = state.rules.app_limits[i];
        if (lim && lim.app) {
          limitsByApp.set(String(lim.app).trim().toLowerCase(), lim);
        }
      }
    }

    for (let i = 0; i < filtered.length; i++) {
      const app = filtered[i];
      const tone = categoryToneClass(app.category);
      const row = createEl('div', 'ranked-row ' + tone);

      const top = createEl('div', 'row-top');
      const identity = createEl('div', 'row-identity');
      const mono = createEl('div', 'monogram', buildMonogram(app.name));
      mono.setAttribute('aria-hidden', 'true');

      const nameWrap = createEl('div', 'row-name-wrap');
      const titleLine = createEl('div', 'row-title-line');
      titleLine.appendChild(createEl('span', 'row-title', app.name || 'Unknown'));
      titleLine.appendChild(
        createEl('span', 'category-pill ' + tone, app.category || 'Other')
      );

      const matchedLimit = limitsByApp.get(String(app.name || '').trim().toLowerCase());
      if (matchedLimit) {
        let badgeText = '';
        let badgeClass = 'app-limit-badge ';
        if (!matchedLimit.enabled) {
          badgeText = 'Limit paused';
          badgeClass += 'is-muted';
        } else if (matchedLimit.unlocked_today) {
          badgeText = 'Unlocked · ' + matchedLimit.effective_limit_minutes + 'm';
          badgeClass += 'is-unlocked';
        } else if (matchedLimit.exceeded) {
          badgeText = 'Limit reached';
          badgeClass += 'is-exceeded';
        } else {
          badgeText =
            formatDurationHM(matchedLimit.remaining_seconds) +
            ' left / ' +
            matchedLimit.effective_limit_minutes +
            'm';
          badgeClass += 'is-ok';
        }
        titleLine.appendChild(createEl('span', badgeClass, badgeText));
      }

      const wifiMins = formatMinutesNumber(app.wifi_seconds, app.wifi_minutes);
      const subText = wifiMins + ' min on Wi-Fi';
      nameWrap.appendChild(titleLine);
      nameWrap.appendChild(createEl('div', 'row-sub', subText));

      identity.appendChild(mono);
      identity.appendChild(nameWrap);

      const metrics = createEl('div', 'row-metrics');
      metrics.appendChild(
        createEl('div', 'row-duration', formatAppDurationFull(app.seconds, app.minutes))
      );
      metrics.appendChild(createEl('div', 'row-share', formatSharePct(app.share_pct)));

      top.appendChild(identity);
      top.appendChild(metrics);

      const track = createEl('div', 'progress-track');
      const fill = createEl('div', 'progress-fill');
      const pct = Math.min(100, Math.max(0, Number(app.share_pct) || 0));
      fill.style.width = (pct > 0 ? Math.max(pct, 2) : 0) + '%';
      track.appendChild(fill);

      row.appendChild(top);
      row.appendChild(track);
      els.appsList.appendChild(row);
    }
  }

  function renderWebsitesList() {
    const sum = state.summary;
    const st = state.status;
    const sites = Array.isArray(sum && sum.websites) ? sum.websites : [];
    const rules = state.rules || {};
    const websiteMode = rules.website_mode === 'allowlist' ? 'allowlist' : 'blocklist';
    const blockedDomains = Array.isArray(rules.blocked_domains) ? rules.blocked_domains : [];
    const allowedDomains = Array.isArray(rules.allowed_domains) ? rules.allowed_domains : [];

    // Update toggle buttons
    const segBtns = els.toggleWifiOnly.querySelectorAll('.seg-btn');
    for (let i = 0; i < segBtns.length; i++) {
      const btn = segBtns[i];
      const isWifiBtn = btn.getAttribute('data-wifi') === '1';
      const active = isWifiBtn === state.wifiOnly;
      btn.classList.toggle('is-active', active);
      btn.setAttribute('aria-pressed', active ? 'true' : 'false');
    }

    els.websitesSubtitle.textContent = state.wifiOnly
      ? 'Browser domains visited on Wi-Fi'
      : 'Browser domains across all connections';

    // Subtle tip banner when extension_active === false
    els.extensionTip.hidden = !(st && st.extension_active === false);

    // Fallback banner if Wi-Fi Only list is empty while All Connections has entries
    clearChildren(els.websitesFallbackBanner);
    if (state.wifiOnly && sites.length === 0 && state.fallbackAllCount > 0) {
      els.websitesFallbackBanner.hidden = false;
      const msg = createEl(
        'span',
        '',
        'No websites recorded on Wi-Fi yet, though ' +
          state.fallbackAllCount +
          (state.fallbackAllCount === 1 ? ' site was' : ' sites were') +
          ' visited on other connections.'
      );
      const switchBtn = createEl('button', 'fallback-btn', 'Switch to All Connections');
      switchBtn.type = 'button';
      switchBtn.addEventListener('click', function () {
        if (!state.wifiOnly) return;
        state.wifiOnly = false;
        loadSummaryOnly();
      });
      els.websitesFallbackBanner.appendChild(msg);
      els.websitesFallbackBanner.appendChild(switchBtn);
    } else {
      els.websitesFallbackBanner.hidden = true;
    }

    clearChildren(els.websitesList);

    if (sites.length === 0) {
      const empty = createEl('div', 'empty-state');
      empty.appendChild(
        createEl(
          'p',
          '',
          state.wifiOnly
            ? 'No websites tracked on Wi-Fi for this date.'
            : 'No websites tracked for this date yet.'
        )
      );
      els.websitesList.appendChild(empty);
      return;
    }

    let maxSecs = 0;
    for (let i = 0; i < sites.length; i++) {
      const s = state.wifiOnly ? Number(sites[i].wifi_seconds) || 0 : Number(sites[i].seconds) || 0;
      if (s > maxSecs) maxSecs = s;
    }

    for (let i = 0; i < sites.length; i++) {
      const site = sites[i];
      const tone = categoryToneClass(site.category);
      const row = createEl('div', 'ranked-row ' + tone);

      const top = createEl('div', 'row-top website-row-top');
      const identity = createEl('div', 'row-identity');
      const labelForMono = site.display_name || site.domain;
      const mono = createEl('div', 'monogram', buildMonogram(labelForMono));
      mono.setAttribute('aria-hidden', 'true');

      const siteDomain = normalizeDomainKey(site.domain);
      const isBlocked = siteDomain ? domainMatchesList(siteDomain, blockedDomains) : false;
      const isAllowed = siteDomain ? domainMatchesList(siteDomain, allowedDomains) : false;

      const nameWrap = createEl('div', 'row-name-wrap');
      const titleLine = createEl('div', 'row-title-line');
      titleLine.appendChild(
        createEl('span', 'row-title', site.display_name || site.domain || 'Unknown')
      );
      if (site.domain) {
        titleLine.appendChild(createEl('span', 'row-domain', site.domain));
      }
      if (site.category) {
        titleLine.appendChild(createEl('span', 'category-pill ' + tone, site.category));
      }
      if (isBlocked) {
        titleLine.appendChild(createEl('span', 'site-rule-badge is-blocked', 'Disallowed'));
      } else if (isAllowed) {
        titleLine.appendChild(createEl('span', 'site-rule-badge is-allowed', 'Allowed'));
      }

      const wifiMins = formatMinutesNumber(site.wifi_seconds, site.wifi_minutes);
      const subParts = [formatVisits(site.visits)];
      if (!state.wifiOnly && (Number(site.wifi_seconds) || 0) > 0) {
        subParts.push(wifiMins + ' min on Wi-Fi');
      }
      nameWrap.appendChild(titleLine);
      nameWrap.appendChild(createEl('div', 'row-sub', subParts.join(' · ')));

      identity.appendChild(mono);
      identity.appendChild(nameWrap);

      const activeSecs = state.wifiOnly
        ? Number(site.wifi_seconds) || 0
        : Number(site.seconds) || 0;
      const activeApiMins = state.wifiOnly ? site.wifi_minutes : site.minutes;

      const metrics = createEl('div', 'row-metrics');
      metrics.appendChild(
        createEl('div', 'row-duration', formatAppDurationFull(activeSecs, activeApiMins))
      );
      metrics.appendChild(createEl('div', 'row-share', formatSharePct(site.share_pct)));

      const rightCluster = createEl('div', 'row-right-cluster');
      rightCluster.appendChild(metrics);

      if (siteDomain) {
        const shouldAllow = isBlocked || (websiteMode === 'allowlist' && !isAllowed);
        const actionType = shouldAllow ? 'allow' : 'block';
        const btnLabel = shouldAllow ? 'Allow' : 'Block';
        const btnClass = shouldAllow ? 'btn-row-rule is-allow' : 'btn-row-rule is-block';
        const ruleBtn = createEl('button', btnClass, btnLabel);
        ruleBtn.type = 'button';
        ruleBtn.setAttribute('aria-label', btnLabel + ' ' + siteDomain);
        ruleBtn.addEventListener('click', function () {
          submitWebsiteRule({ action: actionType, domain: siteDomain }, ruleBtn);
        });
        rightCluster.appendChild(ruleBtn);
      }

      top.appendChild(identity);
      top.appendChild(rightCluster);

      const track = createEl('div', 'progress-track');
      const fill = createEl('div', 'progress-fill');
      const widthPct = maxSecs > 0 ? Math.max((activeSecs / maxSecs) * 100, activeSecs > 0 ? 2 : 0) : 0;
      fill.style.width = Math.min(100, widthPct) + '%';
      track.appendChild(fill);

      row.appendChild(top);
      row.appendChild(track);
      els.websitesList.appendChild(row);
    }
  }

  /* ---------------- 24-Hour Interactive SVG Chart ---------------- */

  function roundedTopRectPath(x, y, width, height, radius) {
    if (height <= 0) return '';
    const r = Math.min(radius, width / 2, height);
    return (
      'M' + x + ',' + (y + height) +
      ' L' + x + ',' + (y + r) +
      ' Q' + x + ',' + y + ' ' + (x + r) + ',' + y +
      ' L' + (x + width - r) + ',' + y +
      ' Q' + (x + width) + ',' + y + ' ' + (x + width) + ',' + (y + r) +
      ' L' + (x + width) + ',' + (y + height) + ' Z'
    );
  }

  function showHourTooltip(hourEntry, colCenterX) {
    const wrapRect = els.hourlyChartWrap.getBoundingClientRect();
    const svgWidth = 840;
    const ratioX = (colCenterX / svgWidth) * wrapRect.width;

    clearChildren(els.chartTooltip);
    els.chartTooltip.appendChild(
      createEl('div', 'tooltip-title', formatHourRangeLabel(hourEntry.hour))
    );
    els.chartTooltip.appendChild(
      createEl(
        'div',
        'tooltip-total',
        formatChartMins(hourEntry.active_secs) +
          ' active · ' +
          formatChartMins(hourEntry.wifi_secs) +
          ' Wi-Fi'
      )
    );

    const breakdown = createEl('div', 'tooltip-breakdown');
    const gamingRow = createEl('div', 'tooltip-row');
    gamingRow.appendChild(createEl('span', '', 'Gaming'));
    gamingRow.appendChild(createEl('span', '', formatChartMins(hourEntry.gaming_secs)));

    const browserRow = createEl('div', 'tooltip-row');
    browserRow.appendChild(createEl('span', '', 'Browser'));
    browserRow.appendChild(createEl('span', '', formatChartMins(hourEntry.browser_secs)));

    const otherSecs = Math.max(
      0,
      (Number(hourEntry.active_secs) || 0) -
        (Number(hourEntry.gaming_secs) || 0) -
        (Number(hourEntry.browser_secs) || 0)
    );
    const otherRow = createEl('div', 'tooltip-row');
    otherRow.appendChild(createEl('span', '', 'Other'));
    otherRow.appendChild(createEl('span', '', formatChartMins(otherSecs)));

    breakdown.appendChild(gamingRow);
    breakdown.appendChild(browserRow);
    breakdown.appendChild(otherRow);
    els.chartTooltip.appendChild(breakdown);

    els.chartTooltip.hidden = false;
    const tipWidth = els.chartTooltip.offsetWidth || 180;
    const desiredLeft = ratioX - tipWidth / 2;
    const clampedLeft = Math.max(4, Math.min(wrapRect.width - tipWidth - 4, desiredLeft));
    els.chartTooltip.style.left = clampedLeft + 'px';
  }

  function hideHourTooltip() {
    els.chartTooltip.hidden = true;
    state.selectedHour = null;
    const selected = els.hourlyChartSvg.querySelector('.chart-hour-group.is-selected');
    if (selected) selected.classList.remove('is-selected');
  }

  function renderHourlyChart() {
    const sum = state.summary;
    const rawHourly = Array.isArray(sum && sum.hourly) ? sum.hourly : [];

    // Build complete 24-hour normalized array 0..23
    const byHour = new Map();
    for (let i = 0; i < rawHourly.length; i++) {
      const h = rawHourly[i];
      if (h && typeof h.hour === 'number') {
        byHour.set(h.hour, h);
      }
    }
    const hourly = [];
    let peakSecs = 0;
    for (let h = 0; h < 24; h++) {
      const entry = byHour.get(h) || {
        hour: h,
        active_secs: 0,
        wifi_secs: 0,
        gaming_secs: 0,
        browser_secs: 0,
      };
      const g = Math.max(0, Number(entry.gaming_secs) || 0);
      const b = Math.max(0, Number(entry.browser_secs) || 0);
      const a = Math.max(0, Number(entry.active_secs) || 0, g + b);
      const w = Math.max(0, Number(entry.wifi_secs) || 0);
      if (a > peakSecs) peakSecs = a;
      hourly.push({
        hour: h,
        active_secs: a,
        wifi_secs: w,
        gaming_secs: g,
        browser_secs: b,
      });
    }

    const peakMins = peakSecs / 60;
    let maxMins = 60;
    if (peakMins <= 15) maxMins = 15;
    else if (peakMins <= 30) maxMins = 30;
    else if (peakMins <= 45) maxMins = 45;
    else if (peakMins <= 60) maxMins = 60;
    else maxMins = Math.ceil(peakMins / 15) * 15;

    const maxSecs = maxMins * 60;

    if (sum && sum.date) {
      els.timelineSubtitle.textContent =
        'Hourly focus breakdown for ' + formatDateOptionLabel(sum.date, state.todayDate);
    }

    const svg = els.hourlyChartSvg;
    clearChildren(svg);
    hideHourTooltip();

    const width = 840;
    const padLeft = 42;
    const padRight = 14;
    const padTop = 16;
    const padBottom = 30;
    const plotWidth = width - padLeft - padRight;
    const plotHeight = 230 - padTop - padBottom;
    const baseY = padTop + plotHeight;
    const colWidth = plotWidth / 24;
    const barWidth = Math.min(20, colWidth * 0.62);

    // Horizontal guide lines (0, 1/3, 2/3, 1)
    const ticks = [0, 1 / 3, 2 / 3, 1];
    for (let i = 0; i < ticks.length; i++) {
      const frac = ticks[i];
      const y = baseY - frac * plotHeight;
      const line = document.createElementNS(SVG_NS, 'line');
      line.setAttribute('x1', String(padLeft));
      line.setAttribute('x2', String(width - padRight));
      line.setAttribute('y1', String(y));
      line.setAttribute('y2', String(y));
      line.setAttribute('class', i === 0 ? 'chart-axis-baseline' : 'chart-grid-line');
      svg.appendChild(line);

      const labelVal = Math.round(maxMins * frac);
      const label = document.createElementNS(SVG_NS, 'text');
      label.setAttribute('x', String(padLeft - 8));
      label.setAttribute('y', String(y + 3.5));
      label.setAttribute('text-anchor', 'end');
      label.setAttribute('class', 'chart-axis-label');
      label.textContent = labelVal + 'm';
      svg.appendChild(label);
    }

    for (let h = 0; h < 24; h++) {
      const entry = hourly[h];
      const slotX = padLeft + h * colWidth;
      const barX = slotX + (colWidth - barWidth) / 2;
      const colCenterX = slotX + colWidth / 2;

      const gGroup = document.createElementNS(SVG_NS, 'g');
      gGroup.setAttribute('class', 'chart-hour-group');
      gGroup.setAttribute('tabindex', '0');
      gGroup.setAttribute(
        'aria-label',
        formatHourRangeLabel(h) +
          ': ' +
          formatChartMins(entry.active_secs) +
          ' active, ' +
          formatChartMins(entry.wifi_secs) +
          ' on Wi-Fi'
      );

      // Hover slot highlight
      const slotBg = document.createElementNS(SVG_NS, 'rect');
      slotBg.setAttribute('x', String(slotX + 1));
      slotBg.setAttribute('y', String(padTop));
      slotBg.setAttribute('width', String(colWidth - 2));
      slotBg.setAttribute('height', String(plotHeight));
      slotBg.setAttribute('rx', '4');
      slotBg.setAttribute('class', 'chart-bar-slot-bg');
      gGroup.appendChild(slotBg);

      const otherSecs = Math.max(
        0,
        entry.active_secs - entry.gaming_secs - entry.browser_secs
      );

      const segments = [
        { secs: entry.gaming_secs, color: 'var(--accent-amber)' },
        { secs: entry.browser_secs, color: 'var(--accent-cobalt)' },
        { secs: otherSecs, color: 'var(--accent-slate)' },
      ].filter(function (seg) {
        return seg.secs > 0;
      });

      if (segments.length === 0) {
        const emptyTick = document.createElementNS(SVG_NS, 'rect');
        emptyTick.setAttribute('x', String(barX));
        emptyTick.setAttribute('y', String(baseY - 2));
        emptyTick.setAttribute('width', String(barWidth));
        emptyTick.setAttribute('height', '2');
        emptyTick.setAttribute('rx', '1');
        emptyTick.setAttribute('fill', 'var(--chart-empty)');
        gGroup.appendChild(emptyTick);
      } else {
        let cursorY = baseY;
        for (let sIdx = 0; sIdx < segments.length; sIdx++) {
          const seg = segments[sIdx];
          let segH = (seg.secs / maxSecs) * plotHeight;
          if (segH < 2) segH = 2;
          const topY = Math.max(padTop, cursorY - segH);
          const actualH = cursorY - topY;
          const isTop = sIdx === segments.length - 1;

          if (isTop) {
            const path = document.createElementNS(SVG_NS, 'path');
            path.setAttribute('d', roundedTopRectPath(barX, topY, barWidth, actualH, 3));
            path.setAttribute('fill', seg.color);
            gGroup.appendChild(path);
          } else {
            const rect = document.createElementNS(SVG_NS, 'rect');
            rect.setAttribute('x', String(barX));
            rect.setAttribute('y', String(topY));
            rect.setAttribute('width', String(barWidth));
            rect.setAttribute('height', String(actualH));
            rect.setAttribute('fill', seg.color);
            gGroup.appendChild(rect);
          }
          cursorY = topY;
        }
      }

      // X-axis label
      const xLabel = document.createElementNS(SVG_NS, 'text');
      xLabel.setAttribute('x', String(colCenterX));
      xLabel.setAttribute('y', String(baseY + 17));
      xLabel.setAttribute('text-anchor', 'middle');
      xLabel.setAttribute(
        'class',
        h % 2 === 1 ? 'chart-axis-label chart-hour-odd' : 'chart-axis-label'
      );
      xLabel.textContent = formatHourShort(h);
      gGroup.appendChild(xLabel);

      // Full-height transparent hit area
      const hit = document.createElementNS(SVG_NS, 'rect');
      hit.setAttribute('x', String(slotX));
      hit.setAttribute('y', String(padTop));
      hit.setAttribute('width', String(colWidth));
      hit.setAttribute('height', String(plotHeight + 22));
      hit.setAttribute('class', 'chart-bar-hit');
      gGroup.appendChild(hit);

      gGroup.addEventListener('mouseenter', function () {
        showHourTooltip(entry, colCenterX);
      });
      gGroup.addEventListener('focus', function () {
        showHourTooltip(entry, colCenterX);
      });
      gGroup.addEventListener('mouseleave', function () {
        if (state.selectedHour !== entry.hour) {
          hideHourTooltip();
        }
      });
      gGroup.addEventListener('blur', function () {
        if (state.selectedHour !== entry.hour) {
          hideHourTooltip();
        }
      });
      gGroup.addEventListener('click', function (ev) {
        ev.stopPropagation();
        if (state.selectedHour === entry.hour && !els.chartTooltip.hidden) {
          hideHourTooltip();
        } else {
          const prev = els.hourlyChartSvg.querySelector('.chart-hour-group.is-selected');
          if (prev) prev.classList.remove('is-selected');
          state.selectedHour = entry.hour;
          gGroup.classList.add('is-selected');
          showHourTooltip(entry, colCenterX);
        }
      });

      svg.appendChild(gGroup);
    }
  }

  function renderRecentSessions() {
    const sum = state.summary;
    const rawSessions = Array.isArray(sum && sum.recent_sessions) ? sum.recent_sessions : [];

    // Sort newest first safely
    const sessions = rawSessions.slice().sort(function (a, b) {
      const ta = Date.parse(a.end || a.start || '') || 0;
      const tb = Date.parse(b.end || b.start || '') || 0;
      return tb - ta;
    });

    els.sessionsCount.textContent =
      sessions.length === 1 ? '1 session' : sessions.length + ' sessions';

    clearChildren(els.sessionsList);

    if (sessions.length === 0) {
      const empty = createEl('div', 'empty-state');
      empty.appendChild(createEl('p', '', 'No recent focus sessions logged for this date.'));
      els.sessionsList.appendChild(empty);
      return;
    }

    for (let i = 0; i < sessions.length; i++) {
      const sess = sessions[i];
      const tone = categoryToneClass(sess.category);
      const row = createEl('div', 'session-row');

      const left = createEl('div', 'session-left');
      left.appendChild(createEl('span', 'session-dot ' + tone));

      const main = createEl('div', 'session-main');
      const appLine = createEl('div', 'session-app-line');
      appLine.appendChild(createEl('span', 'session-app', sess.app || 'Unknown'));
      if (sess.domain) {
        appLine.appendChild(createEl('span', 'session-domain-tag', sess.domain));
      }
      main.appendChild(appLine);
      main.appendChild(
        createEl('div', 'session-time', formatTimeRange(sess.start, sess.end))
      );

      left.appendChild(main);

      const right = createEl('div', 'session-right');
      right.appendChild(
        createEl('span', 'session-duration', formatDurationMS(sess.duration_sec))
      );

      if (sess.on_wifi) {
        const wifiLabel = sess.wifi_ssid ? 'Wi-Fi · ' + sess.wifi_ssid : 'Wi-Fi';
        right.appendChild(createEl('span', 'wifi-tag is-wifi', wifiLabel));
      } else {
        right.appendChild(createEl('span', 'wifi-tag is-offline', 'No Wi-Fi'));
      }

      row.appendChild(left);
      row.appendChild(right);
      els.sessionsList.appendChild(row);
    }
  }

  function renderTailscaleCard() {
    const st = state.status;
    clearChildren(els.portalUrlsList);

    if (!st) {
      els.tailscaleStatePill.textContent = 'Unavailable';
      els.tailscaleStatePill.className = 'status-pill is-muted';
      return;
    }

    if (st.tailscale_online) {
      els.tailscaleStatePill.textContent = 'Connected';
      els.tailscaleStatePill.className = 'status-pill is-online';
      els.tailscaleSubtitle.textContent = st.tailscale_ip
        ? 'Tailscale IP ' + st.tailscale_ip
        : 'Tailscale network active';
      els.tailscaleNote.textContent =
        'Open a Tailscale link above from any phone, tablet, or computer signed into the same Tailscale network.';
    } else {
      els.tailscaleStatePill.textContent = 'Offline';
      els.tailscaleStatePill.className = 'status-pill is-offline';
      els.tailscaleSubtitle.textContent = 'Tailscale not detected on this PC';
      els.tailscaleNote.textContent =
        'Start Tailscale on this PC to get a remote Tailscale IP or MagicDNS link for your phone or another computer.';
    }

    let urls = Array.isArray(st.portal_urls) ? st.portal_urls.filter(Boolean) : [];
    if (urls.length === 0) {
      const port = st.port || 8787;
      urls = ['http://localhost:' + port];
    }

    for (let i = 0; i < urls.length; i++) {
      const rawUrl = String(urls[i]);
      const safeUrl = sanitizeHttpUrl(rawUrl);
      if (!safeUrl) continue;

      const row = createEl('div', 'portal-url-row');
      const info = createEl('div', 'portal-url-info');
      info.appendChild(
        createEl('span', 'portal-url-label', classifyPortalUrl(safeUrl, st))
      );

      const link = createEl('a', 'portal-url-link', rawUrl);
      link.setAttribute('href', safeUrl);
      link.setAttribute('target', '_blank');
      link.setAttribute('rel', 'noopener noreferrer');
      info.appendChild(link);

      const copyBtn = createEl('button', 'btn-copy', 'Copy Link');
      copyBtn.type = 'button';
      copyBtn.setAttribute('aria-label', 'Copy ' + rawUrl);
      copyBtn.addEventListener('click', async function () {
        const ok = await copyText(rawUrl);
        if (ok) {
          copyBtn.textContent = 'Copied!';
          copyBtn.classList.add('is-copied');
          setTimeout(function () {
            copyBtn.textContent = 'Copy Link';
            copyBtn.classList.remove('is-copied');
          }, 1800);
        }
      });

      row.appendChild(info);
      row.appendChild(copyBtn);
      els.portalUrlsList.appendChild(row);
    }
  }

  /* ---------------- Wave 2: Limits, Website Controls & Settings Rendering ---------------- */

  function renderLimitsAndRulesSection() {
    renderExaminatorCard();
    renderAppLimitsCard();
    renderWebsiteRulesCard();
  }

  function renderExaminatorCard() {
    if (!els.examinatorStatePill) return;
    const rules = state.rules || {};
    const ex = rules.examinator || {};
    const enabled = Boolean(ex.enabled);
    const unlocked = Boolean(ex.unlocked_today);
    const tempRemSecs = Math.max(0, Number(ex.temp_unlock_remaining_seconds) || 0);
    const tempUnlocked = tempRemSecs > 0;
    const locked = Boolean(ex.locked);
    const qEarned = Math.max(0, Number(ex.questions_earned) || 0);
    const qMax = Math.max(1, Number(ex.max_questions_per_day) || 5);
    const minsPerQ = Math.max(1, Number(ex.minutes_per_question) || 60);
    const maxDailyMins = Math.max(1, Number(ex.max_daily_minutes) || 300);
    const effectiveMins = Math.max(0, Number(ex.effective_limit_minutes) || 0);
    const usedSecs = Math.max(0, Number(ex.used_seconds) || 0);
    const remSecs = Math.max(0, Number(ex.remaining_seconds) || 0);

    els.toggleExaminatorEnabled.checked = enabled;
    els.toggleExaminatorEnabled.setAttribute('aria-checked', enabled ? 'true' : 'false');

    if (!enabled) {
      els.examinatorStatePill.textContent = 'Paused';
      els.examinatorStatePill.className = 'status-pill is-muted';
      els.examinatorSubtitle.textContent =
        'Off — toggle ON to require Examinator questions (' + minsPerQ + 'm/question, max ' + formatDurationHM(maxDailyMins * 60) + '/day)';
    } else if (unlocked) {
      els.examinatorStatePill.textContent = 'Unlocked Today';
      els.examinatorStatePill.className = 'status-pill is-online';
      els.examinatorSubtitle.textContent = 'Unlocked for today by parent override';
    } else if (tempUnlocked) {
      els.examinatorStatePill.textContent = 'PIN Unlock (' + formatDurationHM(tempRemSecs) + ')';
      els.examinatorStatePill.className = 'status-pill is-online';
      els.examinatorSubtitle.textContent = 'Temporary override active — re-locks in ' + formatDurationHM(tempRemSecs);
    } else if (locked) {
      els.examinatorStatePill.textContent = 'Locked';
      els.examinatorStatePill.className = 'status-pill is-error';
      els.examinatorSubtitle.textContent =
        effectiveMins === 0
          ? 'Locked until Examinator questions are passed (' + qEarned + '/' + qMax + ' today)'
          : 'Locked — today\'s earned screen time (' + formatDurationHM(effectiveMins * 60) + ') is used up';
    } else {
      els.examinatorStatePill.textContent = 'Active';
      els.examinatorStatePill.className = 'status-pill is-teal';
      els.examinatorSubtitle.textContent =
        formatDurationHM(remSecs) + ' earned screen time left today (' + qEarned + '/' + qMax + ' questions)';
    }

    els.examinatorQuestionsText.textContent = qEarned + ' / ' + qMax;
    els.examinatorEarnedText.textContent = formatDurationHM(effectiveMins * 60);
    els.examinatorUsedText.textContent = formatDurationHM(usedSecs);
    els.examinatorRemainingText.textContent = unlocked
      ? 'Unlocked'
      : tempUnlocked
        ? formatDurationHM(tempRemSecs) + ' (PIN)'
        : formatDurationHM(remSecs);

    let barPct = 0;
    let barClass = 'progress-fill limit-progress-fill is-muted';
    if (unlocked) {
      barPct = 100;
      barClass = 'progress-fill limit-progress-fill is-unlocked';
    } else if (effectiveMins > 0) {
      barPct = Math.min(100, Math.max(0, (usedSecs / (effectiveMins * 60)) * 100));
      if (locked) {
        barClass = 'progress-fill limit-progress-fill is-exceeded';
      } else if (barPct >= 80) {
        barClass = 'progress-fill limit-progress-fill is-warn';
      } else {
        barClass = 'progress-fill limit-progress-fill is-ok';
      }
    } else if (enabled && locked) {
      barPct = 100;
      barClass = 'progress-fill limit-progress-fill is-exceeded';
    }
    els.examinatorProgressFill.className = barClass;
    els.examinatorProgressFill.style.width = barPct + '%';

    els.btnExaminatorUnlock.textContent = unlocked ? 'Re-lock' : 'Unlock Today';

    if (els.examinatorTomorrowBanner && els.examinatorTomorrowText) {
      const tom = ex.tomorrow || {};
      const tomDate = tom.date || ex.target_date || '';
      const tomQ = Math.max(0, Number(tom.questions_earned) || 0);
      const tomMins = Math.max(0, Number(tom.earned_minutes) || 0) + Math.max(0, Number(tom.bonus_minutes) || 0);
      const dateSuffix = tomDate ? ' (' + tomDate + ')' : '';
      if (tomQ > 0 || tomMins > 0) {
        els.examinatorTomorrowBanner.classList.add('has-banked');
        els.examinatorTomorrowText.textContent =
          'Tomorrow' + dateSuffix + ': ' + formatDurationHM(tomMins * 60) + ' banked (' + tomQ + ' / ' + qMax + ' questions)';
        if (els.btnExaminatorResetTomorrow) {
          els.btnExaminatorResetTomorrow.hidden = false;
        }
      } else {
        els.examinatorTomorrowBanner.classList.remove('has-banked');
        els.examinatorTomorrowText.textContent =
          'Tomorrow' + dateSuffix + ': 0m banked (0 / ' + qMax + ' questions)';
        if (els.btnExaminatorResetTomorrow) {
          els.btnExaminatorResetTomorrow.hidden = true;
        }
      }
    }

    const lastPing = formatTimestampShort(ex.last_ping_at);
    if (lastPing) {
      const msgPart = ex.last_message ? ' · ' + ex.last_message : '';
      els.examinatorLastPing.textContent = 'Last ping: ' + lastPing + msgPart;
    } else {
      els.examinatorLastPing.textContent = 'No Examinator ping yet today';
    }

    const activeEl = document.activeElement;
    const editingForm = els.examinatorConfigForm && els.examinatorConfigForm.contains(activeEl);
    if (!state.examinatorDirty && !editingForm) {
      els.inputExaminatorMaxQ.value = String(qMax);
      els.inputExaminatorMinsPerQ.value = String(minsPerQ);
      els.inputExaminatorMaxMins.value = String(maxDailyMins);
      els.inputExaminatorReminder.value = String(
        typeof ex.reminder_interval_minutes === 'number' ? ex.reminder_interval_minutes : 30
      );
      els.selectExaminatorLockAction.value =
        ex.lock_action === 'lock_screen' ? 'lock_screen' : 'close_apps';
      els.inputExaminatorUrl.value = ex.examinator_url || '';
      els.inputExaminatorExempt.value = Array.isArray(ex.exempt_apps)
        ? ex.exempt_apps.join(', ')
        : 'Examinator, ScreenTime Portal';
      els.inputExaminatorSecret.value = '';
      els.inputExaminatorSecret.placeholder = ex.has_webhook_secret
        ? 'Secret set (enter new value to replace)'
        : 'Optional shared secret';
    }
    els.btnClearExaminatorSecret.hidden = !ex.has_webhook_secret;

    const port = (state.status && state.status.port) || 8787;
    els.examinatorEndpointCode.textContent = 'POST http://127.0.0.1:' + port + '/api/examinator/ping';
  }

  function updateTrackedAppsDatalist(limits) {
    const seen = new Set();
    const names = [];
    const defaults = ['Roblox', 'Minecraft', 'Discord', 'Comet', 'Google Chrome'];
    const summaryApps = Array.isArray(state.summary && state.summary.apps)
      ? state.summary.apps
      : [];

    function addCandidate(rawName) {
      const clean = String(rawName || '').trim();
      if (!clean) return;
      const key = clean.toLowerCase();
      if (seen.has(key)) return;
      seen.add(key);
      names.push(clean);
    }

    for (let i = 0; i < summaryApps.length; i++) {
      addCandidate(summaryApps[i] && summaryApps[i].name);
    }
    for (let i = 0; i < limits.length; i++) {
      addCandidate(limits[i] && limits[i].app);
    }
    for (let i = 0; i < defaults.length; i++) {
      addCandidate(defaults[i]);
    }

    const sig = names.join('\n');
    if (sig === state.datalistSignature) return;
    state.datalistSignature = sig;

    clearChildren(els.trackedAppsDatalist);
    for (let i = 0; i < names.length; i++) {
      const opt = document.createElement('option');
      opt.value = names[i];
      els.trackedAppsDatalist.appendChild(opt);
    }
  }

  function renderAppLimitsCard() {
    const rules = state.rules || {};
    const enforced = typeof rules.enforcement_enabled === 'boolean' ? rules.enforcement_enabled : true;
    const limits = Array.isArray(rules.app_limits) ? rules.app_limits : [];

    els.toggleEnforcement.checked = enforced;
    els.toggleEnforcement.setAttribute('aria-checked', enforced ? 'true' : 'false');
    els.appLimitsSubtitle.textContent = enforced
      ? 'Enforcement active — closes apps when daily time runs out'
      : 'Enforcement paused — limits are tracked without closing apps';

    updateTrackedAppsDatalist(limits);
    clearChildren(els.appLimitsList);

    if (limits.length === 0) {
      const empty = createEl('div', 'empty-state');
      empty.appendChild(
        createEl('p', '', 'No app time limits set yet. Add an app above to set a daily limit.')
      );
      els.appLimitsList.appendChild(empty);
      return;
    }

    for (let i = 0; i < limits.length; i++) {
      const lim = limits[i];
      const enabled = Boolean(lim.enabled);
      const unlocked = Boolean(lim.unlocked_today);
      const exceeded = Boolean(lim.exceeded);
      const effectiveMins = Math.max(1, Number(lim.effective_limit_minutes) || Number(lim.daily_minutes) || 1);
      const bonusMins = Math.max(0, Number(lim.bonus_minutes) || 0);
      const usedSecs = Math.max(0, Number(lim.used_seconds) || 0);
      const remSecs = Math.max(0, Number(lim.remaining_seconds) || 0);
      const usedMinsText = formatMinutesNumber(usedSecs, lim.used_minutes);
      const pct = Math.min(100, Math.max(0, (usedSecs / (effectiveMins * 60)) * 100));

      let rowClass = 'limit-row';
      let pillText = 'Remaining';
      let pillClass = 'limit-status-pill is-remaining';
      let barClass = pct >= 80 ? 'progress-fill limit-progress-fill is-warn' : 'progress-fill limit-progress-fill is-ok';
      let rightMeta = formatDurationHM(remSecs) + ' left';

      if (!enabled) {
        rowClass += ' is-disabled';
        pillText = 'Paused';
        pillClass = 'limit-status-pill is-muted';
        barClass = 'progress-fill limit-progress-fill is-muted';
        rightMeta = 'Limit paused';
      } else if (unlocked) {
        pillText = 'Unlocked Today';
        pillClass = 'limit-status-pill is-unlocked';
        barClass = 'progress-fill limit-progress-fill is-unlocked';
        rightMeta = 'Unlocked for today';
      } else if (exceeded) {
        rowClass += ' is-exceeded';
        pillText = 'Limit Reached';
        pillClass = 'limit-status-pill is-exceeded';
        barClass = 'progress-fill limit-progress-fill is-exceeded';
        rightMeta = 'Daily limit reached';
      }

      const row = createEl('div', rowClass);

      const top = createEl('div', 'limit-row-top');
      const identity = createEl('div', 'limit-identity');
      const mono = createEl('div', 'monogram', buildMonogram(lim.app));
      mono.setAttribute('aria-hidden', 'true');
      mono.style.background = 'var(--accent-teal-soft)';
      mono.style.color = 'var(--accent-teal-text)';

      const titleLine = createEl('div', 'limit-title-line');
      titleLine.appendChild(createEl('span', 'row-title', lim.app || 'Unknown App'));
      titleLine.appendChild(createEl('span', pillClass, pillText));

      identity.appendChild(mono);
      identity.appendChild(titleLine);

      const switchWrap = createEl('label', 'switch-control is-compact');
      const switchInput = document.createElement('input');
      switchInput.type = 'checkbox';
      switchInput.className = 'switch-input';
      switchInput.checked = enabled;
      switchInput.setAttribute('role', 'switch');
      switchInput.setAttribute('aria-checked', enabled ? 'true' : 'false');
      switchInput.setAttribute('aria-label', 'Enable limit for ' + lim.app);
      switchInput.addEventListener('change', function () {
        submitAppLimitAction(
          {
            action: 'upsert',
            app: lim.app,
            daily_minutes: Number(lim.daily_minutes) || effectiveMins,
            enabled: Boolean(switchInput.checked),
          },
          switchInput,
          function () {
            switchInput.checked = enabled;
          }
        );
      });
      const switchTrack = createEl('span', 'switch-track');
      switchTrack.setAttribute('aria-hidden', 'true');
      switchTrack.appendChild(createEl('span', 'switch-thumb'));
      switchWrap.appendChild(switchInput);
      switchWrap.appendChild(switchTrack);

      top.appendChild(identity);
      top.appendChild(switchWrap);

      const metaRow = createEl('div', 'limit-meta-row');
      const usageText =
        usedMinsText +
        ' / ' +
        effectiveMins +
        ' min' +
        (bonusMins > 0 ? ' (+' + bonusMins + 'm bonus)' : '');
      metaRow.appendChild(createEl('span', '', usageText));
      metaRow.appendChild(createEl('span', '', rightMeta));

      const track = createEl('div', 'progress-track');
      const fill = createEl('div', barClass);
      fill.style.width = (usedSecs > 0 ? Math.max(pct, 2) : 0) + '%';
      track.appendChild(fill);

      const actionsRow = createEl('div', 'limit-actions-row');
      const bonusBtn = createEl('button', 'btn-chip-action', '+15m');
      bonusBtn.type = 'button';
      bonusBtn.setAttribute('aria-label', 'Add 15 bonus minutes for ' + lim.app);
      bonusBtn.addEventListener('click', function () {
        submitAppLimitAction(
          { action: 'bonus', app: lim.app, bonus_minutes: 15 },
          bonusBtn
        );
      });

      const unlockBtn = createEl(
        'button',
        'btn-chip-action',
        unlocked ? 'Re-lock' : 'Unlock Today'
      );
      unlockBtn.type = 'button';
      unlockBtn.addEventListener('click', function () {
        submitAppLimitAction(
          { action: unlocked ? 'relock_today' : 'unlock_today', app: lim.app },
          unlockBtn
        );
      });

      const delBtn = createEl('button', 'btn-chip-danger', 'Remove');
      delBtn.type = 'button';
      delBtn.setAttribute('aria-label', 'Remove limit for ' + lim.app);
      delBtn.addEventListener('click', function () {
        submitAppLimitAction({ action: 'delete', app: lim.app }, delBtn);
      });

      actionsRow.appendChild(bonusBtn);
      actionsRow.appendChild(unlockBtn);
      actionsRow.appendChild(delBtn);

      row.appendChild(top);
      row.appendChild(metaRow);
      row.appendChild(track);
      row.appendChild(actionsRow);
      els.appLimitsList.appendChild(row);
    }
  }

  function renderDomainChips(containerEl, countEl, domains, variantClass) {
    clearChildren(containerEl);
    const list = Array.isArray(domains) ? domains : [];
    countEl.textContent = String(list.length);

    if (list.length === 0) {
      containerEl.appendChild(
        createEl(
          'span',
          'domain-chips-empty',
          variantClass === 'is-blocked' ? 'No disallowed sites' : 'No allowed sites'
        )
      );
      return;
    }

    for (let i = 0; i < list.length; i++) {
      const domain = list[i];
      const chip = createEl('span', 'domain-chip ' + variantClass);
      chip.appendChild(createEl('span', 'domain-chip-text', domain));

      const removeBtn = createEl('button', 'domain-chip-remove', '×');
      removeBtn.type = 'button';
      removeBtn.setAttribute('aria-label', 'Remove ' + domain);
      removeBtn.title = 'Remove ' + domain;
      removeBtn.addEventListener('click', function () {
        submitWebsiteRule({ action: 'remove', domain: domain }, removeBtn);
      });

      chip.appendChild(removeBtn);
      containerEl.appendChild(chip);
    }
  }

  function renderWebsiteRulesCard() {
    const st = state.status;
    const rules = state.rules || {};
    const extActive = Boolean(st && st.extension_active);

    if (extActive) {
      els.rulesExtHint.className = 'rules-ext-hint is-active';
      els.rulesExtHintText.textContent =
        'Comet/Chrome/Edge companion extension active — website & Shorts restrictions are enforced live.';
    } else {
      els.rulesExtHint.className = 'rules-ext-hint is-inactive';
      els.rulesExtHintText.textContent =
        'Companion extension not active yet. Load C:\\Program Files\\ScreenTimePortal\\browser-extension in Comet, Chrome, or Edge to enforce website & Shorts rules.';
    }

    const urlRules = Array.isArray(rules.url_rules) ? rules.url_rules : [];
    let shortsRule = null;
    let reelsRule = null;
    const customRules = [];

    for (let i = 0; i < urlRules.length; i++) {
      const r = urlRules[i];
      if (!r) continue;
      if (r.id === 'youtube-shorts') {
        shortsRule = r;
      } else if (r.id === 'instagram-reels') {
        reelsRule = r;
      } else {
        customRules.push(r);
      }
    }

    const shortsBlocked =
      typeof rules.block_youtube_shorts === 'boolean'
        ? rules.block_youtube_shorts
        : Boolean(shortsRule && shortsRule.blocked);
    els.toggleYoutubeShorts.checked = shortsBlocked;
    els.toggleYoutubeShorts.setAttribute('aria-checked', shortsBlocked ? 'true' : 'false');

    const reelsBlocked = Boolean(reelsRule && reelsRule.blocked);
    els.toggleInstagramReels.checked = reelsBlocked;
    els.toggleInstagramReels.setAttribute('aria-checked', reelsBlocked ? 'true' : 'false');

    const aislopBlocked = Boolean(rules.block_youtube_aislop);
    if (els.toggleYoutubeAislop) {
      els.toggleYoutubeAislop.checked = aislopBlocked;
      els.toggleYoutubeAislop.setAttribute('aria-checked', aislopBlocked ? 'true' : 'false');
    }
    renderAiSListSubpanel(rules);

    clearChildren(els.urlRulesList);
    if (customRules.length === 0) {
      els.urlRulesList.appendChild(
        createEl('p', 'url-rules-empty', 'No custom path rules added yet.')
      );
    } else {
      for (let i = 0; i < customRules.length; i++) {
        const rule = customRules[i];
        const row = createEl('div', 'url-rule-row');
        const meta = createEl('div', 'url-rule-meta');
        meta.appendChild(
          createEl('span', 'url-rule-label', rule.label || (rule.domain + rule.path_prefix))
        );
        meta.appendChild(
          createEl('span', 'url-rule-pattern', (rule.domain || '') + (rule.path_prefix || ''))
        );

        const actions = createEl('div', 'url-rule-actions');
        const toggleBtn = createEl(
          'button',
          rule.blocked ? 'btn-chip-danger' : 'btn-chip-action',
          rule.blocked ? 'Restricted' : 'Allowed'
        );
        toggleBtn.type = 'button';
        toggleBtn.setAttribute(
          'aria-label',
          (rule.blocked ? 'Unrestrict ' : 'Restrict ') + (rule.label || rule.domain)
        );
        toggleBtn.addEventListener('click', function () {
          submitUrlRuleAction(
            { action: 'toggle', id: rule.id, blocked: !rule.blocked },
            toggleBtn
          );
        });
        actions.appendChild(toggleBtn);

        if (!rule.builtin) {
          const delBtn = createEl('button', 'btn-chip-danger', '×');
          delBtn.type = 'button';
          delBtn.setAttribute('aria-label', 'Delete rule ' + (rule.label || rule.id));
          delBtn.title = 'Delete rule';
          delBtn.addEventListener('click', function () {
            submitUrlRuleAction({ action: 'delete', id: rule.id }, delBtn);
          });
          actions.appendChild(delBtn);
        }

        row.appendChild(meta);
        row.appendChild(actions);
        els.urlRulesList.appendChild(row);
      }
    }

    const mode = rules.website_mode === 'allowlist' ? 'allowlist' : 'blocklist';
    const segBtns = els.toggleWebsiteMode.querySelectorAll('.seg-btn');
    for (let i = 0; i < segBtns.length; i++) {
      const btn = segBtns[i];
      const active = btn.getAttribute('data-mode') === mode;
      btn.classList.toggle('is-active', active);
      btn.setAttribute('aria-pressed', active ? 'true' : 'false');
    }
    els.websiteModeHint.textContent =
      mode === 'allowlist'
        ? 'Allowlist mode: only allowed domains can be visited (content restrictions still apply)'
        : 'Blocklist mode: all sites allowed except disallowed domains and content restrictions';

    renderDomainChips(
      els.blockedDomainsList,
      els.blockedDomainsCount,
      rules.blocked_domains,
      'is-blocked'
    );
    renderDomainChips(
      els.allowedDomainsList,
      els.allowedDomainsCount,
      rules.allowed_domains,
      'is-allowed'
    );
  }

  function renderAiSListSubpanel(rules) {
    if (!els.aislistStatusText || !els.aislistExemptList) return;
    const status = (rules && rules.aislist_status) || null;
    const parts = [];
    if (status && typeof status.channel_count === 'number' && status.channel_count > 0) {
      parts.push(status.channel_count.toLocaleString() + ' channels');
    }
    if (status && status.syncing) {
      parts.push('Syncing from GitHub…');
    } else if (status && status.source === 'github') {
      const syncedAt = formatTimestampShort(status.last_synced_at);
      parts.push(syncedAt ? 'Synced from GitHub · ' + syncedAt : 'Synced from GitHub');
    } else if (status && status.source === 'bundled') {
      parts.push('Bundled snapshot (GitHub refresh pending)');
    } else {
      parts.push('Ready');
    }
    if (status && status.last_error) {
      parts.push('Last sync failed: ' + status.last_error);
      els.aislistStatusText.className = 'aislist-status-text is-error';
    } else {
      els.aislistStatusText.className = 'aislist-status-text';
    }
    els.aislistStatusText.textContent = parts.join(' · ');

    if (els.btnRefreshAislist) {
      els.btnRefreshAislist.disabled = Boolean(status && status.syncing);
    }

    clearChildren(els.aislistExemptList);
    const exempt = Array.isArray(rules && rules.aislist_exempt_channels)
      ? rules.aislist_exempt_channels
      : [];
    if (exempt.length === 0) {
      els.aislistExemptList.appendChild(
        createEl('span', 'domain-chips-empty', 'No exempted channels (e.g. @raywilliamjohnson)')
      );
      return;
    }
    for (let i = 0; i < exempt.length; i++) {
      const channel = exempt[i];
      const chip = createEl('span', 'domain-chip is-allowed');
      chip.appendChild(createEl('span', 'domain-chip-text', channel));

      const removeBtn = createEl('button', 'domain-chip-remove', '×');
      removeBtn.type = 'button';
      removeBtn.setAttribute('aria-label', 'Remove exemption for ' + channel);
      removeBtn.title = 'Remove exemption';
      removeBtn.addEventListener('click', function () {
        submitAiSListExemptAction({ action: 'remove', channel: channel }, removeBtn);
      });

      chip.appendChild(removeBtn);
      els.aislistExemptList.appendChild(chip);
    }
  }

  function renderSettingsCard() {
    const s = state.settings;
    const st = state.status;

    const rawVer = (s && s.version) || (st && st.version) || '1.2.1';
    els.settingsVersion.textContent = formatVersionLabel(rawVer);

    const installDir = (s && s.install_dir) || (st && st.install_dir) || '';
    const inProgramFiles = s
      ? Boolean(s.installed_in_program_files)
      : Boolean(st && st.installed_in_program_files);
    if (installDir) {
      els.settingsInstallPath.textContent = inProgramFiles
        ? installDir
        : installDir + ' (Portable)';
    } else {
      els.settingsInstallPath.textContent = 'Portable mode';
    }

    const autoUp = s ? Boolean(s.auto_update) : Boolean(st && st.auto_update);
    els.toggleAutoUpdate.checked = autoUp;
    els.toggleAutoUpdate.setAttribute('aria-checked', autoUp ? 'true' : 'false');

    if (!state.updateUrlDirty && document.activeElement !== els.inputUpdateUrl) {
      els.inputUpdateUrl.value = (s && s.update_url) || '';
    }

    const up = (s && s.update_state) || null;
    const upStatus = up && up.status ? String(up.status) : 'idle';
    let badgeText = 'Idle';
    let badgeClass = 'status-pill is-muted';
    let defaultText = 'Update check has not run yet.';

    switch (upStatus) {
      case 'checking':
        badgeText = 'Checking';
        badgeClass = 'status-pill is-teal';
        defaultText = 'Checking update feed…';
        break;
      case 'up_to_date':
        badgeText = 'Up to Date';
        badgeClass = 'status-pill is-online';
        defaultText = 'You are running the latest version.';
        break;
      case 'update_available':
        badgeText = 'Update Available';
        badgeClass = 'status-pill is-offline';
        defaultText = 'A newer version is ready to install.';
        break;
      case 'unconfigured':
        badgeText = 'Not Configured';
        badgeClass = 'status-pill is-muted';
        defaultText = 'Add an Update Feed URL below to enable update checks.';
        break;
      case 'downloading':
        badgeText = 'Downloading';
        badgeClass = 'status-pill is-teal';
        defaultText = 'Downloading update package…';
        break;
      case 'applied':
        badgeText = 'Applied';
        badgeClass = 'status-pill is-online';
        defaultText = 'Update applied. Restarting ScreenTime Portal…';
        break;
      case 'error':
        badgeText = 'Error';
        badgeClass = 'status-pill is-error';
        defaultText = 'Update check failed.';
        break;
      default:
        break;
    }

    els.updateStatusBadge.textContent = badgeText;
    els.updateStatusBadge.className = badgeClass;

    const parts = [];
    if (up && up.update_available && up.latest_version) {
      parts.push(formatVersionLabel(up.latest_version) + ' available');
    }
    if (up && up.message) {
      parts.push(up.message);
    } else {
      parts.push(defaultText);
    }
    const checkedLabel = up ? formatTimestampShort(up.last_checked_at) : '';
    if (checkedLabel) {
      parts.push('Last checked ' + checkedLabel);
    }
    els.updateStatusText.textContent = parts.join(' · ');

    const canApply = Boolean(up && up.update_available === true);
    els.btnApplyUpdate.hidden = !canApply;

    if (up && up.update_available && up.release_notes) {
      els.updateReleaseNotes.textContent = up.release_notes;
      els.updateReleaseNotes.hidden = false;
    } else {
      els.updateReleaseNotes.textContent = '';
      els.updateReleaseNotes.hidden = true;
    }
  }

  /* ---------------- Wave 2: Actions ---------------- */

  function applyUpdatedRules(newRules) {
    state.rules = newRules;
    renderLimitsAndRulesSection();
    renderAppsList();
    renderWebsitesList();
  }

  async function submitRulesPatch(patch, triggerEl, feedbackEl, revertFn) {
    clearInlineMessage(feedbackEl);
    if (triggerEl) triggerEl.disabled = true;
    try {
      const updated = await apiPostJson('/api/rules', patch);
      applyUpdatedRules(updated);
    } catch (err) {
      if (typeof revertFn === 'function') revertFn();
      if (err instanceof AuthRequiredError) {
        state.pinRequired = true;
        showPinModal('');
        return;
      }
      showInlineMessage(
        feedbackEl,
        err && err.message ? err.message : 'Unable to update rules.',
        true
      );
    } finally {
      if (triggerEl) triggerEl.disabled = false;
    }
  }

  async function submitAiSListExemptAction(payload, triggerEl) {
    clearInlineMessage(els.rulesError);
    if (triggerEl) triggerEl.disabled = true;
    try {
      const updated = await apiPostJson('/api/aislist/exempt', payload);
      applyUpdatedRules(updated);
      return true;
    } catch (err) {
      if (err instanceof AuthRequiredError) {
        state.pinRequired = true;
        showPinModal('');
        return false;
      }
      showInlineMessage(
        els.rulesError,
        err && err.message ? err.message : 'Unable to update exempted channel.',
        true
      );
      return false;
    } finally {
      if (triggerEl) triggerEl.disabled = false;
    }
  }

  async function handleRefreshAiSList() {
    clearInlineMessage(els.rulesError);
    if (els.btnRefreshAislist) {
      els.btnRefreshAislist.disabled = true;
      els.btnRefreshAislist.textContent = 'Refreshing…';
    }
    try {
      const updated = await apiPostJson('/api/aislist/refresh', {});
      applyUpdatedRules(updated);
      showInlineMessage(els.rulesError, 'AiSList blocklist refreshed from GitHub.', false);
    } catch (err) {
      if (err instanceof AuthRequiredError) {
        state.pinRequired = true;
        showPinModal('');
        return;
      }
      showInlineMessage(
        els.rulesError,
        err && err.message ? err.message : 'Unable to refresh AiSList from GitHub.',
        true
      );
    } finally {
      if (els.btnRefreshAislist) {
        els.btnRefreshAislist.disabled = false;
        els.btnRefreshAislist.textContent = 'Refresh List';
      }
    }
  }

  async function submitExaminatorAction(payload, triggerEl, successMsg, revertFn) {
    clearInlineMessage(els.examinatorFeedback);
    if (triggerEl) triggerEl.disabled = true;
    try {
      const updated = await apiPostJson('/api/rules/examinator', payload);
      state.examinatorDirty = false;
      applyUpdatedRules(updated);
      if (successMsg) {
        showInlineMessage(els.examinatorFeedback, successMsg, false);
      }
      return true;
    } catch (err) {
      if (typeof revertFn === 'function') revertFn();
      if (err instanceof AuthRequiredError) {
        state.pinRequired = true;
        showPinModal('');
        return false;
      }
      showInlineMessage(
        els.examinatorFeedback,
        err && err.message ? err.message : 'Unable to update Examinator settings.',
        true
      );
      return false;
    } finally {
      if (triggerEl) triggerEl.disabled = false;
    }
  }

  async function submitAppLimitAction(payload, triggerEl, revertFn) {
    clearInlineMessage(els.appLimitError);
    if (triggerEl) triggerEl.disabled = true;
    try {
      const updated = await apiPostJson('/api/rules/app-limit', payload);
      applyUpdatedRules(updated);
      return true;
    } catch (err) {
      if (typeof revertFn === 'function') revertFn();
      if (err instanceof AuthRequiredError) {
        state.pinRequired = true;
        showPinModal('');
        return false;
      }
      showInlineMessage(
        els.appLimitError,
        err && err.message ? err.message : 'Unable to update app limit.',
        true
      );
      return false;
    } finally {
      if (triggerEl) triggerEl.disabled = false;
    }
  }

  async function submitAiSListExemptAction(payload, triggerEl) {
    clearInlineMessage(els.rulesError);
    if (triggerEl) triggerEl.disabled = true;
    try {
      const updated = await apiPostJson('/api/aislist/exempt', payload);
      applyUpdatedRules(updated);
      return true;
    } catch (err) {
      if (err instanceof AuthRequiredError) {
        state.pinRequired = true;
        showPinModal('');
        return false;
      }
      showInlineMessage(
        els.rulesError,
        err && err.message ? err.message : 'Unable to update exempted channel.',
        true
      );
      return false;
    } finally {
      if (triggerEl) triggerEl.disabled = false;
    }
  }

  async function handleRefreshAiSList() {
    clearInlineMessage(els.rulesError);
    if (els.btnRefreshAislist) {
      els.btnRefreshAislist.disabled = true;
      els.btnRefreshAislist.textContent = 'Refreshing…';
    }
    try {
      const updated = await apiPostJson('/api/aislist/refresh', {});
      applyUpdatedRules(updated);
      showInlineMessage(els.rulesError, 'AiSList blocklist refreshed from GitHub.', false);
    } catch (err) {
      if (err instanceof AuthRequiredError) {
        state.pinRequired = true;
        showPinModal('');
        return;
      }
      showInlineMessage(
        els.rulesError,
        err && err.message ? err.message : 'Unable to refresh AiSList from GitHub.',
        true
      );
    } finally {
      if (els.btnRefreshAislist) {
        els.btnRefreshAislist.disabled = false;
        els.btnRefreshAislist.textContent = 'Refresh List';
      }
    }
  }

  async function submitWebsiteRule(payload, triggerEl) {
    clearInlineMessage(els.rulesError);
    if (triggerEl) triggerEl.disabled = true;
    try {
      const updated = await apiPostJson('/api/rules/website', payload);
      applyUpdatedRules(updated);
      return true;
    } catch (err) {
      if (err instanceof AuthRequiredError) {
        state.pinRequired = true;
        showPinModal('');
        return false;
      }
      showInlineMessage(
        els.rulesError,
        err && err.message ? err.message : 'Unable to update website rules.',
        true
      );
      return false;
    } finally {
      if (triggerEl) triggerEl.disabled = false;
    }
  }

  async function submitAiSListExemptAction(payload, triggerEl) {
    clearInlineMessage(els.rulesError);
    if (triggerEl) triggerEl.disabled = true;
    try {
      const updated = await apiPostJson('/api/aislist/exempt', payload);
      applyUpdatedRules(updated);
      return true;
    } catch (err) {
      if (err instanceof AuthRequiredError) {
        state.pinRequired = true;
        showPinModal('');
        return false;
      }
      showInlineMessage(
        els.rulesError,
        err && err.message ? err.message : 'Unable to update exempted channel.',
        true
      );
      return false;
    } finally {
      if (triggerEl) triggerEl.disabled = false;
    }
  }

  async function handleRefreshAiSList() {
    clearInlineMessage(els.rulesError);
    if (els.btnRefreshAislist) {
      els.btnRefreshAislist.disabled = true;
      els.btnRefreshAislist.textContent = 'Refreshing…';
    }
    try {
      const updated = await apiPostJson('/api/aislist/refresh', {});
      applyUpdatedRules(updated);
      showInlineMessage(els.rulesError, 'AiSList blocklist refreshed from GitHub.', false);
    } catch (err) {
      if (err instanceof AuthRequiredError) {
        state.pinRequired = true;
        showPinModal('');
        return;
      }
      showInlineMessage(
        els.rulesError,
        err && err.message ? err.message : 'Unable to refresh AiSList from GitHub.',
        true
      );
    } finally {
      if (els.btnRefreshAislist) {
        els.btnRefreshAislist.disabled = false;
        els.btnRefreshAislist.textContent = 'Refresh List';
      }
    }
  }

  async function submitUrlRuleAction(payload, triggerEl, revertFn) {
    clearInlineMessage(els.rulesError);
    if (triggerEl) triggerEl.disabled = true;
    try {
      const updated = await apiPostJson('/api/rules/url-rule', payload);
      applyUpdatedRules(updated);
      return true;
    } catch (err) {
      if (typeof revertFn === 'function') revertFn();
      if (err instanceof AuthRequiredError) {
        state.pinRequired = true;
        showPinModal('');
        return false;
      }
      showInlineMessage(
        els.rulesError,
        err && err.message ? err.message : 'Unable to update content restriction.',
        true
      );
      return false;
    } finally {
      if (triggerEl) triggerEl.disabled = false;
    }
  }

  async function submitAiSListExemptAction(payload, triggerEl) {
    clearInlineMessage(els.rulesError);
    if (triggerEl) triggerEl.disabled = true;
    try {
      const updated = await apiPostJson('/api/aislist/exempt', payload);
      applyUpdatedRules(updated);
      return true;
    } catch (err) {
      if (err instanceof AuthRequiredError) {
        state.pinRequired = true;
        showPinModal('');
        return false;
      }
      showInlineMessage(
        els.rulesError,
        err && err.message ? err.message : 'Unable to update exempted channel.',
        true
      );
      return false;
    } finally {
      if (triggerEl) triggerEl.disabled = false;
    }
  }

  async function handleRefreshAiSList() {
    clearInlineMessage(els.rulesError);
    if (els.btnRefreshAislist) {
      els.btnRefreshAislist.disabled = true;
      els.btnRefreshAislist.textContent = 'Refreshing…';
    }
    try {
      const updated = await apiPostJson('/api/aislist/refresh', {});
      applyUpdatedRules(updated);
      showInlineMessage(els.rulesError, 'AiSList blocklist refreshed from GitHub.', false);
    } catch (err) {
      if (err instanceof AuthRequiredError) {
        state.pinRequired = true;
        showPinModal('');
        return;
      }
      showInlineMessage(
        els.rulesError,
        err && err.message ? err.message : 'Unable to refresh AiSList from GitHub.',
        true
      );
    } finally {
      if (els.btnRefreshAislist) {
        els.btnRefreshAislist.disabled = false;
        els.btnRefreshAislist.textContent = 'Refresh List';
      }
    }
  }

  async function submitSettingsUpdate(autoUpdate, updateUrl, triggerEl, successMsg, revertFn) {
    clearInlineMessage(els.settingsFeedback);
    if (triggerEl) triggerEl.disabled = true;
    try {
      const updated = await apiPostJson('/api/settings', {
        auto_update: Boolean(autoUpdate),
        update_url: String(updateUrl || '').trim(),
      });
      state.settings = updated;
      state.updateUrlDirty = false;
      renderSettingsCard();
      if (successMsg) {
        showInlineMessage(els.settingsFeedback, successMsg, false);
      }
      return true;
    } catch (err) {
      if (typeof revertFn === 'function') revertFn();
      if (err instanceof AuthRequiredError) {
        state.pinRequired = true;
        showPinModal('');
        return false;
      }
      showInlineMessage(
        els.settingsFeedback,
        err && err.message ? err.message : 'Unable to save settings.',
        true
      );
      return false;
    } finally {
      if (triggerEl) triggerEl.disabled = false;
    }
  }

  async function submitAiSListExemptAction(payload, triggerEl) {
    clearInlineMessage(els.rulesError);
    if (triggerEl) triggerEl.disabled = true;
    try {
      const updated = await apiPostJson('/api/aislist/exempt', payload);
      applyUpdatedRules(updated);
      return true;
    } catch (err) {
      if (err instanceof AuthRequiredError) {
        state.pinRequired = true;
        showPinModal('');
        return false;
      }
      showInlineMessage(
        els.rulesError,
        err && err.message ? err.message : 'Unable to update exempted channel.',
        true
      );
      return false;
    } finally {
      if (triggerEl) triggerEl.disabled = false;
    }
  }

  async function handleRefreshAiSList() {
    clearInlineMessage(els.rulesError);
    if (els.btnRefreshAislist) {
      els.btnRefreshAislist.disabled = true;
      els.btnRefreshAislist.textContent = 'Refreshing…';
    }
    try {
      const updated = await apiPostJson('/api/aislist/refresh', {});
      applyUpdatedRules(updated);
      showInlineMessage(els.rulesError, 'AiSList blocklist refreshed from GitHub.', false);
    } catch (err) {
      if (err instanceof AuthRequiredError) {
        state.pinRequired = true;
        showPinModal('');
        return;
      }
      showInlineMessage(
        els.rulesError,
        err && err.message ? err.message : 'Unable to refresh AiSList from GitHub.',
        true
      );
    } finally {
      if (els.btnRefreshAislist) {
        els.btnRefreshAislist.disabled = false;
        els.btnRefreshAislist.textContent = 'Refresh List';
      }
    }
  }

  async function handleCheckUpdates() {
    clearInlineMessage(els.settingsFeedback);
    const prevText = els.btnCheckUpdate.textContent;
    els.btnCheckUpdate.disabled = true;
    els.btnCheckUpdate.textContent = 'Checking…';
    try {
      const updated = await apiPostJson('/api/update/check', {});
      state.settings = updated;
      renderSettingsCard();
      const up = updated && updated.update_state;
      if (up && up.status === 'error') {
        showInlineMessage(
          els.settingsFeedback,
          up.message || 'Update check failed.',
          true
        );
      } else if (up && up.update_available) {
        showInlineMessage(
          els.settingsFeedback,
          'Update ' + formatVersionLabel(up.latest_version) + ' is available.',
          false
        );
      } else if (up && up.message) {
        showInlineMessage(els.settingsFeedback, up.message, false);
      }
    } catch (err) {
      if (err instanceof AuthRequiredError) {
        state.pinRequired = true;
        showPinModal('');
        return;
      }
      showInlineMessage(
        els.settingsFeedback,
        err && err.message ? err.message : 'Failed to check for updates.',
        true
      );
    } finally {
      els.btnCheckUpdate.disabled = false;
      els.btnCheckUpdate.textContent = prevText;
    }
  }

  async function handleApplyUpdate() {
    clearInlineMessage(els.settingsFeedback);
    const prevText = els.btnApplyUpdate.textContent;
    els.btnApplyUpdate.disabled = true;
    els.btnApplyUpdate.textContent = 'Installing…';
    try {
      const res = await apiPostJson('/api/update/apply', {});
      showInlineMessage(
        els.settingsFeedback,
        (res && res.message) || 'Update installed. Restarting ScreenTime Portal…',
        false
      );
      if (state.settings && state.settings.update_state) {
        state.settings.update_state.status = 'applied';
        state.settings.update_state.update_available = false;
        renderSettingsCard();
      }
    } catch (err) {
      if (err instanceof AuthRequiredError) {
        state.pinRequired = true;
        showPinModal('');
        return;
      }
      showInlineMessage(
        els.settingsFeedback,
        err && err.message ? err.message : 'Failed to apply update.',
        true
      );
    } finally {
      els.btnApplyUpdate.disabled = false;
      els.btnApplyUpdate.textContent = prevText;
    }
  }

  /* ---------------- Actions & Event Wiring ---------------- */

  async function handleExportCsv() {
    const date = state.selectedDate || state.todayDate || localTodayISO();
    const url = '/api/export.csv?date=' + encodeURIComponent(date);

    try {
      const res = await fetch(url, { credentials: 'same-origin' });
      if (res.status === 401) {
        state.pinRequired = true;
        showPinModal('');
        return;
      }
      if (!res.ok) {
        throw new Error('Failed to export CSV (' + res.status + ')');
      }
      const blob = await res.blob();
      const blobUrl = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = blobUrl;
      a.download = 'screentime-' + date + '.csv';
      document.body.appendChild(a);
      a.click();
      document.body.removeChild(a);
      setTimeout(function () {
        URL.revokeObjectURL(blobUrl);
      }, 1000);
    } catch (err) {
      showErrorBanner(err && err.message ? err.message : 'Unable to export CSV.');
    }
  }

  function bindEvents() {
    els.btnThemeToggle.addEventListener('click', function () {
      applyTheme(getTheme() === 'dark' ? 'light' : 'dark');
    });

    els.btnRefresh.addEventListener('click', function () {
      loadDashboardData({ spinRefresh: true, includeSettings: true });
    });

    els.btnRetryBanner.addEventListener('click', function () {
      hideErrorBanner();
      loadDashboardData({ spinRefresh: true, includeSettings: true });
    });

    els.btnExportCsv.addEventListener('click', handleExportCsv);

    els.btnPrevDay.addEventListener('click', function () {
      const idx = state.dates.indexOf(state.selectedDate);
      if (idx !== -1 && idx < state.dates.length - 1) {
        state.selectedDate = state.dates[idx + 1];
        loadSummaryOnly();
      }
    });

    els.btnNextDay.addEventListener('click', function () {
      const idx = state.dates.indexOf(state.selectedDate);
      if (idx > 0) {
        state.selectedDate = state.dates[idx - 1];
        loadSummaryOnly();
      }
    });

    els.btnToday.addEventListener('click', function () {
      if (state.todayDate && state.selectedDate !== state.todayDate) {
        state.selectedDate = state.todayDate;
        loadSummaryOnly();
      }
    });

    els.dateSelect.addEventListener('change', function () {
      const val = els.dateSelect.value;
      if (val && val !== state.selectedDate) {
        state.selectedDate = val;
        loadSummaryOnly();
      }
    });

    els.appCategoryTabs.addEventListener('click', function (ev) {
      const btn = ev.target.closest('.cat-tab');
      if (!btn) return;
      const cat = btn.getAttribute('data-category');
      if (cat && cat !== state.appCategory) {
        state.appCategory = cat;
        renderAppsList();
      }
    });

    els.toggleWifiOnly.addEventListener('click', function (ev) {
      const btn = ev.target.closest('.seg-btn');
      if (!btn) return;
      const nextWifiOnly = btn.getAttribute('data-wifi') === '1';
      if (nextWifiOnly !== state.wifiOnly) {
        state.wifiOnly = nextWifiOnly;
        loadSummaryOnly();
      }
    });

    if (els.toggleExaminatorEnabled) {
      els.toggleExaminatorEnabled.addEventListener('change', function () {
        const prev = state.rules && state.rules.examinator ? Boolean(state.rules.examinator.enabled) : false;
        const nextVal = Boolean(els.toggleExaminatorEnabled.checked);
        submitExaminatorAction(
          { action: 'configure', enabled: nextVal },
          els.toggleExaminatorEnabled,
          nextVal ? 'Examinator enforcement enabled.' : 'Examinator enforcement paused.',
          function () {
            els.toggleExaminatorEnabled.checked = prev;
          }
        );
      });
    }

    if (els.btnExaminatorAddQ) {
      els.btnExaminatorAddQ.addEventListener('click', function () {
        submitExaminatorAction(
          { action: 'grant', questions: 1, message: 'Manual +1 question credit' },
          els.btnExaminatorAddQ,
          'Granted +1 Examinator question credit.'
        );
      });
    }

    if (els.btnExaminatorBonus30) {
      els.btnExaminatorBonus30.addEventListener('click', function () {
        submitExaminatorAction(
          { action: 'grant', bonus_minutes: 30, message: 'Manual +30m bonus' },
          els.btnExaminatorBonus30,
          'Granted +30m bonus time.'
        );
      });
    }

    if (els.btnExaminatorUnlock30) {
      els.btnExaminatorUnlock30.addEventListener('click', function () {
        submitExaminatorAction(
          { action: 'unlock_temp', temp_unlock_minutes: 30 },
          els.btnExaminatorUnlock30,
          'Unlocked all websites & apps for 30 minutes.'
        );
      });
    }

    if (els.btnExaminatorUnlock) {
      els.btnExaminatorUnlock.addEventListener('click', function () {
        const unlocked = Boolean(state.rules && state.rules.examinator && state.rules.examinator.unlocked_today);
        submitExaminatorAction(
          { action: unlocked ? 'relock_today' : 'unlock_today' },
          els.btnExaminatorUnlock,
          unlocked ? 'Re-locked Examinator allowance for today.' : 'Unlocked screen time for today.'
        );
      });
    }

    if (els.btnExaminatorReset) {
      els.btnExaminatorReset.addEventListener('click', function () {
        submitExaminatorAction(
          { action: 'reset_today' },
          els.btnExaminatorReset,
          'Reset today\'s Examinator progress to 0.'
        );
      });
    }

    if (els.btnExaminatorResetTomorrow) {
      els.btnExaminatorResetTomorrow.addEventListener('click', function () {
        const tom = state.rules && state.rules.examinator && state.rules.examinator.tomorrow;
        const tomDate = (tom && tom.date) || (state.rules && state.rules.examinator && state.rules.examinator.target_date) || '';
        if (!tomDate) return;
        submitExaminatorAction(
          { action: 'reset_today', target_date: tomDate },
          els.btnExaminatorResetTomorrow,
          'Cleared banked Examinator allowance for ' + tomDate + '.'
        );
      });
    }

    if (els.examinatorConfigForm) {
      els.examinatorConfigForm.addEventListener('input', function () {
        state.examinatorDirty = true;
        clearInlineMessage(els.examinatorFeedback);
      });

      els.examinatorConfigForm.addEventListener('submit', async function (ev) {
        ev.preventDefault();
        const maxQ = Number.parseInt(els.inputExaminatorMaxQ.value, 10);
        const minsPerQ = Number.parseInt(els.inputExaminatorMinsPerQ.value, 10);
        const maxMins = Number.parseInt(els.inputExaminatorMaxMins.value, 10);
        const remMins = Number.parseInt(els.inputExaminatorReminder.value, 10);

        if (Number.isNaN(maxQ) || maxQ < 1 || maxQ > 100) {
          showInlineMessage(els.examinatorFeedback, 'Max questions/day must be between 1 and 100.', true);
          return;
        }
        if (Number.isNaN(minsPerQ) || minsPerQ < 1 || minsPerQ > 1440) {
          showInlineMessage(els.examinatorFeedback, 'Minutes per question must be between 1 and 1440.', true);
          return;
        }
        if (Number.isNaN(maxMins) || maxMins < 1 || maxMins > 1440) {
          showInlineMessage(els.examinatorFeedback, 'Max daily minutes must be between 1 and 1440.', true);
          return;
        }
        if (Number.isNaN(remMins) || remMins < 0 || remMins > 240) {
          showInlineMessage(els.examinatorFeedback, 'Reminder interval must be between 0 and 240 minutes.', true);
          return;
        }

        const exemptApps = String(els.inputExaminatorExempt.value || '')
          .split(',')
          .map(function (s) { return s.trim(); })
          .filter(Boolean);

        const payload = {
          action: 'configure',
          max_questions_per_day: maxQ,
          minutes_per_question: minsPerQ,
          max_daily_minutes: maxMins,
          reminder_interval_minutes: remMins,
          lock_action: els.selectExaminatorLockAction.value,
          examinator_url: String(els.inputExaminatorUrl.value || '').trim(),
          exempt_apps: exemptApps,
        };
        const secretVal = String(els.inputExaminatorSecret.value || '').trim();
        if (secretVal) {
          payload.webhook_secret = secretVal;
        }

        const ok = await submitExaminatorAction(
          payload,
          els.btnSaveExaminator,
          'Examinator rules saved.'
        );
        if (ok) {
          els.inputExaminatorSecret.value = '';
        }
      });
    }

    if (els.btnClearExaminatorSecret) {
      els.btnClearExaminatorSecret.addEventListener('click', function () {
        submitExaminatorAction(
          { action: 'configure', clear_webhook_secret: true },
          els.btnClearExaminatorSecret,
          'Webhook secret cleared.'
        );
      });
    }

    if (els.btnCopyExaminatorEndpoint) {
      els.btnCopyExaminatorEndpoint.addEventListener('click', async function () {
        const port = (state.status && state.status.port) || 8787;
        const url = 'http://127.0.0.1:' + port + '/api/examinator/ping';
        const ok = await copyText(url);
        if (ok) {
          els.btnCopyExaminatorEndpoint.textContent = 'Copied!';
          els.btnCopyExaminatorEndpoint.classList.add('is-copied');
          setTimeout(function () {
            els.btnCopyExaminatorEndpoint.textContent = 'Copy Endpoint';
            els.btnCopyExaminatorEndpoint.classList.remove('is-copied');
          }, 1800);
        }
      });
    }

    els.toggleEnforcement.addEventListener('change', function () {
      const prev = state.rules ? Boolean(state.rules.enforcement_enabled) : true;
      const nextVal = Boolean(els.toggleEnforcement.checked);
      submitRulesPatch(
        { enforcement_enabled: nextVal },
        els.toggleEnforcement,
        els.appLimitError,
        function () {
          els.toggleEnforcement.checked = prev;
        }
      );
    });

    els.appLimitForm.addEventListener('submit', async function (ev) {
      ev.preventDefault();
      clearInlineMessage(els.appLimitError);

      const appName = String(els.inputLimitApp.value || '').trim();
      const rawMins = String(els.inputLimitMinutes.value || '').trim();
      const mins = Number.parseInt(rawMins, 10);

      if (!appName) {
        showInlineMessage(els.appLimitError, 'Enter an app name to set a limit.', true);
        els.inputLimitApp.focus();
        return;
      }
      if (!rawMins || Number.isNaN(mins) || mins < 1 || mins > 1440) {
        showInlineMessage(
          els.appLimitError,
          'Enter a daily limit between 1 and 1440 minutes.',
          true
        );
        els.inputLimitMinutes.focus();
        return;
      }

      const ok = await submitAppLimitAction(
        { action: 'upsert', app: appName, daily_minutes: mins, enabled: true },
        els.btnAddAppLimit
      );
      if (ok) {
        els.inputLimitApp.value = '';
      }
    });

    els.toggleYoutubeShorts.addEventListener('change', function () {
      const prev = state.rules ? Boolean(state.rules.block_youtube_shorts) : false;
      const nextVal = Boolean(els.toggleYoutubeShorts.checked);
      submitRulesPatch(
        { block_youtube_shorts: nextVal },
        els.toggleYoutubeShorts,
        els.rulesError,
        function () {
          els.toggleYoutubeShorts.checked = prev;
        }
      );
    });

    els.toggleInstagramReels.addEventListener('change', function () {
      const urlRules = Array.isArray(state.rules && state.rules.url_rules)
        ? state.rules.url_rules
        : [];
      let prev = false;
      for (let i = 0; i < urlRules.length; i++) {
        if (urlRules[i] && urlRules[i].id === 'instagram-reels') {
          prev = Boolean(urlRules[i].blocked);
          break;
        }
      }
      const nextVal = Boolean(els.toggleInstagramReels.checked);
      submitUrlRuleAction(
        { action: 'toggle', id: 'instagram-reels', blocked: nextVal },
        els.toggleInstagramReels,
        function () {
          els.toggleInstagramReels.checked = prev;
        }
      );
    });

    if (els.toggleYoutubeAislop) {
      els.toggleYoutubeAislop.addEventListener('change', function () {
        const prev = state.rules ? Boolean(state.rules.block_youtube_aislop) : false;
        const nextVal = Boolean(els.toggleYoutubeAislop.checked);
        submitRulesPatch(
          { block_youtube_aislop: nextVal },
          els.toggleYoutubeAislop,
          els.rulesError,
          function () {
            els.toggleYoutubeAislop.checked = prev;
          }
        );
      });
    }

    if (els.btnRefreshAislist) {
      els.btnRefreshAislist.addEventListener('click', handleRefreshAiSList);
    }

    if (els.aislistExemptForm) {
      els.aislistExemptForm.addEventListener('submit', async function (ev) {
        ev.preventDefault();
        clearInlineMessage(els.rulesError);
        const rawChannel = String(els.inputAislistExempt.value || '').trim();
        if (!rawChannel) {
          showInlineMessage(
            els.rulesError,
            'Enter a YouTube @handle, channel ID, or channel URL to keep visible.',
            true
          );
          els.inputAislistExempt.focus();
          return;
        }
        const ok = await submitAiSListExemptAction(
          { action: 'add', channel: rawChannel },
          els.btnAddAislistExempt
        );
        if (ok) {
          els.inputAislistExempt.value = '';
        }
      });
    }

    els.pathRuleForm.addEventListener('submit', async function (ev) {
      ev.preventDefault();
      clearInlineMessage(els.rulesError);

      const rawLabel = String(els.inputPathLabel.value || '').trim();
      const domain = normalizeDomainKey(els.inputPathDomain.value);
      let prefix = String(els.inputPathPrefix.value || '').trim();

      if (!domain) {
        showInlineMessage(els.rulesError, 'Enter a domain for the path rule (e.g. reddit.com).', true);
        els.inputPathDomain.focus();
        return;
      }
      if (!prefix) {
        showInlineMessage(els.rulesError, 'Enter a URL path prefix (e.g. /r/popular).', true);
        els.inputPathPrefix.focus();
        return;
      }
      if (prefix.charAt(0) !== '/') {
        prefix = '/' + prefix;
      }

      const label = rawLabel || (domain + prefix);
      const ok = await submitUrlRuleAction(
        {
          action: 'add',
          label: label,
          domain: domain,
          path_prefix: prefix,
          blocked: true,
        },
        els.btnAddPathRule
      );
      if (ok) {
        els.inputPathLabel.value = '';
        els.inputPathDomain.value = '';
        els.inputPathPrefix.value = '';
      }
    });

    els.toggleWebsiteMode.addEventListener('click', function (ev) {
      const btn = ev.target.closest('.seg-btn');
      if (!btn) return;
      const nextMode = btn.getAttribute('data-mode');
      const currentMode = state.rules && state.rules.website_mode === 'allowlist'
        ? 'allowlist'
        : 'blocklist';
      if (nextMode && nextMode !== currentMode) {
        submitWebsiteRule({ action: 'set_mode', website_mode: nextMode }, btn);
      }
    });

    async function handleSiteSubmitAction(actionType, triggerBtn) {
      clearInlineMessage(els.rulesError);
      const rawDomain = String(els.inputSiteDomain.value || '').trim();
      if (!rawDomain) {
        showInlineMessage(els.rulesError, 'Enter a website domain (e.g. poki.com).', true);
        els.inputSiteDomain.focus();
        return;
      }
      const ok = await submitWebsiteRule(
        { action: actionType, domain: rawDomain },
        triggerBtn
      );
      if (ok) {
        els.inputSiteDomain.value = '';
      }
    }

    els.btnBlockSite.addEventListener('click', function () {
      handleSiteSubmitAction('block', els.btnBlockSite);
    });

    els.btnAllowSite.addEventListener('click', function () {
      handleSiteSubmitAction('allow', els.btnAllowSite);
    });

    els.websiteRuleForm.addEventListener('submit', function (ev) {
      ev.preventDefault();
      const mode = state.rules && state.rules.website_mode === 'allowlist'
        ? 'allowlist'
        : 'blocklist';
      if (mode === 'allowlist') {
        handleSiteSubmitAction('allow', els.btnAllowSite);
      } else {
        handleSiteSubmitAction('block', els.btnBlockSite);
      }
    });

    els.inputUpdateUrl.addEventListener('input', function () {
      state.updateUrlDirty = true;
      clearInlineMessage(els.settingsFeedback);
    });

    els.toggleAutoUpdate.addEventListener('change', function () {
      const prev = state.settings ? Boolean(state.settings.auto_update) : false;
      const nextVal = Boolean(els.toggleAutoUpdate.checked);
      const savedUrl = (state.settings && state.settings.update_url) || '';
      submitSettingsUpdate(
        nextVal,
        savedUrl,
        els.toggleAutoUpdate,
        nextVal ? 'Automatic updates enabled.' : 'Automatic updates paused.',
        function () {
          els.toggleAutoUpdate.checked = prev;
        }
      );
    });

    els.settingsForm.addEventListener('submit', function (ev) {
      ev.preventDefault();
      submitSettingsUpdate(
        Boolean(els.toggleAutoUpdate.checked),
        els.inputUpdateUrl.value,
        els.btnSaveSettings,
        'Update settings saved.'
      );
    });

    els.btnCheckUpdate.addEventListener('click', handleCheckUpdates);
    els.btnApplyUpdate.addEventListener('click', handleApplyUpdate);

    els.btnLock.addEventListener('click', async function () {
      try {
        await apiJson('/api/auth/logout', { method: 'POST' });
      } catch (e) {
        // Proceed to lock UI regardless
      }
      showPinModal('');
    });

    els.pinForm.addEventListener('submit', async function (ev) {
      ev.preventDefault();
      const pin = els.pinInput.value;
      if (!pin) {
        els.pinError.textContent = 'Please enter your PIN.';
        els.pinError.hidden = false;
        els.pinInput.focus();
        return;
      }

      els.pinSubmit.disabled = true;
      els.pinSubmit.textContent = 'Unlocking…';
      els.pinError.hidden = true;

      try {
        const res = await fetch('/api/auth/login', {
          method: 'POST',
          credentials: 'same-origin',
          headers: {
            'Content-Type': 'application/json',
            Accept: 'application/json',
          },
          body: JSON.stringify({ pin: pin }),
        });

        let body = null;
        try {
          body = await res.json();
        } catch (e) {
          body = null;
        }

        if (!res.ok) {
          els.pinError.textContent = (body && body.error) || 'Invalid PIN';
          els.pinError.hidden = false;
          els.pinInput.focus();
          els.pinInput.select();
          return;
        }

        state.authenticated = true;
        hidePinModal();
        await loadDashboardData({ includeSettings: true });
      } catch (err) {
        els.pinError.textContent = 'Connection error. Please try again.';
        els.pinError.hidden = false;
      } finally {
        els.pinSubmit.disabled = false;
        els.pinSubmit.textContent = 'Unlock Portal';
      }
    });

    document.addEventListener('click', function (ev) {
      if (!els.hourlyChartWrap.contains(ev.target)) {
        hideHourTooltip();
      }
    });

    document.addEventListener('visibilitychange', function () {
      if (!document.hidden && !state.pinOpen && isViewingToday() && !state.isFetching) {
        loadDashboardData({ silent: true });
      }
    });
  }

  function startAutoRefresh() {
    if (state.refreshTimer) clearInterval(state.refreshTimer);
    state.refreshTimer = setInterval(function () {
      if (state.pinOpen || document.hidden || !isViewingToday() || state.isFetching) {
        return;
      }
      loadDashboardData({ silent: true });
    }, AUTO_REFRESH_MS);
  }

  async function init() {
    applyTheme(getTheme());
    bindEvents();

    try {
      const auth = await apiJson('/api/auth/check');
      state.pinRequired = Boolean(auth && auth.pin_required);
      state.authenticated = Boolean(auth && auth.authenticated);

      if (state.pinRequired && !state.authenticated) {
        showPinModal('');
      } else {
        await loadDashboardData({ includeSettings: true });
      }
    } catch (err) {
      if (err instanceof AuthRequiredError) {
        state.pinRequired = true;
        showPinModal('');
      } else {
        showErrorBanner(
          err && err.message ? err.message : 'Unable to connect to ScreenTime Portal.'
        );
      }
    }

    startAutoRefresh();
  }

  init();
})();
