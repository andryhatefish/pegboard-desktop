const state = {
  config: { calendars: [] },
  todos: [],
  notes: [],
  events: [],
  lastSync: "",
  syncErrors: {},
  dataDir: "",
  viewDate: new Date(),
  selectedDateKey: null,
  newTodoPrio: "normal",
};

const PRIOS = ["normal", "high", "low"];
const MONTHS_ID = [
  "Januari", "Februari", "Maret", "April", "Mei", "Juni",
  "Juli", "Agustus", "September", "Oktober", "November", "Desember"
];
const DAYS_ID = ["Minggu", "Senin", "Selasa", "Rabu", "Kamis", "Jumat", "Sabtu"];
const RETRO_QUOTES = [
  ["pelan-pelan", "asal jalan terus"],
  ["sedikit demi sedikit", "lama-lama selesai"],
  ["fokus satu hal", "lalu rayakan progresnya"],
  ["istirahat sebentar", "bukan berarti berhenti"],
];

let noteSaveTimer = null;
let deletedTodoBackup = null;
let undoTimer = null;
let quoteIndex = 0;

function esc(str = "") {
  return String(str)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function dateKey(d) {
  const y = d.getFullYear();
  const m = String(d.getMonth() + 1).padStart(2, "0");
  const day = String(d.getDate()).padStart(2, "0");
  return `${y}-${m}-${day}`;
}

function uid() {
  return Date.now().toString(36) + Math.random().toString(36).slice(2, 6);
}

/* ===== CLOCK ===== */
function updateClock() {
  const now = new Date();
  const hh = String(now.getHours()).padStart(2, "0");
  const mm = String(now.getMinutes()).padStart(2, "0");
  document.getElementById("clock-time").textContent = `${hh}:${mm}`;
  document.getElementById("clock-date").textContent =
    `${DAYS_ID[now.getDay()]}, ${now.getDate()} ${MONTHS_ID[now.getMonth()]}`;
}

/* ===== API ===== */
async function fetchState() {
  try {
    const res = await fetch("/api/state");
    if (!res.ok) return;
    const data = await res.json();
    applyServerState(data);
  } catch (err) {
    console.error("Gagal memuat state:", err);
  }
}

function applyServerState(data) {
  const isEditingNote =
    noteSaveTimer !== null ||
    Boolean(document.activeElement && document.activeElement.closest("#notes-grid"));

  state.config = data.config || state.config;
  state.todos = data.todos || [];
  if (!isEditingNote) {
    state.notes = data.notes || [];
  }
  state.events = data.events || [];
  state.lastSync = data.lastSync || "";
  state.syncErrors = data.syncErrors || {};
  state.dataDir = data.dataDir || "";

  renderCalendar();
  renderAgenda();
  renderTodos();
  applyAppearance();
  renderProgressStats();
  if (!isEditingNote) {
    renderNotes();
  }
}

async function saveConfig() {
  const res = await fetch("/api/config", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(state.config),
  });
  if (res.ok) {
    applyServerState(await res.json());
  }
}

async function saveTodos() {
  await fetch("/api/todos", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(state.todos),
  });
}

function scheduleSaveNotes() {
  const ind = document.getElementById("save-indicator");
  ind.textContent = "Menyimpan...";
  clearTimeout(noteSaveTimer);
  noteSaveTimer = setTimeout(async () => {
    noteSaveTimer = null;
    try {
      await fetch("/api/notes", {
        method: "PUT",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(state.notes),
      });
      ind.textContent = "Tersimpan";
      setTimeout(() => {
        if (ind.textContent === "Tersimpan") ind.textContent = "";
      }, 1800);
    } catch {
      ind.textContent = "Gagal simpan";
    }
  }, 550);
}

/* ===== CALENDAR & AGENDA ===== */
function eventsByDateMap() {
  const map = new Map();
  for (const ev of state.events) {
    const k = dateKey(new Date(ev.start));
    if (!map.has(k)) map.set(k, []);
    map.get(k).push(ev);
  }
  return map;
}

