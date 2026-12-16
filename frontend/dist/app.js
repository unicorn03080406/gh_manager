// ghm frontend: plain JS over the Go API in app.go (window.go.main.App).
// The page edits a working copy of the config; the pending bar applies it.
"use strict";

const api = () => window.go.main.App;
const $ = (s, el = document) => el.querySelector(s);
const $$ = (s, el = document) => [...el.querySelectorAll(s)];

// ---------- icons (16px line set) ----------
const P = {
  map: '<path d="M9 4 3.5 6v14L9 18l6 2 5.5-2V4L15 6 9 4Z"/><path d="M9 4v14M15 6v14"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  folder: '<path d="M3.5 7.5a2 2 0 0 1 2-2h3.6l2 2.2h7.4a2 2 0 0 1 2 2v7.8a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2Z"/>',
  key: '<circle cx="8" cy="15" r="3.6"/><path d="m10.6 12.4 8.4-8.4M16 7l2.4 2.4M14 9l1.6 1.6"/>',
  check: '<path d="m5 12.5 4.2 4.2L19 7"/>',
  checkCircle: '<circle cx="12" cy="12" r="8.6"/><path d="m8.4 12.3 2.6 2.6 4.8-5.2"/>',
  alert: '<path d="M12 4 2.8 19.5h18.4Z"/><path d="M12 10v4.2M12 17.2v.1"/>',
  xCircle: '<circle cx="12" cy="12" r="8.6"/><path d="m9.2 9.2 5.6 5.6M14.8 9.2l-5.6 5.6"/>',
  x: '<path d="m6.5 6.5 11 11M17.5 6.5l-11 11"/>',
  sun: '<circle cx="12" cy="12" r="3.8"/><path d="M12 3v1.8M12 19.2V21M3 12h1.8M19.2 12H21M5.6 5.6l1.3 1.3M17.1 17.1l1.3 1.3M5.6 18.4l1.3-1.3M17.1 6.9l1.3-1.3"/>',
  moon: '<path d="M19.5 14.2A7.8 7.8 0 0 1 9.8 4.5 7.8 7.8 0 1 0 19.5 14.2Z"/>',
  monitor: '<rect x="3.5" y="4.5" width="17" height="11.5" rx="1.8"/><path d="M9 20h6M12 16v4"/>',
  pulse: '<path d="M3 12h4l2.5-6 5 12 2.5-6h4"/>',
  gear: '<circle cx="12" cy="12" r="3"/><path d="M12 3.5v2.2M12 18.3v2.2M3.5 12h2.2M18.3 12h2.2M6 6l1.6 1.6M16.4 16.4 18 18M6 18l1.6-1.6M16.4 7.6 18 6"/>',
  search: '<circle cx="11" cy="11" r="6"/><path d="m20 20-4.6-4.6"/>',
  open: '<path d="M14 4.5h5.5V10M19.5 4.5 11 13M18 14v4.5a1 1 0 0 1-1 1H5.5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1H10"/>',
  trash: '<path d="M4.5 7h15M9.5 7V4.8h5V7M6.5 7l.9 12.2a1 1 0 0 0 1 .9h7.2a1 1 0 0 0 1-.9L17.5 7"/>',
  download: '<path d="M12 4v11M7.5 10.5 12 15l4.5-4.5M5 19.5h14"/>',
  terminal: '<rect x="3.5" y="4.5" width="17" height="15" rx="2"/><path d="m7.5 9.5 3 2.5-3 2.5M12.5 15h4"/>',
  info: '<circle cx="12" cy="12" r="8.6"/><path d="M12 11v5.2M12 7.8v.1"/>',
  dot: '<circle cx="12" cy="12" r="3"/>',
};
const icon = (n, cls = "") => `<svg class="i ${cls}" viewBox="0 0 24 24" aria-hidden="true">${P[n]}</svg>`;

// ---------- state ----------
const S = {
  cfg: null, savedCfg: null, env: {}, view: "map", status: {}, firstRun: false, theme: "system",
  lookup: "", lookupRes: null,
};

const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
const clone = (o) => JSON.parse(JSON.stringify(o));
const folders = (a) => a.folders || [];
const acct = (id) => S.cfg.accounts.find((a) => a.id === id);
const isDefault = (a) => !!a && a.id === S.cfg.defaultId;
const nameOf = (a) => (a && (a.login || a.id)) || "";
const lower = (s) => (s || "").toLowerCase();
const plural = (n, w) => `${n} ${w}${n === 1 ? "" : "s"}`;
const errText = (e) => (e && (e.message || String(e))) || "Something went wrong";
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

// Every account keeps one identity colour: its position in the config.
const hue = (a) => `--id: var(--id-${Math.max(0, S.cfg.accounts.indexOf(a)) % 6})`;

function tilde(p) {
  const h = S.env.home || "";
  if (p && h && (lower(p) === lower(h) || lower(p).startsWith(lower(h) + "/"))) return "~" + p.slice(h.length);
  return p || "";
}

// Path as segments: parents dimmed, the folder itself strong.
function pathHTML(p) {
  const t = tilde(p);
  const i = t.lastIndexOf("/");
  if (i < 0) return `<span class="seg-end">${esc(t)}</span>`;
  return `<span class="seg-dim">${esc(t.slice(0, i + 1))}</span><span class="seg-end">${esc(t.slice(i + 1))}</span>`;
}

