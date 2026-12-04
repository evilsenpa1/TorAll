const $ = (id) => document.getElementById(id);

const I18N = {
  ru: {
    langButton: "EN",
    hide: "Скрыть в трей",
    phase_off: "Выключено",
    phase_arming: "Включение...",
    phase_pending: "Подтвердите",
    phase_on: "Включено",
    phase_degraded: "Трафик заблокирован",
    phase_error: "Ошибка",
    phase_unknown: "Нет связи с демоном",
    hint_off: "Трафик идёт напрямую",
    hint_arming: "Блокирую трафик и запускаю Tor...",
    hint_pending: "Осталось {n} с на подтверждение",
    hint_on: "Трафик идёт через Tor",
    hint_degraded: "Tor недоступен. Трафик заблокирован.",
    hint_error: "Проверьте журнал демона",
    hint_unknown: "Запущен ли toralld?",
    badge_off: "OFF",
    badge_arming: "ARM",
    badge_pending: "PEND",
    badge_on: "ON",
    badge_degraded: "BLOCK",
    badge_error: "ERR",
    badge_unknown: "—",
    toggleOn: "Включить",
    toggleOnSub: "весь трафик через Tor",
    toggleOff: "Выключить",
    toggleOffSub: "вернуть прямой доступ",
    toggleKeep: "Оставить",
    toggleKeepSub: "подтвердить защиту",
    toggleArming: "Включение...",
    toggleArmingSub: "подождите",
    confirmTitle: "Подтвердите защиту",
    confirmHint: "Если не подтвердить, щит выключится сам.",
    confirmButton: "Оставить",
    check: "Проверить защиту",
    checking: "Проверяю...",
    nym: "Новые цепочки",
    nymOk: "Запрошены новые цепочки. Откройте новую вкладку.",
    details: "Детали",
    settings: "Настройки",
    about: "О защите",
    torActive: "Tor",
    firewall: "Firewall",
    protected: "Защита",
    since: "С момента",
    notifications: "Уведомления",
    allowLan: "Allow LAN",
    allowLanOn: "разрешён",
    allowLanOff: "запрещён",
    allowLanHint: "Меняется в {path} (нужен root).",
    reportTitle: "Проверка защиты",
    exitIp: "Exit IP",
    tor: "Tor",
    dns: "DNS",
    ipv6: "IPv6",
    https: "HTTPS",
    ok: "ok",
    fail: "FAIL",
    yes: "да",
    no: "нет",
    blocked: "заблокирован",
    notBlocked: "НЕ заблокирован",
    connected: "связь с демоном есть",
    noDaemon: "нет связи с toralld",
    runtimeMissing: "Wails runtime не загрузился",
    busy: "Выполняю...",
    aboutText: "TorAll направляет TCP через Tor, DNS — в DNSPort, блокирует прямой UDP и IPv6. Это не делает браузер анонимным: fingerprint, cookies и логины остаются. UDP через Tor не идёт. При падении Tor трафик блокируется. TorAll не заменяет Tor Browser, Whonix или Qubes.",
  },
  en: {
    langButton: "RU",
    hide: "Hide to tray",
    phase_off: "Off",
    phase_arming: "Enabling...",
    phase_pending: "Confirm",
    phase_on: "On",
    phase_degraded: "Traffic blocked",
    phase_error: "Error",
    phase_unknown: "Daemon unavailable",
    hint_off: "Traffic goes directly",
    hint_arming: "Blocking traffic and starting Tor...",
    hint_pending: "{n}s left to confirm",
    hint_on: "Traffic goes through Tor",
    hint_degraded: "Tor is down. Traffic is blocked.",
    hint_error: "Check the daemon log",
    hint_unknown: "Is toralld running?",
    badge_off: "OFF",
    badge_arming: "ARM",
    badge_pending: "PEND",
    badge_on: "ON",
    badge_degraded: "BLOCK",
    badge_error: "ERR",
    badge_unknown: "—",
    toggleOn: "Turn on",
    toggleOnSub: "all traffic through Tor",
    toggleOff: "Turn off",
    toggleOffSub: "restore direct access",
    toggleKeep: "Keep",
    toggleKeepSub: "confirm protection",
    toggleArming: "Enabling...",
    toggleArmingSub: "please wait",
    confirmTitle: "Confirm protection",
    confirmHint: "Without confirmation the shield turns itself off.",
    confirmButton: "Keep",
    check: "Check protection",
    checking: "Checking...",
    nym: "New circuits",
    nymOk: "New circuits requested. Open a new tab.",
    details: "Details",
    settings: "Settings",
    about: "About protection",
    torActive: "Tor",
    firewall: "Firewall",
    protected: "Protection",
    since: "Since",
    notifications: "Notifications",
    allowLan: "Allow LAN",
    allowLanOn: "allowed",
    allowLanOff: "blocked",
    allowLanHint: "Change in {path} (root required).",
    reportTitle: "Protection check",
    exitIp: "Exit IP",
    tor: "Tor",
    dns: "DNS",
    ipv6: "IPv6",
    https: "HTTPS",
    ok: "ok",
    fail: "FAIL",
    yes: "yes",
    no: "no",
    blocked: "blocked",
    notBlocked: "NOT blocked",
    connected: "daemon connected",
    noDaemon: "no connection to toralld",
    runtimeMissing: "Wails runtime did not load",
    busy: "Working...",
    aboutText: "TorAll sends TCP through Tor and DNS to DNSPort, and blocks direct UDP and IPv6. It does not make a browser anonymous: fingerprints, cookies and logins remain. UDP does not go through Tor. If Tor dies, traffic is blocked. TorAll is not a replacement for Tor Browser, Whonix or Qubes.",
  },
};