function renderCalendar() {
  const year = state.viewDate.getFullYear();
  const month = state.viewDate.getMonth();
  document.getElementById("cal-month-label").textContent = `${MONTHS_ID[month]} ${year}`;

  const firstDay = new Date(year, month, 1);
  const startOffset = firstDay.getDay();
  const gridStart = new Date(year, month, 1 - startOffset);
  const todayStr = dateKey(new Date());
  const evMap = eventsByDateMap();

  const grid = document.getElementById("cal-grid");
  grid.innerHTML = "";

  for (let i = 0; i < 42; i++) {
    const d = new Date(gridStart.getFullYear(), gridStart.getMonth(), gridStart.getDate() + i);
    const k = dateKey(d);
    const btn = document.createElement("button");
    btn.className = "cal-day";
    if (d.getMonth() !== month) btn.classList.add("other-month");
    if (k === todayStr) btn.classList.add("today");
    if (k === state.selectedDateKey) btn.classList.add("selected");

    const dayEvents = evMap.get(k) || [];
    const dotsHtml = dayEvents
      .slice(0, 3)
      .map((e) => `<span class="cal-dot" style="background:${esc(e.color)}"></span>`)
      .join("");

    btn.innerHTML = `<span>${d.getDate()}</span><div class="cal-dots">${dotsHtml}</div>`;
    btn.addEventListener("click", () => {
      state.selectedDateKey = state.selectedDateKey === k ? null : k;
      renderCalendar();
      renderAgenda();
    });
    grid.appendChild(btn);
  }
}

function renderAgenda() {
  const list = document.getElementById("agenda-list");
  const titleEl = document.getElementById("agenda-title");
  const syncEl = document.getElementById("sync-status");

  if (Object.keys(state.syncErrors).length > 0) {
    syncEl.textContent = "Sebagian gagal sync";
  } else if (state.lastSync) {
    const t = new Date(state.lastSync);
    syncEl.textContent = `Sync ${String(t.getHours()).padStart(2, "0")}:${String(t.getMinutes()).padStart(2, "0")}`;
  } else {
    syncEl.textContent = "";
  }

  let items = [];
  if (state.selectedDateKey) {
    const [, m, d] = state.selectedDateKey.split("-").map(Number);
    titleEl.textContent = `Agenda ${d} ${MONTHS_ID[m - 1]}`;
    items = state.events.filter((e) => dateKey(new Date(e.start)) === state.selectedDateKey);
  } else {
    titleEl.textContent = "Agenda 7 Hari Ke Depan";
    const now = new Date();
    const startOfToday = new Date(now.getFullYear(), now.getMonth(), now.getDate());
    const limit = new Date(startOfToday.getTime() + 8 * 86400000);
    items = state.events.filter((e) => {
      const s = new Date(e.start);
      return s >= startOfToday && s < limit;
    });
  }

  if (state.config.calendars.length === 0) {
    list.innerHTML = `<div class="muted-text">Belum ada kalender terhubung. Klik tombol ⚙ untuk menempel link iCal Google Calendar.</div>`;
    return;
  }

  if (items.length === 0) {
    list.innerHTML = `<div class="muted-text">Tidak ada jadwal di rentang ini.</div>`;
    return;
  }

  list.innerHTML = items.map((ev) => {
    const s = new Date(ev.start);
    const e = new Date(ev.end);
    const dayStr = `${DAYS_ID[s.getDay()].slice(0, 3)}, ${s.getDate()} ${MONTHS_ID[s.getMonth()].slice(0, 3)}`;
    const startClock = `${String(s.getHours()).padStart(2, "0")}:${String(s.getMinutes()).padStart(2, "0")}`;
    const endClock = `${String(e.getHours()).padStart(2, "0")}:${String(e.getMinutes()).padStart(2, "0")}`;
    const timeStr = ev.allDay ? `${dayStr} • Seharian` : `${dayStr} • ${startClock} - ${endClock}`;

    return `
      <div class="agenda-item">
        <div class="agenda-bar" style="background:${esc(ev.color)}"></div>
        <div>
          <div>${esc(ev.title)}</div>
          <div class="agenda-time">${esc(timeStr)}${ev.location ? ` · ${esc(ev.location)}` : ""}</div>
        </div>
      </div>
    `;
  }).join("");
}

