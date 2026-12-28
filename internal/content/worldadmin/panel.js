"use strict";
// Fresh minimal WorldAdmin panel (written for the Go port).
// Talks to the same routes as upstream: /api/catalog, /api/monitor, /api/preview,
// /api/apply, /api/cancel, /api/players[/save|/action],
// /api/plugins/import|install|delete. Auth is the wa_token cookie
// set by the ?token= login redirect.
const $ = (id) => document.getElementById(id);
let catalog = null;

async function api(path, options) {
  const res = await fetch(path, options);
  const body = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(body.error || ("HTTP " + res.status));
  return body;
}
const postJSON = (path, body) => api(path, {
  method: "POST",
  headers: { "Content-Type": "application/json" },
  body: JSON.stringify(body),
});
function el(tag, text) {
  const node = document.createElement(tag);
  if (text !== undefined) node.textContent = text;
  return node;
}
function show(tab) {
  for (const id of ["dashboard", "monitor", "config", "players", "bots", "news", "plugins"]) {
    $(id).hidden = id !== tab;
  }
  if (tab !== "monitor") stopMonitor();
  $("login").hidden = true;
  $("tabs").hidden = false;
}

async function loadCatalog() {
  catalog = await api("/api/catalog");
  renderDashboard();
  renderConfig();
  renderPlugins();
}
function renderDashboard() {
  const box = $("dashboard");
  box.replaceChildren(el("h2", "Dashboard"));
  const lines = [
    "Mode: " + catalog.mode + " (apply writes world.local.json; restart to take effect, except the experience rate)",
    "Players online: " + catalog.playerCount + " (bots: " + catalog.botCount + ")",
    "Members world: " + catalog.catalog.membersWorld,
    "world.local.json: " + (catalog.layers.localExists ? "present" : "absent") +
      (catalog.layers.localError ? " — does not parse: " + catalog.layers.localError : ""),
    "Countdown: " + (catalog.countdown.available ? catalog.countdown.remainingSeconds + "s" : "not available"),
  ];
  for (const line of lines) box.append(el("p", line));
  if (catalog.cacheEditorUrl) {
    const a = el("a", "Cache editor"); a.href = catalog.cacheEditorUrl; box.append(a, document.createTextNode(" "));
  }
  if (catalog.mapEditorUrl) {
    const a = el("a", "Map editor"); a.href = catalog.mapEditorUrl; box.append(a);
  }
}

// --- Monitor tab (Phase 171): /api/monitor polled every 2s while
// the tab is visible. CPU % is a between-polls delta server-side,
// so the first poll shows n/a and later polls are real.
let monitorTimer = null;
const monitorHistory = { cpu: [], tick: [] };
function stopMonitor() {
  if (monitorTimer !== null) { clearInterval(monitorTimer); monitorTimer = null; }
}
const fmtBytes = (n) => n === null || n === undefined ? "n/a" :
  n >= 1073741824 ? (n / 1073741824).toFixed(2) + " GiB" :
  n >= 1048576 ? (n / 1048576).toFixed(1) + " MiB" :
  n >= 1024 ? (n / 1024).toFixed(1) + " KiB" : n + " B";