const state = {
  lang: "ru",
  status: null,
  settings: { notifications: true },
  config: null,
  busy: false,
  checking: false,
};

function t(key, vars = {}) {
  let text = (I18N[state.lang] && I18N[state.lang][key]) || key;
  for (const [k, v] of Object.entries(vars)) {
    text = text.replaceAll(`{${k}}`, String(v));
  }
  return text;
}

function setText(id, text) {
  const el = $(id);
  if (el) el.textContent = text;
}

function show(id) { $(id)?.classList.remove("hidden"); }
function hide(id) { $(id)?.classList.add("hidden"); }

function setError(message) {
  const box = $("errorBox");
  if (!box) return;
  if (!message) {
    box.textContent = "";
    box.classList.add("hidden");
    return;
  }
  box.textContent = message;
  box.classList.remove("hidden");
}

let toastTimer;
function toast(message) {
  const el = $("toast");
  if (!el) return;
  el.textContent = message;
  el.classList.remove("hidden");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => el.classList.add("hidden"), 3500);
}

function phaseClass(phase) {
  switch (phase) {
    case "on":
    case "degraded":
    case "pending_confirm":
    case "arming":
    case "error":
      return phase;
    default:
      return "off";
  }
}

function phaseKey(phase) {
  switch (phase) {
    case "on": return "phase_on";
    case "degraded": return "phase_degraded";
    case "pending_confirm": return "phase_pending";
    case "arming": return "phase_arming";
    case "error": return "phase_error";
    case "off": return "phase_off";
    default: return "phase_unknown";
  }
}

