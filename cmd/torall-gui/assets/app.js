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
    armTitle: "Включить щит?",
    armText: "Весь TCP-трафик пойдёт через Tor, DNS — через DNSPort, прямой UDP и IPv6 будут блокироваться.",
    armWarning: "Не включайте по SSH или удалённо. Если не подтвердить защиту за 60 секунд, она откатится сама.",
    armConfirm: "Включить",
    cancel: "Отмена",
    recoveryTitle: "Щит включается или ждёт подтверждения",
    recoveryText: "Если это неожиданно — выключите его. Без подтверждения он откатится сам.",
    recoveryOff: "Выключить сейчас",
    trayUnavailable: "Трей недоступен. Закрытие окна завершит приложение.",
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
    autostart: "Автозапуск при загрузке",
    autostartHint: "Включать щит при старте системы, до остальных подключений. По умолчанию выключено.",
    autostartTitle: "Включить автозапуск?",
    autostartText: "При следующей загрузке TorAll включит щит до того, как сеть станет доступна другим приложениям.",
    autostartWarning: "Если Tor не поднимется, щит откатится. Не включайте на удалённой машине: SSH может отвалиться до отката.",
    autostartConfirm: "Включить автозапуск",
    autostartOn: "Автозапуск включён",
    autostartOff: "Автозапуск отключён",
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
    aboutText: "TorAll направляет TCP через Tor, DNS — в DNSPort, блокирует прямой UDP и IPv6. Это не делает браузер анонимным: fingerprint, cookies и логины остаются. UDP через Tor не идёт. При падении Tor трафик блокируется. TorAll не заменяет Tor Browser, Whonix или Qubes. Закрытие окна не выключает щит: если Tor был включён, он остаётся включённым.",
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
    armTitle: "Turn on the shield?",
    armText: "All TCP traffic will go through Tor, DNS through DNSPort, and direct UDP and IPv6 will be blocked.",
    armWarning: "Do not enable over SSH or remotely. Without confirmation the shield rolls back after 60 seconds.",
    armConfirm: "Turn on",
    cancel: "Cancel",
    recoveryTitle: "The shield is arming or waiting for confirmation",
    recoveryText: "If this was unexpected, turn it off. Without confirmation it rolls back automatically.",
    recoveryOff: "Turn off now",
    trayUnavailable: "Tray is unavailable. Closing the window quits the app.",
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
    autostart: "Start at boot",
    autostartHint: "Turn the shield on at boot before other connections. Off by default.",
    autostartTitle: "Enable boot autostart?",
    autostartText: "On the next boot TorAll will enable the shield before the network is available to other applications.",
    autostartWarning: "If Tor fails to start, the shield rolls back. Do not enable this on a remote machine: SSH may drop before the rollback.",
    autostartConfirm: "Enable autostart",
    autostartOn: "Autostart enabled",
    autostartOff: "Autostart disabled",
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
    aboutText: "TorAll sends TCP through Tor and DNS to DNSPort, and blocks direct UDP and IPv6. It does not make a browser anonymous: fingerprints, cookies and logins remain. UDP does not go through Tor. If Tor dies, traffic is blocked. TorAll is not a replacement for Tor Browser, Whonix or Qubes. Closing the window does not turn the shield off: if Tor was on, it stays on.",
  },
};