function avatar(a, size = "") {
  const letter = esc(nameOf(a).slice(0, 1).toUpperCase() || "?");
  const st = statusOf(a);
  const flag = size === "" && (st.cls === "bad" || st.cls === "warn") ? `<i class="flag ${st.cls === "bad" ? "bad" : ""}"></i>` : "";
  // The letter sits underneath; the GitHub photo covers it when it loads.
  const img = a.login ? `<img src="https://github.com/${encodeURIComponent(a.login)}.png?size=120" alt="" onerror="this.remove()">` : "";
  return `<span class="av ${size}" style="${hue(a)}">${letter}${img}${flag}</span>`;
}

function statusOf(a) {
  const s = S.status[a.id];
  if (!s) return { cls: "", text: "Checking…" };
  if (!s.activeLogin) return { cls: "bad", text: "Not signed in" };
  const real = (s.problems || []).filter((p) => p !== "git config not applied yet");
  if (real.length) return { cls: "warn", text: real[0] };
  return { cls: "ok", text: `Signed in as ${s.activeLogin}` };
}

// ---------- toast & dialogs ----------
let toastT;
function toast(msg, bad = false) {
  const t = $("#toast");
  t.innerHTML = (bad ? icon("alert") : icon("check")) + `<span>${esc(msg)}</span>`;
  t.className = "toast" + (bad ? " bad" : "");
  t.hidden = false;
  clearTimeout(toastT);
  toastT = setTimeout(() => (t.hidden = true), bad ? 6500 : 3200);
}

let onClose = null;
function dialog(html, { wide = false, close } = {}) {
  const d = $("#dialog");
  d.className = "dialog" + (wide ? " wide" : "");
  d.innerHTML = html;
  $("#scrim").hidden = false;
  onClose = close || null;
  setTimeout(() => { const f = d.querySelector("input:not([type=checkbox]), .btn.primary"); if (f) f.focus(); }, 30);
  return d;
}
function closeDialog() {
  if ($("#scrim").hidden) return;
  $("#scrim").hidden = true;
  const cb = onClose;
  onClose = null;
  if (cb) cb();
}
$("#scrim").addEventListener("mousedown", (e) => { if (e.target.id === "scrim") closeDialog(); });
document.addEventListener("keydown", (e) => { if (e.key === "Escape") closeDialog(); });

function confirmDialog({ title, body, ok, danger = false, check = "" }) {
  return new Promise((resolve) => {
    let result = null;
    const d = dialog(`<h3>${esc(title)}</h3><p>${body}</p>${check}
      <div class="dialog-actions"><button class="btn ghost" data-no>Cancel</button><button class="btn ${danger ? "solid-danger" : "primary"}" data-yes>${esc(ok)}</button></div>`,
      { close: () => resolve(result) });
    $("[data-no]", d).onclick = closeDialog;
    $("[data-yes]", d).onclick = () => { result = { checked: !!$("input[type=checkbox]:checked", d) }; closeDialog(); };
  });
}

async function call(fn, ...args) {
  try { return await api()[fn](...args); }
  catch (e) { toast(errText(e), true); throw e; }
}

// ---------- theme ----------
const media = matchMedia("(prefers-color-scheme: dark)");
function paintTheme() {
  const dark = S.theme === "dark" || (S.theme === "system" && media.matches);
  document.documentElement.dataset.theme = dark ? "dark" : "light";
  $$("#theme-seg button").forEach((b) => b.setAttribute("aria-checked", String(b.dataset.theme === S.theme)));
}
media.addEventListener("change", paintTheme);
function renderThemeSeg() {
  $("#theme-seg").innerHTML = [["system", "monitor", "Auto"], ["light", "sun", "Light"], ["dark", "moon", "Dark"]]
    .map(([t, i, l]) => `<button role="radio" data-theme="${t}" title="${l === "Auto" ? "Follow system" : l}">${icon(i)}<span>${l}</span></button>`).join("");
  $$("#theme-seg button").forEach((b) => (b.onclick = () => {
    S.theme = b.dataset.theme;
    localStorage.setItem("ghm.theme", S.theme);
    paintTheme();
    api().SetTheme(S.theme).catch(() => {});
  }));
  paintTheme();
}

// ---------- pending changes ----------
function changeList() {
  const out = [];
  const now = S.cfg;
  if (S.firstRun || !S.savedCfg) {
    out.push(`Set up ghm with ${plural(now.accounts.length, "account")}`);
    const d = now.accounts.find(isDefault);
    if (d) out.push(`${nameOf(d)} is the default account`);
  }
  const was = S.savedCfg || { accounts: [], defaultId: "", shellHooks: now.shellHooks };
  const before = Object.fromEntries(was.accounts.map((a) => [a.id, a]));
  for (const a of now.accounts) {
    const b = before[a.id];
    const n = nameOf(a);
    if (!b) {
      out.push(`Add ${n}` + (folders(a).length ? ` for ${folders(a).map(tilde).join(", ")}` : ""));
      continue;
    }
    if (a.name !== b.name || a.email !== b.email) out.push(`${n} commits as ${a.name} <${a.email}>`);
    const bf = folders(b).map(lower), af = folders(a).map(lower);
    folders(a).filter((f) => !bf.includes(lower(f))).forEach((f) => out.push(`${n} gets ${tilde(f)}`));
    folders(b).filter((f) => !af.includes(lower(f))).forEach((f) => out.push(`${n} no longer owns ${tilde(f)}`));
    if ((a.sshKey || "") !== (b.sshKey || "")) out.push(a.sshKey ? `${n} uses SSH key ${tilde(a.sshKey)}` : `${n} stops using an SSH key`);
    if (!!a.claudeSettings !== !!b.claudeSettings) out.push(`${n}: Claude Code settings ${a.claudeSettings ? "on" : "off"}`);
    if (a.login !== b.login && a.login) out.push(`${n} is linked to GitHub user ${a.login}`);
  }
  for (const b of was.accounts) if (!acct(b.id)) out.push(`Remove ${nameOf(b)}`);
  if (S.savedCfg && was.defaultId !== now.defaultId && acct(now.defaultId)) out.push(`${nameOf(acct(now.defaultId))} becomes the default`);
  if (S.savedCfg && !!was.shellHooks !== !!now.shellHooks) out.push(`Shell hooks ${now.shellHooks ? "on" : "off"}`);
  return out;
}