function render(st) {
  state.status = st;
  const phase = st?.phase || "unknown";
  const cls = phaseClass(phase);
  const label = t(phaseKey(phase));

  const dot = $("statusDot");
  dot.className = `dot ${cls}`;
  setText("statusLabel", label);
  setText("phaseBadge", t(`badge_${phase === "pending_confirm" ? "pending" : phase === "unknown" ? "unknown" : phase}`));

  let hint = t(`hint_${phase === "pending_confirm" ? "pending" : phase === "unknown" ? "unknown" : phase}`, {
    n: st?.confirm_seconds_left || 0,
  });
  if (phase === "unknown") hint = t("hint_unknown");
  setText("phaseHint", hint);

  const toggle = $("toggle");
  toggle.className = `toggle ${cls}`;
  if (phase === "on") {
    setText("toggleText", t("toggleOff"));
    setText("toggleSub", t("toggleOffSub"));
  } else if (phase === "pending_confirm") {
    setText("toggleText", t("toggleKeep"));
    setText("toggleSub", t("toggleKeepSub"));
  } else if (phase === "arming") {
    setText("toggleText", t("toggleArming"));
    setText("toggleSub", t("toggleArmingSub"));
  } else {
    setText("toggleText", t("toggleOn"));
    setText("toggleSub", t("toggleOnSub"));
  }
  toggle.disabled = state.busy || phase === "arming";

  if (phase === "pending_confirm") {
    show("confirmBox");
    setText("confirmTitle", t("confirmTitle"));
    setText("confirmHint", t("hint_pending", { n: st?.confirm_seconds_left || 0 }));
    setText("confirmBtn", t("confirmButton"));
  } else {
    hide("confirmBox");
  }

  const err = st?.last_error || "";
  if (err) setError(err);
  else if (state.status) setError("");

  setText("instance", st?.instance || "torall");
  setText("dTor", st?.tor_active ? t("yes") : t("no"));
  setText("dFirewall", st?.firewall_present ? t("yes") : t("no"));
  setText("dProtected", st?.protected ? t("yes") : t("no"));
  setText("dSince", formatSince(st?.since));
  setText("conn", state.status ? t("connected") : t("noDaemon"));
  document.title = `TorAll — ${label}`;
}

function formatSince(value) {
  if (!value || value.startsWith("0001-01-01")) return "—";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "—";
  return date.toLocaleString(state.lang === "ru" ? "ru-RU" : "en-GB");
}

async function call(method, ...args) {
  if (!window.wails?.Call?.ByName) {
    throw new Error(t("runtimeMissing"));
  }
  return window.wails.Call.ByName(`main.GuiService.${method}`, ...args);
}

async function refreshStatus() {
  try {
    const st = await call("Status");
    render(st);
  } catch (err) {
    state.status = null;
    render(null);
    setError(String(err));
  }
}

async function refreshSettings() {
  try {
    const settings = await call("GetSettings");
    state.settings = settings || { notifications: true };
    const box = $("notifications");
    if (box) box.checked = !!state.settings.notifications;
  } catch (err) {
    console.warn("settings", err);
  }
}

async function refreshConfig() {
  try {
    const cfg = await call("ConfigSummary");
    state.config = cfg;
    const pill = $("allowLan");
    pill.textContent = cfg.allow_lan ? t("allowLanOn") : t("allowLanOff");
    pill.className = `pill ${cfg.allow_lan ? "on" : "off"}`;
    setText("allowLanHint", t("allowLanHint", { path: cfg.path }));
  } catch (err) {
    $("allowLan").textContent = "—";
    $("allowLan").className = "pill";
    setText("allowLanHint", String(err));
  }
}

async function toggleShield() {
  if (state.busy) return;
  state.busy = true;
  setText("toggleText", t("busy"));
  $("toggle").disabled = true;
  try {
    const st = await call("Toggle");
    render(st);
    await refreshStatus();
  } catch (err) {
    setError(String(err));
  } finally {
    state.busy = false;
    render(state.status);
  }
}

async function confirmShield() {
  if (state.busy) return;
  state.busy = true;
  try {
    const st = await call("Confirm");
    render(st);
  } catch (err) {
    setError(String(err));
  } finally {
    state.busy = false;
    render(state.status);
  }
}

async function newCircuits() {
  try {
    await call("NewNym");
    toast(t("nymOk"));
    await refreshStatus();
  } catch (err) {
    setError(String(err));
  }
}

function renderReport(r) {
  show("report");
  setText("rExit", r.exit_ip || "—");
  setText("rTor", r.is_tor ? t("yes") : t("fail"));
  setText("rDNS", r.dns_ok ? t("ok") : (r.dns_error || t("fail")));
  setText("rIPv6", r.ipv6_blocked ? t("blocked") : t("notBlocked"));
  setText("rHTTP", r.http_status ? `HTTP ${r.http_status}` : (r.http_error || "—"));

  const errors = [r.tor_error, r.dns_error, r.http_error].filter(Boolean);
  const box = $("rError");
  if (errors.length) {
    box.textContent = errors.join(" · ");
    box.classList.remove("hidden");
  } else {
    box.classList.add("hidden");
  }
}

