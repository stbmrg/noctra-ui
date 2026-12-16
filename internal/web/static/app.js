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

  // success notices are transient: remove them after 10 seconds
  $$(".notices .flash-ok").forEach((el) => {
    setTimeout(() => {
      el.classList.add("flash-hide");
      setTimeout(() => el.remove(), 300);
    }, 10000);
  });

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

  // diagnostics: netstat port viewer
  const netstatDialog = $("#netstat-dialog");
  if (netstatDialog) {
    const netstatRun = $("[data-netstat-run]", netstatDialog);
    const netstatOutput = $("[data-netstat-output]", netstatDialog);
    const netstatStatus = $("[data-netstat-status]", netstatDialog);
    const netstatCommand = $("[data-netstat-command]", netstatDialog);
    let netstatBusy = false;
    const runNetstat = async () => {
      if (netstatBusy) return;
      netstatBusy = true;
      if (netstatRun) netstatRun.disabled = true;
      if (netstatStatus) {
        netstatStatus.className = "badge badge-muted";
        netstatStatus.textContent = netstatDialog.dataset.labelRunning || "Running…";
      }
      if (netstatCommand) netstatCommand.textContent = "";
      if (netstatOutput) netstatOutput.textContent = "…";
      try {
        const res = await fetch("/diagnostics/netstat", { headers: { Accept: "application/json" }, cache: "no-store" });
        if (!res.ok) throw new Error("HTTP " + res.status);
        const data = await res.json();
        if (netstatCommand) netstatCommand.textContent = data.command || "";
        if (netstatStatus) {
          netstatStatus.className = "badge " + (data.error ? "badge-err" : "badge-ok");
          netstatStatus.textContent = data.error ? (netstatDialog.dataset.labelError || "Error") : (netstatDialog.dataset.labelReady || "Ready");
        }
        if (netstatOutput) netstatOutput.textContent = data.error || data.output || "—";
      } catch (e) {
        if (netstatStatus) {
          netstatStatus.className = "badge badge-err";
          netstatStatus.textContent = netstatDialog.dataset.labelError || "Error";
        }
        if (netstatOutput) netstatOutput.textContent = String(e);
      } finally {
        netstatBusy = false;
        if (netstatRun) netstatRun.disabled = false;
      }
    };
    $$("[data-netstat-open]").forEach((btn) => {
      btn.addEventListener("click", () => {
        if (netstatDialog.showModal) netstatDialog.showModal();
        runNetstat();
      });
    });
    if (netstatRun) netstatRun.addEventListener("click", runNetstat);
  }

  // confirmations
  $$("form[data-confirm]").forEach((form) => {
    form.addEventListener("submit", (e) => {
      if (!window.confirm(form.dataset.confirm)) e.preventDefault();
    });
  });
  $$("button[data-confirm]").forEach((button) => {
    button.addEventListener("click", (e) => {
      if (!window.confirm(button.dataset.confirm)) e.preventDefault();
    });
  });
  $$("[data-select-all]").forEach((box) => {
    box.addEventListener("change", () => {
      $$("[data-select-item]").forEach((item) => { item.checked = box.checked; });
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

  // file pickers: show the selected file name in a panel-styled field
  $$("[data-file-picker]").forEach((picker) => {
    const input = picker.querySelector("[data-file-input]");
    const name = picker.querySelector("[data-file-name]");
    if (!input || !name) return;
    const empty = name.textContent;
    const sync = () => {
      const file = input.files && input.files[0];
      name.textContent = file ? file.name : empty;
      name.classList.toggle("has-file", !!file);
    };
    input.addEventListener("change", sync);
    const form = picker.closest("form");
    if (form) form.addEventListener("reset", () => setTimeout(sync, 0));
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
        row.dispatchEvent(new Event("input", { bubbles: true }));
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
        transportsRoot.dispatchEvent(new Event("input", { bubbles: true }));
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
    light: { enable: true, frag: true, ms: 10, ft: "TCP_FRAGMENT_TARGET_SESSION", fmin: 0, fmax: 0, ffrag: 0, nonce: "NONCE_TYPE_PRINTABLE_SUBSET", mid: 0, end: 0, le: "LOW_ENTROPY_MODE_OFF" },
    medium: { enable: true, frag: true, ms: 30, ft: "TCP_FRAGMENT_TARGET_SESSION", fmin: 0, fmax: 0, ffrag: 0, nonce: "NONCE_TYPE_PRINTABLE", mid: 32, end: 64, le: "LOW_ENTROPY_MODE_OFF" },
    strong: { enable: true, frag: true, ms: 60, ft: "TCP_FRAGMENT_TARGET_SESSION", fmin: 0, fmax: 0, ffrag: 0, nonce: "NONCE_TYPE_FIXED", mid: 64, end: 128, le: "LOW_ENTROPY_MODE_40" },
    tspu: { enable: true, frag: true, ms: 20, ft: "TCP_FRAGMENT_TARGET_FIRST_WRITE", fmin: 8, fmax: 16, ffrag: 2, nonce: "NONCE_TYPE_PRINTABLE_SUBSET", mid: 0, end: 0, le: "LOW_ENTROPY_MODE_56" }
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
        set("tp_frag_target", p.ft || "TCP_FRAGMENT_TARGET_SESSION");
        set("tp_frag_min", String(p.fmin || 0));
        set("tp_frag_max", String(p.fmax || 0));
        set("tp_frag_max_fragments", String(p.ffrag || 0));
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

  // PWA: install prompt and instructions
  let deferredInstall = null;
  const installButton = $("[data-pwa-install]");
  const pwaDialog = $("#pwa-dialog");
  window.addEventListener("beforeinstallprompt", (event) => {
    event.preventDefault();
    deferredInstall = event;
  });
  if (installButton) {
    installButton.addEventListener("click", async () => {
      if (pwaDialog && pwaDialog.showModal) {
        pwaDialog.showModal();
        return;
      }
      if (deferredInstall) deferredInstall.prompt();
    });
  }
  const pwaPromptButton = $("[data-pwa-prompt]");
  if (pwaPromptButton) {
    pwaPromptButton.addEventListener("click", async () => {
      if (!deferredInstall) return;
      deferredInstall.prompt();
      try {
        const choice = await deferredInstall.userChoice;
        if (choice && choice.outcome === "accepted") toast("OK");
      } catch (e) { /* ignore */ }
      deferredInstall = null;
      pwaPromptButton.hidden = true;
      if (pwaDialog) pwaDialog.close();
    });
  }
  window.addEventListener("beforeinstallprompt", (event) => {
    event.preventDefault();
    deferredInstall = event;
    if (pwaPromptButton) pwaPromptButton.hidden = false;
  });
  window.addEventListener("appinstalled", () => {
    deferredInstall = null;
    if (pwaPromptButton) pwaPromptButton.hidden = true;
    if (pwaDialog) pwaDialog.close();
  });
  const pwaInsecure = () => {
    $$("[data-pwa-insecure]").forEach((el) => { el.hidden = false; });
  };
  if (!("serviceWorker" in navigator) || location.protocol !== "https:") {
    pwaInsecure();
  } else {
    navigator.serviceWorker.register("/sw.js").catch(pwaInsecure);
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
    let initial = formSnapshot(form);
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
    // Page scripts may disable fields or normalize hidden inputs while they
    // initialize; re-capture the baseline once that synchronous setup is done.
    setTimeout(() => {
      initial = formSnapshot(form);
      sync();
    }, 0);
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

  // localized time picker (the native time popup follows the OS theme and looks out of place)
  const parseTime = (value) => {
    const m = /^([01]?\d|2[0-3]):([0-5]\d)$/.exec((value || "").trim());
    return m ? { hour: pad2(Number(m[1])), minute: m[2] } : { hour: "04", minute: "00" };
  };
  const timePopover = document.createElement("div");
  timePopover.className = "time-popover";
  timePopover.hidden = true;
  document.body.appendChild(timePopover);
  let activeTimeField = null;
  let activeTimeValue = "04:00";

  function closeTimePicker() {
    timePopover.hidden = true;
    activeTimeField = null;
  }
  function positionTimePicker() {
    if (!activeTimeField || timePopover.hidden) return;
    const r = activeTimeField.getBoundingClientRect();
    const w = timePopover.offsetWidth || 330;
    const h = timePopover.offsetHeight || 220;
    let left = Math.min(Math.max(8, r.left), window.innerWidth - w - 8);
    let top = r.bottom + 6;
    if (top + h > window.innerHeight - 8) top = Math.max(8, r.top - h - 6);
    timePopover.style.left = left + "px";
    timePopover.style.top = top + "px";
  }
  function syncTimeDisplay(field) {
    const hidden = field.querySelector("[data-time-value]");
    const display = field.querySelector("[data-time-display]");
    const t = parseTime(hidden.value);
    hidden.value = t.hour + ":" + t.minute;
    activeTimeValue = hidden.value;
    if (display) display.value = hidden.value;
  }
  function setTimeValue(hour, minute) {
    if (!activeTimeField) return;
    const hidden = activeTimeField.querySelector("[data-time-value]");
    const display = activeTimeField.querySelector("[data-time-display]");
    hidden.value = hour + ":" + minute;
    display.value = hidden.value;
    activeTimeValue = hidden.value;
    const valueEl = timePopover.querySelector(".time-popover-value");
    if (valueEl) valueEl.textContent = hidden.value;
    hidden.dispatchEvent(new Event("input", { bubbles: true }));
    hidden.dispatchEvent(new Event("change", { bubbles: true }));
  }
  function renderTimePicker() {
    if (!activeTimeField) return;
    const title = activeTimeField.dataset.title || "Time";
    const hoursLabel = activeTimeField.dataset.hours || "Hours";
    const minutesLabel = activeTimeField.dataset.minutes || "Minutes";
    const t = parseTime(activeTimeValue);
    let hours = "";
    for (let h = 0; h < 24; h++) {
      const value = pad2(h);
      hours += '<option value="' + value + '"' + (value === t.hour ? " selected" : "") + ">" + value + "</option>";
    }
    let minutes = "";
    for (let m = 0; m < 60; m++) {
      const value = pad2(m);
      minutes += '<option value="' + value + '"' + (value === t.minute ? " selected" : "") + ">" + value + "</option>";
    }
    timePopover.innerHTML =
      '<div class="time-popover-head"><span class="time-popover-title">' + title + '</span><span class="time-popover-value">' + t.hour + ":" + t.minute + "</span></div>" +
      '<div class="time-popover-fields">' +
        '<label class="field"><span>' + hoursLabel + '</span><select class="select" data-time-hour>' + hours + "</select></label>" +
        '<span class="time-sep">:</span>' +
        '<label class="field"><span>' + minutesLabel + '</span><select class="select" data-time-minute>' + minutes + "</select></label>" +
      "</div>" +
      '<div class="time-popover-foot">' +
        '<button class="btn btn-ghost btn-sm" type="button" data-time-now>' + (activeTimeField.dataset.now || "Now") + "</button>" +
        '<button class="btn btn-primary btn-sm" type="button" data-time-done>' + (activeTimeField.dataset.done || "Done") + "</button>" +
      "</div>";
    timePopover.querySelector("[data-time-hour]").addEventListener("change", (e) => {
      const minute = timePopover.querySelector("[data-time-minute]").value;
      setTimeValue(e.target.value, minute);
    });
    timePopover.querySelector("[data-time-minute]").addEventListener("change", (e) => {
      const hour = timePopover.querySelector("[data-time-hour]").value;
      setTimeValue(hour, e.target.value);
    });
    timePopover.querySelector("[data-time-now]").addEventListener("click", () => {
      const now = new Date();
      setTimeValue(pad2(now.getHours()), pad2(now.getMinutes()));
      closeTimePicker();
    });
    timePopover.querySelector("[data-time-done]").addEventListener("click", closeTimePicker);
  }
  function openTimePicker(field) {
    activeTimeField = field;
    activeTimeValue = field.querySelector("[data-time-value]").value;
    renderTimePicker();
    timePopover.hidden = false;
    positionTimePicker();
  }
  $$("[data-time-picker]").forEach((field) => {
    syncTimeDisplay(field);
    const display = field.querySelector("[data-time-display]");
    display.addEventListener("click", () => openTimePicker(field));
    field.querySelector("[data-time-open]").addEventListener("click", () => openTimePicker(field));
    const form = field.closest("form");
    if (form) form.addEventListener("reset", () => setTimeout(() => syncTimeDisplay(field), 0));
  });
  document.addEventListener("click", (e) => {
    if (timePopover.hidden) return;
    if (timePopover.contains(e.target) || e.target.closest("[data-time-picker]")) return;
    closeTimePicker();
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") closeTimePicker();
  });
  $$("dialog").forEach((dialog) => dialog.addEventListener("close", closeTimePicker));
  window.addEventListener("resize", positionTimePicker);
  window.addEventListener("scroll", positionTimePicker, true);

  // outbounds: add, remove and reorder SOCKS5 proxies / rules
  const outboundsForm = $("#outbounds-form");
  if (outboundsForm) {
    const addRow = (containerId, templateId) => {
      const container = document.getElementById(containerId);
      const template = document.getElementById(templateId);
      if (!container || !template) return;
      container.appendChild(template.content.cloneNode(true));
      const empty = container.parentElement.querySelector(".empty-inline");
      if (empty) empty.remove();
      outboundsForm.dispatchEvent(new Event("input", { bubbles: true }));
    };
    $("[data-add-proxy]", outboundsForm).addEventListener("click", () => addRow("egress-proxies", "egress-proxy-template"));
    $("[data-add-rule]", outboundsForm).addEventListener("click", () => addRow("egress-rules", "egress-rule-template"));
    outboundsForm.addEventListener("click", (event) => {
      const row = event.target.closest("[data-egress-row]");
      if (!row) return;
      if (event.target.closest("[data-rule-import]")) {
        openRuleImport(row);
      } else if (event.target.closest("[data-egress-remove]")) {
        row.remove();
      } else if (event.target.closest("[data-egress-up]") && row.previousElementSibling) {
        row.parentNode.insertBefore(row, row.previousElementSibling);
      } else if (event.target.closest("[data-egress-down]") && row.nextElementSibling) {
        row.parentNode.insertBefore(row.nextElementSibling, row);
      } else {
        return;
      }
      outboundsForm.dispatchEvent(new Event("input", { bubbles: true }));
    });

    outboundsForm.addEventListener("change", (event) => {
      const toggle = event.target.closest("[data-rule-enabled]");
      if (!toggle) return;
      const row = toggle.closest("[data-egress-row]");
      if (!row) return;
      const hidden = row.querySelector('input[name="rule_enabled"]');
      if (hidden) hidden.value = toggle.checked ? "1" : "0";
      row.dataset.disabled = toggle.checked ? "false" : "true";
      outboundsForm.dispatchEvent(new Event("input", { bubbles: true }));
    });

    // rule importer: parse a small list in the browser; the server still
    // validates the resulting rule and its total size.
    const importDialog = $("#rule-import-dialog");
    const IMPORT_MAX_LINES = 30000;
    const IMPORT_MAX_BYTES = 5 * 1024 * 1024;
    const PART_SIZE = 3000;
    const SERVER_MAX_ENTRIES = 30000;
    let importRow = null;
    let importTimer = 0;
    let importParsed = null;

    const setImportError = (message) => {
      const box = $("[data-import-error]", importDialog);
      if (!box) return;
      box.textContent = message;
      box.hidden = !message;
    };
    const splitRuleValues = (value) => String(value || "")
      .split(/[\s,]+/)
      .map((item) => item.trim())
      .filter(Boolean);
    const normalizeDomain = (raw) => {
      let value = String(raw || "").trim().toLowerCase();
      value = value.replace(/^\*\./, "").replace(/^\./, "").replace(/\.$/, "");
      if (!value || value.length > 253 || value.includes("..") || !value.includes(".")) return "";
      if (!/^[a-z0-9.-]+$/.test(value)) return "";
      const labels = value.split(".");
      if (!/[a-z]/.test(labels[labels.length - 1])) return "";
      if (labels.some((label) => !label || label.length > 63 || label.startsWith("-") || label.endsWith("-"))) return "";
      return value;
    };
    const normalizeAddress = (raw) => {
      const value = String(raw || "").trim();
      const v4 = value.match(/^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})(?:\/(\d{1,2}))?$/);
      if (v4) {
        const octets = v4.slice(1, 5).map(Number);
        if (octets.some((part) => part > 255)) return "";
        const prefix = v4[5] === undefined ? 32 : Number(v4[5]);
        if (prefix > 32) return "";
        return octets.join(".") + "/" + prefix;
      }
      const v6 = value.match(/^([0-9a-f:]+)(?:\/(\d{1,3}))?$/i);
      if (v6 && value.includes(":")) {
        const prefix = v6[2] === undefined ? 128 : Number(v6[2]);
        if (prefix < 0 || prefix > 128) return "";
        return v6[1].toLowerCase() + "/" + prefix;
      }
      return "";
    };
    const addImportValue = (value, domains, ips) => {
      const address = normalizeAddress(value);
      if (address) {
        if (ips.has(address)) return "duplicate";
        ips.add(address);
        return "ip";
      }
      const domain = normalizeDomain(value);
      if (domain) {
        if (domains.has(domain)) return "duplicate";
        domains.add(domain);
        return "domain";
      }
      return "skipped";
    };

    const maskToPrefix = (mask) => {
      const parts = mask.split(".").map(Number);
      if (parts.length !== 4 || parts.some((part) => Number.isNaN(part) || part < 0 || part > 255)) return -1;
      const bits = parts.map((part) => part.toString(2).padStart(8, "0")).join("");
      if (!/^1*0*$/.test(bits)) return -1;
      return bits.indexOf("0") === -1 ? 32 : bits.indexOf("0");
    };
    const parseRuleImport = (text, requestedFormat) => {
      const lines = String(text || "").replace(/\r\n/g, "\n").split("\n");
      let format = requestedFormat || "auto";
      if (format === "auto") {
        const trimmed = String(text || "").trim();
        if (trimmed.startsWith("{") || trimmed.startsWith("[")) {
          try {
            const parsed = JSON.parse(trimmed);
            if (Array.isArray(parsed)) format = "amnezia";
            else if (parsed && Array.isArray(parsed.rules)) format = "singbox";
            else format = "iplist";
          } catch (err) {
            format = "text";
          }
        } else if (/^\s*route(?:\s+-p)?\s+add\b/im.test(text)) format = "bat";
        else if (/^\s*kvas\s+add\b/im.test(text)) format = "kvas";
        else if (/^\s*(?:ipset|nfset)=\//im.test(text)) format = "ipset";
        else if (/^\s*(?:DOMAIN|DOMAIN-SUFFIX|IP-CIDR|IP-CIDR6),/im.test(text)) format = "clashx";
        else if (/^\s*add\s+list=/im.test(text) || /^\/ip\s+firewall\s+address-list/im.test(text)) format = "mikrotik";
        else format = "text";
      }
      const domains = new Set();
      const ips = new Set();
      let skipped = 0;
      let duplicates = 0;
      const add = (value) => {
        const result = addImportValue(value, domains, ips);
        if (result === "duplicate") duplicates++;
        else if (result === "skipped") skipped++;
      };
      if (format === "singbox" || format === "iplist" || format === "amnezia") {
        let parsed;
        try {
          parsed = JSON.parse(String(text || "").trim());
        } catch (err) {
          return { format, domains, ips, skipped, duplicates, lines: 1, error: "json" };
        }
        if (format === "singbox") {
          const rules = Array.isArray(parsed.rules) ? parsed.rules : [];
          for (const rule of rules) {
            for (const key of ["domain", "domain_suffix", "domain_keyword"]) {
              if (!Array.isArray(rule[key])) continue;
              for (const value of rule[key]) add(value);
            }
            if (!Array.isArray(rule.ip_cidr)) continue;
            for (const value of rule.ip_cidr) add(value);
          }
        } else if (format === "iplist") {
          if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
            for (const [domain, addresses] of Object.entries(parsed)) {
              add(domain);
              const list = Array.isArray(addresses) ? addresses : [addresses];
              for (const value of list) add(value);
            }
          }
        } else {
          const items = Array.isArray(parsed) ? parsed : [];
          for (const item of items) {
            if (!item || typeof item !== "object") continue;
            if (item.hostname) add(item.hostname);
            if (item.ip) add(item.ip);
          }
        }
        return { format, domains, ips, skipped, duplicates, lines: 1 };
      }
      for (const rawLine of lines) {
        const line = rawLine.trim();
        if (!line || line.startsWith("#") || line.startsWith(";") || /^rem\b/i.test(line) || /^@echo\b/i.test(line)) continue;
        if (format === "bat") {
          if (/^route\s+delete\b/i.test(line)) continue;
          const match = line.match(/^route(?:\s+-p)?\s+add\s+(\S+)\s+mask\s+(\S+)(?:\s+\S+)?$/i);
          if (!match) { skipped++; continue; }
          const prefix = maskToPrefix(match[2]);
          const address = prefix < 0 ? "" : normalizeAddress(match[1] + "/" + prefix);
          if (!address) { skipped++; continue; }
          if (ips.has(address)) duplicates++; else ips.add(address);
          continue;
        }
        if (format === "kvas") {
          const match = line.match(/^kvas\s+add\s+(\S+)(?:\s+(\S+))?/i);
          if (!match) { skipped++; continue; }
          if (match[2] && /^(n|no|false|0)$/i.test(match[2])) continue;
          add(match[1]);
          continue;
        }
        if (format === "ipset") {
          const match = line.match(/^(?:ipset|nfset)=\/([^/]+)\//i);
          if (!match) { skipped++; continue; }
          for (const value of match[1].split(",")) add(value);
          continue;
        }
        if (format === "clashx") {
          const parts = line.split(",").map((value) => value.trim());
          if (parts.length < 2) { skipped++; continue; }
          const kind = parts[0].toUpperCase();
          const value = parts[1];
          if (kind === "DOMAIN" || kind === "DOMAIN-SUFFIX" || kind === "HOST") add(value);
          else if (kind === "IP-CIDR" || kind === "IP-CIDR6" || kind === "IP") add(value);
          else skipped++;
          continue;
        }
        if (format === "mikrotik") {
          const match = line.match(/\baddress=([^\s]+)/i);
          if (!match) { skipped++; continue; }
          add(match[1]);
          continue;
        }
        if (format === "dns") {
          const value = line.replace(/^#.*$/, "").trim();
          if (!value) continue;
          const domain = normalizeDomain(value);
          if (domain) {
            if (domains.has(domain)) duplicates++; else domains.add(domain);
          } else {
            skipped++;
          }
          continue;
        }
        for (const value of line.split(/[\s,]+/)) {
          if (value) add(value);
        }
      }
      return { format, domains, ips, skipped, duplicates, lines: lines.filter((line) => line.trim()).length };
    };
    const importFormatLabel = () => {
      const select = $("[data-import-format]", importDialog);
      return select ? select.value : "auto";
    };
    const currentRuleValues = (row) => {
      const domainsField = row.querySelector('[name="rule_domains"]');
      const ipsField = row.querySelector('[name="rule_ips"]');
      return {
        domains: splitRuleValues(domainsField ? domainsField.value : ""),
        ips: splitRuleValues(ipsField ? ipsField.value : ""),
      };
    };
    const ruleNameField = (row) => row.querySelector('[name="rule_name"]');
    const ruleEntryCount = (row) => {
      const values = currentRuleValues(row);
      return values.domains.length + values.ips.length;
    };
    const allRuleRows = () => $$("#egress-rules [data-egress-row]");
    const serverEntryCount = () => allRuleRows().reduce((sum, row) => sum + ruleEntryCount(row), 0);
    const splitPartName = (row, defaultName) => {
      const field = ruleNameField(row);
      const raw = field ? field.value.trim() : "";
      let base = raw.replace(/\s+\d+$/, "").trim() || defaultName;
      if (base.length > 74) base = base.slice(0, 74).trim();
      const used = new Set(allRuleRows()
        .filter((candidate) => candidate !== row)
        .map((candidate) => {
          const candidateField = ruleNameField(candidate);
          return candidateField ? candidateField.value.trim().toLowerCase() : "";
        })
        .filter(Boolean));
      let candidate = base;
      let suffix = 2;
      while (true) {
        let collision = false;
        for (let i = 1; i <= 100; i += 1) {
          if (used.has((candidate + " " + i).toLowerCase())) { collision = true; break; }
        }
        if (!collision) return candidate;
        candidate = base + " (" + suffix + ")";
        suffix += 1;
      }
    };

    const updateImportPreview = () => {
      if (!importDialog || !importRow) return;
      importParsed = null;
      const textField = $("[data-import-text]", importDialog);
      const text = textField ? textField.value : "";
      const error = $("[data-import-error]", importDialog);
      const preview = $("[data-import-preview]", importDialog);
      const apply = $("[data-import-apply]", importDialog);
      const batWarning = $("[data-import-bat-warning]", importDialog);
      const batConfirmWrap = $("[data-import-bat-confirm-wrap]", importDialog);
      const batConfirm = $("[data-import-bat-confirm]", importDialog);
      const splitWarning = $("[data-import-split-warning]", importDialog);
      if (error) error.hidden = true;
      if (preview) preview.hidden = true;
      if (splitWarning) splitWarning.hidden = true;
      if (apply) apply.disabled = true;
      if (!text.trim()) {
        if (batWarning) batWarning.hidden = true;
        if (batConfirmWrap) batConfirmWrap.hidden = true;
        return;
      }
      const parsed = parseRuleImport(text, importFormatLabel());
      const isBat = parsed.format === "bat";
      if (batWarning) batWarning.hidden = !isBat;
      if (batConfirmWrap) batConfirmWrap.hidden = !isBat;
      if (!isBat && batConfirm) batConfirm.checked = false;
      if (parsed.lines > IMPORT_MAX_LINES) {
        setImportError(importDialog.dataset.msgTooManyLines || "");
        return;
      }
      const existing = currentRuleValues(importRow);
      const modeField = $("[data-import-mode]", importDialog);
      const mode = modeField ? modeField.value : "append";
      const finalDomains = new Set(mode === "replace" ? [] : existing.domains);
      const finalIps = new Set(mode === "replace" ? [] : existing.ips);
      parsed.domains.forEach((value) => finalDomains.add(value));
      parsed.ips.forEach((value) => finalIps.add(value));
      const total = finalDomains.size + finalIps.size;
      if (parsed.domains.size + parsed.ips.size === 0) {
        setImportError(importDialog.dataset.msgEmpty || "");
        return;
      }
      const targetCurrent = ruleEntryCount(importRow);
      const finalServerTotal = serverEntryCount() - targetCurrent + total;
      if (finalServerTotal > SERVER_MAX_ENTRIES) {
        setImportError(importDialog.dataset.msgServerLimit || "");
        return;
      }
      const parts = Math.ceil(total / PART_SIZE);
      const baseName = splitPartName(importRow, importDialog.dataset.defaultPartName || "Import");
      const splitText = $("[data-import-split-text]", importDialog);
      const splitNames = $("[data-import-split-names]", importDialog);
      if (splitWarning) splitWarning.hidden = parts <= 1;
      if (parts > 1) {
        if (splitText) {
          let message = importDialog.dataset.msgSplit || "";
          message = message.replace("%d", String(total)).replace("%d", String(parts));
          splitText.textContent = message;
        }
        if (splitNames) splitNames.textContent = baseName + " 1 … " + baseName + " " + parts;
      }
      if (preview) {
        const setCount = (selector, value) => { const node = $(selector, importDialog); if (node) node.textContent = String(value); };
        setCount("[data-import-domains]", parsed.domains.size);
        setCount("[data-import-ips]", parsed.ips.size);
        setCount("[data-import-skipped]", parsed.skipped);
        setCount("[data-import-duplicates]", parsed.duplicates);
        preview.hidden = false;
      }
      if (isBat && batConfirm && !batConfirm.checked) {
        setImportError(importDialog.dataset.msgBatAck || "");
        return;
      }
      importParsed = { parsed, mode, total, parts, baseName, finalDomains, finalIps };
      if (apply) apply.disabled = false;
    };
    const splitEntries = (domains, ips) => {
      const entries = [];
      domains.forEach((value) => entries.push({ domain: value }));
      ips.forEach((value) => entries.push({ ip: value }));
      const parts = [];
      for (let i = 0; i < entries.length; i += PART_SIZE) {
        const chunk = { domains: [], ips: [] };
        for (const entry of entries.slice(i, i + PART_SIZE)) {
          if (entry.domain) chunk.domains.push(entry.domain);
          else chunk.ips.push(entry.ip);
        }
        parts.push(chunk);
      }
      return parts;
    };

    const importTitle = $("[data-import-title]", importDialog);
    const importBaseTitle = importTitle ? importTitle.textContent : "";
    function openRuleImport(row) {
      if (!importDialog) return;
      importRow = row;
      importParsed = null;
      const file = $("[data-import-file]", importDialog);
      const text = $("[data-import-text]", importDialog);
      const format = $("[data-import-format]", importDialog);
      const mode = $("[data-import-mode]", importDialog);
      const confirm = $("[data-import-bat-confirm]", importDialog);
      if (file) file.value = "";
      if (text) text.value = "";
      if (format) format.value = "auto";
      if (mode) mode.value = "append";
      if (confirm) confirm.checked = false;
      if (importTitle) {
        const nameField = row.querySelector('[name="rule_name"]');
        const name = nameField ? nameField.value.trim() : "";
        importTitle.textContent = importBaseTitle + (name ? ": " + name : "");
      }
      setImportError("");
      updateImportPreview();
      if (typeof importDialog.showModal === "function") importDialog.showModal();
      else importDialog.setAttribute("open", "");
      if (text) text.focus();
    }
    const applyRuleImport = () => {
      if (!importParsed || !importRow) return;
      updateImportPreview();
      if (!importParsed) return;
      const domainsField = importRow.querySelector('[name="rule_domains"]');
      const ipsField = importRow.querySelector('[name="rule_ips"]');
      if (!domainsField || !ipsField) return;
      const parts = splitEntries(importParsed.finalDomains, importParsed.finalIps);
      if (!parts.length) return;
      const fillRow = (row, part, name) => {
        const nameField = row.querySelector('[name="rule_name"]');
        const domainsInput = row.querySelector('[name="rule_domains"]');
        const ipsInput = row.querySelector('[name="rule_ips"]');
        const header = row.querySelector(".egress-row-head b");
        if (nameField && name) nameField.value = name;
        if (domainsInput) domainsInput.value = part.domains.join("\n");
        if (ipsInput) ipsInput.value = part.ips.join("\n");
        if (header && name) header.textContent = name;
      };
      const targetNameField = importRow.querySelector('[name="rule_name"]');
      const targetAction = importRow.querySelector('[name="rule_action"]');
      const targetProxies = importRow.querySelector('[name="rule_proxies"]');
      const targetEnabledField = importRow.querySelector('input[name="rule_enabled"]');
      const targetEnabled = targetEnabledField ? targetEnabledField.value !== "0" : true;
      if (parts.length === 1) {
        fillRow(importRow, parts[0], "");
      } else {
        const firstName = importParsed.baseName + " 1";
        fillRow(importRow, parts[0], firstName);
        if (targetNameField) targetNameField.value = firstName;
        let anchor = importRow;
        for (let i = 1; i < parts.length; i += 1) {
          const template = document.getElementById("egress-rule-template");
          if (!template) break;
          const clone = template.content.firstElementChild.cloneNode(true);
          const partName = importParsed.baseName + " " + (i + 1);
          fillRow(clone, parts[i], partName);
          const cloneName = clone.querySelector('[name="rule_name"]');
          const cloneAction = clone.querySelector('[name="rule_action"]');
          const cloneProxies = clone.querySelector('[name="rule_proxies"]');
          const cloneEnabled = clone.querySelector('input[name="rule_enabled"]');
          const cloneToggle = clone.querySelector('[data-rule-enabled]');
          if (cloneName) cloneName.value = partName;
          if (cloneAction && targetAction) cloneAction.value = targetAction.value;
          if (cloneProxies && targetProxies) cloneProxies.value = targetProxies.value;
          if (cloneEnabled) cloneEnabled.value = targetEnabled ? "1" : "0";
          if (cloneToggle) cloneToggle.checked = targetEnabled;
          clone.dataset.disabled = targetEnabled ? "false" : "true";
          anchor.insertAdjacentElement("afterend", clone);
          anchor = clone;
        }
      }
      outboundsForm.dispatchEvent(new Event("input", { bubbles: true }));
      if (importDialog) importDialog.close();
      toast(importDialog ? importDialog.dataset.msgDone || "" : "");
    };
    if (importDialog) {
      const text = $("[data-import-text]", importDialog);
      const file = $("[data-import-file]", importDialog);
      const format = $("[data-import-format]", importDialog);
      const mode = $("[data-import-mode]", importDialog);
      const confirm = $("[data-import-bat-confirm]", importDialog);
      const apply = $("[data-import-apply]", importDialog);
      const check = $("[data-import-check]", importDialog);
      const invalidate = () => {
        importParsed = null;
        if (apply) apply.disabled = true;
      };
      if (text) {
        text.addEventListener("input", () => {
          invalidate();
          clearTimeout(importTimer);
          importTimer = setTimeout(updateImportPreview, 250);
        });
      }
      if (format) format.addEventListener("change", () => { invalidate(); updateImportPreview(); });
      if (mode) mode.addEventListener("change", () => { invalidate(); updateImportPreview(); });
      if (confirm) confirm.addEventListener("change", updateImportPreview);
      if (check) check.addEventListener("click", updateImportPreview);
      if (apply) apply.addEventListener("click", applyRuleImport);
      if (file) {
        file.addEventListener("change", () => {
          const selected = file.files && file.files[0];
          if (!selected) return;
          invalidate();
          if (selected.size > IMPORT_MAX_BYTES) {
            setImportError(importDialog.dataset.msgTooLarge || "");
            return;
          }
          const reader = new FileReader();
          reader.onload = () => {
            if (text) text.value = String(reader.result || "");
            if (format && format.value === "auto" && /\.bat$/i.test(selected.name)) format.value = "bat";
            updateImportPreview();
          };
          reader.readAsText(selected);
        });
      }
    }

  }

  // additional subscription endpoints: add and remove server rows
  const endpointsForm = $("#endpoints-form");
  if (endpointsForm) {
    const list = $("#endpoint-list", endpointsForm);
    const addButton = $("[data-add-endpoint]", endpointsForm);
    const maxRows = Number(endpointsForm.dataset.maxEndpoints || 10);
    const ensureEmpty = () => {
      if (!list || $("[data-endpoint-row]", list)) return;
      const note = $("[data-endpoint-empty]", endpointsForm);
      if (note) return;
      const empty = document.createElement("div");
      empty.className = "empty-inline muted";
      empty.dataset.endpointEmpty = "true";
      empty.textContent = endpointsForm.dataset.empty || "";
      list.appendChild(empty);
    };
    if (addButton) {
      addButton.addEventListener("click", () => {
        const template = document.getElementById("endpoint-template");
        if (!template || !list) return;
        if ($$("[data-endpoint-row]", list).length >= maxRows) {
          toast(endpointsForm.dataset.limit || "");
          return;
        }
        const note = $("[data-endpoint-empty]", endpointsForm);
        if (note) note.remove();
        list.appendChild(template.content.cloneNode(true));
        const rows = $$("[data-endpoint-row]", list);
        const last = rows[rows.length - 1];
        const input = last && last.querySelector('input[name="endpoint_name"]');
        if (input) input.focus();
        endpointsForm.dispatchEvent(new Event("input", { bubbles: true }));
      });
    }
    endpointsForm.addEventListener("click", (event) => {
      const button = event.target.closest("[data-endpoint-remove]");
      if (!button) return;
      const row = button.closest("[data-endpoint-row]");
      if (row) row.remove();
      ensureEmpty();
      endpointsForm.dispatchEvent(new Event("input", { bubbles: true }));
    });
  }

  // managed nodes: the user picker only applies in "selected" mode
  const nodeUserMode = $("[data-node-user-mode]");
  if (nodeUserMode) {
    const userBox = $("[data-node-users]");
    const syncNodeUserMode = () => {
      if (!userBox) return;
      const selected = nodeUserMode.value === "selected";
      userBox.hidden = !selected;
      $$('input[name="node_user"]', userBox).forEach((box) => {
        box.disabled = !selected;
      });
    };
    nodeUserMode.addEventListener("change", syncNodeUserMode);
    syncNodeUserMode();
  }

  // managed nodes: hide the manual token field for one-time enrolment
  const nodeAuthMode = $("[data-node-auth-mode]");
  if (nodeAuthMode) {
    const tokenField = $("[data-node-token-field]");
    const tokenInput = tokenField && $('input[name="token"]', tokenField);
    const tokenRequired = tokenInput && tokenInput.dataset.tokenRequired === "1";
    const syncNodeAuthMode = () => {
      if (!tokenField) return;
      const enroll = nodeAuthMode.value === "enroll";
      tokenField.hidden = enroll;
      if (tokenInput) {
        tokenInput.disabled = enroll;
        tokenInput.required = tokenRequired && !enroll;
      }
    };
    nodeAuthMode.addEventListener("change", syncNodeAuthMode);
    syncNodeAuthMode();
  }

  // SSH terminal
  const terminalForm = $("#terminal-form");
  if (terminalForm) {
    const vaultKey = terminalForm.dataset.vaultKey || "";
    const storageKey = "noctra_terminal_vault_v1";
    let connections = [];
    let term = null;
    let socket = null;
    let fitTerminal = null;

    const enc = new TextEncoder();
    const dec = new TextDecoder();
    const b64ToBytes = (s) => Uint8Array.from(atob(s), (c) => c.charCodeAt(0));
    const bytesToB64 = (bytes) => btoa(String.fromCharCode.apply(null, bytes));

    async function vaultCryptoKey(usage) {
      if (!window.crypto || !window.crypto.subtle || !vaultKey) return null;
      return crypto.subtle.importKey("raw", b64ToBytes(vaultKey), { name: "AES-GCM" }, false, usage);
    }
    async function encryptConnections(list) {
      const key = await vaultCryptoKey(["encrypt"]);
      if (!key) return null;
      const iv = crypto.getRandomValues(new Uint8Array(12));
      const cipher = await crypto.subtle.encrypt({ name: "AES-GCM", iv }, key, enc.encode(JSON.stringify(list)));
      return bytesToB64(iv) + "." + bytesToB64(new Uint8Array(cipher));
    }
    async function decryptConnections(text) {
      const key = await vaultCryptoKey(["decrypt"]);
      if (!key) return [];
      try {
        const [ivText, dataText] = text.split(".");
        if (!ivText || !dataText) return [];
        const plain = await crypto.subtle.decrypt({ name: "AES-GCM", iv: b64ToBytes(ivText) }, key, b64ToBytes(dataText));
        return JSON.parse(dec.decode(plain));
      } catch (e) { return []; }
    }
    async function persistConnections() {
      if (!vaultKey || !window.crypto || !window.crypto.subtle) return;
      const encrypted = await encryptConnections(connections);
      if (encrypted) localStorage.setItem(storageKey, encrypted);
    }
    function renderSaved() {
      const select = $("#terminal-saved");
      if (!select) return;
      const current = select.value;
      select.textContent = "";
      const none = document.createElement("option");
      none.value = "";
      none.textContent = select.dataset.empty || "—";
      select.appendChild(none);
      connections.forEach((conn, index) => {
        const opt = document.createElement("option");
        opt.value = String(index);
        opt.textContent = conn.name || conn.host || ("SSH " + index);
        select.appendChild(opt);
      });
      if (current && connections[Number(current)]) select.value = current;
    }
    function fillForm(conn) {
      if (!conn) return;
      $("#terminal-name").value = conn.name || "";
      $("#terminal-host").value = conn.host || "";
      $("#terminal-port").value = conn.port || 22;
      $("#terminal-user").value = conn.user || "root";
      $("#terminal-auth").value = conn.auth || "password";
      $("#terminal-password").value = conn.password || "";
      $("#terminal-key").value = conn.privateKey || "";
      $("#terminal-save").checked = true;
      syncAuth();
    }
    function readForm() {
      return {
        name: $("#terminal-name").value.trim(),
        host: $("#terminal-host").value.trim(),
        port: Number($("#terminal-port").value || 22),
        user: $("#terminal-user").value.trim(),
        auth: $("#terminal-auth").value,
        password: $("#terminal-password").value,
        privateKey: $("#terminal-key").value
      };
    }
    function syncAuth() {
      const isKey = $("#terminal-auth").value === "key";
      $("[data-auth-password]").hidden = isKey;
      $("[data-auth-key]").hidden = !isKey;
    }
    async function loadConnections() {
      try {
        const raw = localStorage.getItem(storageKey);
        if (!raw) return;
        connections = await decryptConnections(raw);
        renderSaved();
        if (connections.length) fillForm(connections[0]);
      } catch (e) { /* ignore broken vault */ }
    }
    async function rememberConnection(conn) {
      if (!$("#terminal-save").checked) return;
      const key = conn.name || conn.host + ":" + conn.port;
      const index = connections.findIndex((c) => (c.name || c.host + ":" + c.port) === key);
      if (index >= 0) connections[index] = conn; else connections.push(conn);
      await persistConnections();
      renderSaved();
    }
    function ensureTerminal() {
      if (term || !window.Terminal) return;
      term = new Terminal({
        cursorBlink: true,
        fontFamily: "Menlo, Monaco, Consolas, monospace",
        fontSize: 13,
        theme: { background: "#0b0f18", foreground: "#e9eefb", cursor: "#a78bfa", selectionBackground: "#334155" }
      });
      term.open($("#terminal"));
      term.onData((data) => {
        if (socket && socket.readyState === WebSocket.OPEN) socket.send(enc.encode(data));
      });
      term.onResize(({ cols, rows }) => {
        if (socket && socket.readyState === WebSocket.OPEN) {
          socket.send(JSON.stringify({ type: "resize", cols, rows }));
        }
      });
      fitTerminal = () => {
        const host = $("#terminal");
        const cols = Math.max(40, Math.floor((host.clientWidth - 24) / 8));
        const rows = Math.max(10, Math.floor((host.clientHeight - 24) / 17));
        term.resize(cols, rows);
      };
      fitTerminal();
      window.addEventListener("resize", fitTerminal);
    }
    function setStatus(text, kind) {
      const el = $("#terminal-status");
      if (!el) return;
      el.textContent = text;
      el.className = "badge " + (kind === "ok" ? "badge-ok" : kind === "err" ? "badge-err" : "badge-muted");
    }
    function closeSocket() {
      if (socket) {
        try { socket.close(); } catch (e) { /* ignore */ }
        socket = null;
      }
      const btn = $("#terminal-disconnect");
      if (btn) btn.disabled = true;
    }
    function connectTerminal() {
      const conn = readForm();
      if (!conn.host || !conn.user) {
        toast("Host and user are required");
        return;
      }
      ensureTerminal();
      if (!term) {
        toast("Terminal is unavailable");
        return;
      }
      closeSocket();
      term.reset();
      term.focus();
      const proto = location.protocol === "https:" ? "wss:" : "ws:";
      socket = new WebSocket(proto + "//" + location.host + "/terminal/ws");
      socket.binaryType = "arraybuffer";
      setStatus(terminalForm.dataset.labelConnecting || "Connecting…", "warn");
      socket.onopen = () => {
        socket.send(JSON.stringify({
          host: conn.host, port: conn.port, user: conn.user, auth: conn.auth,
          password: conn.password, privateKey: conn.privateKey,
          cols: term.cols, rows: term.rows
        }));
        $("#terminal-disconnect").disabled = false;
        rememberConnection(conn);
      };
      socket.onmessage = (event) => {
        if (typeof event.data === "string") {
          try {
            const msg = JSON.parse(event.data);
            if (msg.type === "error") {
              term.write("\r\n\x1b[31m" + msg.message + "\x1b[0m\r\n");
              setStatus(terminalForm.dataset.labelError || "Error", "err");
            } else if (msg.type === "notice") {
              term.write("\r\n\x1b[33m" + msg.message + "\x1b[0m\r\n");
            } else if (msg.type === "closed") {
              term.write("\r\n\x1b[90m" + (terminalForm.dataset.labelClosed || "Connection closed") + "\x1b[0m\r\n");
              setStatus(terminalForm.dataset.labelClosed || "Closed", "muted");
            }
          } catch (e) { term.write(event.data); }
        } else {
          term.write(new Uint8Array(event.data));
          setStatus(terminalForm.dataset.labelConnected || "Connected", "ok");
        }
      };
      socket.onerror = () => setStatus(terminalForm.dataset.labelError || "Error", "err");
      socket.onclose = () => {
        $("#terminal-disconnect").disabled = true;
        setStatus(terminalForm.dataset.labelClosed || "Closed", "muted");
        socket = null;
      };
    }

    $("#terminal-auth").addEventListener("change", syncAuth);
    $("#terminal-saved").addEventListener("change", (event) => {
      const index = Number(event.target.value);
      fillForm(connections[index]);
    });
    $("#terminal-delete").addEventListener("click", async () => {
      const index = Number($("#terminal-saved").value);
      if (Number.isNaN(index) || !connections[index]) return;
      connections.splice(index, 1);
      await persistConnections();
      renderSaved();
      if (!connections.length) {
        $("#terminal-name").value = "";
        $("#terminal-host").value = "";
        $("#terminal-user").value = "root";
        $("#terminal-password").value = "";
        $("#terminal-key").value = "";
      }
    });
    $("#terminal-connect").addEventListener("click", connectTerminal);
    $("#terminal-disconnect").addEventListener("click", closeSocket);
    terminalForm.addEventListener("submit", (event) => event.preventDefault());
    syncAuth();
    ensureTerminal();
    loadConnections();
  }

  // diagnostics checks: show the port field and help text for the selected check
  const checkForm = $("[data-check-form]");
  if (checkForm) {
    if (window.location.pathname === "/diagnostics/action") {
      window.history.replaceState(null, "", "/diagnostics#checks");
    }
    const checkKind = $("[data-check-kind]", checkForm);
    const checkPortField = $("[data-check-port-field]", checkForm);
    const checkPortInput = checkPortField ? $("input", checkPortField) : null;
    const checkDesc = $("[data-check-desc]", checkForm);
    const syncCheck = () => {
      const kind = checkKind ? checkKind.value : "ping";
      if (checkPortField) checkPortField.hidden = kind !== "tcp";
      if (checkPortInput) checkPortInput.required = kind === "tcp";
      if (checkDesc) checkDesc.textContent = (checkDesc.dataset && checkDesc.dataset[kind]) || "";
    };
    if (checkKind) checkKind.addEventListener("change", syncCheck);
    syncCheck();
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
        if (!vals.some((v) => v > 0)) return;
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

  // live server metrics: values, one-hour sparklines and the compact process list
  const systemRoot = $("[data-system-dashboard]");
  if (systemRoot) {
    let systemTimer = null;
    let systemStopped = false;
    const number = (v, digits) => (Number.isFinite(Number(v)) ? Number(v).toFixed(digits || 0) : "—");
    const bytes = (v) => {
      const n = Number(v) || 0;
      if (n < 1024) return Math.round(n) + " B";
      const units = ["KiB", "MiB", "GiB", "TiB", "PiB"];
      let x = n / 1024;
      let i = 0;
      while (x >= 1024 && i < units.length - 1) { x /= 1024; i++; }
      return (x >= 10 ? x.toFixed(1) : x.toFixed(2)) + " " + units[i];
    };
    const rate = (v) => bytes(v) + "/s";
    const setAll = (key, value) => {
      $$('[data-sys-text="' + key + '"]', systemRoot).forEach((node) => { node.textContent = value; });
    };
    const setValue = (key, value) => {
      $$('[data-sys-value="' + key + '"]', systemRoot).forEach((node) => { node.textContent = value; });
    };
    const drawSpark = (name, series, opts) => {
      const svg = $('[data-sys-chart="' + name + '"]', systemRoot);
      if (!svg) return;
      const all = [];
      series.forEach((item) => item.values.forEach((v) => { if (Number.isFinite(Number(v))) all.push(Number(v)); }));
      if (all.length < 2) {
        svg.innerHTML = "";
        return;
      }
      const W = 320, H = name === "connections" ? 100 : 58, P = 3;
      let max = Math.max.apply(null, all.concat([1]));
      if (opts && opts.percent) max = 100;
      let out = "";
      series.forEach((item) => {
        const vals = item.values.map((v) => Number(v) || 0);
        if (vals.length < 2) return;
        const step = W / Math.max(vals.length - 1, 1);
        const coords = vals.map((v, i) => [i * step, H - P - (v / max) * (H - 2 * P)]);
        const line = coords.map((c, i) => (i ? "L" : "M") + c[0].toFixed(1) + " " + c[1].toFixed(1)).join(" ");
        const area = line + " L " + W + " " + H + " L 0 " + H + " Z";
        out += '<path class="' + (item.secondary ? "sys-area-secondary" : "sys-area") + '" d="' + area + '"></path>';
        out += '<path class="' + (item.secondary ? "sys-line-secondary" : "sys-line") + '" d="' + line + '"></path>';
      });
      svg.innerHTML = out;
    };
    const renderProcesses = (items) => {
      const body = $("[data-sys-processes]", systemRoot);
      if (!body) return;
      if (!Array.isArray(items) || !items.length) {
        body.innerHTML = "";
        return;
      }
      body.innerHTML = items.map((p) =>
        '<tr><td class="muted">' + Number(p.pid || 0) + '</td><td>' + String(p.name || "") +
        '</td><td>' + number(p.cpu, 1) + '%</td><td>' + bytes(p.memory) + '</td></tr>'
      ).join("");
    };

    const renderSystem = (data) => {
      const current = data && data.current;
      if (!current) return;
      const history = Array.isArray(data.history) ? data.history : [];
      if (!current.available) {
        $$("[data-sys-value], [data-sys-text]", systemRoot).forEach((node) => { node.textContent = "—"; });
        return;
      }
      const cpu = current.cpu || {};
      const mem = current.memory || {};
      const swap = current.swap || {};
      const disk = current.disk || {};
      const net = current.network || {};
      setValue("cpu_percent", number(cpu.percent, 1));
      setValue("memory_percent", number(mem.percent, 1));
      setValue("disk_percent", number(disk.percent, 1));
      setValue("net_up", rate(net.up));
      setValue("net_down", rate(net.down));
      setValue("connections_total", Number(net.tcp || 0) + Number(net.udp || 0));
      setAll("cpu_detail", number(cpu.cores, 0) + " cores" + (cpu.model ? " · " + cpu.model : ""));
      const coreList = $("[data-sys-cores]", systemRoot);
      if (coreList) {
        coreList.innerHTML = (Array.isArray(cpu.per_core) ? cpu.per_core : []).map((v) => '<span>' + number(v, 1) + '%</span>').join("");
      }
      setAll("memory_detail", bytes(mem.used) + " / " + bytes(mem.total));
      setAll("swap", bytes(swap.used) + " / " + bytes(swap.total));
      setAll("disk_detail", bytes(disk.used) + " / " + bytes(disk.total) + " · free " + bytes(disk.free));
      setAll("disk_io", "R " + rate(disk.read_rate) + " · W " + rate(disk.write_rate));
      setAll("iface", net.interface || "—");
      setAll("net_sent", bytes(net.sent));
      setAll("net_recv", bytes(net.recv));
      setAll("tcp", String(net.tcp || 0));
      setAll("udp", String(net.udp || 0));
      setAll("conn_tcp", String(net.tcp || 0));
      setAll("conn_udp", String(net.udp || 0));
      setAll("uptime", current.uptime || "—");
      setAll("strip_load", number(cpu.load1, 2));
      setAll("load", number(cpu.load1, 2) + " / " + number(cpu.load5, 2) + " / " + number(cpu.load15, 2));
      const seriesOf = (key) => history.map((p) => Number(p[key]) || 0);
      const avg = (values) => values.length ? values.reduce((a, b) => a + b, 0) / values.length : 0;
      const peak = (values) => values.length ? Math.max.apply(null, values) : 0;
      [["cpu", "cpu"], ["memory", "memory"], ["disk", "disk"], ["network", "net_up"]].forEach(([name, key]) => {
        const values = seriesOf(key);
        const avgNode = $('[data-sys-avg="' + name + '"]', systemRoot);
        const peakNode = $('[data-sys-peak="' + name + '"]', systemRoot);
        if (avgNode) avgNode.textContent = name === "network" ? rate(avg(values)) : number(avg(values), 1) + "%";
        if (peakNode) peakNode.textContent = name === "network" ? rate(peak(values)) : number(peak(values), 1) + "%";
      });
      const connPeak = $('[data-sys-peak="connections"]', systemRoot);
      if (connPeak) connPeak.textContent = String(peak(history.map((p) => (Number(p.tcp) || 0) + (Number(p.udp) || 0))));
      drawSpark("cpu", [{ values: seriesOf("cpu") }], { percent: true });
      drawSpark("memory", [{ values: seriesOf("memory") }], { percent: true });
      drawSpark("disk", [{ values: seriesOf("disk") }], { percent: true });
      drawSpark("network", [
        { values: seriesOf("net_down"), secondary: true },
        { values: seriesOf("net_up") },
      ]);
      drawSpark("connections", [{ values: history.map((p) => (Number(p.tcp) || 0) + (Number(p.udp) || 0)) }]);
      renderProcesses(current.processes);
    };

    const tickSystem = async () => {
      try {
        const res = await fetch("/api/system", { headers: { Accept: "application/json" }, cache: "no-store" });
        if (res.ok) renderSystem(await res.json());
      } catch (e) { /* keep the last values and retry below */ }
      if (!systemStopped) systemTimer = setTimeout(tickSystem, 5000);
    };
    const stopSystem = () => { systemStopped = true; clearTimeout(systemTimer); };
    const startSystem = () => {
      if (!systemStopped) return;
      systemStopped = false;
      tickSystem();
    };
    tickSystem();
    document.addEventListener("visibilitychange", () => {
      if (document.hidden) stopSystem();
      else startSystem();
    });
    window.addEventListener("beforeunload", stopSystem);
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
        else if (data.status === "done") {
          toast("Installation finished");
          if (job.dataset.jobReload) {
            // Drop ?job=<id> before reloading: otherwise the finished job is
            // rendered again and the page keeps reloading in a loop.
            setTimeout(() => {
              const url = new URL(window.location.href);
              url.searchParams.delete("job");
              window.location.replace(url.toString());
            }, 900);
          }
        }
      } catch (e) {
        timer = setTimeout(tick, 4000);
      }
    };
    tick();
    window.addEventListener("beforeunload", () => clearTimeout(timer));
  }
  // panel self-update: explicit start, live status and safe reload
  const updateDialog = $("#panel-update-dialog");
  if (updateDialog) {
    const startButton = $("[data-update-start]", updateDialog);
    const progress = $("[data-update-progress]", updateDialog);
    const progressBar = $("[data-update-progress-bar]", updateDialog);
    const stateText = $("[data-update-state-text]", updateDialog);
    const errorBox = $("[data-update-error]", updateDialog);
    const checkResult = $("[data-update-check-result]", updateDialog);
    const availableVersion = $("[data-update-available-version]", updateDialog);
    const closeButton = $("[data-update-close]", updateDialog);
    const title = $("[data-update-title]", updateDialog);
    const cascadeConfirm = $("[data-cascade-confirm]", updateDialog);
    const startLabel = startButton ? startButton.dataset.startLabel || startButton.textContent : "";
    let polling = false;
    let checking = false;
    let checkDirty = false;
    let updateStarted = false;

    const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));
    const setError = (message) => {
      if (!errorBox) return;
      errorBox.textContent = message;
      errorBox.hidden = !message;
    };
    const resetDialog = () => {
      if (progress) progress.hidden = true;
      if (progressBar) progressBar.style.width = "12%";
      if (stateText) stateText.textContent = startButton ? startButton.dataset.labelPending || "" : "";
      if (checkResult) checkResult.hidden = true;
      if (startButton) {
        startButton.hidden = false;
        startButton.disabled = false;
        startButton.textContent = startLabel;
      }
      if (closeButton) closeButton.textContent = startButton ? startButton.dataset.labelClose || "" : "";
      if (title) title.textContent = startButton ? startButton.dataset.titleUpdate || "" : "";
      setError("");
      polling = false;
      checking = false;
      checkDirty = false;
      updateStarted = false;
      if (cascadeConfirm) cascadeConfirm.checked = false;
    };
    const showAvailable = (data) => {
      if (availableVersion) {
        availableVersion.textContent = data.channel === "beta"
          ? (startButton.dataset.labelBeta || "Beta") + (data.commit ? " · " + data.commit : "")
          : "v" + (data.latest || "");
      }
      if (checkResult) {
        checkResult.textContent = (startButton.dataset.labelAvailable || "") + " · " + (availableVersion ? availableVersion.textContent : "");
        checkResult.hidden = false;
      }
      if (progress) progress.hidden = true;
      if (startButton) {
        startButton.hidden = false;
        startButton.disabled = false;
        startButton.textContent = startLabel;
      }
      if (closeButton) closeButton.textContent = startButton ? startButton.dataset.labelLater || "" : "";
    };
    const showNoUpdate = () => {
      if (availableVersion) availableVersion.textContent = startButton.dataset.labelNone || "";
      if (progress) progress.hidden = true;
      if (checkResult) {
        checkResult.textContent = startButton.dataset.labelNone || "";
        checkResult.hidden = false;
      }
      if (startButton) startButton.hidden = true;
      if (closeButton) closeButton.textContent = startButton ? startButton.dataset.labelClose || "" : "";
    };
    const runCheck = async () => {
      if (!startButton || checking) return;
      checking = true;
      try {
        const body = new URLSearchParams({ csrf: startButton.dataset.csrf || "" });
        const response = await fetch(startButton.dataset.checkUrl || "/updates/check", {
          method: "POST",
          credentials: "same-origin",
          headers: {
            Accept: "application/json",
            "X-Requested-With": "XMLHttpRequest",
            "Content-Type": "application/x-www-form-urlencoded",
          },
          body,
        });
        let data = {};
        try { data = await response.json(); } catch (err) { /* handled below */ }
        if (!response.ok || !data.ok) throw new Error(data.error || startButton.dataset.labelCheckFailed || "");
        if (data.available) showAvailable(data);
        else showNoUpdate();
      } catch (err) {
        if (progress) progress.hidden = true;
        if (startButton) startButton.hidden = true;
        if (availableVersion) availableVersion.textContent = "—";
        setError(err.message || startButton.dataset.labelCheckFailed || "");
      } finally {
        checking = false;
      }
    };
    const openDialog = (mode) => {
      resetDialog();
      if (mode === "check") {
        checkDirty = true;
        if (title) title.textContent = startButton ? startButton.dataset.titleCheck || "" : "";
        if (startButton) startButton.hidden = true;
        if (progress) progress.hidden = false;
        if (progressBar) progressBar.style.width = "20%";
        if (stateText) stateText.textContent = startButton ? startButton.dataset.labelChecking || "" : "";
      }
      if (typeof updateDialog.showModal === "function") updateDialog.showModal();
      else updateDialog.setAttribute("open", "");
      if (mode === "check") void runCheck();
    };
    $$("[data-update-form]").forEach((form) => {
      form.addEventListener("submit", (event) => {
        event.preventDefault();
        openDialog("update");
      });
    });
    $$("[data-check-form]").forEach((form) => {
      form.addEventListener("submit", (event) => {
        event.preventDefault();
        openDialog("check");
      });
    });
    updateDialog.addEventListener("close", () => {
      if (checkDirty && !updateStarted) window.location.reload();
    });
    if (startButton) {
      startButton.addEventListener("click", async () => {
        if (polling) return;
        if (cascadeConfirm && !cascadeConfirm.checked) {
          setError(startButton.dataset.labelCascadeConfirm || "");
          cascadeConfirm.focus();
          return;
        }
        polling = true;
        checkDirty = false;
        updateStarted = true;
        setError("");
        if (progress) progress.hidden = false;
        if (progressBar) progressBar.style.width = "25%";
        if (stateText) stateText.textContent = startButton.dataset.labelPending || "";
        startButton.disabled = true;
        startButton.textContent = startButton.dataset.labelPending || startLabel;
        try {
          const body = new URLSearchParams({
            csrf: startButton.dataset.csrf || "",
            confirm_cascade: cascadeConfirm && cascadeConfirm.checked ? "on" : "",
          });
          const response = await fetch(startButton.dataset.startUrl || "/updates/install", {
            method: "POST",
            credentials: "same-origin",
            headers: {
              Accept: "application/json",
              "X-Requested-With": "XMLHttpRequest",
              "Content-Type": "application/x-www-form-urlencoded",
            },
            body,
          });
          let data = {};
          try { data = await response.json(); } catch (err) { /* non-JSON fallback below */ }
          if (!response.ok || !data.ok) throw new Error(data.error || (startButton.dataset.labelError || ""));
          if (data.warning && stateText) stateText.textContent = data.warning;
          if (!data.runId) throw new Error(startButton.dataset.labelError || "");
          const deadline = Date.now() + 180000;
          while (Date.now() < deadline) {
            await sleep(1500);
            try {
              const statusResponse = await fetch(startButton.dataset.statusUrl || "/updates/status", {
                credentials: "same-origin",
                cache: "no-store",
                headers: { Accept: "application/json" },
              });
              if (statusResponse.ok) {
                const status = await statusResponse.json();
                if (status.runId === data.runId) {
                  if (status.state === "success") {
                    if (progressBar) progressBar.style.width = "100%";
                    if (stateText) stateText.textContent = startButton.dataset.labelSuccess || "";
                    await sleep(900);
                    window.location.reload();
                    return;
                  }
                  if (status.state === "failed") {
                    if (progress) progress.hidden = true;
                    setError(status.message || startButton.dataset.labelFailed || "");
                    startButton.disabled = false;
                    startButton.textContent = startLabel;
                    polling = false;
                    updateStarted = false;
                    checkDirty = true;
                    return;
                  }
                }
              }
            } catch (err) {
              // The panel is restarting; keep polling until it is back.
            }
            if (progressBar) {
              const width = Math.min(90, 25 + Math.round((180000 - (deadline - Date.now())) / 3000));
              progressBar.style.width = width + "%";
            }
          }
          if (progress) progress.hidden = true;
          setError(startButton.dataset.labelTimeout || "");
          startButton.disabled = false;
          startButton.textContent = startLabel;
          polling = false;
          updateStarted = false;
          checkDirty = true;
        } catch (err) {
          if (progress) progress.hidden = true;
          setError(err.message || startButton.dataset.labelError || "");
          startButton.disabled = false;
          startButton.textContent = startLabel;
          polling = false;
          updateStarted = false;
          checkDirty = true;
        }
      });
    }
  }

  // mieru update dialog: stable versions are selected inside the dialog
  const mitaDialog = $("#mita-update-dialog");
  if (mitaDialog) {
    const mitaCheck = $("[data-mita-check]");
    const mitaOpen = $("[data-mita-open-update]");
    const mitaForm = $("[data-mita-install-form]", mitaDialog);
    const mitaVersion = $("[data-mita-version]", mitaDialog);
    const mitaInstall = $("[data-mita-install]", mitaDialog);
    const mitaTitle = $("[data-mita-dialog-title]", mitaDialog);
    const mitaAvailable = $("[data-mita-dialog-available]", mitaDialog);
    const mitaResult = $("[data-mita-dialog-result]", mitaDialog);
    const mitaError = $("[data-mita-dialog-error]", mitaDialog);
    const mitaCascadeConfirm = $("[data-cascade-confirm]", mitaDialog);
    const mitaCard = $("#mieru") || document;
    const mitaStatusLabel = $("[data-mita-status-label]", mitaCard);
    const mitaStatusValue = $("[data-mita-status-value]", mitaCard);
    const mitaBadge = $("[data-mita-badge]", mitaCard);
    let mitaChecking = false;
    let mitaAvailableText = mitaAvailable ? mitaAvailable.textContent : "";

    const setMitaError = (message) => {
      if (!mitaError) return;
      mitaError.textContent = message;
      mitaError.hidden = !message;
    };
    const syncMitaInstall = () => {
      if (!mitaForm || !mitaInstall) return;
      const installed = mitaForm.dataset.installed || "";
      const latest = mitaForm.dataset.latest || "";
      const selected = mitaVersion ? mitaVersion.value : "latest";
      const target = selected === "latest" ? latest : selected;
      const cascadeBlocked = Boolean(mitaCascadeConfirm) && !mitaCascadeConfirm.checked;
      const canInstall = Boolean(target) && target !== installed && !cascadeBlocked;
      mitaInstall.disabled = !canInstall;
      mitaInstall.textContent = canInstall
        ? (selected === "latest" ? mitaForm.dataset.labelUpdate || "" : mitaForm.dataset.labelInstall || "")
        : mitaForm.dataset.labelUpdate || "";
    };
    const updateMitaCard = (data) => {
      if (mitaStatusLabel) {
        mitaStatusLabel.textContent = data.available
          ? mitaCheck.dataset.labelAvailableVersion || ""
          : mitaCheck.dataset.labelStatus || "";
      }
      if (mitaStatusValue) {
        mitaStatusValue.textContent = data.available
          ? (data.latest || "—")
          : mitaCheck.dataset.labelNone || "";
      }
      if (mitaBadge) {
        mitaBadge.className = "badge " + (data.available ? "badge-warn" : "badge-ok");
        mitaBadge.textContent = data.available
          ? mitaCheck.dataset.labelAvailable || ""
          : mitaCheck.dataset.labelActual || "";
      }
      if (mitaOpen) mitaOpen.hidden = !data.available;
    };
    const updateMitaDialog = (data) => {
      if (mitaForm && data.latest) {
        mitaForm.dataset.latest = data.latest;
        const latestOption = $('option[value="latest"]', mitaForm);
        if (latestOption) latestOption.textContent = (mitaForm.dataset.labelLatest || "") + " · " + data.latest;
      }
      if (mitaAvailable) {
        mitaAvailableText = data.available
          ? (data.latest || "—")
          : mitaCheck.dataset.labelNone || "";
        mitaAvailable.textContent = mitaAvailableText;
      }
      if (mitaResult) {
        mitaResult.textContent = data.available
          ? (mitaCheck.dataset.labelAvailable || "") + (data.latest ? " · " + data.latest : "")
          : mitaCheck.dataset.labelNone || "";
        mitaResult.hidden = false;
      }
      if (data.available && mitaVersion) mitaVersion.value = "latest";
      syncMitaInstall();
    };
    const openMitaDialog = (mode) => {
      setMitaError("");
      if (mitaResult) mitaResult.hidden = true;
      if (mitaAvailable) mitaAvailable.textContent = mitaAvailableText;
      if (mitaTitle) {
        mitaTitle.textContent = mode === "update"
          ? mitaCheck.dataset.titleUpdate || ""
          : mitaCheck.dataset.titleCheck || "";
      }
      if (mode === "update" && mitaVersion) mitaVersion.value = "latest";
      if (mode === "update" && mitaCascadeConfirm) mitaCascadeConfirm.checked = false;
      syncMitaInstall();
      if (typeof mitaDialog.showModal === "function") mitaDialog.showModal();
      else mitaDialog.setAttribute("open", "");
      if (mode === "check") void runMitaCheck();
    };
    const runMitaCheck = async () => {
      if (!mitaCheck || mitaChecking) return;
      mitaChecking = true;
      const initialLabel = mitaCheck.textContent;
      mitaCheck.disabled = true;
      mitaCheck.textContent = mitaCheck.dataset.labelChecking || initialLabel;
      if (mitaAvailable && mitaCheck.dataset.labelChecking) mitaAvailable.textContent = mitaCheck.dataset.labelChecking;
      if (mitaInstall) mitaInstall.disabled = true;
      try {
        const body = new URLSearchParams({ csrf: mitaCheck.dataset.csrf || "" });
        const response = await fetch(mitaCheck.dataset.checkUrl || "/updates/check/mieru", {
          method: "POST",
          credentials: "same-origin",
          headers: {
            Accept: "application/json",
            "X-Requested-With": "XMLHttpRequest",
            "Content-Type": "application/x-www-form-urlencoded",
          },
          body,
        });
        let data = {};
        try { data = await response.json(); } catch (err) { /* handled below */ }
        if (!response.ok || !data.ok) throw new Error(data.error || mitaCheck.dataset.labelFailed || "");
        updateMitaCard(data);
        updateMitaDialog(data);
        if (mitaCheck.dataset.labelDone) toast(mitaCheck.dataset.labelDone);
      } catch (err) {
        if (mitaAvailable) mitaAvailable.textContent = mitaAvailableText;
        setMitaError(err.message || mitaCheck.dataset.labelFailed || "");
        toast(err.message || mitaCheck.dataset.labelFailed || "");
        syncMitaInstall();
      } finally {
        mitaChecking = false;
        mitaCheck.disabled = false;
        mitaCheck.textContent = initialLabel;
      }
    };
    if (mitaCheck) mitaCheck.addEventListener("click", () => openMitaDialog("check"));
    if (mitaOpen) mitaOpen.addEventListener("click", () => openMitaDialog("update"));
    if (mitaVersion) mitaVersion.addEventListener("change", syncMitaInstall);
    if (mitaCascadeConfirm) mitaCascadeConfirm.addEventListener("change", syncMitaInstall);
    if (mitaForm) {
      mitaForm.addEventListener("submit", (event) => {
        if (mitaCascadeConfirm && !mitaCascadeConfirm.checked) {
          event.preventDefault();
          setMitaError(mitaForm.dataset.labelCascadeConfirm || "");
          mitaCascadeConfirm.focus();
        }
      });
    }
    syncMitaInstall();
  }

  // panel self-update: fallback for browsers without the dialog's fetch flow
  const query = new URLSearchParams(window.location.search);
  if (query.get("m") === "panel.update_started") {
    // The rollback-check starts after 25s and may need up to 40s for health.
    setTimeout(() => window.location.replace("/?m=panel.update_done"), 65000);
  }
  if (query.get("m") === "backups.restore_started") {
    setTimeout(() => window.location.replace("/backups"), 10000);
  }
})();

// QR images are blurred by default so shoulder-surfers cannot scan them.
// A click (or Enter/Space) toggles the blur.
(() => {
  const toggle = (img) => {
    const locked = img.classList.toggle("qr-locked");
    img.setAttribute("aria-pressed", locked ? "false" : "true");
  };
  document.addEventListener("click", (e) => {
    const img = e.target.closest("[data-qr-reveal]");
    if (img) toggle(img);
  });
  document.addEventListener("keydown", (e) => {
    if (e.key !== "Enter" && e.key !== " ") return;
    const img = e.target.closest("[data-qr-reveal]");
    if (img) {
      e.preventDefault();
      toggle(img);
    }
  });
})();

// Route assistant (Connections page). Data comes from /outbounds/explain.
(() => {
  const btn = document.getElementById("explain-run");
  if (!btn) return;
  const input = document.getElementById("explain-domain");
  const formatSel = document.getElementById("explain-format");
  const steps = document.getElementById("explain-steps");
  const concl = document.getElementById("explain-conclusion");
  if (!steps || !concl) return;
  const run = () => {
    const domain = (input && input.value ? input.value : "").trim();
    const format = formatSel ? formatSel.value : "clash";
    steps.hidden = false;
    steps.innerHTML = "";
    fetch(`/outbounds/explain?domain=${encodeURIComponent(domain)}&format=${encodeURIComponent(format)}`, { headers: { Accept: "application/json" }, cache: "no-store" })
      .then((r) => { if (!r.ok) throw new Error("invalid domain"); return r.json(); })
      .then((d) => {
        (d.steps || []).forEach((st) => {
          const li = document.createElement("li");
          li.textContent = (st.status === "ok" ? "\u2713 " : st.status === "warn" ? "\u26a0 " : "\u00b7 ") + st.detail;
          steps.appendChild(li);
        });
        concl.hidden = false;
        concl.textContent = "\u2192 " + d.conclusion;
      })
      .catch((e) => {
        const li = document.createElement("li");
        li.className = "cascade-error";
        li.textContent = String(e.message || e);
        steps.appendChild(li);
        concl.hidden = true;
      });
  };
  btn.addEventListener("click", run);
  if (input) {
    input.addEventListener("keydown", (e) => {
      if (e.key === "Enter") { e.preventDefault(); run(); }
    });
  }
})();

// Node diagnostics (Nodes page). Labels live in a hidden data-* element.
(() => {
  const labels = document.querySelector("[data-diag-labels]");
  if (!labels) return;
  const names = labels.dataset;
  document.querySelectorAll("[data-node-diagnose]").forEach((btn) => {
    btn.addEventListener("click", () => {
      const id = btn.getAttribute("data-node-diagnose");
      const out = document.querySelector('[data-diag-output="' + id + '"]');
      if (!out) return;
      out.hidden = false;
      out.textContent = "\u2026";
      fetch(`/nodes/${id}/diagnose`, { headers: { Accept: "application/json" }, cache: "no-store" })
        .then((r) => { if (!r.ok) throw new Error("HTTP " + r.status); return r.json(); })
        .then((d) => {
          const ul = document.createElement("ul");
          ul.className = "stack";
          (d.steps || []).forEach((st) => {
            const li = document.createElement("li");
            const mark = st.status === "ok" ? "\u2713" : st.status === "warn" ? "\u26a0" : "\u2717";
            li.textContent = mark + " " + (names[st.key] || st.key) + ": " + st.detail;
            ul.appendChild(li);
          });
          const note = document.createElement("small");
          note.className = "hint";
          note.textContent = names.disclaimer || "";
          out.innerHTML = "";
          out.appendChild(ul);
          out.appendChild(note);
        })
        .catch((e) => { out.textContent = String(e.message || e); });
    });
  });
})();

// Unified number steppers: every input[type=number] gets panel-styled arrows.
(() => {
  const enhance = (input) => {
    if (!input || input.readOnly || input.dataset.stepper) return;
    input.dataset.stepper = "1";
    const wrap = document.createElement("span");
    wrap.className = "num-stepper";
    input.parentNode.insertBefore(wrap, input);
    wrap.appendChild(input);
    const controls = document.createElement("span");
    controls.className = "num-stepper-controls";
    const make = (dir, label, path) => {
      const b = document.createElement("button");
      b.type = "button";
      b.className = "num-stepper-btn";
      b.setAttribute("aria-label", label);
      b.innerHTML = '<svg viewBox="0 0 24 24" width="11" height="11" fill="none" stroke="currentColor" stroke-width="2.6"><path d="' + path + '"/></svg>';
      b.addEventListener("click", () => {
        if (input.disabled) return;
        input.stepUp(dir);
        input.dispatchEvent(new Event("input", { bubbles: true }));
        input.dispatchEvent(new Event("change", { bubbles: true }));
      });
      return b;
    };
    controls.appendChild(make(1, "increase", "M6 14l6-6 6 6"));
    controls.appendChild(make(-1, "decrease", "M6 10l6 6 6-6"));
    wrap.appendChild(controls);
  };
  const scan = (root) => (root || document).querySelectorAll('input[type="number"]').forEach(enhance);
  scan();
  try {
    new MutationObserver(() => scan()).observe(document.body, { childList: true, subtree: true });
  } catch (e) {}
})();

// Settings tabs: keep every panel in the DOM so unsaved form values survive
// tab switches; the active tab is stored per browser tab and can be deep-linked.
(() => {
  const $ = (sel, root) => (root || document).querySelector(sel);
  const $$ = (sel, root) => Array.from((root || document).querySelectorAll(sel));
  const page = document.querySelector("[data-settings-tabs]");
  if (!page) return;
  const strip = $(".settings-tabs", page);
  const tabs = $$("[data-settings-tab]", page);
  const panels = $$("[data-settings-panel]", page);
  if (!strip || !tabs.length || !panels.length) return;
  const valid = new Set(tabs.map((tab) => tab.dataset.settingsTab));
  const key = "noctra-settings-tab";
  const normalize = (name) => valid.has(name) ? name : "general";
  let stored = "";
  try { stored = sessionStorage.getItem(key) || ""; } catch (e) {}
  const urlTab = new URLSearchParams(location.search).get("tab") || "";
  const initial = normalize(urlTab || page.dataset.activeTab || stored);

  const activate = (name, updateURL) => {
    const active = normalize(name);
    tabs.forEach((tab) => {
      const on = tab.dataset.settingsTab === active;
      tab.classList.toggle("is-active", on);
      tab.setAttribute("aria-selected", on ? "true" : "false");
      tab.tabIndex = on ? 0 : -1;
    });
    panels.forEach((panel) => {
      panel.classList.toggle("is-active", panel.dataset.settingsPanel === active);
    });
    page.classList.add("tabs-ready");
    try { sessionStorage.setItem(key, active); } catch (e) {}
    if (updateURL) {
      const url = new URL(location.href);
      if (active === "general") url.searchParams.delete("tab");
      else url.searchParams.set("tab", active);
      history.replaceState(null, "", url);
    }
    const tab = tabs.find((item) => item.dataset.settingsTab === active);
    if (tab) {
      const left = tab.offsetLeft;
      if (left < strip.scrollLeft) {
        strip.scrollTo({ left: Math.max(0, left - 10), behavior: "smooth" });
      } else if (left + tab.offsetWidth > strip.scrollLeft + strip.clientWidth) {
        strip.scrollTo({ left: left + tab.offsetWidth - strip.clientWidth + 10, behavior: "smooth" });
      }
    }
  };

  tabs.forEach((tab, index) => {
    tab.addEventListener("click", (event) => {
      event.preventDefault();
      activate(tab.dataset.settingsTab, true);
    });
    tab.addEventListener("keydown", (event) => {
      let next = null;
      if (event.key === "ArrowRight") next = (index + 1) % tabs.length;
      if (event.key === "ArrowLeft") next = (index - 1 + tabs.length) % tabs.length;
      if (event.key === "Home") next = 0;
      if (event.key === "End") next = tabs.length - 1;
      if (next === null) return;
      event.preventDefault();
      tabs[next].focus();
      activate(tabs[next].dataset.settingsTab, true);
    });
  });

  // Show a dot on the tab when a form in that panel has unsaved input.
  panels.forEach((panel) => {
    const dot = $('[data-tab-dirty="' + panel.dataset.settingsPanel + '"]', page);
    if (!dot) return;
    $$("form", panel).forEach((form) => {
      const mark = () => { dot.hidden = false; };
      form.addEventListener("input", mark);
      form.addEventListener("change", mark);
    });
  });

  activate(initial, true);
})();