function updatePending() {
  const list = changeList();
  const bar = $("#pending");
  bar.hidden = list.length === 0;
  $("#pending-text").textContent = S.firstRun ? "Ready to set up this machine" : `${plural(list.length, "change")} not applied`;
  $("#pending-discard").hidden = S.firstRun || !S.savedCfg;
}

$("#pending-review").onclick = () => {
  const d = dialog(`<h3>Changes to apply</h3><p>Nothing on this machine changes until you apply.</p>
    <div class="list">${changeList().map((c) => `<div class="li">${icon("dot", "neutral")}<div class="grow">${esc(c)}</div></div>`).join("")}</div>
    <div class="dialog-actions"><button class="btn ghost" data-x>Close</button><button class="btn primary" data-apply>Apply changes</button></div>`);
  $("[data-x]", d).onclick = closeDialog;
  $("[data-apply]", d).onclick = () => { closeDialog(); applyNow(); };
};
$("#pending-discard").onclick = async () => {
  const ok = await confirmDialog({ title: "Discard changes?", body: "Your edits since the last apply are thrown away. Sign-ins you completed stay.", ok: "Discard", danger: true });
  if (!ok) return;
  S.cfg = clone(S.savedCfg);
  if (!acct(S.view)) S.view = "map";
  render();
};
$("#btn-apply").onclick = () => applyNow();

async function applyNow() {
  const problems = await api().Validate(S.cfg);
  if (problems) {
    const d = dialog(`<h3>A few things to fix first</h3><p>Apply needs these settled.</p>
      <div class="list">${problems.split("\n").map((p) => `<div class="li">${icon("alert", "warn")}<div class="grow">${esc(p)}</div></div>`).join("")}</div>
      <div class="dialog-actions"><button class="btn primary" data-x>OK</button></div>`);
    $("[data-x]", d).onclick = closeDialog;
    return;
  }
  const b = $("#btn-apply");
  b.disabled = true;
  b.innerHTML = `<span class="spinner"></span> Applying`;
  try {
    const res = await api().SaveAndApply(S.cfg);
    S.cfg = res.config;
    S.cfg.accounts = S.cfg.accounts || [];
    S.savedCfg = clone(S.cfg);
    S.firstRun = false;
    showApplied(res.report);
    refreshStatus();
  } catch (e) {
    const d = dialog(`<h3>Apply stopped</h3><p>Nothing after this point was changed.</p><div class="list"><div class="li">${icon("xCircle", "bad")}<div class="grow">${esc(errText(e))}</div></div></div>
      <div class="dialog-actions"><button class="btn primary" data-x>OK</button></div>`);
    $("[data-x]", d).onclick = closeDialog;
  } finally {
    b.disabled = false;
    b.textContent = "Apply changes";
    render();
  }
}

function showApplied(r) {
  const items = (r.changes || []).map((c) => `<div class="li">${icon("check", "ok")}<div class="grow sub">${esc(c)}</div></div>`)
    .concat((r.warnings || []).map((w) => `<div class="li">${icon("alert", "warn")}<div class="grow">${esc(w)}</div></div>`));
  const d = dialog(`<h3>Applied</h3><p>Git uses the new setup right away.${S.cfg.shellHooks ? " Open a new terminal so gh follows it too." : ""}</p>
    <div class="list">${items.join("")}</div>
    <div class="dialog-actions"><button class="btn primary" data-x>Done</button></div>`, { wide: true });
  $("[data-x]", d).onclick = closeDialog;
}

// ---------- rendering ----------
function render() {
  if (S.view !== "map" && !acct(S.view)) S.view = "map";
  renderSide();
  $("#main").innerHTML = S.view === "map" ? mapPage() : accountPage(acct(S.view));
  bindPage();
  updatePending();
}

function renderSide() {
  const nav = $("#nav-map");
  nav.innerHTML = `${icon("map")}<span>Map</span>`;
  nav.classList.toggle("on", S.view === "map");
  const sorted = [...S.cfg.accounts].sort((x, y) => (isDefault(y) - isDefault(x)) || nameOf(x).localeCompare(nameOf(y)));
  $("#account-list").innerHTML = sorted.map((a) => {
    const st = statusOf(a);
    const sub = st.cls === "bad" || st.cls === "warn" ? `<div class="acct-sub ${st.cls}">${esc(st.cls === "bad" ? "Not signed in" : "Needs attention")}</div>`
      : `<div class="acct-sub">${isDefault(a) ? "Default" : plural(folders(a).length, "folder")}</div>`;
    return `<button class="acct ${S.view === a.id ? "on" : ""}" data-go="${esc(a.id)}">${avatar(a)}<span class="acct-text"><div class="acct-name">${esc(nameOf(a))}</div>${sub}</span></button>`;
  }).join("");
  $("#btn-add").innerHTML = icon("plus");
  $("#btn-import").innerHTML = `${icon("download")}<span>Import from gh</span>`;
  $("#btn-doctor").innerHTML = `${icon("pulse")}<span>Health check</span>`;
  $("#btn-settings").innerHTML = `${icon("gear")}<span>Settings</span>`;
}