const fmtPct = (n) => n === null || n === undefined ? "n/a" : n.toFixed(1) + "%";
const fmtUptime = (s) => {
  s = Math.floor(s);
  const d = Math.floor(s / 86400), h = Math.floor(s % 86400 / 3600),
    m = Math.floor(s % 3600 / 60), sec = s % 60;
  return (d ? d + "d " : "") + h + "h " + m + "m " + sec + "s";
};
function bar(pct) {
  const outer = el("div"); outer.className = "bar";
  const fill = el("div");
  const value = Math.max(0, Math.min(100, pct || 0));
  fill.style.width = value + "%";
  if (value >= 85) fill.className = "hot";
  outer.append(fill);
  return outer;
}
function sparkline(values, max) {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "0 0 100 30");
  svg.setAttribute("preserveAspectRatio", "none");
  svg.classList.add("spark");
  if (values.length > 1) {
    const peak = Math.max(max, ...values);
    const points = values.map((v, i) =>
      (i / (values.length - 1) * 100).toFixed(1) + "," +
      (29 - Math.min(1, v / peak) * 28).toFixed(1)).join(" ");
    const line = document.createElementNS("http://www.w3.org/2000/svg", "polyline");
    line.setAttribute("points", points);
    line.setAttribute("fill", "none");
    line.setAttribute("stroke", "#2e7d32");
    line.setAttribute("stroke-width", "1.5");
    svg.append(line);
  }
  return svg;
}
function card(title) {
  const box = el("div"); box.className = "card";
  box.append(el("h3", title));
  return box;
}
async function renderMonitor() {
  const box = $("monitor");
  let m;
  try { m = await api("/api/monitor"); }
  catch (err) {
    box.replaceChildren(el("h2", "Monitor"), el("p", String(err.message || err)));
    return;
  }
  if (m.cpu.processPercent !== null) {
    monitorHistory.cpu.push(m.cpu.processPercent);
    if (monitorHistory.cpu.length > 60) monitorHistory.cpu.shift();
  }
  monitorHistory.tick.push(m.tick.avgMs);
  if (monitorHistory.tick.length > 60) monitorHistory.tick.shift();

  const cards = el("div"); cards.className = "cards";

  const cpu = card("CPU");
  const cpuBig = el("div", fmtPct(m.cpu.processPercent)); cpuBig.className = "big";
  cpu.append(cpuBig, el("p", "server process, of " + m.cpu.cores + " cores"),
    bar(m.cpu.processPercent),
    el("p", "System: " + fmtPct(m.cpu.systemPercent)),
    bar(m.cpu.systemPercent),
    el("p", "Load: " + [m.cpu.load1, m.cpu.load5, m.cpu.load15]
      .map((v) => v === null ? "n/a" : v.toFixed(2)).join(" / ")),
    sparkline(monitorHistory.cpu, 100));
  cards.append(cpu);

  const mem = card("Memory");
  const memBig = el("div", fmtBytes(m.memory.processRssBytes)); memBig.className = "big";
  mem.append(memBig, el("p", "server RSS (peak " + fmtBytes(m.memory.processPeakRssBytes) + ")"),
    el("p", "Go heap: " + fmtBytes(m.memory.heapAllocBytes) + " live, " +
      fmtBytes(m.memory.goSysBytes) + " from OS, " + m.memory.heapObjects + " objects"),
    el("p", "GC: " + m.memory.gcCount + " cycles, last pause " +
      (m.memory.gcLastPauseMs === null ? "n/a" : m.memory.gcLastPauseMs.toFixed(2) + "ms") +
      ", total " + m.memory.gcPauseTotalMs.toFixed(1) + "ms"),
    el("p", "System: " + fmtPct(m.memory.systemUsedPercent) + " used (" +
      fmtBytes(m.memory.systemAvailBytes) + " available of " +
      fmtBytes(m.memory.systemTotalBytes) + ")"),
    bar(m.memory.systemUsedPercent));
  if (m.memory.swapTotalBytes) {
    mem.append(el("p", "Swap: " + fmtBytes(m.memory.swapFreeBytes) + " free of " +
      fmtBytes(m.memory.swapTotalBytes)));
  }
  cards.append(mem);

  const tick = card("Tick");
  const tickBig = el("div", m.tick.avgMs.toFixed(2) + "ms"); tickBig.className = "big";
  tick.append(tickBig,
    el("p", "avg of last " + m.tick.samples + " ticks, max " + m.tick.maxMs.toFixed(2) + "ms"),
    bar(m.tick.budgetPct),
    el("p", fmtPct(m.tick.budgetPct) + " of " + m.tick.rateMs + "ms budget, tick #" + m.tick.number),
    el("p", "Drift avg " + m.tick.driftAvgMs.toFixed(1) + "ms, max " + m.tick.driftMaxMs.toFixed(1) + "ms"),
    sparkline(monitorHistory.tick, m.tick.rateMs || 600));
  for (const phase of m.tick.topPhases.slice(0, 5)) {
    tick.append(el("p", phase.name + ": " + phase.avgMs.toFixed(2) + "ms avg"));
  }
  cards.append(tick);

  const worldCard = card("World");
  const playersBig = el("div", String(m.players)); playersBig.className = "big";
  worldCard.append(playersBig, el("p", "players online"),
    el("p", "Bots: " + m.bots + " · NPCs: " + m.npcs + " · Tasks: " + m.tasks),
    el("p", "Gateway: " + (m.gateway.enabled
      ? "on :" + m.gateway.port + ", " + m.gateway.sessions + " sessions, " +
        m.gateway.js5 + " JS5, " + m.gateway.connections + " connections, " +
        m.gateway.totalLogins + " logins total"
      : "off (GATEWAY_PORT unset)")));
  cards.append(worldCard);

  const runtimeCard = card("Runtime");
  const upBig = el("div", fmtUptime(m.uptimeSeconds)); upBig.className = "big";
  runtimeCard.append(upBig, el("p", "process uptime"),
    el("p", "Goroutines: " + m.goroutines +
      (m.memory.threads === null ? "" : " · Threads: " + m.memory.threads)),
    el("p", m.goVersion + " · " + m.os + "/" + m.arch + " · pid " + m.pid +
      " · GOMAXPROCS " + m.cpu.gomaxprocs));
  cards.append(runtimeCard);

  box.replaceChildren(el("h2", "Monitor"), cards,
    el("p", "Updates every 2 seconds while this tab is open."));
}
function startMonitor() {
  stopMonitor();
  renderMonitor();
  monitorTimer = setInterval(() => {
    if (!document.hidden && !$("monitor").hidden) renderMonitor();
  }, 2000);
}