const state = {
  lang: "ru",
  status: null,
  settings: { notifications: true },
  config: null,
  busy: false,
  checking: false,
  trayAvailable: true,
  autostart: false,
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

  if (phase === "arming" || phase === "pending_confirm") {
    show("recovery");
    setText("recoveryTitle", t("recoveryTitle"));
    setText("recoveryText", t("recoveryText"));
    setText("recoveryOff", t("recoveryOff"));
  } else {
    hide("recovery");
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

async function refreshAutostart() {
  try {
    state.autostart = !!(await call("GetAutostart"));
    $("autostart").checked = state.autostart;
    setText("autostartHint", state.autostart ? t("autostartOn") : t("autostartOff"));
  } catch (err) {
    console.warn("autostart", err);
  }
}

function openAutostartModal() {
  setText("autostartTitle", t("autostartTitle"));
  setText("autostartText", t("autostartText"));
  setText("autostartWarning", t("autostartWarning"));
  setText("autostartConfirm", t("autostartConfirm"));
  setText("autostartCancel", t("cancel"));
  show("autostartModal");
}

function closeAutostartModal() {
  hide("autostartModal");
  const box = $("autostart");
  if (box) box.checked = state.autostart;
}

async function confirmAutostart() {
  closeAutostartModal();
  try {
    state.autostart = !!(await call("SetAutostart", true));
    $("autostart").checked = state.autostart;
    setText("autostartHint", state.autostart ? t("autostartOn") : t("autostartOff"));
  } catch (err) {
    $("autostart").checked = state.autostart;
    setError(String(err));
  }
}

async function onAutostartChange(event) {
  if (event.target.checked) {
    // Do not apply until the user confirms the warning.
    openAutostartModal();
    return;
  }
  try {
    state.autostart = !!(await call("SetAutostart", false));
    event.target.checked = state.autostart;
    setText("autostartHint", state.autostart ? t("autostartOn") : t("autostartOff"));
  } catch (err) {
    event.target.checked = state.autostart;
    setError(String(err));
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

function openArmModal() {
  setText("armTitle", t("armTitle"));
  setText("armText", t("armText"));
  setText("armWarning", t("armWarning"));
  setText("armConfirm", t("armConfirm"));
  setText("armCancel", t("cancel"));
  show("armModal");
}

function closeArmModal() {
  hide("armModal");
}

async function armShield() {
  closeArmModal();
  if (state.busy) return;
  state.busy = true;
  setText("toggleText", t("busy"));
  $("toggle").disabled = true;
  try {
    const st = await call("TurnOn");
    render(st);
    await refreshStatus();
  } catch (err) {
    setError(String(err));
  } finally {
    state.busy = false;
    render(state.status);
  }
}

async function toggleShield() {
  const phase = state.status?.phase;
  if (phase === "arming") return;
  if (phase === "off" || phase === "error" || phase === "degraded" || !phase) {
    openArmModal();
    return;
  }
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

async function turnOffNow() {
  if (state.busy) return;
  state.busy = true;
  try {
    const st = await call("TurnOff");
    render(st);
  } catch (err) {
    setError(`${String(err)}. Если GUI не отвечает: sudo torall restore`);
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
  setText("lblAutostart", t("autostart"));
  setText("autostartHint", state.autostart ? t("autostartOn") : t("autostartOff"));
  setText("autostartTitle", t("autostartTitle"));
  setText("autostartText", t("autostartText"));
  setText("autostartWarning", t("autostartWarning"));
  setText("autostartConfirm", t("autostartConfirm"));
  setText("autostartCancel", t("cancel"));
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
  setText("armTitle", t("armTitle"));
  setText("armText", t("armText"));
  setText("armWarning", t("armWarning"));
  setText("armConfirm", t("armConfirm"));
  setText("armCancel", t("cancel"));
  setText("recoveryOff", t("recoveryOff"));
  if (!state.trayAvailable) $("hide").title = t("trayUnavailable");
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
  $("recoveryOff").addEventListener("click", turnOffNow);
  $("checkBtn").addEventListener("click", runCheck);
  $("nymBtn").addEventListener("click", newCircuits);
  $("lang").addEventListener("click", () => setLang(state.lang === "ru" ? "en" : "ru"));
  $("armConfirm").addEventListener("click", armShield);
  $("armCancel").addEventListener("click", closeArmModal);
  $("armModal").addEventListener("click", (event) => {
    if (event.target === $("armModal")) closeArmModal();
  });
  $("autostart").addEventListener("change", onAutostartChange);
  $("autostartConfirm").addEventListener("click", confirmAutostart);
  $("autostartCancel").addEventListener("click", closeAutostartModal);
  $("autostartModal").addEventListener("click", (event) => {
    if (event.target === $("autostartModal")) closeAutostartModal();
  });
  $("hide").addEventListener("click", () => {
    try {
      if (state.trayAvailable) window.wails?.Window?.Hide?.();
      else window.wails?.Window?.Close?.();
    } catch (_) {}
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
    window.wails.Events.On("torall:request-toggle", () => {
      toggleShield();
    });
  }

  call("Version").then((v) => setText("version", v)).catch(() => {});
  call("TrayAvailable")
    .then((ok) => {
      state.trayAvailable = !!ok;
      applyStatic();
      if (!ok) toast(t("trayUnavailable"));
    })
    .catch(() => {});
  refreshStatus();
  refreshSettings();
  refreshAutostart();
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