function mapPage() {
  const d = S.cfg.accounts.find(isDefault);
  const rules = [];
  for (const a of S.cfg.accounts) if (!isDefault(a)) for (const f of folders(a)) rules.push({ f, a });
  rules.sort((x, y) => lower(tilde(x.f)).localeCompare(lower(tilde(y.f))));
  const hit = S.lookupRes;
  const rowCls = (a, f) => !hit ? "" : (hit.accountId === a.id && lower(hit.folder) === lower(f) ? "hit" : "dim");
  const who = (a) => `<span class="ter-who"><span class="who-text"><b>${esc(nameOf(a))}</b><span>${esc(a.email || "no email yet")}</span></span>${avatar(a, "sm")}</span>`;

  const notices = [];
  if (!S.env.ghInstalled) notices.push(`<div class="notice bad">${icon("xCircle")}<p><b>GitHub CLI isn't installed.</b> ghm signs accounts in through gh. Install it from cli.github.com, then reopen ghm.</p></div>`);
  if (S.firstRun) notices.push(`<div class="notice">${icon("info")}<p>${d ? `ghm found <b>${esc(nameOf(d))}</b> signed in to gh and made it your default account.` : "No gh sign-in found yet."} Add your other accounts and give each a folder. Nothing on this machine changes until you apply.</p></div>`);

  return `<div class="page">
    ${notices.join("")}
    <div class="page-head"><div class="grow"><h1>Who you are, folder by folder</h1>
      <p>Inside each folder below, commits, pushes and gh commands use its account. Everywhere else uses the default.</p></div></div>

    <label class="lookup">${icon("search")}<input id="lookup" value="${esc(S.lookup)}" placeholder="Check any folder: type or paste a path" spellcheck="false">
      <button class="btn ghost sm" id="lookup-pick">${icon("folder")}Browse</button></label>
    <div class="answer" id="answer">${answerHTML()}</div>

    <div class="territory">
      ${rules.map((r) => `<button class="ter ${rowCls(r.a, r.f)}" style="${hue(r.a)}" data-go="${esc(r.a.id)}">
        <span class="bar"></span><span class="ter-path"><span class="segs path">${pathHTML(r.f)}</span><small>and everything inside it</small></span>${who(r.a)}</button>`).join("")}
      ${d ? `<button class="ter rest ${hit ? (hit.accountId === d.id && !hit.folder ? "hit" : "dim") : ""}" style="${hue(d)}" data-go="${esc(d.id)}">
        <span class="bar"></span><span class="ter-path"><span class="segs">Everywhere else</span><small>the default account</small></span>${who(d)}</button>` : ""}
      ${rules.length === 0 ? `<div class="empty-map"><p>${d ? "Only the default account so far. Add a work or client account and give it the folder that holds its repositories." : "No accounts yet. Add the GitHub account you use most; it becomes the default."}</p>
        <button class="btn primary" id="empty-add">${icon("plus")}Add account</button></div>` : ""}
    </div>

    <div class="mechanics">
      <div>${icon("terminal")}<h3>Commits</h3><p>Name and email per folder, through <code>includeIf</code> in your global git config.</p></div>
      <div>${icon("key")}<h3>Push and pull</h3><p>HTTPS signs in through gh with the folder's account. SSH uses the account's key when it has one.</p></div>
      <div>${icon("folder")}<h3>gh commands</h3><p class="${S.cfg.shellHooks ? "" : "off"}">${S.cfg.shellHooks ? "Your shell switches gh's account when you change folder." : "Shell hooks are off, so gh uses one account everywhere. Turn them on in Settings."}</p></div>
    </div>
  </div>`;
}

function answerHTML() {
  const r = S.lookupRes;
  if (!S.lookup.trim()) return `<span class="hint">See which account git and gh will use in any folder, including ones that don't exist yet.</span>`;
  if (!r) return `<span class="hint">Checking…</span>`;
  const a = acct(r.accountId);
  if (!a) return `<span class="hint">Add an account first.</span>`;
  const where = r.folder ? `inside <span class="path">${esc(tilde(r.folder))}</span>` : "outside every scoped folder";
  let s = `<span style="${hue(a)}">This path is ${where}, so you work as <span class="who">${esc(nameOf(a))}</span>: commits by <b>${esc(a.name || "?")} &lt;${esc(a.email || "?")}&gt;</b>.</span>`;
  if (r.inRepo && r.gitMismatch) s += `<br><span class="warn">${esc(r.gitMismatch)}</span>`;
  else if (r.inRepo) s += ` <span class="hint">Git confirms it for this repository.</span>`;
  return s;
}