function currentValue(option) {
  if (option.local !== undefined) return option.local;
  if (option.shipped !== undefined) return option.shipped;
  return option.decl.default;
}
function renderConfig() {
  const box = $("config");
  box.replaceChildren(el("h2", "Config"));
  const worldInputs = {};
  for (const option of catalog.catalog.world) {
    const row = el("div"); row.className = "row";
    row.append(el("label", option.decl.label + " (" + option.key + ") "));
    const input = el("input"); input.type = "text";
    const value = currentValue(option);
    input.value = value === undefined ? "" : (typeof value === "object" ? JSON.stringify(value) : String(value));
    input.dataset.key = option.key;
    worldInputs[option.key] = input;
    row.append(input, el("span", " " + option.decl.help));
    box.append(row);
  }
  box.append(el("h3", "Plugin switches"));
  const switchInputs = {};
  for (const plugin of catalog.catalog.plugins) {
    const row = el("div"); row.className = "row";
    const input = el("input"); input.type = "checkbox"; input.checked = plugin.enabled;
    switchInputs[plugin.name] = input;
    row.append(input, el("span", " " + plugin.name +
      (plugin.loaded ? " (loaded)" : "") + (plugin.awaitingLoad ? " (awaiting load)" : "") +
      (plugin.description ? " — " + plugin.description : "")));
    box.append(row);
  }
  box.append(el("h3", "Plugin config (JSON object of namespace:key values)"));
  const configArea = el("textarea"); configArea.rows = 8; configArea.cols = 70;
  const currentConfig = {};
  for (const option of catalog.catalog.options) {
    const value = currentValue(option);
    if (value !== undefined) currentConfig[option.key] = value;
  }
  configArea.value = JSON.stringify(currentConfig, null, 2);
  box.append(configArea);
  const status = el("pre");
  const collect = () => {
    const world = {};
    for (const option of catalog.catalog.world) {
      const raw = worldInputs[option.key].value.trim();
      if (raw === "") { world[option.key] = null; continue; }
      if (option.decl.type === "number") world[option.key] = Number(raw);
      else if (option.decl.type === "json") world[option.key] = JSON.parse(raw);
      else world[option.key] = raw;
    }
    const plugins = {};
    for (const plugin of catalog.catalog.plugins) {
      if (switchInputs[plugin.name].checked !== plugin.enabled) {
        plugins[plugin.name] = switchInputs[plugin.name].checked;
      }
    }
    return { world, plugins, pluginConfig: JSON.parse(configArea.value || "{}") };
  };
  const preview = el("button", "Preview");
  preview.onclick = async () => {
    try {
      const plan = await postJSON("/api/preview", { changes: collect(), localHash: catalog.layers.localHash });
      status.textContent = JSON.stringify(plan, null, 2);
    } catch (err) { status.textContent = String(err.message || err); }
  };
  const apply = el("button", "Apply");
  apply.onclick = async () => {
    try {
      const result = await postJSON("/api/apply", { changes: collect(), localHash: catalog.layers.localHash });
      status.textContent = "Applied: " + result.applied +
        (result.restartNeeded ? " — restart the server to take effect." : " — live now.") +
        "\n" + JSON.stringify(result.plan, null, 2);
      await loadCatalog();
    } catch (err) { status.textContent = String(err.message || err); }
  };
  const cancel = el("button", "Cancel countdown");
  cancel.onclick = async () => {
    const result = await postJSON("/api/cancel", {});
    status.textContent = "Cancelled: " + result.cancelled;
  };
  box.append(el("div"), preview, apply, cancel, status);
}

