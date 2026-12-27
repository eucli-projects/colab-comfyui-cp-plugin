const qs = new URLSearchParams(location.search);
export const token = qs.get("token") || "";
export const pluginId = qs.get("pluginId") || "comfyui-colab";
export const apiBase = `/api/plugins/${encodeURIComponent(pluginId)}`;

export const state = {
  overview: null,
  logs: [],
  activeView: "workbench",
  hwSortMode: "perf",
  galleryQuery: "",
  galleryVisibleCount: 60,
  toastTimer: null,
  oauthState: { flowId: "", authUrl: "" },
  launchSelectionsInitialized: false,
};

// Action handler registry populated by ui-actions.js to keep module dependencies strictly acyclic.
export const handlers = {};

export function authHeaders(extra = {}) {
  const h = { ...extra };
  if (token) h["Authorization"] = "Bearer " + token;
  return h;
}

export async function apiFetch(path, opts = {}) {
  const res = await fetch(path, { ...opts, headers: authHeaders(opts.headers || {}) });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.message || `HTTP ${res.status}`);
  return data;
}

export function showToast(msg, isErr = false) {
  const el = document.getElementById("toast");
  el.textContent = msg;
  el.className = "toast show " + (isErr ? "err" : "ok");
  if (state.toastTimer) clearTimeout(state.toastTimer);
  state.toastTimer = setTimeout(() => {
    el.classList.remove("show");
  }, isErr ? 6500 : 3600);
}

export function openExternal(url) {
  if (!url) return;
  if (window.parent && window.parent !== window) {
    window.parent.postMessage({ type: "pilot:open-url", url }, "*");
  } else {
    window.open(url, "_blank", "noopener,noreferrer");
  }
}

export function fmtDur(sec) {
  const s = Math.max(0, Math.floor(sec || 0));
  const m = Math.floor(s / 60);
  if (m >= 60) return `${Math.floor(m / 60)}h ${m % 60}m`;
  return `${m}m ${s % 60}s`;
}

export function fmtFixed(val, digits = 2) {
  const n = Number(val);
  return Number.isFinite(n) ? n.toFixed(digits) : (0).toFixed(digits);
}

export function fmtSize(bytes) {
  const b = Number(bytes);
  if (!Number.isFinite(b) || b <= 0) return "0 B";
  if (b >= 1024 ** 3) return fmtFixed(b / 1024 ** 3, 2) + " GB";
  if (b >= 1024 ** 2) return fmtFixed(b / 1024 ** 2, 1) + " MB";
  return fmtFixed(b / 1024, 0) + " KB";
}

export function esc(s) {
  return String(s ?? "").replace(/[&<>"']/g, c => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", "\"": "&quot;", "'": "&#39;" }[c]));
}

export function outputUrl(filename) {
  return `/api/outputs/${encodeURIComponent(filename)}?token=${encodeURIComponent(token)}`;
}

export function isAutoSyncEnabled() {
  if (!state.overview || !state.overview.prefs || typeof state.overview.prefs.auto_sync_outputs !== "boolean") {
    return true;
  }
  return state.overview.prefs.auto_sync_outputs;
}

/* 分区切换：固定视口内切换激活面板，0 高度跳变 */
export function switchView(viewId) {
  state.activeView = viewId;
  document.querySelectorAll("#navBar .nav-btn").forEach(btn => {
    btn.classList.toggle("active", btn.getAttribute("data-view") === viewId);
  });
  document.querySelectorAll(".view-pane").forEach(pane => {
    pane.classList.toggle("active", pane.id === "view-" + viewId);
  });
}

export function switchAssetSubTab(sub) {
  document.querySelectorAll("#assetSubBar .sub-tab").forEach(b => {
    b.classList.toggle("active", b.getAttribute("data-asset-tab") === sub);
  });
  document.getElementById("pane-models").style.display = sub === "models" ? "flex" : "none";
  document.getElementById("pane-drive").style.display = sub === "drive" ? "flex" : "none";
  document.getElementById("btnScanDrive").style.display = sub === "drive" ? "" : "none";
}

export function switchActivitySubTab(sub) {
  document.querySelectorAll("#activitySubBar .sub-tab").forEach(b => {
    b.classList.toggle("active", b.getAttribute("data-act-tab") === sub);
  });
  document.getElementById("pane-ledger").style.display = sub === "ledger" ? "block" : "none";
  document.getElementById("pane-logs").style.display = sub === "logs" ? "flex" : "none";
  document.getElementById("btnClearLedger").style.display = sub === "ledger" ? "" : "none";
  document.getElementById("btnClearLogs").style.display = sub === "logs" ? "" : "none";
}

export function initCoreNavigation(onGalleryFilterChange) {
  document.getElementById("toast").addEventListener("click", () => {
    document.getElementById("toast").classList.remove("show");
  });

  document.querySelectorAll("#navBar .nav-btn").forEach(btn => {
    btn.addEventListener("click", () => switchView(btn.getAttribute("data-view")));
  });

  document.getElementById("btnGoModels").addEventListener("click", () => {
    switchView("assets");
    switchAssetSubTab("models");
  });

  document.getElementById("btnGoAccounts").addEventListener("click", () => {
    switchView("accounts");
  });

  document.getElementById("btnToggleAdv").addEventListener("click", () => {
    const p = document.getElementById("advPanel");
    const open = p.classList.toggle("open");
    document.getElementById("btnToggleAdv").textContent = open
      ? "收起高级选项 ▴"
      : "高级选项（闲置自动退卡 / 实例名 / 端口） ▾";
  });

  document.querySelectorAll("#assetSubBar .sub-tab").forEach(b => {
    b.addEventListener("click", () => switchAssetSubTab(b.getAttribute("data-asset-tab")));
  });

  document.querySelectorAll("#activitySubBar .sub-tab").forEach(b => {
    b.addEventListener("click", () => switchActivitySubTab(b.getAttribute("data-act-tab")));
  });

  document.querySelectorAll("#gallerySizeBar .sub-tab").forEach(b => {
    b.addEventListener("click", () => {
      const sz = b.getAttribute("data-gsize");
      document.querySelectorAll("#gallerySizeBar .sub-tab").forEach(x => x.classList.toggle("active", x === b));
      document.getElementById("galleryContainer").className = "gallery " + sz;
    });
  });

  document.getElementById("inpGallerySearch").addEventListener("input", e => {
    state.galleryQuery = e.target.value.trim().toLowerCase();
    state.galleryVisibleCount = 60;
    onGalleryFilterChange();
  });
}