function accountPage(a) {
  const st = S.status[a.id];
  const def = isDefault(a);
  const signed = st && st.activeLogin;
  const dir = a.ghConfigDir || S.env.systemGhDir;
  const ss = statusOf(a);
  const issues = st ? (st.problems || []).filter((p) => !p.startsWith("not signed in") && p !== "git config not applied yet") : [];
  const sIcon = ss.cls === "ok" ? "checkCircle" : ss.cls === "bad" ? "xCircle" : ss.cls === "warn" ? "alert" : "dot";

  return `<div class="page" style="${hue(a)}">
    <div class="page-head">${avatar(a, "lg")}
      <div class="grow"><h1>${esc(nameOf(a))}</h1>
        <p>${def ? "Default account. Used everywhere no folder rule applies." : folders(a).length ? `Used inside ${plural(folders(a).length, "folder")}.` : "Not used anywhere yet: add a folder below."}</p></div>
      ${def ? "" : `<button class="btn" id="make-default">Make default</button>`}
    </div>

    <section class="group"><h2>GitHub sign-in</h2><div class="box">
      <div class="row"><div class="status ${ss.cls} grow">${st ? icon(sIcon) : `<span class="spinner"></span>`}
          <div class="grow"><div class="label">${esc(st ? ss.text : "Checking gh…")}</div>
          <div class="sub ellipsis">Stored in <span class="path" title="${esc(dir)}">${esc(tilde(dir))}</span></div></div></div>
        <button class="btn ${signed ? "ghost" : "primary"}" id="login-web">${signed ? "Sign in again" : "Sign in with browser"}</button>
        <button class="btn ghost" id="login-token">Use a token</button>
        ${signed ? `<button class="btn ghost" id="logout">Sign out</button>` : ""}
      </div>
      ${issues.length ? `<ul class="issues">${issues.map((p) => `<li>${esc(p)}</li>`).join("")}</ul>` : ""}
    </div></section>

    <section class="group"><h2>Commits</h2><div class="box"><div class="fields">
      <div class="row"><label class="field">Name<input class="input" data-f="name" value="${esc(a.name)}" spellcheck="false" placeholder="Jane Doe"></label></div>
      <div class="row"><label class="field">Email<input class="input" data-f="email" value="${esc(a.email)}" spellcheck="false" placeholder="jane@example.com"></label></div>
    </div>
    ${st && st.user ? `<div class="row"><div class="sub grow">Keep your address private with GitHub's no-reply email.</div><button class="btn ghost sm" id="use-noreply">Use ${esc(`${st.user.id}+${st.user.login}@users.noreply.github.com`)}</button></div>` : ""}
    </div></section>

    ${def ? "" : `<section class="group"><h2>Folders</h2><div class="box">
      ${folders(a).map((f, i) => `<div class="row folder-row">${icon("folder")}<span class="path" title="${esc(f)}">${pathHTML(f)}</span>
        <span class="row-actions"><button class="btn ghost sm" data-reveal="${esc(f)}" title="Show in file manager">${icon("open")}Open</button>
        <button class="btn ghost sm" data-rmf="${i}">${icon("x")}Remove</button></span></div>`).join("")}
      <div class="row"><button class="btn" id="add-folder">${icon("plus")}Add folder</button>
        <input class="input mono" id="folder-path" placeholder="or paste a path and press Enter" spellcheck="false"></div>
    </div></section>`}

    <section class="group"><h2>SSH key</h2><div class="box">
      <div class="row"><label class="field">Private key for git@github.com remotes<input class="input mono" data-f="sshKey" value="${esc(a.sshKey || "")}" placeholder="None: HTTPS through gh only" spellcheck="false"></label>
        <button class="btn" id="pick-key" style="align-self:flex-end">Browse</button></div>
      <div class="row"><button class="btn" id="gen-key">${icon("key")}Create key and add to GitHub</button>
        ${a.sshKey ? `<button class="btn ghost" id="upload-key">Add public key to GitHub</button><button class="btn ghost" id="test-key">Test connection</button>` : ""}
        <span class="result" id="ssh-result"></span></div>
    </div></section>

    ${def ? "" : `<section class="group"><h2>Claude Code</h2><div class="box">
      <div class="row"><div class="grow"><div class="label">Run gh as ${esc(nameOf(a))} in Claude Code sessions</div>
        <div class="sub">Adds GH_CONFIG_DIR to .claude/settings.local.json in each folder. Other settings in that file stay.</div></div>
        <span class="switch"><input type="checkbox" data-f="claudeSettings" ${a.claudeSettings ? "checked" : ""} aria-label="Claude Code settings"><span></span></span></div>
    </div></section>`}

    <div class="page-foot"><button class="btn danger" id="remove-acct">${icon("trash")}Remove account</button></div>
  </div>`;
}

// ---------- page events ----------
document.addEventListener("click", (e) => {
  const t = e.target.closest("[data-go], [data-view]");
  if (!t) return;
  S.view = t.dataset.go || t.dataset.view;
  render();
  $("#main-scroll").scrollTop = 0;
});

let lookupT;
function bindPage() {
  const m = $("#main");
  if (S.view === "map") {
    const inp = $("#lookup", m);
    inp.oninput = () => {
      S.lookup = inp.value;
      clearTimeout(lookupT);
      if (!S.lookup.trim()) { S.lookupRes = null; return refreshMap(); }
      lookupT = setTimeout(runLookup, 220);
    };
    $("#lookup-pick", m).onclick = async (e) => {
      e.preventDefault();
      const p = await call("PickFolder", "Folder to check");
      if (p) { S.lookup = p; inp.value = p; runLookup(); }
    };
    const ea = $("#empty-add", m);
    if (ea) ea.onclick = addAccountDialog;
    return;
  }
  const a = acct(S.view);
  $$("[data-f]", m).forEach((inp) => {
    const f = inp.dataset.f;
    inp.addEventListener(inp.type === "checkbox" ? "change" : "input", () => {
      a[f] = inp.type === "checkbox" ? inp.checked : inp.value;
      updatePending();
      if (f === "name" || f === "email") renderSide();
      if (f === "sshKey") { clearTimeout(S.keyT); S.keyT = setTimeout(render, 700); }
    });
  });
  const on = (id, fn) => { const el = $("#" + id, m); if (el) el.onclick = fn; };
  on("make-default", async () => {
    S.cfg = await call("SetDefault", S.cfg, a.id);
    S.cfg.accounts = S.cfg.accounts || [];
    render();
  });
  on("login-web", () => loginWeb(a));
  on("login-token", () => loginToken(a));
  on("logout", async () => {
    const login = S.status[a.id].activeLogin;
    const ok = await confirmDialog({ title: `Sign out ${login}?`, body: `Pushes and pulls in ${esc(nameOf(a))}'s folders stop working until you sign in again.`, ok: "Sign out", danger: true });
    if (!ok) return;
    await call("Logout", a.ghConfigDir || "", login);
    toast(`Signed out ${login}`);
    refreshStatus(a.id);
  });
  on("use-noreply", () => { const s = S.status[a.id]; a.email = `${s.user.id}+${s.user.login}@users.noreply.github.com`; render(); });
  on("add-folder", async () => { const p = await call("PickFolder", `Folder for ${nameOf(a)}`); if (p) addFolder(a, p); });
  const fp = $("#folder-path", m);
  if (fp) fp.onkeydown = (e) => { if (e.key === "Enter" && fp.value.trim()) addFolder(a, fp.value.trim()); };
  $$("[data-rmf]", m).forEach((b) => (b.onclick = () => { a.folders.splice(+b.dataset.rmf, 1); render(); }));
  $$("[data-reveal]", m).forEach((b) => (b.onclick = () => call("Reveal", b.dataset.reveal)));
  on("pick-key", async () => { const p = await call("PickFile", "Private SSH key (not the .pub file)"); if (p) { a.sshKey = p.replace(/\.pub$/, ""); render(); } });
  const result = (cls, html) => { const el = $("#ssh-result"); el.className = "result " + cls; el.innerHTML = html; };
  on("gen-key", async () => {
    if (!a.email) return toast("Add the commit email first: it labels the key.", true);
    result("", `<span class="spinner"></span>`);
    try {
      const r = await api().GenerateSSHKey(a.id, a.email, a.ghConfigDir || "");
      a.sshKey = r.path;
      render();
      r.uploaded ? result("ok", "Created and added to GitHub.") : result("warn", `Created, but GitHub didn't take it: ${esc(r.error)}`);
    } catch (e) { result("bad", esc(errText(e))); }
  });
  on("upload-key", async () => {
    result("", `<span class="spinner"></span>`);
    try { await api().UploadSSHKey(a.id, a.sshKey, a.ghConfigDir || ""); result("ok", "Added to GitHub."); }
    catch (e) { result("bad", esc(errText(e))); }
  });
  on("test-key", async () => {
    result("", `<span class="spinner"></span>`);
    try {
      const who = await api().TestSSH(a.sshKey);
      !a.login || lower(who) === lower(a.login) ? result("ok", `GitHub knows this key as ${esc(who)}.`) : result("warn", `This key belongs to ${esc(who)}, not ${esc(a.login)}.`);
    } catch (e) { result("bad", esc(errText(e))); }
  });
  on("remove-acct", () => removeAccount(a));
}