async function renderPlayers() {
  const box = $("players");
  box.replaceChildren(el("h2", "Players"));
  const { players } = await api("/api/players");
  const table = el("table");
  const head = el("tr");
  for (const title of ["Name", "Online", "Rights", "Combat", "Total", "Banned", "Muted", "Actions"]) {
    head.append(el("th", title));
  }
  table.append(head);
  for (const player of players) {
    const row = el("tr");
    row.append(
      el("td", player.username), el("td", String(player.online)),
      el("td", String(player.rights)), el("td", String(player.combat ?? "")),
      el("td", String(player.total ?? "")), el("td", String(player.banned)),
      el("td", String(player.muted)));
    const actions = el("td");
    const act = async (body) => {
      await postJSON("/api/players/action?name=" + encodeURIComponent(player.username), body);
      renderPlayers();
    };
    const rights = el("select");
    for (let i = 0; i <= 4; i++) {
      const opt = el("option", String(i)); opt.value = i;
      if (i === player.rights) opt.selected = true;
      rights.append(opt);
    }
    rights.onchange = () => act({ action: "rights", rights: Number(rights.value) });
    actions.append(rights);
    if (player.online) {
      const kick = el("button", "Kick");
      kick.onclick = () => act({ action: "kick" });
      actions.append(kick);
    }
    const ban = el("button", player.banned ? "Unban" : "Ban");
    ban.onclick = () => act({ action: "ban", enabled: !player.banned });
    const mute = el("button", player.muted ? "Unmute" : "Mute");
    mute.onclick = () => act({ action: "mute", enabled: !player.muted });
    const inspect = el("button", "Save");
    inspect.onclick = async () => {
      const detail = await api("/api/players/save?name=" + encodeURIComponent(player.username));
      const pre = el("pre", JSON.stringify(detail, null, 2));
      box.append(pre);
    };
    actions.append(ban, mute, inspect);
    row.append(actions);
    table.append(row);
  }
  box.append(table);

  // LostCity save import (Phase 146): the .sav carries no
  // username/password/rights, so the form collects a username
  // (prefilled from the filename) and a fresh local password.
  box.append(el("h3", "Import LostCity save (.sav)"));
  const lcFile = el("input"); lcFile.type = "file";
  const lcChoose = el("label", "Choose .sav file");
  lcChoose.style.cssText = "display:inline-block;padding:6px 12px;border:1px solid #888;border-radius:4px;cursor:pointer";
  lcChoose.append(lcFile);
  const lcChosen = el("span", " no file chosen ");
  const lcName = el("input"); lcName.type = "text"; lcName.placeholder = "username";
  const lcPassword = el("input"); lcPassword.type = "password";
  lcPassword.placeholder = "fresh local password";
  const lcOverwrite = el("input"); lcOverwrite.type = "checkbox";
  const lcStatus = el("pre");
  lcFile.onchange = () => {
    const file = lcFile.files[0];
    lcChosen.textContent = file ? " " + file.name + " " : " no file chosen ";
    if (file && !lcName.value) lcName.value = file.name.replace(/\.sav$/i, "");
  };
  const lcImport = el("button", "Import");
  lcImport.onclick = async () => {
    try {
      const file = lcFile.files[0];
      if (!file) throw new Error("Select a LostCity .sav file.");
      const bytes = new Uint8Array(await file.arrayBuffer());
      let binary = "";
      for (let i = 0; i < bytes.length; i += 0x8000) {
        binary += String.fromCharCode.apply(null, bytes.subarray(i, i + 0x8000));
      }
      const result = await postJSON("/api/players/import-lostcity", {
        username: lcName.value.trim(),
        password: lcPassword.value,
        overwrite: lcOverwrite.checked,
        dataBase64: btoa(binary),
      });
      lcStatus.textContent = "Imported " + result.summary.username +
        " (total level " + result.summary.totalLevel + ", bank items " +
        result.summary.bankItems + ").\n" +
        (result.warnings || []).map((w) => "Warning: " + w).join("\n");
      lcPassword.value = "";
      renderPlayers().then(() => box.append(lcStatus));
    } catch (err) { lcStatus.textContent = String(err.message || err); }
  };
  const lcRow = el("div");
  lcRow.append(lcChoose, lcChosen, lcName, lcPassword,
    el("label", " overwrite existing save "), lcOverwrite, lcImport);
  box.append(lcRow, lcStatus);
}

