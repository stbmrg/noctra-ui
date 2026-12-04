(function () {
  "use strict";
  const $ = (sel, root) => (root || document).querySelector(sel);
  const $$ = (sel, root) => Array.from((root || document).querySelectorAll(sel));

  function toast(message) {
    const el = $("#toast");
    if (!el) return;
    el.textContent = message;
    el.classList.add("show");
    clearTimeout(el._t);
    el._t = setTimeout(() => el.classList.remove("show"), 2200);
  }
  window.mpToast = toast;

  // mobile menu
  const sidebar = $("#sidebar");
  function setDrawer(open) {
    if (!sidebar) return;
    sidebar.classList.toggle("open", open);
    document.body.classList.toggle("drawer-open", open);
  }
  $$("[data-menu]").forEach((btn) => {
    btn.addEventListener("click", () => setDrawer(!sidebar.classList.contains("open")));
  });
  $$("[data-backdrop]").forEach((el) => el.addEventListener("click", () => setDrawer(false)));

  // dialogs
  $$("[data-open-dialog]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const d = document.getElementById(btn.dataset.openDialog);
      if (d && d.showModal) d.showModal();
    });
  });
  $$("[data-close-dialog]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const d = btn.closest("dialog");
      if (d) d.close();
    });
  });

  // confirmations
  $$("form[data-confirm]").forEach((form) => {
    form.addEventListener("submit", (e) => {
      if (!window.confirm(form.dataset.confirm)) e.preventDefault();
    });
  });

  // clipboard
  async function copyText(text) {
    try {
      await navigator.clipboard.writeText(text);
      toast("OK");
      return;
    } catch (e) { /* fallback below */ }
    const ta = document.createElement("textarea");
    ta.value = text;
    ta.style.position = "fixed";
    ta.style.opacity = "0";
    document.body.appendChild(ta);
    ta.select();
    try { document.execCommand("copy"); toast("OK"); } catch (err) { toast("Copy failed"); }
    document.body.removeChild(ta);
  }
  $$("[data-copy-sibling]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const row = btn.closest(".copy-row");
      const input = row && row.querySelector("input");
      if (input) copyText(input.value);
    });
  });

  // password generator
  const alphabet = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789";
  function generatePassword(length) {
    const buf = new Uint32Array(length || 18);
    crypto.getRandomValues(buf);
    let out = "";
    for (let i = 0; i < buf.length; i++) out += alphabet[buf[i] % alphabet.length];
    return out;
  }
  $$("[data-generate-password]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const el = document.getElementById(btn.dataset.generatePassword);
      if (!el) return;
      el.value = generatePassword(18);
      el.type = "text";
      el.focus();
    });
  });

  // reveal secrets
  $$("[data-secret]").forEach((input) => { input.type = "password"; });
  $$("[data-reveal]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const row = btn.closest(".copy-row");
      const input = row && row.querySelector("input");
      if (!input) return;
      const hidden = input.type === "password";
      input.type = hidden ? "text" : "password";
      btn.textContent = hidden ? (btn.dataset.hideLabel || "Hide") : (btn.dataset.showLabel || "Show");
    });
  });
  // port bindings
  const ports = $("#ports");
  function bindPortRow(row) {
    const btn = row.querySelector("[data-remove-port]");
    if (!btn) return;
    btn.addEventListener("click", () => {
      if (ports && ports.children.length > 1) row.remove();
      else toast("At least one port is required");
    });
  }
  $$(".port-row").forEach(bindPortRow);
  $$("[data-add-port]").forEach((btn) => {
    btn.addEventListener("click", () => {
      if (!ports) return;
      const row = document.createElement("div");
      row.className = "port-row";
      row.innerHTML =
        '<select class="select" name="pb_protocol"><option value="TCP">TCP</option><option value="UDP">UDP</option></select>' +
        '<input class="input mono" name="pb_value" placeholder="42242 or 20200-20210" required>' +
        '<button class="btn btn-ghost btn-sm" type="button" data-remove-port>✕</button>';
      ports.appendChild(row);
      bindPortRow(row);
      const input = row.querySelector("input");
      if (input) input.focus();
    });
  });

  // traffic pattern presets
  const presets = {
    off: { enable: false },
    light: { enable: true, frag: true, ms: 10, nonce: "NONCE_TYPE_PRINTABLE_SUBSET", mid: 0, end: 0, le: "LOW_ENTROPY_MODE_OFF" },
    medium: { enable: true, frag: true, ms: 30, nonce: "NONCE_TYPE_PRINTABLE", mid: 32, end: 64, le: "LOW_ENTROPY_MODE_OFF" },
    strong: { enable: true, frag: true, ms: 60, nonce: "NONCE_TYPE_FIXED", mid: 64, end: 128, le: "LOW_ENTROPY_MODE_40" }
  };
  const presetRoot = $("[data-tp-preset]");
  if (presetRoot) {
    const set = (name, value) => {
      const el = document.querySelector('[name="' + name + '"]');
      if (el) el.value = value;
    };
    const check = (name, value) => {
      const el = document.querySelector('[name="' + name + '"]');
      if (el) el.checked = value;
    };
    $$("button[data-preset]", presetRoot).forEach((btn) => {
      btn.addEventListener("click", () => {
        const p = presets[btn.dataset.preset];
        if (!p) return;
        $$("button[data-preset]", presetRoot).forEach((b) => b.classList.toggle("active", b === btn));
        const hidden = $("[data-preset-input]");
        if (hidden) hidden.value = btn.dataset.preset;
        check("tp_enable", p.enable);
        if (!p.enable) return;
        check("tp_frag_enable", p.frag);
        set("tp_frag_ms", String(p.ms));
        set("tp_nonce", p.nonce);
        set("tp_padding_mid", String(p.mid));
        set("tp_padding_end", String(p.end));
        set("tp_low_entropy", p.le);
        const hex = $('[name="tp_custom_hex"]');
        if (p.nonce === "NONCE_TYPE_FIXED" && hex && !hex.value) hex.value = "00010203,04050607";
      });
    });
  }

  // traffic chart
  const chart = $("[data-traffic-chart]");
  if (chart) {
    fetch("/api/traffic", { headers: { Accept: "application/json" } })
      .then((r) => (r.ok ? r.json() : null))
      .then((points) => {
        if (!Array.isArray(points) || points.length < 2) return;
        const vals = [];
        for (let i = 1; i < points.length; i++) {
          const d = Number(points[i].bytes) - Number(points[i - 1].bytes);
          if (d >= 0) vals.push(d);
        }
        if (!vals.length) return;
        const max = Math.max.apply(null, vals.concat([1]));
        const W = 600, H = 150, P = 8;
        const step = W / Math.max(vals.length - 1, 1);
        const coords = vals.map((v, i) => [i * step, H - P - (v / max) * (H - 2 * P)]);
        const line = coords.map((c, i) => (i ? "L" : "M") + c[0].toFixed(1) + " " + c[1].toFixed(1)).join(" ");
        const area = line + " L " + W + " " + H + " L 0 " + H + " Z";
        const svg = chart.querySelector("svg");
        if (!svg) return;
        svg.innerHTML = '<path class="area" d="' + area + '"></path><path class="line" d="' + line + '"></path>';
        chart.classList.add("has-data");
      })
      .catch(() => {});
  }

  // install job polling
  const job = $("[data-job]");
  if (job) {
    const id = job.dataset.job;
    const log = $("[data-job-log]", job);
    const badge = $("[data-job-status]", job);
    let timer = null;
    const tick = async () => {
      try {
        const res = await fetch("/api/jobs/" + encodeURIComponent(id), { headers: { Accept: "application/json" } });
        if (!res.ok) throw new Error("HTTP " + res.status);
        const data = await res.json();
        if (log) {
          log.textContent = (data.log || []).join("\n");
          log.scrollTop = log.scrollHeight;
        }
        if (badge) {
          badge.className = "badge " + (data.status === "done" ? "badge-ok" : data.status === "error" ? "badge-err" : "badge-warn");
          badge.textContent = data.status;
        }
        if (data.status === "running") timer = setTimeout(tick, 1500);
        else if (data.status === "done") toast("Installation finished");
      } catch (e) {
        timer = setTimeout(tick, 4000);
      }
    };
    tick();
    window.addEventListener("beforeunload", () => clearTimeout(timer));
  }
})();