async function runLookup() {
  try { S.lookupRes = await api().Resolve(S.cfg, S.lookup.trim()); } catch { S.lookupRes = null; }
  refreshMap();
}
function refreshMap() {
  // Re-render the map but keep the caret in the lookup field.
  const inp = $("#lookup");
  const pos = inp ? inp.selectionStart : null;
  render();
  const n = $("#lookup");
  if (n && pos !== null) { n.focus(); n.setSelectionRange(pos, pos); }
}

function addFolder(a, p) {
  const norm = p.replace(/\\/g, "/").replace(/\/+$/, "");
  const owner = S.cfg.accounts.find((x) => folders(x).some((f) => lower(f) === lower(norm)));
  if (owner) return toast(`${tilde(norm)} already belongs to ${nameOf(owner)}.`, true);
  a.folders = [...folders(a), norm];
  render();
}

// ---------- accounts ----------
async function slug(s) { return api().Slug(s); }

function addAccountDialog() {
  const d = dialog(`<h3>Add an account</h3>
    <p>Name it after where you use it. Its GitHub sign-in is kept apart from your other accounts.</p>
    <label class="field">Name<input class="input" id="new-id" placeholder="work, client-a, oss" spellcheck="false"></label>
    <p class="note" id="new-hint">&nbsp;</p>
    <div class="dialog-actions"><button class="btn ghost" data-x>Cancel</button><button class="btn primary" data-ok disabled>Add and sign in</button></div>`);
  const inp = $("#new-id", d), ok = $("[data-ok]", d);
  let id = "";
  inp.oninput = async () => {
    id = await slug(inp.value);
    const taken = !!acct(id);
    ok.disabled = !id || taken;
    $("#new-hint", d).innerHTML = !id ? "&nbsp;" : taken ? `<span class="result bad">${esc(id)} is already an account.</span>` : `Its gh sign-in will live in <span class="path">${esc(tilde(S.env.home + "/.config/gh-" + id))}</span>`;
  };
  inp.onkeydown = (e) => { if (e.key === "Enter" && !ok.disabled) ok.click(); };
  $("[data-x]", d).onclick = closeDialog;
  ok.onclick = async () => {
    const first = S.cfg.accounts.length === 0;
    const a = { id, login: "", name: "", email: "", ghConfigDir: first ? "" : await api().AccountGHDir(id), sshKey: "", folders: [], claudeSettings: false };
    S.cfg.accounts.push(a);
    if (first) S.cfg.defaultId = id;
    S.status[id] = { id, logins: [], activeLogin: "", problems: ["not signed in"] };
    closeDialog();
    S.view = id;
    render();
    loginWeb(a);
  };
}
$("#btn-add").onclick = addAccountDialog;