/* ===== TO-DO LIST ===== */
function showUndoToast(item, index) {
  deletedTodoBackup = { item, index };
  const toast = document.getElementById("undo-toast");
  document.getElementById("undo-msg").textContent = `Dihapus: "${item.text.slice(0, 24)}${item.text.length > 24 ? "…" : ""}"`;
  toast.classList.remove("hidden");
  clearTimeout(undoTimer);
  undoTimer = setTimeout(() => {
    toast.classList.add("hidden");
    deletedTodoBackup = null;
  }, 4500);
}

function renderTodos() {
  const ul = document.getElementById("todo-list");
  const remaining = state.todos.filter((t) => !t.done).length;
  document.getElementById("todo-count").textContent = remaining;
  renderProgressStats();

  if (state.todos.length === 0) {
    ul.innerHTML = `<li class="muted-text">Semua beres! Tambahkan tugas baru di atas.</li>`;
    return;
  }

  ul.innerHTML = "";
  state.todos.forEach((todo, index) => {
    const li = document.createElement("li");
    li.className = `todo-item${todo.done ? " done" : ""}`;
    li.innerHTML = `
      <button class="todo-check" aria-label="Centang">${todo.done ? "✓" : ""}</button>
      <span class="prio-dot prio-${esc(todo.priority || "normal")}"></span>
      <span class="todo-text">${esc(todo.text)}</span>
      <button class="del-btn" title="Hapus">✕</button>
    `;
    const toggle = () => {
      todo.done = !todo.done;
      renderTodos();
      saveTodos();
    };
    li.querySelector(".todo-check").addEventListener("click", toggle);
    li.querySelector(".todo-text").addEventListener("click", toggle);
    li.querySelector(".del-btn").addEventListener("click", () => {
      const removed = state.todos[index];
      state.todos = state.todos.filter((x) => x.id !== todo.id);
      renderTodos();
      saveTodos();
      if (removed) showUndoToast(removed, index);
    });
    ul.appendChild(li);
  });
}

/* ===== STICKY NOTES GRID ===== */
function renderNotes() {
  const grid = document.getElementById("notes-grid");
  grid.innerHTML = "";

  if (state.notes.length === 0) {
    grid.innerHTML = `<div class="muted-text">Klik "+ Catatan" untuk menambah sticky note.</div>`;
    return;
  }

  for (const note of state.notes) {
    const tile = document.createElement("article");
    tile.className = "note-tile";
    tile.dataset.color = note.color || "amber";

    tile.innerHTML = `
      <div class="note-top">
        <input class="note-title" type="text" placeholder="Judul..." value="${esc(note.title)}" />
        <button class="del-btn" title="Hapus catatan">✕</button>
      </div>
      <textarea class="note-body" placeholder="Tulis catatan di sini...">${esc(note.body)}</textarea>
      <div class="note-colors">
        <button class="color-swatch swatch-amber" data-c="amber" title="Amber"></button>
        <button class="color-swatch swatch-peach" data-c="peach" title="Peach"></button>
        <button class="color-swatch swatch-sage" data-c="sage" title="Sage"></button>
        <button class="color-swatch swatch-cream" data-c="cream" title="Biru Lembut"></button>
      </div>
    `;

    tile.querySelector(".note-title").addEventListener("input", (e) => {
      note.title = e.target.value;
      note.updatedAt = new Date().toISOString();
      scheduleSaveNotes();
    });
    tile.querySelector(".note-body").addEventListener("input", (e) => {
      note.body = e.target.value;
      note.updatedAt = new Date().toISOString();
      scheduleSaveNotes();
    });
    tile.querySelector(".del-btn").addEventListener("click", () => {
      state.notes = state.notes.filter((x) => x.id !== note.id);
      renderNotes();
      scheduleSaveNotes();
    });
    tile.querySelectorAll(".color-swatch").forEach((sw) => {
      sw.addEventListener("click", () => {
        note.color = sw.dataset.c;
        tile.dataset.color = note.color;
        scheduleSaveNotes();
      });
    });

    grid.appendChild(tile);
  }
}