async function renderBots() {
  const box = $("bots");
  box.replaceChildren(el("h2", "Player bots"));
  let status;
  try { status = await api("/api/bots"); }
  catch (err) { box.append(el("p", String(err.message || err))); return; }
  const act = async (body) => {
    try { await postJSON("/api/bots/action", body); }
    catch (err) { box.append(el("p", String(err.message || err))); return; }
    renderBots();
  };
  const providers = status.providers.length
    ? status.providers.map((p) => p.name + "/" + p.model).join(", ")
    : "none configured (bots wander/skill silently)";
  box.append(el("p", "Providers: " + providers));
  box.append(el("p", "Model calls last minute: " + status.caps.usedLastMinute +
    " / " + status.caps.perMinute + " (per bot cap " + status.caps.perBotPerMinute + ")"));
  box.append(el("p", "Brain tick avg " + status.tick.avgMs.toFixed(2) + "ms, p95 " +
    status.tick.p95Ms.toFixed(2) + "ms, max " + status.tick.maxMs.toFixed(2) + "ms"));
  if (status.stress.want) {
    box.append(el("p", "Stress bots: " + status.stress.spawned + " / " + status.stress.want));
  }
  const enabled = el("input"); enabled.type = "checkbox"; enabled.checked = status.aiEnabled;
  const count = el("input"); count.type = "number"; count.min = "0"; count.max = "100";
  count.value = status.aiCount;
  const applyAI = el("button", "Apply AI bots");
  applyAI.onclick = () => act({ action: "ai", enabled: enabled.checked, count: Number(count.value) });
  const aiRow = el("div");
  aiRow.append(el("label", "AI bots enabled "), enabled, el("label", " count "), count, applyAI);
  if (status.parked) aiRow.append(el("span", " (parked: world empty)"));
  box.append(aiRow);
  const behaviour = el("select");
  for (const mode of ["woodcutting", "mining", "fishing", "combat_training", "pvp", "recruit", "auto"]) {
    const opt = el("option", mode); opt.value = mode; behaviour.append(opt);
  }
  const spawn = el("button", "Spawn bot");
  spawn.onclick = () => act({ action: "spawn", behaviour: behaviour.value });
  const spawnRow = el("div");
  spawnRow.append(behaviour, spawn);
  box.append(spawnRow);
  const table = el("table");
  const head = el("tr");
  for (const title of ["Name", "Kind", "Place", "HP%", "Provider", "Calls/min", "Behaviour", ""]) {
    head.append(el("th", title));
  }
  table.append(head);
  for (const bot of status.bots) {
    const row = el("tr");
    row.append(el("td", bot.displayName), el("td", bot.kind),
      el("td", bot.place + " (" + bot.x + "," + bot.y + ")"),
      el("td", String(bot.hpPercent)), el("td", bot.provider || ""),
      el("td", String(bot.callsLastMinute)));
    const sel = el("select");
    const modes = ["woodcutting", "mining", "fishing", "combat_training", "pvp", "auto", "manual"];
    if (!modes.includes(bot.kind)) {
      // Current state (ai/wander/stress/...) is not a settable
      // behaviour; show it selected so the dropdown tells the
      // truth and picking any mode below fires onchange.
      const cur = el("option", bot.kind); cur.value = ""; cur.selected = true;
      sel.append(cur);
    }
    for (const mode of modes) {
      const opt = el("option", mode); opt.value = mode;
      if (mode === bot.kind) opt.selected = true;
      sel.append(opt);
    }
    sel.onchange = () => act({ action: "behaviour", name: bot.name, behaviour: sel.value });
    const cell = el("td"); cell.append(sel); row.append(cell);
    const despawn = el("button", "Despawn");
    despawn.onclick = () => act({ action: "despawn", name: bot.name });
    const cell2 = el("td"); cell2.append(despawn); row.append(cell2);
    table.append(row);
  }
  box.append(table);
}