$("#btn-import").onclick = async () => {
  const cands = await call("ImportCandidates", S.cfg);
  if (!cands || !cands.length) return toast("No other gh sign-ins to import.");
  const d = dialog(`<h3>Import from gh</h3>
    <p>gh's own config holds these sign-ins, but only one can be active there at a time. Importing gives each its own account in ghm.</p>
    <div class="list">${cands.map((l) => `<div class="li" style="align-items:center"><span class="av sm" style="--id: var(--id-${S.cfg.accounts.length % 6})">${esc(l[0].toUpperCase())}</span><div class="grow"><b>${esc(l)}</b></div><button class="btn primary sm" data-imp="${esc(l)}">Import</button></div>`).join("")}</div>
    <div class="dialog-actions"><button class="btn ghost" data-x>Close</button></div>`);
  $("[data-x]", d).onclick = closeDialog;
  $$("[data-imp]", d).forEach((b) => (b.onclick = async () => {
    b.disabled = true;
    b.innerHTML = `<span class="spinner"></span>`;
    try {
      const a = await api().ImportLogin(S.cfg, b.dataset.imp);
      a.folders = a.folders || [];
      S.cfg.accounts.push(a);
      closeDialog();
      S.view = a.id;
      render();
      refreshStatus(a.id);
      toast(`Imported ${a.login}. Give it a folder, then apply.`);
    } catch (e) { b.textContent = "Failed"; toast(errText(e), true); }
  }));
};

async function removeAccount(a) {
  if (isDefault(a) && S.cfg.accounts.length > 1) return toast("Make another account the default first.", true);
  const own = !!a.ghConfigDir && lower(a.ghConfigDir) !== lower(S.env.systemGhDir);
  const r = await confirmDialog({
    title: `Remove ${nameOf(a)}?`,
    body: "Its folder rules go away when you apply. Repositories and SSH keys stay where they are.",
    ok: "Remove", danger: true,
    check: own ? `<label class="check"><input type="checkbox"><span>Also sign out and delete its gh sign-in now<small>${esc(tilde(a.ghConfigDir))} is deleted immediately and can't be restored.</small></span></label>` : "",
  });
  if (!r) return;
  if (r.checked) { try { await api().RemoveAuth(a.ghConfigDir, a.login); } catch (e) { toast(errText(e), true); } }
  S.cfg.accounts = S.cfg.accounts.filter((x) => x !== a);
  if (!S.cfg.accounts.length) S.cfg.defaultId = "";
  delete S.status[a.id];
  S.view = "map";
  render();
}

// ---------- sign-in ----------
function fillFromUser(a, res) {
  if (!res || !res.user) return;
  a.login = res.user.login;
  if (!a.name) a.name = res.user.name || res.user.login;
  if (!a.email) a.email = res.user.email || res.noreply;
}

let loginFor = null, loginDone = false;
function loginWeb(a) {
  loginFor = a;
  loginDone = false;
  const d = dialog(`<h3>Sign in ${esc(nameOf(a))}</h3>
    <p id="lw-text">Starting GitHub sign-in…</p>
    <div id="lw-code"></div>
    <div class="waiting" id="lw-wait"><span class="spinner"></span><span>Waiting for GitHub</span></div>
    <div class="dialog-actions"><button class="btn ghost" id="lw-open" hidden>${icon("open")}Open GitHub again</button><button class="btn ghost" data-x>Cancel</button></div>`,
    { close: () => { if (!loginDone) api().CancelLogin(); loginFor = null; } });
  $("[data-x]", d).onclick = closeDialog;
  api().StartLogin(a.ghConfigDir || "");
}

function onLogin(ev) {
  const a = loginFor;
  if (!a) return;
  if (ev.stage === "code") {
    const [l, r] = ev.code.split("-");
    $("#lw-text").innerHTML = "GitHub opened in your browser. Enter this code there. It's already on your clipboard. <b>Check the browser is signed in as the account you want</b> before you approve.";
    $("#lw-code").innerHTML = `<div class="code"><span>${esc(l)}</span><span class="dash">-</span><span>${esc(r)}</span></div>`;
    const o = $("#lw-open");
    o.hidden = false;
    o.onclick = () => window.runtime.BrowserOpenURL(ev.url);
  } else if (ev.stage === "done") {
    loginDone = true;
    if (ev.error) {
      if (/cancel/i.test(ev.error)) return;
      $("#lw-text").innerHTML = `<span class="result bad">${esc(ev.error)}</span>`;
      $("#lw-code").innerHTML = "";
      $("#lw-wait").hidden = true;
      return;
    }
    const dup = S.cfg.accounts.find((x) => x !== a && x.login && lower(x.login) === lower(ev.user.login));
    fillFromUser(a, ev);
    closeDialog();
    toast(dup ? `Signed in as ${ev.user.login}, the same GitHub user as ${dup.id}.` : `Signed in as ${ev.user.login}`, !!dup);
    render();
    refreshStatus(a.id);
  }
}

