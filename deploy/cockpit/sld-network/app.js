(function () {
  "use strict";

  const $ = (id) => document.getElementById(id);
  const state = { busy: false, hasUnit: false, checks: [], checking: false };

  function setNotice(message, isError) {
    const el = $("notice");
    if (!message) {
      el.hidden = true;
      el.textContent = "";
      return;
    }
    el.hidden = false;
    el.textContent = message;
    el.className = "notice" + (isError ? " error" : "");
  }

  function text(value, fallback) {
    return value && value.trim() ? value.trim() : (fallback || "—");
  }

  function esc(value) {
    return String(value == null ? "" : value)
      .replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;").replace(/'/g, "&#39;");
  }

  function adminError(err) {
    const message = err && err.message ? err.message : String(err);
    if (/not permitted|access denied|authentication|not authorized/i.test(message)) {
      return "Cockpit administrative access is not enabled. Use “Limited access” → “Switch to administrative access”, then retry.";
    }
    return message;
  }

  async function run(args, options) {
    const opts = Object.assign({ err: "out" }, options || {});
    const result = await cockpit.spawn(args, opts);
    return result || "";
  }

  async function read(args) {
    try {
      return await run(args, { superuser: "try" });
    } catch (err) {
      return "ERROR: " + (err && err.message ? err.message : String(err));
    }
  }

  function parseService(output) {
    const data = {};
    for (const line of String(output || "").split("\n")) {
      const i = line.indexOf("=");
      if (i > 0) data[line.slice(0, i)] = line.slice(i + 1);
    }
    return data;
  }

  function serviceTone(active) {
    if (active === "active") return "ok";
    if (active === "failed") return "bad";
    return "warn";
  }

  function serviceRow(name, info, fallback) {
    if (!info || !info.LoadState || info.LoadState === "not-found") {
      return `<div class="service-row"><span class="service-name">${name}</span><span class="service-meta">${fallback || "not installed"}</span><span class="service-state chip">unknown</span></div>`;
    }
    const active = info.ActiveState || "unknown";
    const sub = info.SubState || "";
    const unit = info.UnitFileState || "";
    return `<div class="service-row">
      <span class="service-name">${name}</span>
      <span class="service-meta">${unit || "—"}</span>
      <span class="service-state chip ${serviceTone(active)}">${active}${sub ? " / " + sub : ""}</span>
    </div>`;
  }

  async function loadServices() {
    const names = [
      ["sld-network", "sld-network.service"],
      ["caddy", "caddy.service"],
      ["cockpit.socket", "cockpit.socket"],
      ["firewalld", "firewalld.service"]
    ];
    const results = await Promise.all(names.map(async ([name, unit]) => {
      const out = await read(["systemctl", "show", unit, "--no-pager", "-p", "LoadState", "-p", "ActiveState", "-p", "SubState", "-p", "UnitFileState"]);
      return [name, parseService(out)];
    }));

    // .160-style development installs may run the binary manually without a unit.
    let sld = results[0][1];
    state.hasUnit = sld.LoadState && sld.LoadState !== "not-found";
    if (!state.hasUnit) {
      const process = await read(["bash", "-lc", "pgrep -af '[s]ld-network' | head -3"]);
      if (process && !process.startsWith("ERROR:") && process.trim()) {
        sld = { LoadState: "loaded", ActiveState: "active", SubState: "manual process", UnitFileState: "no systemd unit" };
      }
    }

    const display = results.map(([name, info]) => [name, name === "sld-network" ? sld : info]);
    $("services").innerHTML = display.map(([name, info]) => serviceRow(name, info, "not installed")).join("");
    $("card-service").textContent = text(sld.ActiveState, "unknown");
    $("card-service").className = "tone-" + serviceTone(sld.ActiveState);
    $("card-service-detail").textContent = text(sld.SubState, "systemd");
    $("restart").disabled = !state.hasUnit;
    $("restorecon").disabled = !state.hasUnit;
    return sld;
  }

  async function loadHealth() {
    const out = await read(["curl", "-sS", "--max-time", "4", "http://127.0.0.1:8080/healthz"]);
    if (out.startsWith("ERROR:")) {
      $("card-health").textContent = "unreachable";
      $("card-health").className = "tone-bad";
      $("card-health-detail").textContent = out.replace(/^ERROR:\s*/, "").slice(0, 100);
      return;
    }
    try {
      const data = JSON.parse(out);
      $("card-health").textContent = text(data.status, "ok");
      $("card-health").className = "tone-ok";
      $("card-health-detail").textContent = "version " + text(data.version, "unknown");
    } catch {
      $("card-health").textContent = "invalid response";
      $("card-health").className = "tone-warn";
      $("card-health-detail").textContent = out.slice(0, 100);
    }
  }

  function formatStatusTime(value) {
    if (!value) return "unknown time";
    const date = new Date(value);
    return Number.isNaN(date.getTime()) ? value : date.toLocaleString();
  }

  function formatDuration(ms) {
    const value = Number(ms);
    if (!Number.isFinite(value) || value <= 0) return "";
    const seconds = Math.round(value / 1000);
    if (seconds < 60) return seconds + "s";
    return Math.floor(seconds / 60) + "m " + (seconds % 60) + "s";
  }

  async function loadBackup() {
    const card = $("card-backup");
    const detail = $("card-backup-detail");
    if (!card || !detail) return;
    detail.title = "";

    const dataDir = "/var/lib/sld-network";
    let out = "";
    for (const bin of ["/usr/bin/sld-network", "/usr/local/bin/sld-network", "sld-network"]) {
      out = await read([bin, "status", "--json", "--data-dir", dataDir]);
      if (!out.startsWith("ERROR:")) break;
    }
    if (out.startsWith("ERROR:") || !out.trim()) {
      card.textContent = "unknown";
      card.className = "tone-warn";
      detail.textContent = "status unavailable · enable administrative access";
      detail.title = out.replace(/^ERROR:\s*/, "");
      return;
    }

    let data;
    try {
      data = JSON.parse(out);
    } catch {
      card.textContent = "invalid status";
      card.className = "tone-warn";
      detail.textContent = "sld-network status returned invalid JSON";
      return;
    }
    const backup = data.backup || {};
    const protocol = text(backup.protocol, "backup");
    const repo = text(backup.repoPath, "Restic repository");

    if (!backup.configured) {
      card.textContent = "not configured";
      card.className = "tone-warn";
      detail.textContent = "Open SLD-Network → Settings → Backup";
      return;
    }
    if (!backup.enabled) {
      card.textContent = "disabled";
      card.className = "tone-warn";
      detail.textContent = protocol + " · " + repo + " · " + text(backup.cron, "no cron");
      detail.title = detail.textContent;
      return;
    }

    const last = backup.lastRun;
    if (!last) {
      card.textContent = "no runs yet";
      card.className = "tone-warn";
      detail.textContent = protocol + " · " + repo + " · " + text(backup.cron, "no cron");
      detail.title = detail.textContent;
      return;
    }

    const status = String(last.status || "unknown").toLowerCase();
    const when = formatStatusTime(last.createdAt);
    const duration = formatDuration(last.durationMs);
    const suffix = when + (duration ? " · " + duration : "");
    if (status === "done" || status === "success" || status === "completed") {
      if (last.error) {
        card.textContent = "warning";
        card.className = "tone-warn";
        detail.textContent = "done with warning · " + last.error;
      } else {
        card.textContent = "ok";
        card.className = "tone-ok";
        detail.textContent = "last done · " + suffix;
      }
    } else if (status === "failed" || status === "error") {
      card.textContent = "failed";
      card.className = "tone-bad";
      detail.textContent = text(last.error, "last failed · " + when);
    } else if (status === "running") {
      card.textContent = "running";
      card.className = "tone-warn";
      detail.textContent = "started " + suffix;
    } else {
      card.textContent = status;
      card.className = "tone-warn";
      detail.textContent = "last " + status + " · " + suffix;
    }
    detail.title = protocol + " · " + repo + " · last " + status + " at " + when +
      (last.error ? "\n" + last.error : "");
  }

  async function loadSelinux() {
    const mode = (await read(["getenforce"])).trim() || "unknown";
    const summary = (await read(["sestatus"])).trim();
    const policy = /Loaded policy name:\s*(\S+)/.exec(summary);
    $("selinux-mode").textContent = mode.toLowerCase();
    $("selinux-mode").className = "chip " + (mode.toLowerCase() === "enforcing" ? "ok" : mode.toLowerCase() === "permissive" ? "warn" : "bad");
    $("card-selinux").textContent = mode.toLowerCase();
    $("card-selinux").className = "tone-" + (mode.toLowerCase() === "enforcing" ? "ok" : "warn");
    $("card-selinux-detail").textContent = (policy ? policy[1] + " policy" : "SELinux policy") + " · check AVC below";
  }

  async function loadDisk() {
    let path = "/var/lib/sld-network";
    let out = await read(["df", "-h", path]);
    if (out.startsWith("ERROR:") || /No such file/i.test(out)) {
      path = "~/sld-network-data";
      out = await read(["bash", "-lc", 'df -h "$HOME/sld-network-data" 2>/dev/null']);
    }
    const lines = out.trim().split("\n");
    if (lines.length > 1) {
      const cols = lines[1].split(/\s+/);
      $("card-disk").textContent = cols[3] + " free";
      $("card-disk").className = "tone-ok";
      $("card-disk-detail").textContent = cols[1] + " total · " + cols[4] + " used · " + path;
    } else {
      $("card-disk").textContent = "unknown";
      $("card-disk").className = "tone-warn";
      $("card-disk-detail").textContent = "cannot read data directory";
    }
  }

  async function loadLogs() {
    $("logs-output").textContent = "Loading…";
    let out = await read(["bash", "-lc", "journalctl -u sld-network -u caddy -n 120 --no-pager 2>&1 | tail -120"]);
    if (!out.trim() || out.includes("-- No entries --") || out.includes("No journal files")) {
      const manual = await read(["bash", "-lc", 'tail -n 120 "$HOME/sld-network-data/server.log" 2>/dev/null']);
      if (manual && !manual.startsWith("ERROR:") && manual.trim()) {
        out = "manual log: ~/sld-network-data/server.log\n\n" + manual;
      } else if (!out.trim()) {
        out = "No log lines readable. Journal access may require the systemd-journal group or sudo.";
      }
    }
    $("logs-output").textContent = text(out, "No log lines returned.");
  }

  async function loadAvc(explain) {
    $("avc-output").textContent = "Checking recent AVC denials…";
    if (explain) {
      const out = await read(["bash", "-lc", "timeout 4 ausearch -m AVC,USER_AVC -ts recent 2>/dev/null | audit2why 2>&1 | tail -100"]);
      $("avc-output").textContent = text(out, "No AVC explanation returned.");
      return;
    }
    const out = await read(["bash", "-lc", "timeout 2 ausearch -m AVC,USER_AVC -ts recent 2>&1 | tail -120"]);
    const lines = String(out).split("\n").filter((line) => line.includes("type=AVC") || line.includes("type=USER_AVC"));
    if (/Permission denied|Error opening config/i.test(out) && lines.length === 0) {
      $("selinux-summary").textContent = "AVC log is not readable as the current user. Use Explain AVC for a sudo-assisted view, or check the Cockpit SELinux page.";
      $("selinux-summary").className = "warn-text";
    } else {
      $("selinux-summary").textContent = lines.length
        ? lines.length + " recent AVC denial line(s). Review the output and fix labels/ports, not audit2allow blindly."
        : "No recent AVC denial lines found. If outbound DB/SMTP/HTTPS still fails, check firewalld, DNS, TLS and credentials.";
      $("selinux-summary").className = lines.length ? "warn-text" : "muted";
    }
    $("avc-output").textContent = text(out, "No AVC data returned.");
  }

  function checkTarget(check) {
    if (check.type === "http" || check.type === "https") return check.url || "";
    return (check.host || "?") + ":" + (check.port || "?");
  }

  function renderChecks() {
    if (!state.checks.length) {
      $("core-checks").innerHTML = '<p class="muted">No checks configured. Create <code>/etc/sld-network/cockpit-checks.json</code>.</p>';
      return;
    }
    $("core-checks").innerHTML = state.checks.map((check, index) => `
      <div class="check-row" data-check-index="${index}">
        <div class="check-main">
          <strong>${esc(check.label || check.id || "Check")}</strong>
          <span class="muted">${esc(check.group || "Core")} · ${esc(checkTarget(check))}</span>
        </div>
        <span class="check-status chip">not run</span>
      </div>`).join("");
  }

  async function loadCheckConfig() {
    const out = await read(["cat", "/etc/sld-network/cockpit-checks.json"]);
    if (out.startsWith("ERROR:") || !out.trim()) {
      state.checks = [];
      renderChecks();
      return;
    }
    try {
      const parsed = JSON.parse(out);
      state.checks = Array.isArray(parsed.checks) ? parsed.checks : [];
    } catch (err) {
      state.checks = [];
      $("core-checks").innerHTML = '<p class="warn-text">Cannot parse cockpit-checks.json: ' + esc(err.message || String(err)) + "</p>";
      return;
    }
    renderChecks();
  }

  async function runOneCheck(check) {
    if (check.type === "http" || check.type === "https") {
      const url = String(check.url || "").trim();
      try {
        const parsed = new URL(url);
        if (!["http:", "https:"].includes(parsed.protocol)) throw new Error("bad protocol");
      } catch {
        return { ok: false, detail: "Invalid URL" };
      }
      const out = await read(["curl", "-sS", "-o", "/dev/null", "-w", "HTTP %{http_code} · %{time_total}s", "--max-time", "10", url]);
      return { ok: /HTTP [23]\d\d/.test(out), detail: out.trim() };
    }
    const host = String(check.host || "").trim();
    const port = String(check.port || "").trim();
    if (!/^[A-Za-z0-9._:-]+$/.test(host) || !/^\d+$/.test(port) || Number(port) < 1 || Number(port) > 65535) {
      return { ok: false, detail: "Invalid host or port" };
    }
    const out = await read(["bash", "-lc", `nc -zv -w 3 ${host} ${port} 2>&1 || true`]);
    return { ok: /Connected|succeeded|open/i.test(out), detail: out.trim() };
  }

  async function runCoreChecks() {
    if (state.checking || !state.checks.length) return;
    state.checking = true;
    $("run-checks").disabled = true;
    setNotice("Running " + state.checks.length + " core service checks…");
    try {
      await Promise.all(state.checks.map(async (check, index) => {
        const row = document.querySelector(`[data-check-index="${index}"] .check-status`);
        if (row) { row.textContent = "checking…"; row.className = "check-status chip"; }
        const result = await runOneCheck(check);
        if (row) {
          row.textContent = result.ok ? "reachable" : "unreachable";
          row.className = "check-status chip " + (result.ok ? "ok" : "bad");
          row.title = result.detail || "";
        }
      }));
      setNotice("Core checks completed. Hover a status for the command output.");
    } finally {
      state.checking = false;
      $("run-checks").disabled = false;
    }
  }

  async function loadAdmin() {
    const chip = $("admin-chip");
    if (!chip) return;
    let admin = false;
    try {
      admin = (await run(["id", "-u"], { superuser: "try" })).trim() === "0";
    } catch {
      admin = false;
    }
    if (!admin && typeof cockpit.user === "function") {
      try {
        const user = await cockpit.user();
        admin = !!(user && (user.is_superuser === true || user.id === 0));
      } catch {
        admin = false;
      }
    }
    chip.textContent = admin ? "administrative" : "read-only";
    chip.className = "chip" + (admin ? " ok" : "");
  }

  async function loadReadiness() {
    const parts = [];
    parts.push("SELinux: " + (await read(["getenforce"])).trim());
    parts.push("process context:\n" + text(await read(["bash", "-lc", "ps -eo label,args | grep '[s]ld-network' | head -3"]), "not running"));
    parts.push("file contexts:\n" + text(await read(["bash", "-lc", "for p in /usr/bin/sld-network /usr/local/bin/sld-network /var/lib/sld-network /var/log/sld-network; do [ -e \"$p\" ] && ls -Zd \"$p\"; done 2>&1"]), "not found"));
    parts.push("custom ports:\n" + text(await read(["bash", "-lc", "semanage port -l 2>/dev/null | grep -E 'sld_network|8080' | head -20"]), "no custom port type"));
    parts.push("network booleans:\n" + text(await read(["bash", "-lc", "getsebool -a 2>/dev/null | grep -E 'httpd_can_network_connect|nfs_export_all_rw|use_nfs_home_dirs|samba_export_all_rw|use_samba_home_dirs|ftpd_full_access' | head -20"]), "none"));
    $("readiness-output").textContent = parts.join("\n\n");
  }

  async function refreshAll() {
    if (state.busy) return;
    state.busy = true;
    $("refresh").disabled = true;
    setNotice("");
    try {
      await Promise.all([loadServices(), loadHealth(), loadBackup(), loadAdmin(), loadSelinux(), loadDisk(), loadLogs(), loadCheckConfig(), loadReadiness()]);
    } finally {
      state.busy = false;
      $("refresh").disabled = false;
    }
  }

  async function adminAction(args, message) {
    if (!window.confirm(message)) return;
    setNotice("Running: " + args.join(" ") + " …");
    try {
      const out = await run(args, { superuser: "require" });
      setNotice("Completed: " + args.join(" ") + (out ? "\n" + out : ""));
      await loadServices();
    } catch (err) {
      setNotice("Command failed: " + adminError(err), true);
    }
  }

  function wire() {
    $("refresh").addEventListener("click", refreshAll);
    $("refresh-services").addEventListener("click", loadServices);
    $("refresh-logs").addEventListener("click", loadLogs);
    $("refresh-avc").addEventListener("click", () => loadAvc(false));
    $("explain-avc").addEventListener("click", () => loadAvc(true));
    $("run-checks").addEventListener("click", runCoreChecks);
    $("refresh-readiness").addEventListener("click", loadReadiness);
    if (typeof cockpit.addEventListener === "function") {
      try { cockpit.addEventListener("superuser", loadAdmin); } catch { /* older Cockpit */ }
    }

    $("restart").addEventListener("click", () => adminAction(
      ["systemctl", "restart", "sld-network"],
      "Restart SLD-Network? Active users may see a short outage."
    ));

    $("restorecon").addEventListener("click", () => adminAction(
      ["bash", "-lc", "for p in /usr/bin/sld-network /usr/local/bin/sld-network; do [ -e \"$p\" ] && restorecon -Fv \"$p\"; done; restorecon -RFv /var/lib/sld-network /var/log/sld-network"],
      "Restore standard SELinux file contexts for SLD-Network production paths?"
    ));

    $("probe-type").addEventListener("change", () => {
      const https = $("probe-type").value === "https";
      document.querySelector(".probe-host").hidden = https;
      document.querySelector(".probe-port").hidden = https;
      document.querySelector(".probe-url").hidden = !https;
      if (!https && !$("probe-port").value) $("probe-port").value = "5432";
    });

    $("probe-form").addEventListener("submit", async (event) => {
      event.preventDefault();
      const type = $("probe-type").value;
      const out = $("probe-output");
      out.textContent = "Checking…";
      if (type === "https") {
        const url = $("probe-url").value.trim();
        try {
          const parsed = new URL(url);
          if (!["http:", "https:"].includes(parsed.protocol)) throw new Error("only http/https");
        } catch {
          out.textContent = "Enter a valid http:// or https:// URL.";
          return;
        }
        const result = await read(["curl", "-sS", "-o", "/dev/null", "-w", "HTTP %{http_code} · %{time_total}s", "--max-time", "10", url]);
        out.textContent = result;
        return;
      }
      const host = $("probe-host").value.trim();
      const port = $("probe-port").value.trim();
      if (!/^[A-Za-z0-9._:-]+$/.test(host) || !/^\d+$/.test(port) || Number(port) < 1 || Number(port) > 65535) {
        out.textContent = "Enter a valid hostname/IP and port.";
        return;
      }
      const result = await read(["nc", "-zv", "-w", "4", host, port]);
      out.textContent = result;
    });
  }

  wire();
  refreshAll();
})();