/* ===== PROGRESS STATS ===== */
function renderProgressStats() {
  const doneCount = state.todos.filter((t) => t.done).length;
  const pendingCount = state.todos.filter((t) => !t.done).length;
  const todayStr = dateKey(new Date());
  const todayAgendaCount = state.events.filter((ev) => dateKey(new Date(ev.start)) === todayStr).length;

  const elDone = document.getElementById("prog-done");
  const elPending = document.getElementById("prog-pending");
  const elAgenda = document.getElementById("prog-agenda");
  if (elDone) elDone.textContent = `${doneCount} tugas beres`;
  if (elPending) elPending.textContent = `${pendingCount} tugas tersisa`;
  if (elAgenda) elAgenda.textContent = `${todayAgendaCount} agenda hari ini`;
}

/* ===== SETTINGS MODAL ===== */
function renderCalendarSourceRows(sources) {
  const container = document.getElementById("cal-sources-list");
  container.innerHTML = "";
  for (const s of sources) {
    const row = document.createElement("div");
    row.className = "cal-source-row";
    row.innerHTML = `
      <input type="text" class="input-field cal-name" placeholder="Nama (Kerja)" value="${esc(s.name)}" />
      <input type="text" class="input-field cal-url" placeholder="https://calendar.google.com/calendar/ical/..." value="${esc(s.url)}" />
      <input type="color" class="cal-color" value="${esc(s.color || "#e26d52")}" />
      <button type="button" class="del-btn" title="Hapus">✕</button>
    `;
    row.querySelector(".del-btn").addEventListener("click", () => row.remove());
    container.appendChild(row);
  }
}

const DEFAULT_THEME = {
  bg: "#e5aa2b",
  todoBg: "#fffaf0",
  todoText: "#231f1d",
  todoBorder: "#231f1d",
  calHeader: "#e26d52",
  calBg: "#fffaf0",
  calText: "#231f1d",
};

let pendingMascotImage = "";
let pendingPolaroids = ["", "", ""];

function applyThemeVars(theme) {
  const root = document.documentElement.style;
  const t = theme || {};

  if (t.bg && t.bg !== DEFAULT_THEME.bg) {
    root.setProperty(
      "--bg-base",
      `radial-gradient(rgba(0, 0, 0, 0.18) 1.7px, transparent 1.8px) 0 0 / 22px 22px, ${t.bg}`
    );
  } else {
    root.removeProperty("--bg-base");
  }

  const setOrRemove = (prop, val, def) => {
    if (val && val !== def) root.setProperty(prop, val);
    else root.removeProperty(prop);
  };

  setOrRemove("--todo-bg", t.todoBg, DEFAULT_THEME.todoBg);
  setOrRemove("--todo-text", t.todoText, DEFAULT_THEME.todoText);
  setOrRemove("--todo-border", t.todoBorder, DEFAULT_THEME.todoBorder);
  setOrRemove("--cal-header", t.calHeader, DEFAULT_THEME.calHeader);
  setOrRemove("--cal-bg", t.calBg, DEFAULT_THEME.calBg);
  setOrRemove("--cal-text", t.calText, DEFAULT_THEME.calText);
}

function applyMascot(mascotImage) {
  const img = document.getElementById("custom-mascot-img");
  const svg = document.getElementById("default-cat-svg");
  if (!img || !svg) return;
  if (mascotImage) {
    img.src = mascotImage;
    img.classList.remove("hidden");
    svg.classList.add("hidden");
  } else {
    img.removeAttribute("src");
    img.classList.add("hidden");
    svg.classList.remove("hidden");
  }
}

function applyPolaroids(imgs) {
  const list = Array.isArray(imgs) ? imgs : [];
  [0, 1, 2].forEach((i) => {
    const el = document.querySelector(`.polaroid.p${i + 1} .polaroid-pic`);
    if (!el) return;
    if (list[i]) {
      el.style.backgroundImage = `url(${list[i]})`;
      el.style.backgroundSize = "cover";
      el.style.backgroundPosition = "center";
    } else {
      el.style.backgroundImage = "";
      el.style.backgroundSize = "";
      el.style.backgroundPosition = "";
    }
  });
}

