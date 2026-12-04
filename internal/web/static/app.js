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
      el.dispatchEvent(new Event("input", { bubbles: true }));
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
  // transports and their ports
  const transportsRoot = $("#transports");
  if (transportsRoot) {
    const boxes = $$("[data-transport-toggle]", transportsRoot);
    const savedPorts = { TCP: [], UDP: [] };
    const cardFor = (proto) => transportsRoot.querySelector('[data-transport-card="' + proto + '"]');
    const listFor = (proto) => transportsRoot.querySelector('[data-transport-ports="' + proto + '"]');
    const rowsFor = (proto) => Array.from(listFor(proto).querySelectorAll(".port-row"));

    function makeRow(proto, value) {
      const row = document.createElement("div");
      row.className = "port-row";
      row.dataset.proto = proto;
      const hidden = document.createElement("input");
      hidden.type = "hidden";
      hidden.name = "pb_protocol";
      hidden.value = proto;
      const input = document.createElement("input");
      input.className = "input mono";
      input.name = "pb_value";
      input.required = true;
      input.placeholder = cardFor(proto).dataset.placeholder || "";
      input.value = value || "";
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = "btn btn-ghost btn-sm";
      btn.dataset.removePort = "";
      btn.textContent = "✕";
      row.append(hidden, input, btn);
      return row;
    }

    function addRow(proto, value) {
      const list = listFor(proto);
      list.insertBefore(makeRow(proto, value), list.querySelector("[data-add-transport-port]"));
    }

    function syncTransports() {
      boxes.forEach((box) => {
        const proto = box.dataset.transportToggle;
        const card = cardFor(proto);
        const state = card.querySelector("[data-transport-state]");
        card.classList.toggle("on", box.checked);
        if (state) state.textContent = box.checked ? (card.dataset.onLabel || "on") : (card.dataset.offLabel || "off");
      });
    }

    function setTransport(proto, enabled) {
      const box = boxes.find((b) => b.dataset.transportToggle === proto);
      if (!box) return;
      box.checked = enabled;
      if (enabled) {
        if (rowsFor(proto).length === 0) {
          const values = savedPorts[proto].length ? savedPorts[proto] : [cardFor(proto).dataset.defaultValue || ""];
          values.forEach((v) => addRow(proto, v));
        }
      } else {
        savedPorts[proto] = rowsFor(proto)
          .map((r) => r.querySelector('input[name="pb_value"]').value)
          .filter((v) => v.trim() !== "");
        rowsFor(proto).forEach((r) => r.remove());
      }
      syncTransports();
    }

    boxes.forEach((box) => {
      box.addEventListener("change", () => {
        const proto = box.dataset.transportToggle;
        if (!box.checked && !boxes.some((b) => b !== box && b.checked)) {
          box.checked = true;
          syncTransports();
          toast(transportsRoot.dataset.msgMinOne || "At least one transport must stay enabled");
          return;
        }
        setTransport(proto, box.checked);
      });
    });

    transportsRoot.addEventListener("click", (e) => {
      const add = e.target.closest("[data-add-transport-port]");
      if (add) {
        const row = makeRow(add.dataset.addTransportPort, "");
        listFor(add.dataset.addTransportPort).insertBefore(row, add);
        row.querySelector("input.input").focus();
        return;
      }
      const rm = e.target.closest("[data-remove-port]");
      if (rm) {
        const row = rm.closest(".port-row");
        if (rowsFor(row.dataset.proto).length <= 1) {
          toast(transportsRoot.dataset.msgLastPort || "Keep at least one port");
          return;
        }
        row.remove();
      }
    });

    const serverForm = transportsRoot.closest("form");
    if (serverForm) {
      serverForm.addEventListener("submit", (e) => {
        const enabled = boxes.filter((b) => b.checked).map((b) => b.dataset.transportToggle);
        if (enabled.length === 0) {
          e.preventDefault();
          toast(transportsRoot.dataset.msgMinOne || "At least one transport must stay enabled");
          transportsRoot.scrollIntoView({ behavior: "smooth", block: "start" });
          return;
        }
        for (const proto of enabled) {
          const values = rowsFor(proto).map((r) => r.querySelector('input[name="pb_value"]').value.trim());
          if (values.length === 0 || values.some((v) => v === "")) {
            e.preventDefault();
            toast(transportsRoot.dataset.msgNoPorts || "Every enabled transport needs a port");
            cardFor(proto).scrollIntoView({ behavior: "smooth", block: "center" });
            return;
          }
        }
      });
    }

    syncTransports();
  }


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
        const form = btn.closest("form");
        if (form) form.dispatchEvent(new Event("input", { bubbles: true }));
        if (!p.enable) return;
        check("tp_frag_enable", p.frag);
        set("tp_frag_ms", String(p.ms));
        set("tp_nonce", p.nonce);
        set("tp_padding_mid", String(p.mid));
        set("tp_padding_end", String(p.end));
        set("tp_low_entropy", p.le);
        const hex = $('[name="tp_custom_hex"]');
        if (p.nonce === "NONCE_TYPE_FIXED" && hex && !hex.value) hex.value = "00010203,04050607";
        if (form) form.dispatchEvent(new Event("input", { bubbles: true }));
      });
    });
  }

  // sticky form action: enabled only when the form differs from its initial state
  const formSnapshot = (form) => {
    const parts = [];
    for (const [key, value] of new FormData(form).entries()) {
      if (key === "csrf") continue;
      parts.push(key + "=" + (typeof value === "string" ? value : "[file]"));
    }
    parts.sort();
    return parts.join("&");
  };
  $$("form[data-dirty-form]").forEach((form) => {
    const button = $("[data-dirty-submit]", form);
    const state = $("[data-dirty-state]", form);
    if (!button) return;
    const initial = formSnapshot(form);
    const sync = () => {
      const dirty = formSnapshot(form) !== initial;
      button.disabled = !dirty;
      button.classList.toggle("btn-muted", !dirty);
      button.classList.toggle("btn-primary", dirty);
      if (state) state.textContent = dirty ? (state.dataset.dirty || "") : (state.dataset.clean || "");
    };
    form.addEventListener("input", sync);
    form.addEventListener("change", sync);
    form.addEventListener("reset", () => setTimeout(sync, 0));
    sync();
  });

  // localized date picker (native date inputs follow the OS locale, not the panel)
  const pad2 = (n) => String(n).padStart(2, "0");
  const dateToISO = (d) => d.getFullYear() + "-" + pad2(d.getMonth() + 1) + "-" + pad2(d.getDate());
  const parseISO = (value) => {
    const m = /^([0-9]{4})-([0-9]{2})-([0-9]{2})$/.exec((value || "").trim());
    if (!m) return null;
    const d = new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
    return Number.isNaN(d.getTime()) ? null : d;
  };
  const dateLocale = (el) => el.dataset.lang || document.documentElement.lang || "ru";
  const datePopover = document.createElement("div");
  datePopover.className = "date-popover";
  datePopover.hidden = true;
  document.body.appendChild(datePopover);
  let activeDateField = null;
  let activeDateView = new Date();

  function closeDatePicker() {
    datePopover.hidden = true;
    activeDateField = null;
  }
  function positionDatePicker() {
    if (!activeDateField || datePopover.hidden) return;
    const r = activeDateField.getBoundingClientRect();
    const w = datePopover.offsetWidth || 300;
    const h = datePopover.offsetHeight || 320;
    let left = Math.min(Math.max(8, r.left), window.innerWidth - w - 8);
    let top = r.bottom + 6;
    if (top + h > window.innerHeight - 8) top = Math.max(8, r.top - h - 6);
    datePopover.style.left = left + "px";
    datePopover.style.top = top + "px";
  }

  function renderDatePicker() {
    if (!activeDateField) return;
    const lang = dateLocale(activeDateField);
    const selected = activeDateField.querySelector("[data-date-value]").value;
    const view = activeDateView;
    const y = view.getFullYear(), m = view.getMonth();
    const fmtTitle = new Intl.DateTimeFormat(lang, { month: "long", year: "numeric" }).format(new Date(y, m, 1));
    const weekdays = [];
    const monday = new Date(2024, 0, 1);
    for (let i = 0; i < 7; i++) {
      const d = new Date(monday);
      d.setDate(monday.getDate() + i);
      weekdays.push(new Intl.DateTimeFormat(lang, { weekday: "short" }).format(d));
    }
    const first = new Date(y, m, 1);
    const offset = (first.getDay() + 6) % 7;
    const days = new Date(y, m + 1, 0).getDate();
    const today = dateToISO(new Date());
    let html = '<div class="date-popover-head">' +
      '<button class="icon-btn" type="button" data-date-prev aria-label="prev">‹</button>' +
      '<span class="date-popover-title">' + fmtTitle + '</span>' +
      '<button class="icon-btn" type="button" data-date-next aria-label="next">›</button></div>' +
      '<div class="date-popover-grid">' + weekdays.map((w) => '<span class="date-popover-week">' + w + '</span>').join("");
    for (let i = 0; i < offset; i++) html += "<span></span>";
    for (let day = 1; day <= days; day++) {
      const iso = y + "-" + pad2(m + 1) + "-" + pad2(day);
      const cls = ["date-popover-day"];
      if (iso === today) cls.push("today");
      if (iso === selected) cls.push("selected");
      html += '<button class="' + cls.join(" ") + '" type="button" data-date-pick="' + iso + '">' + day + "</button>";
    }
    html += '</div><div class="date-popover-foot">' +
      '<button class="btn btn-ghost btn-sm" type="button" data-date-today>' + (activeDateField.dataset.today || "Today") + "</button>" +
      '<button class="btn btn-ghost btn-sm" type="button" data-date-clear>' + (activeDateField.dataset.clear || "Clear") + "</button></div>";
    datePopover.innerHTML = html;
    datePopover.querySelector("[data-date-prev]").addEventListener("click", () => {
      activeDateView = new Date(y, m - 1, 1);
      renderDatePicker();
    });
    datePopover.querySelector("[data-date-next]").addEventListener("click", () => {
      activeDateView = new Date(y, m + 1, 1);
      renderDatePicker();
    });
    datePopover.querySelectorAll("[data-date-pick]").forEach((btn) => {
      btn.addEventListener("click", () => {
        setDateValue(btn.dataset.datePick);
        closeDatePicker();
      });
    });
    datePopover.querySelector("[data-date-today]").addEventListener("click", () => {
      setDateValue(today);
      closeDatePicker();
    });
    datePopover.querySelector("[data-date-clear]").addEventListener("click", () => {
      setDateValue("");
      closeDatePicker();
    });
  }

  function setDateValue(value) {
    if (!activeDateField) return;
    const hidden = activeDateField.querySelector("[data-date-value]");
    const display = activeDateField.querySelector("[data-date-display]");
    hidden.value = value;
    const d = parseISO(value);
    display.value = d ? new Intl.DateTimeFormat(dateLocale(activeDateField), { day: "2-digit", month: "2-digit", year: "numeric" }).format(d) : "";
    hidden.dispatchEvent(new Event("input", { bubbles: true }));
    hidden.dispatchEvent(new Event("change", { bubbles: true }));
  }
  function openDatePicker(field) {
    activeDateField = field;
    const host = field.closest("dialog") || document.body;
    if (datePopover.parentElement !== host) host.appendChild(datePopover);
    const d = parseISO(field.querySelector("[data-date-value]").value) || new Date();
    activeDateView = new Date(d.getFullYear(), d.getMonth(), 1);
    renderDatePicker();
    datePopover.hidden = false;
    positionDatePicker();
  }
  $$("[data-date-picker]").forEach((field) => {
    const hidden = field.querySelector("[data-date-value]");
    const display = field.querySelector("[data-date-display]");
    const sync = () => {
      const d = parseISO(hidden.value);
      display.value = d ? new Intl.DateTimeFormat(dateLocale(field), { day: "2-digit", month: "2-digit", year: "numeric" }).format(d) : "";
    };
    display.addEventListener("click", () => openDatePicker(field));
    field.querySelector("[data-date-open]").addEventListener("click", () => openDatePicker(field));
    sync();
  });
  document.addEventListener("click", (e) => {
    if (datePopover.hidden) return;
    if (datePopover.contains(e.target) || e.target.closest("[data-date-picker]")) return;
    closeDatePicker();
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") closeDatePicker();
  });
  $$("dialog").forEach((dialog) => dialog.addEventListener("close", closeDatePicker));
  window.addEventListener("resize", positionDatePicker);
  window.addEventListener("scroll", positionDatePicker, true);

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