function renderPlugins() {
  const box = $("plugins");
  box.replaceChildren(el("h2", "Plugins"));
  const table = el("table");
  const head = el("tr");
  for (const title of ["Name", "Area", "Enabled", "Loaded", "Package", ""]) head.append(el("th", title));
  table.append(head);
  for (const plugin of catalog.catalog.plugins) {
    const row = el("tr");
    row.append(el("td", plugin.name), el("td", plugin.area),
      el("td", String(plugin.enabled)), el("td", String(plugin.loaded)),
      el("td", plugin.packageId || ""));
    const cell = el("td");
    if (plugin.packageId) {
      const del = el("button", "Delete");
      del.onclick = async () => {
        await postJSON("/api/plugins/delete", { packageId: plugin.packageId });
        await loadCatalog(); show("plugins");
      };
      cell.append(del);
    }
    row.append(cell);
    table.append(row);
  }
  box.append(table, el("h3", "Import plugin ZIP"));
  const file = el("input"); file.type = "file"; file.accept = ".zip,application/zip";
  const status = el("pre");
  const upload = el("button", "Upload");
  upload.onclick = async () => {
    try {
      const res = await fetch("/api/plugins/import", {
        method: "POST",
        headers: { "Content-Type": "application/zip" },
        body: file.files[0],
      });
      const body = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(body.error || ("HTTP " + res.status));
      status.textContent = "Installed " + body.name + " " + body.version + " (restart to load; enable it under Config)";
      await loadCatalog(); show("plugins");
    } catch (err) { status.textContent = String(err.message || err); }
  };
  box.append(file, upload, el("h3", "Install from release"));
  const pkg = el("input"); pkg.type = "text"; pkg.placeholder = "package-id";
  const ver = el("input"); ver.type = "text"; ver.placeholder = "1.0.0";
  const install = el("button", "Install");
  install.onclick = async () => {
    try {
      const body = await postJSON("/api/plugins/install", { packageId: pkg.value, version: ver.value });
      status.textContent = "Installed " + body.name + " " + body.version;
      await loadCatalog(); show("plugins");
    } catch (err) { status.textContent = String(err.message || err); }
  };
  box.append(pkg, ver, install, status);
}

// --- News tab (Phase 176): posts appear on the public website. ---
async function renderNews() {
  const box = $("news");
  box.replaceChildren(el("h2", "Website news"));
  const title = document.createElement("input"); title.placeholder = "Title"; title.maxLength = 200;
  const author = document.createElement("input"); author.placeholder = "Author (optional)";
  const body = document.createElement("textarea"); body.placeholder = "Post body"; body.rows = 6;
  const status = el("p");
  const add = el("button", "Post news");
  add.onclick = async () => {
    try {
      await postJSON("/api/news", { title: title.value, body: body.value, author: author.value });
      renderNews();
    } catch (err) { status.textContent = err.message; }
  };
  box.append(title, author, body, add, status);
  let data;
  try { data = await api("/api/news"); } catch (err) { status.textContent = err.message; return; }
  for (const post of data.posts || []) {
    const row = el("div");
    row.append(el("strong", post.title), document.createTextNode(" — " + new Date(post.createdAt).toLocaleString() + " "));
    if (!String(post.id).startsWith("md:")) {
      const del = el("button", "Delete");
      del.onclick = async () => {
        try { await api("/api/news?id=" + encodeURIComponent(post.id), { method: "DELETE" }); renderNews(); }
        catch (err) { status.textContent = err.message; }
      };
      row.append(del);
    }
    row.append(el("p", post.body));
    box.append(row);
  }
}

$("login-btn").onclick = () => {
  const token = $("token").value.trim();
  if (token) location.href = "/?token=" + encodeURIComponent(token);
};
for (const button of document.querySelectorAll("#tabs button")) {
  button.onclick = () => {
    show(button.dataset.tab);
    if (button.dataset.tab === "monitor") startMonitor();
    if (button.dataset.tab === "players") renderPlayers();
    if (button.dataset.tab === "bots") renderBots();
    if (button.dataset.tab === "news") renderNews();
  };
}
// If the cookie is already set, catalog loads and the login form goes away.
loadCatalog().then(() => show("dashboard")).catch(() => { /* stay on login */ });
