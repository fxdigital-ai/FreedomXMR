"use strict";
const token = location.hash.slice(1);
history.replaceState(null, "", "/"); // keep the token out of history/bookmarks
const $ = (id) => document.getElementById(id);

async function api(path, body) {
  const opt = { headers: { "X-Token": token } };
  if (body !== undefined) {
    opt.method = "POST";
    opt.headers["Content-Type"] = "application/json";
    opt.body = JSON.stringify(body);
  }
  const r = await fetch("/api/" + path, opt);
  if (!r.ok) throw new Error(await r.text());
  return r.json();
}

const gb = (b) => (b / 2 ** 30).toFixed(0) + " GB";
const labels = {
  needs_consent: "Not started", paused: "Paused", paused_on_battery: "Paused (battery)",
  starting: "Starting", syncing: "Syncing", synced: "Helping the network", error: "Problem",
};

let cfgLoaded = false;

async function refresh() {
  let s;
  try { s = await api("status"); } catch (e) {
    $("pill").textContent = "App closed";
    $("pill").className = "pill error";
    return;
  }
  const st = s.status;
  $("pill").textContent = labels[st.state] || st.state;
  $("pill").className = "pill " + st.state;
  $("consent").hidden = s.consented;
  $("dash").hidden = !s.consented;

  if (!s.consented) {
    const c = await api("config");
    $("c-datadir").textContent = c.data_dir;
    $("c-free").textContent = gb(st.free_bytes);
    $("c-up").textContent = c.up_limit_kbs;
    $("c-threads").textContent = c.max_threads;
    return;
  }

  $("d-msg").textContent = st.message;
  $("d-free").textContent = gb(st.free_bytes);
  const i = st.info;
  if (i) {
    $("d-height").textContent = i.height.toLocaleString() + (i.target_height > i.height ? " / " + i.target_height.toLocaleString() : "");
    $("d-peers").textContent = i.incoming_connections_count + " / " + i.outgoing_connections_count;
    const pct = st.state === "synced" ? 100 : i.target_height ? (100 * i.height) / i.target_height : 0;
    $("d-bar").style.width = pct.toFixed(1) + "%";
    $("d-tip").textContent = st.state === "synced" && i.incoming_connections_count === 0
      ? "Tip: no incoming peers yet. If this stays at 0, your router may block port 18080. Your node still helps, but opening the port helps more."
      : st.state === "syncing" ? "The first sync can take a day or more depending on your disk and connection. You can keep using your computer." : "";
  } else {
    $("d-height").textContent = "–"; $("d-peers").textContent = "–"; $("d-bar").style.width = "0";
    $("d-tip").textContent = "";
  }
  $("btn-toggle").textContent = s.running ? "Pause" : "Start";
  if (cfgLoaded) refreshPair();
  $("d-args").textContent = "monerod " + s.args.join(" ");
  $("d-log").textContent = s.log_path;

  if (!cfgLoaded) {
    cfgLoaded = true;
    const c = await api("config");
    const f = $("settings");
    for (const el of f.elements) {
      if (!el.name || !(el.name in c)) continue;
      if (el.type === "checkbox") el.checked = c[el.name]; else el.value = c[el.name];
    }
    refreshPair();
  }
}

function copyBtn(value) {
  const b = document.createElement("button");
  b.type = "button";
  b.className = "copy";
  b.textContent = "Copy";
  b.onclick = async () => {
    try {
      await navigator.clipboard.writeText(value);
      b.textContent = "Copied";
      setTimeout(() => (b.textContent = "Copy"), 1500);
    } catch (e) {
      b.textContent = "Copy failed";
    }
  };
  return b;
}

function fieldRow(label, value) {
  const row = document.createElement("div");
  row.className = "pair-field";
  const k = document.createElement("span");
  k.className = "k";
  k.textContent = label;
  const v = document.createElement("code");
  v.textContent = value;
  row.append(k, v, copyBtn(value));
  return row;
}

function showAddrs(list, addrs) {
  list.replaceChildren();
  for (const a of addrs) {
    const d = document.createElement("div");
    d.className = "pair";
    const img = document.createElement("img");
    img.src = a.qr; img.alt = "QR code for pairing this node"; img.width = 200; img.height = 200;
    const fields = document.createElement("div");
    fields.className = "pair-fields";
    fields.append(
      fieldRow("Host", a.host || ""),
      fieldRow("Port", String(a.port || 18089)),
      fieldRow("Username", a.username || ""),
      fieldRow("Password", a.password || ""),
    );
    const hint = document.createElement("p");
    hint.className = "muted";
    hint.textContent = "Scan the QR code, or copy the fields into your wallet.";
    d.append(img, hint, fields);
    list.append(d);
  }
}

let lastPair = "";
async function refreshPair() {
  const p = await api("pair");
  const key = JSON.stringify(p);
  if (key === lastPair) return; // don't redraw QR codes every few seconds
  lastPair = key;
  $("pair-toggle").checked = p.enabled;
  $("pair-box").hidden = !p.enabled;
  $("pair-none").hidden = p.addresses && p.addresses.length > 0;
  showAddrs($("pair-list"), p.addresses || []);
  $("away-toggle").checked = p.away_enabled;
  $("away-box").hidden = !p.away_enabled;
  $("away-status").textContent = p.onion ? "" : (p.away_status || "Connecting to Tor…") + " The first time can take a minute.";
  showAddrs($("away-list"), p.onion ? [p.onion] : []);
}

async function setPairing(field, on) {
  const c = await api("config");
  c[field] = on;
  await api("config", c);
  $("settings").elements[field].value = String(on);
  refreshPair();
}
$("pair-toggle").onchange = (ev) => setPairing("pair_phones", ev.target.checked);
$("away-toggle").onchange = (ev) => setPairing("pair_away", ev.target.checked);
$("btn-new-onion").onclick = async () => {
  if (!confirm("Make a new private address? Wallets using the old address will stop connecting until you add the new one.")) return;
  await api("pair/new-address", {});
  refreshPair();
};

$("btn-consent").onclick = async () => {
  await api("consent", { start_with_os: $("c-login").checked, allow_incoming: $("c-incoming").checked });
  refresh();
};
$("btn-toggle").onclick = async () => {
  const s = await api("status");
  await api(s.running ? "pause" : "start", {});
  refresh();
};
$("btn-quit").onclick = async () => {
  if (!confirm("Quit the app? This stops the node until you open the app again.")) return;
  await api("quit", {});
};
$("btn-delete").onclick = async () => {
  if (!confirm("Delete the downloaded blockchain? You'll need to re-download it to run the node again.")) return;
  try { await api("delete-data", {}); alert("Deleted."); } catch (e) { alert(e.message); }
};
$("settings").onsubmit = async (ev) => {
  ev.preventDefault();
  const out = {};
  for (const el of ev.target.elements) {
    if (!el.name) continue;
    out[el.name] = el.type === "checkbox" ? el.checked : el.type === "number" ? Number(el.value)
      : el.type === "hidden" ? el.value === "true" : el.value;
  }
  try {
    const c = await api("config", out);
    $("saved").textContent = "Saved. The node restarts if needed.";
    for (const el of ev.target.elements) if (el.name && el.name in c && el.type === "number") el.value = c[el.name];
  } catch (e) { $("saved").textContent = "Error: " + e.message; }
  setTimeout(() => ($("saved").textContent = ""), 4000);
};

refresh();
setInterval(refresh, 3000);