function loginToken(a) {
  const d = dialog(`<h3>Sign in with a token</h3>
    <p>Paste a personal access token for this account. Classic tokens need <code>repo</code>, <code>read:org</code> and <code>gist</code>; add <code>admin:public_key</code> to upload SSH keys.</p>
    <label class="field">Token<input class="input mono" type="password" id="tok" placeholder="ghp_… or github_pat_…" spellcheck="false"></label>
    <div class="dialog-actions"><button class="btn ghost" data-x>Cancel</button><button class="btn primary" data-ok>Sign in</button></div>`);
  $("[data-x]", d).onclick = closeDialog;
  $("#tok", d).onkeydown = (e) => { if (e.key === "Enter") $("[data-ok]", d).click(); };
  $("[data-ok]", d).onclick = async () => {
    const b = $("[data-ok]", d);
    b.disabled = true;
    b.innerHTML = `<span class="spinner"></span>`;
    try {
      const res = await api().LoginWithToken(a.ghConfigDir || "", $("#tok", d).value);
      fillFromUser(a, res);
      closeDialog();
      toast(`Signed in as ${res.user.login}`);
      render();
      refreshStatus(a.id);
    } catch (e) { b.disabled = false; b.textContent = "Sign in"; toast(errText(e), true); }
  };
}

// ---------- status ----------
async function refreshStatus(id) {
  try {
    if (id) S.status[id] = await api().AccountStatus(S.cfg, id);
    else {
      const list = await api().Statuses(S.cfg);
      S.status = Object.fromEntries(list.map((s) => [s.id, s]));
    }
  } catch { /* shown per account */ }
  const inp = document.activeElement;
  if (inp && inp.matches("input")) { renderSide(); return; } // don't steal focus while typing
  render();
}

// ---------- health check & settings ----------
$("#btn-doctor").onclick = async () => {
  const d = dialog(`<h3>Health check</h3><p>Checks the applied setup: tools, git config, shell hooks, and each account's sign-in.</p>
    <div id="doc" class="waiting"><span class="spinner"></span><span>Checking</span></div>
    <div class="dialog-actions"><button class="btn primary" data-x>Close</button></div>`, { wide: true });
  $("[data-x]", d).onclick = closeDialog;
  const checks = await call("Doctor", S.cfg);
  const el = $("#doc", d);
  if (!el) return;
  el.className = "list";
  el.innerHTML = checks.map((c) => `<div class="li">${icon(c.ok ? "checkCircle" : "xCircle", c.ok ? "ok" : "bad")}<div class="grow"><b>${esc(c.title)}</b><div class="sub">${esc(c.detail)}</div></div></div>`).join("");
};

$("#btn-settings").onclick = async () => {
  const d = dialog(`<h3>Settings</h3>
    <div class="box" style="margin-top:14px">
      <div class="row"><div class="grow"><div class="label">Shell hooks</div>
        <div class="sub">Let gh follow the folder you're in. Adds one line to your bash, zsh and PowerShell profiles, and a fish config file. Git works without them.</div></div>
        <span class="switch"><input type="checkbox" id="set-hooks" ${S.cfg.shellHooks ? "checked" : ""} aria-label="Shell hooks"><span></span></span></div>
      <div class="row" id="hook-files"><span class="spinner"></span></div>
    </div>
    <div class="box" style="margin-top:14px">
      <div class="row"><div class="grow"><div class="label">Remove ghm's changes</div>
        <div class="sub">Takes ghm's block out of your git config and removes the shell hooks and Claude settings. Your gh sign-ins and SSH keys stay.</div></div>
        <button class="btn danger" id="set-uninstall">Remove changes</button></div>
    </div>
    <div class="dialog-actions"><button class="btn primary" data-x>Done</button></div>`, { wide: true });
  $("[data-x]", d).onclick = closeDialog;
  $("#set-hooks", d).onchange = (e) => { S.cfg.shellHooks = e.target.checked; render(); };
  const hs = await api().HookStatus();
  const keys = Object.keys(hs).sort();
  const hf = $("#hook-files", d);
  if (hf) {
    hf.className = "row stack";
    hf.innerHTML = keys.length ? keys.map((k) => { const [sh, p] = k.split(": "); return `<div class="sub">${hs[k] ? icon("check", "") : icon("dot", "")} ${esc(sh)} <span class="path">${esc(tilde(p))}</span>${hs[k] ? "" : " (not loaded yet)"}</div>`; }).join("") : `<div class="sub">No supported shells found.</div>`;
  }
  $("#set-uninstall", d).onclick = async () => {
    closeDialog();
    const ok = await confirmDialog({ title: "Remove ghm's changes?", body: "Git goes back to your own global config and gh to its usual sign-in everywhere. You can apply again any time.", ok: "Remove changes", danger: true });
    if (!ok) return;
    const rep = await call("Uninstall");
    S.cfg.shellHooks = false;
    S.savedCfg = clone(S.cfg);
    showApplied(rep);
    refreshStatus();
  };
};

// ---------- start ----------
async function start() {
  if (!window.go || !window.runtime) return setTimeout(start, 40);
  renderThemeSeg();
  window.runtime.EventsOn("login", onLogin);
  try { const p = await api().GetPrefs(); S.theme = p.theme || "system"; localStorage.setItem("ghm.theme", S.theme); paintTheme(); } catch { }
  const st = await call("GetState");
  S.cfg = st.config;
  S.cfg.accounts = S.cfg.accounts || [];
  S.env = st.env;
  S.firstRun = st.firstRun;
  S.savedCfg = st.firstRun ? null : clone(S.cfg);
  render();
  refreshStatus();
  try { const c = await api().ImportCandidates(S.cfg); $("#btn-import").hidden = !(c && c.length); } catch { }
}
start();