async function runCheck() {
  if (state.checking) return;
  state.checking = true;
  const btn = $("checkBtn");
  btn.disabled = true;
  btn.textContent = t("checking");
  try {
    const report = await call("Check");
    renderReport(report);
  } catch (err) {
    setError(String(err));
  } finally {
    state.checking = false;
    btn.disabled = false;
    btn.textContent = t("check");
  }
}

function applyStatic() {
  document.documentElement.lang = state.lang;
  setText("lang", t("langButton"));
  $("hide").title = t("hide");
  setText("checkBtn", state.checking ? t("checking") : t("check"));
  setText("nymBtn", t("nym"));
  setText("detailsTitle", t("details"));
  setText("settingsTitle", t("settings"));
  setText("aboutTitle", t("about"));
  setText("lblTorActive", t("torActive"));
  setText("lblFirewall", t("firewall"));
  setText("lblProtected", t("protected"));
  setText("lblSince", t("since"));
  setText("lblNotifications", t("notifications"));
  setText("lblAllowLan", t("allowLan"));
  setText("allowLanHint", t("allowLanHint", { path: state.config?.path || "/etc/torall/config.json" }));
  setText("reportTitle", t("reportTitle"));
  setText("lblExit", t("exitIp"));
  setText("lblTor", t("tor"));
  setText("lblDNS", t("dns"));
  setText("lblIPv6", t("ipv6"));
  setText("lblHTTP", t("https"));
  setText("aboutText", t("aboutText"));
  setText("confirmBtn", t("confirmButton"));
  if (state.config) {
    $("allowLan").textContent = state.config.allow_lan ? t("allowLanOn") : t("allowLanOff");
  }
  if (state.status) render(state.status);
}

function setLang(lang) {
  state.lang = lang;
  localStorage.setItem("torall.lang", lang);
  applyStatic();
}

function init() {
  const saved = localStorage.getItem("torall.lang");
  state.lang = (navigator.language || "en").toLowerCase().startsWith("ru") ? "ru" : "en";
  if (saved === "ru" || saved === "en") state.lang = saved;
  applyStatic();

  $("toggle").addEventListener("click", toggleShield);
  $("confirmBtn").addEventListener("click", confirmShield);
  $("checkBtn").addEventListener("click", runCheck);
  $("nymBtn").addEventListener("click", newCircuits);
  $("lang").addEventListener("click", () => setLang(state.lang === "ru" ? "en" : "ru"));
  $("hide").addEventListener("click", () => {
    try { window.wails?.Window?.Hide?.(); } catch (_) {}
  });
  $("notifications").addEventListener("change", async (event) => {
    try {
      state.settings = await call("SetNotifications", event.target.checked);
    } catch (err) {
      setError(String(err));
    }
  });

  if (window.wails?.Events?.On) {
    window.wails.Events.On("torall:status", (event) => {
      if (event?.data) render(event.data);
    });
    window.wails.Events.On("torall:status-error", (event) => {
      state.status = null;
      render(null);
      setError(String(event?.data || t("noDaemon")));
    });
    window.wails.Events.On("torall:phase", (event) => {
      if (state.settings.notifications) {
        toast(`TorAll: ${t(phaseKey(event?.data))}`);
      }
    });
    window.wails.Events.On("torall:check-requested", () => {
      show("report");
      runCheck();
    });
  }

  call("Version").then((v) => setText("version", v)).catch(() => {});
  refreshStatus();
  refreshSettings();
  refreshConfig();
  setInterval(refreshStatus, 3000);
}

let bootTries = 0;
function boot() {
  if (!window.wails?.Call?.ByName) {
    if (++bootTries < 50) {
      setTimeout(boot, 100);
      return;
    }
    setError(t("runtimeMissing"));
    return;
  }
  init();
}

window.addEventListener("DOMContentLoaded", boot);