function applyAppearance() {
  applyThemeVars(state.config.theme);
  applyMascot(state.config.mascotImage || "");
  applyPolaroids(state.config.polaroidImages || []);
}

function openSettings() {
  renderCalendarSourceRows(state.config.calendars);
  const t = state.config.theme || {};
  document.getElementById("theme-bg").value = t.bg || DEFAULT_THEME.bg;
  document.getElementById("theme-todo-bg").value = t.todoBg || DEFAULT_THEME.todoBg;
  document.getElementById("theme-todo-text").value = t.todoText || DEFAULT_THEME.todoText;
  document.getElementById("theme-todo-border").value = t.todoBorder || DEFAULT_THEME.todoBorder;
  document.getElementById("theme-cal-header").value = t.calHeader || DEFAULT_THEME.calHeader;
  document.getElementById("theme-cal-bg").value = t.calBg || DEFAULT_THEME.calBg;
  document.getElementById("theme-cal-text").value = t.calText || DEFAULT_THEME.calText;
  pendingMascotImage = state.config.mascotImage || "";
  document.getElementById("mascot-file-input").value = "";
  const savedPol = Array.isArray(state.config.polaroidImages) ? state.config.polaroidImages : [];
  pendingPolaroids = [savedPol[0] || "", savedPol[1] || "", savedPol[2] || ""];
  [0, 1, 2].forEach((i) => {
    document.getElementById(`polaroid-file-${i}`).value = "";
  });
  document.getElementById("data-dir-display").textContent = state.dataDir;
  document.getElementById("settings-modal").classList.remove("hidden");
}

function closeSettings() {
  document.getElementById("settings-modal").classList.add("hidden");
}

/* ===== INIT & EVENTS ===== */
document.addEventListener("DOMContentLoaded", () => {
  updateClock();
  setInterval(updateClock, 15000);
  fetchState();
  // Refresh data otomatis tiap 5 menit agar hasil background sync tampil
  setInterval(fetchState, 5 * 60 * 1000);

  document.getElementById("cal-prev").addEventListener("click", () => {
    state.viewDate = new Date(state.viewDate.getFullYear(), state.viewDate.getMonth() - 1, 1);
    renderCalendar();
  });
  document.getElementById("cal-next").addEventListener("click", () => {
    state.viewDate = new Date(state.viewDate.getFullYear(), state.viewDate.getMonth() + 1, 1);
    renderCalendar();
  });
  document.getElementById("cal-today").addEventListener("click", () => {
    state.viewDate = new Date();
    state.selectedDateKey = null;
    renderCalendar();
    renderAgenda();
  });

  document.getElementById("btn-sync").addEventListener("click", async (e) => {
    e.target.textContent = "↻ ...";
    try {
      const res = await fetch("/api/calendar/sync", { method: "POST" });
      if (res.ok) applyServerState(await res.json());
    } finally {
      e.target.textContent = "↻ Sync";
    }
  });

  const prioBtn = document.getElementById("todo-prio-btn");
  prioBtn.addEventListener("click", () => {
    const idx = (PRIOS.indexOf(state.newTodoPrio) + 1) % PRIOS.length;
    state.newTodoPrio = PRIOS[idx];
    prioBtn.className = `prio-dot prio-${state.newTodoPrio}`;
  });

  document.getElementById("todo-form").addEventListener("submit", (e) => {
    e.preventDefault();
    const input = document.getElementById("todo-input");
    const text = input.value.trim();
    if (!text) return;
    state.todos.unshift({
      id: uid(),
      text,
      done: false,
      priority: state.newTodoPrio,
      createdAt: new Date().toISOString(),
    });
    input.value = "";
    renderTodos();
    saveTodos();
  });

  document.getElementById("btn-clear-done").addEventListener("click", () => {
    state.todos = state.todos.filter((t) => !t.done);
    renderTodos();
    saveTodos();
  });

  document.getElementById("btn-undo-todo").addEventListener("click", () => {
    if (!deletedTodoBackup) return;
    const { item, index } = deletedTodoBackup;
    state.todos.splice(Math.min(index, state.todos.length), 0, item);
    deletedTodoBackup = null;
    clearTimeout(undoTimer);
    document.getElementById("undo-toast").classList.add("hidden");
    renderTodos();
    saveTodos();
  });

  document.getElementById("btn-add-note").addEventListener("click", () => {
    const palette = ["amber", "peach", "sage", "cream"];
    state.notes.unshift({
      id: uid(),
      title: "",
      body: "",
      color: palette[state.notes.length % palette.length],
      updatedAt: new Date().toISOString(),
    });
    renderNotes();
    scheduleSaveNotes();
  });

  document.getElementById("retro-quote-card").addEventListener("click", () => {
    quoteIndex = (quoteIndex + 1) % RETRO_QUOTES.length;
    const [top, sub] = RETRO_QUOTES[quoteIndex];
    document.getElementById("retro-quote-text").innerHTML = `<strong>${esc(top)}</strong><span>${esc(sub)}</span>`;
  });

  document.getElementById("retro-cat").addEventListener("click", () => {
    const bubble = document.getElementById("cat-bubble");
    bubble.classList.remove("hidden");
    setTimeout(() => bubble.classList.add("hidden"), 1500);
  });

  document.getElementById("btn-settings").addEventListener("click", openSettings);
  document.getElementById("btn-close-modal").addEventListener("click", closeSettings);
  document.getElementById("settings-modal").addEventListener("click", (e) => {
    if (e.target.id === "settings-modal") closeSettings();
  });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") closeSettings();
  });

  document.getElementById("btn-add-cal").addEventListener("click", () => {
    const list = document.getElementById("cal-sources-list");
    const row = document.createElement("div");
    row.className = "cal-source-row";
    row.innerHTML = `
      <input type="text" class="input-field cal-name" placeholder="Nama (Utama)" />
      <input type="text" class="input-field cal-url" placeholder="https://calendar.google.com/calendar/ical/..." />
      <input type="color" class="cal-color" value="#e26d52" />
      <button type="button" class="del-btn" title="Hapus">✕</button>
    `;
    row.querySelector(".del-btn").addEventListener("click", () => row.remove());
    list.appendChild(row);
  });

  const readThemeInputs = () => ({
    bg: document.getElementById("theme-bg").value,
    todoBg: document.getElementById("theme-todo-bg").value,
    todoText: document.getElementById("theme-todo-text").value,
    todoBorder: document.getElementById("theme-todo-border").value,
    calHeader: document.getElementById("theme-cal-header").value,
    calBg: document.getElementById("theme-cal-bg").value,
    calText: document.getElementById("theme-cal-text").value,
  });

  [
    "theme-bg",
    "theme-todo-bg",
    "theme-todo-text",
    "theme-todo-border",
    "theme-cal-header",
    "theme-cal-bg",
    "theme-cal-text",
  ].forEach((id) => {
    document.getElementById(id).addEventListener("input", () => {
      applyThemeVars(readThemeInputs());
    });
  });

  document.getElementById("btn-reset-theme").addEventListener("click", () => {
    document.getElementById("theme-bg").value = DEFAULT_THEME.bg;
    document.getElementById("theme-todo-bg").value = DEFAULT_THEME.todoBg;
    document.getElementById("theme-todo-text").value = DEFAULT_THEME.todoText;
    document.getElementById("theme-todo-border").value = DEFAULT_THEME.todoBorder;
    document.getElementById("theme-cal-header").value = DEFAULT_THEME.calHeader;
    document.getElementById("theme-cal-bg").value = DEFAULT_THEME.calBg;
    document.getElementById("theme-cal-text").value = DEFAULT_THEME.calText;
    applyThemeVars(DEFAULT_THEME);
  });

  document.getElementById("mascot-file-input").addEventListener("change", (e) => {
    const file = e.target.files && e.target.files[0];
    if (!file) return;
    if (file.size > 2 * 1024 * 1024) {
      alert("Ukuran gambar maksimal 2MB.");
      e.target.value = "";
      return;
    }
    const reader = new FileReader();
    reader.onload = () => {
      pendingMascotImage = typeof reader.result === "string" ? reader.result : "";
      applyMascot(pendingMascotImage);
    };
    reader.readAsDataURL(file);
  });

  document.getElementById("btn-reset-mascot").addEventListener("click", () => {
    pendingMascotImage = "";
    document.getElementById("mascot-file-input").value = "";
    applyMascot("");
  });

  [0, 1, 2].forEach((i) => {
    document.getElementById(`polaroid-file-${i}`).addEventListener("change", (e) => {
      const file = e.target.files && e.target.files[0];
      if (!file) return;
      if (file.size > 2 * 1024 * 1024) {
        alert("Ukuran gambar maksimal 2MB.");
        e.target.value = "";
        return;
      }
      const reader = new FileReader();
      reader.onload = () => {
        pendingPolaroids[i] = typeof reader.result === "string" ? reader.result : "";
        applyPolaroids(pendingPolaroids);
      };
      reader.readAsDataURL(file);
    });
  });

  document.getElementById("btn-reset-polaroids").addEventListener("click", () => {
    pendingPolaroids = ["", "", ""];
    [0, 1, 2].forEach((i) => {
      document.getElementById(`polaroid-file-${i}`).value = "";
    });
    applyPolaroids(pendingPolaroids);
  });

  document.getElementById("btn-save-settings").addEventListener("click", async () => {
    const rows = document.querySelectorAll(".cal-source-row");
    const calendars = [];
    rows.forEach((row) => {
      const url = row.querySelector(".cal-url").value.trim();
      if (!url) return;
      calendars.push({
        id: uid(),
        name: row.querySelector(".cal-name").value.trim() || "Kalender",
        url,
        color: row.querySelector(".cal-color").value || "#e26d52",
      });
    });
    state.config.calendars = calendars;
    state.config.theme = readThemeInputs();
    state.config.mascotImage = pendingMascotImage;
    state.config.polaroidImages = pendingPolaroids;
    closeSettings();
    await saveConfig();
  });

  // Pastikan klik kiri pada color picker tetap memicu dialog warna di Lively Wallpaper
  document.addEventListener("click", (e) => {
    const target = e.target;
    if (target instanceof HTMLInputElement && target.type === "color") {
      target.focus();
      try {
        if (typeof target.showPicker === "function") target.showPicker();
      } catch (_) {}
    }
  });

  // Muat versi aplikasi & tombol cek update GitHub
  fetch("/api/version")
    .then((r) => r.json())
    .then((d) => {
      const el = document.getElementById("app-version-text");
      if (el && d.version) el.textContent = "v" + d.version;
    })
    .catch(() => {});

  const btnUpdate = document.getElementById("btn-check-update");
  const updateStatus = document.getElementById("update-status");
  if (btnUpdate && updateStatus) {
    let hideTimer = null;
    const showStatus = (msg, autoHide = true) => {
      updateStatus.textContent = msg;
      updateStatus.style.display = "inline-flex";
      if (hideTimer) clearTimeout(hideTimer);
      if (autoHide) {
        hideTimer = setTimeout(() => {
          updateStatus.style.display = "none";
        }, 4000);
      }
    };

    btnUpdate.addEventListener("click", async () => {
      btnUpdate.disabled = true;
      showStatus("Mengecek update...", false);
      try {
        const res = await fetch("/api/update", { method: "POST" });
        const data = await res.json();
        if (!res.ok || data.error) {
          showStatus(data.error || "Gagal mengecek update.");
        } else {
          showStatus(data.message || "Selesai.", !data.updated);
          if (data.updated) {
            setTimeout(() => location.reload(), 2000);
          }
        }
      } catch (err) {
        showStatus("Gagal menghubungi server lokal.");
      } finally {
        btnUpdate.disabled = false;
      }
    });
  }

  // Bantu scroll di Lively Wallpaper jika wheel event tidak diteruskan ke container
  const modalBody = document.querySelector(".modal-body");
  if (modalBody) {
    modalBody.addEventListener("wheel", (e) => {
      if (e.deltaY !== 0) {
        modalBody.scrollTop += e.deltaY;
        e.preventDefault();
      }
    }, { passive: false });
  }
});
