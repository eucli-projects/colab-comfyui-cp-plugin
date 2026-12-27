import {
  apiBase,
  apiFetch,
  esc,
  fmtDur,
  fmtFixed,
  fmtSize,
  handlers,
  isAutoSyncEnabled,
  openExternal,
  outputUrl,
  showToast,
  state,
  switchView,
} from "./ui-core.js";
import { openLightbox } from "./ui-lightbox.js";

/* 最小范围局部更新函数群（遵守 UI 局部刷新规范） */
export function renderTelemetry() {
  if (!state.overview) return;
  const u = state.overview.usage;
  document.getElementById("statBalance").textContent = u && u.has_balance ? `${fmtFixed(u.balance, 2)} CU` : "待刷新";
  document.getElementById("statRate").textContent = u && u.has_rate ? `${fmtFixed(u.hourly_rate, 2)} /hr` : "0.00 /hr";
  const instCount = (state.overview.instances || []).length;
  document.getElementById("statActive").textContent = String(instCount);
  document.getElementById("chipActive").classList.toggle("is-active", instCount > 0);
  const sum = state.overview.ledger_summary || {};
  document.getElementById("statTotalCU").textContent = `${fmtFixed(sum.total_actual_cu, 2)} CU`;
  document.getElementById("navAccountCount").textContent = String((state.overview.accounts || []).length);
  document.getElementById("navGalleryCount").textContent = String((state.overview.outputs || []).length);
  document.getElementById("navModelCount").textContent = String((state.overview.models || []).length);
}

function tierPillClass(tier) {
  const t = String(tier || "").toLowerCase();
  if (t === "ultra") return "pill-ultra";
  if (t === "pro+" || t === "pro") return "pill-ok";
  return "";
}

export function renderAccounts() {
  if (!state.overview) return;
  const accs = state.overview.accounts || [];
  const defId = state.overview.default_account_id || "";

  // 1. 同步工作台「计费 Colab 账号」下拉选择框
  const selAcc = document.getElementById("selAccount");
  const prevVal = selAcc.value;
  if (accs.length === 0) {
    selAcc.innerHTML = `<option value="">系统默认 CLI（未入池 · 沿用本机默认登录态）</option>`;
  } else {
    const hasPrev = accs.some(a => a.id === prevVal) || prevVal === "system";
    const targetVal = hasPrev ? prevVal : (defId || accs[0].id);
    const opts = accs.map(a => {
      const tierPart = a.tier ? ` [${a.tier}]` : "";
      const balPart = a.last_usage && a.last_usage.has_balance ? ` · ${fmtFixed(a.last_usage.balance, 2)} CU` : " · 余额待刷新";
      const defPart = a.is_default ? " · 默认" : "";
      const emailPart = a.email ? ` (${a.email})` : "";
      return `<option value="${esc(a.id)}" ${a.id === targetVal ? "selected" : ""}>${esc(a.label)}${esc(tierPart)}${esc(balPart)}${esc(defPart)}${esc(emailPart)}</option>`;
    }).join("");
    selAcc.innerHTML =
      `<optgroup label="插件多账号池（进程级独立凭证隔离）">${opts}</optgroup>` +
      `<optgroup label="系统回退"><option value="system" ${targetVal === "system" ? "selected" : ""}>系统默认 CLI（不经过账号池）</option></optgroup>`;
  }

  // 2. 渲染账号池卡片网格
  const box = document.getElementById("accountsContainer");
  if (accs.length === 0) {
    box.innerHTML = `
      <div class="empty-state" style="grid-column:1/-1;">
        <div class="empty-title">账号池尚未接入 Colab 账号</div>
        <div class="sub" style="max-width:460px;">未导入账号前，插件默认沿用系统 CLI 登录态。你可以先「只读导入系统当前账号（如 Pro）」，再通过「Google 网页授权」添加第二个账号（如 Ultra 2000 余额），两号按进程隔离并发运行、绝不互顶。</div>
        <div class="actions" style="margin-top:6px;">
          <button type="button" class="btn" id="btnEmptyImportSys">一键导入系统当前账号（只读）</button>
          <button type="button" class="btn btn-primary" id="btnEmptyAddAcc">+ 网页授权添加 Colab 账号</button>
        </div>
      </div>`;
    document.getElementById("btnEmptyImportSys")?.addEventListener("click", () => handlers.importSystemAccount?.());
    document.getElementById("btnEmptyAddAcc")?.addEventListener("click", () => handlers.openOAuthModal?.());
    return;
  }

  box.innerHTML = accs.map(a => {
    const u = a.last_usage;
    const balText = u && u.has_balance ? `${fmtFixed(u.balance, 2)} CU` : "待刷新";
    const rateText = u && u.has_rate ? `${fmtFixed(u.hourly_rate, 2)} /hr` : "0.00 /hr";
    const remoteActive = u ? Number(u.active_count || 0) : 0;
    const localActive = Number(a.active_instances || 0);
    const srcLabel = a.source === "system_import" ? "系统只读导入" : "Google 网页授权";
    let checkedStr = "尚未刷新余额";
    if (u && u.checked_at) {
      const dt = new Date(u.checked_at);
      checkedStr = Number.isNaN(dt.getTime())
        ? `最近刷新：${u.checked_at}`
        : `刷新于 ${String(dt.getMonth() + 1).padStart(2, "0")}-${String(dt.getDate()).padStart(2, "0")} ${String(dt.getHours()).padStart(2, "0")}:${String(dt.getMinutes()).padStart(2, "0")}`;
    }
    return `
      <div class="account-card ${a.is_default ? "is-default" : ""}" data-acc-id="${esc(a.id)}">
        <div class="row" style="align-items:flex-start;">
          <div style="min-width:0;">
            <div style="display:flex;align-items:center;gap:6px;flex-wrap:wrap;">
              <strong style="font-size:15px;">${esc(a.label)}</strong>
              ${a.tier ? `<span class="pill ${tierPillClass(a.tier)}">${esc(a.tier)}</span>` : ""}
              ${a.is_default ? `<span class="pill pill-accent">默认计费</span>` : ""}
              <span class="pill">${esc(srcLabel)}</span>
            </div>
            <div class="sub" style="margin-top:4px;overflow:hidden;text-overflow:ellipsis;white-space:nowrap;" title="${esc(a.email || "")}">${esc(a.email || "独立隔离凭证已就绪")}</div>
          </div>
          <button type="button" class="btn" data-acc-refresh="${esc(a.id)}" style="padding:6px 12px;">刷新</button>
        </div>

        <div class="account-metrics">
          <div class="account-metric"><span>实时余额</span><strong class="bal-val">${esc(balText)}</strong></div>
          <div class="account-metric"><span>当前速率</span><strong>${esc(rateText)}</strong></div>
          <div class="account-metric"><span>本机 / 远端实例</span><strong>${localActive} / ${remoteActive}</strong></div>
        </div>

        ${a.last_error ? `<div class="sub" style="color:var(--danger);">最近刷新异常：${esc(a.last_error)}</div>` : ""}

        <div class="row">
          <span class="sub" style="font-size:11.5px;">${esc(checkedStr)}</span>
          <div class="actions">
            ${!a.is_default ? `<button type="button" class="btn btn-ghost" data-acc-default="${esc(a.id)}">设为默认</button>` : ""}
            <button type="button" class="btn btn-ghost" data-acc-edit="${esc(a.id)}">编辑</button>
            <button type="button" class="btn btn-danger-soft" data-acc-del="${esc(a.id)}" data-acc-label="${esc(a.label)}" style="padding:5px 11px;font-size:12px;" ${localActive > 0 ? "disabled title='请先停机该账号下的运行中实例'" : ""}>移除</button>
          </div>
        </div>
      </div>`;
  }).join("");

  box.querySelectorAll("[data-acc-refresh]").forEach(b => b.addEventListener("click", () => handlers.refreshOneAccount?.(b.getAttribute("data-acc-refresh"))));
  box.querySelectorAll("[data-acc-default]").forEach(b => b.addEventListener("click", () => handlers.setDefaultAccount?.(b.getAttribute("data-acc-default"))));
  box.querySelectorAll("[data-acc-edit]").forEach(b => b.addEventListener("click", () => {
    const target = accs.find(x => x.id === b.getAttribute("data-acc-edit"));
    if (target) handlers.openEditAccountModal?.(target);
  }));
  box.querySelectorAll("[data-acc-del]").forEach(b => b.addEventListener("click", () => handlers.removeAccount?.(b.getAttribute("data-acc-del"), b.getAttribute("data-acc-label"))));
}

export function renderSelectedHardwareSpec() {
  const catalog = (state.overview && state.overview.hardware_catalog) || [];
  const selHw = document.getElementById("selHardware");
  const spec = catalog.find(h => h.id === selHw.value) || catalog[0];
  const chk = document.getElementById("chkHighMem");
  const wrap = document.getElementById("highMemWrap");
  const lbl = document.getElementById("highMemLabel");
  const card = document.getElementById("hwSpecCard");

  if (!spec) {
    card.innerHTML = "";
    return;
  }

  if (spec.supports_high_mem) {
    chk.disabled = false;
    wrap.classList.remove("disabled");
    lbl.textContent = "开启高内存";
  } else {
    chk.checked = false;
    chk.disabled = true;
    wrap.classList.add("disabled");
    lbl.textContent = "固定内存形态";
  }

  const compatPill = spec.cuda_compatible
    ? `<span class="pill pill-ok">CUDA 加速</span>`
    : spec.kind === "TPU"
      ? `<span class="pill pill-warn" title="原生 ComfyUI 依赖 PyTorch CUDA，不会调用 TPU 加速">TPU · 非 CUDA</span>`
      : `<span class="pill">通用 CPU</span>`;

  const perfScore = Math.max(0, Math.min(100, Number(spec.perf_score || 0)));
  const valScore = Math.max(0, Math.min(100, Number(spec.value_score || 0)));

  card.innerHTML = `
    <div class="hw-head-row">
      <div class="hw-head-left">
        <strong class="hw-head-title" title="${esc(spec.display_name)}">${esc(spec.display_name)}</strong>
        <span class="pill pill-accent">${esc(spec.arch_name || spec.architecture)}</span>
        ${compatPill}
      </div>
      <button type="button" class="btn btn-ghost" id="btnCompareAllHw" style="flex:0 0 auto;">全系对比 →</button>
    </div>
    <div class="score-strip">
      <div class="score-box">
        <div class="score-head">
          <span>综合性能评分</span>
          <span><strong class="score-val">${perfScore}</strong> / 100 <span class="pill pill-accent" style="margin-left:4px;">${esc(spec.perf_tier || "")}</span></span>
        </div>
        <div class="score-bar"><div class="score-fill-perf" style="width:${perfScore}%"></div></div>
      </div>
      <div class="score-box">
        <div class="score-head">
          <span>算力性价比</span>
          <span><strong class="score-val">${valScore}</strong> / 100 <span class="pill pill-ok" style="margin-left:4px;">${esc(spec.value_label || "")}</span></span>
        </div>
        <div class="score-bar"><div class="score-fill-val" style="width:${valScore}%"></div></div>
      </div>
    </div>
    <div class="hw-kv-grid">
      <div class="hw-kv" title="${esc(spec.architecture)}"><span>芯片架构与核心</span><strong>${esc(spec.architecture)}</strong></div>
      <div class="hw-kv" title="${esc(spec.peak_compute || "")}"><span>参考峰值算力</span><strong>${esc(spec.peak_compute || "-")}</strong></div>
      <div class="hw-kv" title="${esc(spec.vram)} · ${esc(spec.memory_type)}"><span>显存 / HBM 与带宽</span><strong>${esc(spec.vram)} · ${esc(spec.memory_type)}</strong></div>
      <div class="hw-kv" title="${esc(spec.tier_hint)} · ${esc(spec.precision)}"><span>费率 · 档位 · 精度</span><strong>~${fmtFixed(spec.est_cu_per_hour, 2)} CU/hr · ${esc(spec.tier_hint)} · ${esc(spec.precision)}</strong></div>
    </div>
    <div class="hw-notes" title="${esc(spec.arch_note || "")} ${esc(spec.summary || "")}">
      <b>${esc(spec.arch_name || "架构")}：</b>${esc(spec.arch_note || "")} ${esc(spec.summary || "")}
    </div>
  `;
  const btnCmp = document.getElementById("btnCompareAllHw");
  if (btnCmp) btnCmp.addEventListener("click", () => switchView("hardware"));
}

export function renderHardwareSelectAndTable() {
  if (!state.overview) return;
  const catalog = state.overview.hardware_catalog || [];
  const selHw = document.getElementById("selHardware");
  const curHw = selHw.value || state.overview.default_hardware || "L4";
  const groups = [
    { kind: "GPU", label: "NVIDIA GPU（CUDA 原生加速）" },
    { kind: "TPU", label: "Google Cloud TPU（JAX / XLA）" },
    { kind: "CPU", label: "通用 CPU（打包 / 调试）" },
  ];
  selHw.innerHTML = groups.map(g => {
    const items = catalog.filter(h => h.kind === g.kind).sort((a, b) => (b.perf_score || 0) - (a.perf_score || 0));
    if (!items.length) return "";
    return `<optgroup label="${esc(g.label)}">` +
      items.map(h => {
        const archShort = String(h.arch_name || "").replace(/\s*架构$/, "");
        const archPart = archShort && !String(h.display_name || "").includes(archShort.split(" ")[0]) ? ` · ${archShort}` : "";
        return `<option value="${esc(h.id)}" ${h.id === curHw ? "selected" : ""}>${esc(h.display_name)}${esc(archPart)} · ${esc(h.vram)} · ${Number(h.perf_score || 0)}分</option>`;
      }).join("") +
      `</optgroup>`;
  }).join("");
  renderSelectedHardwareSpec();
  renderHardwareTable();
}

export function renderHardwareTable() {
  const catalog = (state.overview && state.overview.hardware_catalog) || [];
  const sorted = catalog.slice().sort((a, b) => {
    if (state.hwSortMode === "value") return (b.value_score || 0) - (a.value_score || 0) || (b.perf_score || 0) - (a.perf_score || 0);
    if (state.hwSortMode === "rate") return (a.est_cu_per_hour || 0) - (b.est_cu_per_hour || 0);
    return (b.perf_score || 0) - (a.perf_score || 0);
  });
  const selHw = document.getElementById("selHardware");
  document.getElementById("hwTableContainer").innerHTML = sorted.length === 0
    ? `<div class="sub">暂无硬件目录</div>`
    : `<table><thead><tr><th>型号与档位</th><th>性能评分</th><th>性价比</th><th>芯片架构</th><th>显存与峰值算力</th><th>参考费率</th><th>操作</th></tr></thead><tbody>` +
      sorted.map(h => {
        const ps = Math.max(0, Math.min(100, Number(h.perf_score || 0)));
        const vs = Math.max(0, Math.min(100, Number(h.value_score || 0)));
        return `<tr>
          <td>
            <div style="display:flex;align-items:center;gap:6px;flex-wrap:wrap;">
              <strong>${esc(h.display_name)}</strong>
              <span class="pill ${h.cuda_compatible ? "pill-ok" : h.kind === "TPU" ? "pill-warn" : ""}">${esc(h.kind)}</span>
            </div>
            <div class="sub">${esc(h.tier_hint)}</div>
          </td>
          <td>
            <div class="mini-score">
              <div class="mini-score-top"><strong>${ps} 分</strong><span class="pill pill-accent">${esc(h.perf_tier || "")}</span></div>
              <div class="score-bar"><div class="score-fill-perf" style="width:${ps}%"></div></div>
            </div>
          </td>
          <td class="nowrap">
            <strong>${vs} 分</strong>
            <div class="sub">${esc(h.value_label || "")}</div>
          </td>
          <td>
            <strong>${esc(h.arch_name || "")}</strong>
            <div class="sub">${esc(h.architecture)}</div>
          </td>
          <td>
            <strong>${esc(h.vram)}</strong> · ${esc(h.memory_type)}
            <div class="sub">${esc(h.peak_compute || "")}</div>
          </td>
          <td class="nowrap">
            <strong>~${fmtFixed(h.est_cu_per_hour, 2)} CU/hr</strong>
            <div class="sub">${h.supports_high_mem ? "支持高内存" : "固定内存形态"}</div>
          </td>
          <td class="nowrap"><button type="button" class="btn" data-pick-hw="${esc(h.id)}">选用</button></td>
        </tr>`;
      }).join("") + `</tbody></table>`;
  document.querySelectorAll("[data-pick-hw]").forEach(btn => btn.addEventListener("click", () => {
    const picked = btn.getAttribute("data-pick-hw");
    selHw.value = picked;
    renderSelectedHardwareSpec();
    switchView("workbench");
    showToast(`已切换算力为 ${picked}`);
  }));
}

export function renderProfileAndVersions() {
  if (!state.overview) return;
  const selProf = document.getElementById("selProfile");
  const curProf = selProf.value || state.overview.default_profile || "image";
  const profs = state.overview.profiles && state.overview.profiles.length ? state.overview.profiles : ["image"];
  selProf.innerHTML = profs.map(p => `<option value="${esc(p)}" ${p === curProf ? "selected" : ""}>${esc(p)}</option>`).join("");

  const selVer = document.getElementById("selVersion");
  const curVer = selVer.value;
  let verOpts = `<option value="">自动使用 latest</option>`;
  const dc = state.overview.drive_cache;
  if (dc && Array.isArray(dc.profiles)) {
    const matched = dc.profiles.find(p => p.profile === selProf.value) || dc.profiles[0];
    if (matched && Array.isArray(matched.bundles)) {
      for (const b of matched.bundles) {
        const label = b.is_latest ? `${b.name} (latest · ${fmtSize(b.size_bytes)})` : `${b.name} (${fmtSize(b.size_bytes)})`;
        verOpts += `<option value="${esc(b.name)}" ${b.name === curVer ? "selected" : ""}>${esc(label)}</option>`;
      }
    }
  }
  selVer.innerHTML = verOpts;
}

export function renderCredentials() {
  if (!state.overview) return;
  const c = state.overview.credentials || {};
  const badge = document.getElementById("hfStatusBadge");
  const btnClear = document.getElementById("btnClearHFToken");
  if (c.hf_token_source === "plugin_data" && c.hf_token_configured) {
    badge.className = "pill pill-ok";
    badge.textContent = `已存插件数据 · ${c.hf_token_masked || "已配置"}`;
    btnClear.style.display = "";
  } else if (c.hf_token_source === "env_fallback" && c.hf_token_configured) {
    badge.className = "pill pill-warn";
    badge.textContent = `本机环境回退 · ${c.hf_token_masked || "已配置"}（建议保存到插件数据）`;
    btnClear.style.display = "none";
  } else {
    badge.className = "pill";
    badge.textContent = "未配置（推荐填入以加速高速直拉）";
    btnClear.style.display = "none";
  }
}

export function renderPrefs() {
  const enabled = isAutoSyncEnabled();
  const chk = document.getElementById("chkAutoSyncOutputs");
  const wrap = document.getElementById("autoSyncWrap");
  const lbl = document.getElementById("autoSyncLabel");
  if (chk) chk.checked = enabled;
  if (wrap) wrap.classList.toggle("is-on", enabled);
  if (lbl) lbl.textContent = enabled ? "自动拉图同步：开" : "自动拉图同步：关";
  const selIdle = document.getElementById("selIdleMinutes");
  if (selIdle) {
    const m = Number((state.overview && state.overview.prefs && state.overview.prefs.idle_timeout_minutes) || 0);
    selIdle.value = String([0, 15, 30, 60].includes(m) ? m : 0);
  }
}

export function updateLaunchModelSummary() {
  const badge = document.getElementById("launchModelSummary");
  if (!badge || !state.overview) return;
  const bundles = state.overview.model_bundles || [];
  const checkedBundles = new Set(Array.from(document.querySelectorAll('#bundleCheckList input:checked')).map(i => i.value));
  const checkedModels = Array.from(document.querySelectorAll('#modelCheckList input:checked')).map(i => i.value);
  const unique = new Set();
  for (const b of bundles) {
    if (checkedBundles.has(b.id)) {
      for (const fn of (b.models || [])) unique.add(String(fn).toLowerCase());
    }
  }
  for (const fn of checkedModels) unique.add(String(fn).toLowerCase());
  if (unique.size === 0) {
    badge.className = "pill";
    badge.textContent = "未勾选 · 按 Profile 默认";
  } else {
    badge.className = "pill pill-accent";
    badge.textContent = `已选 ${unique.size} 个文件 · 并发拉取`;
  }
}

export function renderModels() {
  if (!state.overview) return;
  const models = state.overview.models || [];
  const bundles = state.overview.model_bundles || [];
  const modelMap = new Map(models.map(m => [String(m.filename || "").toLowerCase(), m]));

  const prevCheckedBundles = new Set(Array.from(document.querySelectorAll('#bundleCheckList input:checked')).map(i => i.value));
  const prevCheckedModels = new Set(Array.from(document.querySelectorAll('#modelCheckList input:checked')).map(i => i.value));
  const useDefaults = !state.launchSelectionsInitialized && prevCheckedBundles.size === 0 && prevCheckedModels.size === 0;
  state.launchSelectionsInitialized = true;

  const bundleBlock = document.getElementById("bundleLaunchBlock");
  const bundleCheckList = document.getElementById("bundleCheckList");
  if (bundles.length > 0) {
    bundleBlock.style.display = "flex";
    bundleCheckList.innerHTML = bundles.map(b => {
      const isChk = prevCheckedBundles.has(b.id);
      const count = (b.models || []).length;
      const tip = (b.description ? b.description + " · " : "") + (b.models || []).join(", ");
      return `<label class="model-chip bundle-chip" title="${esc(tip)}"><input type="checkbox" value="${esc(b.id)}" ${isChk ? "checked" : ""}/><span>${esc(b.name)}</span><span class="pill" style="background:rgba(255,255,255,0.75);color:var(--accent);">${count} 件</span></label>`;
    }).join("");
    bundleCheckList.querySelectorAll("input").forEach(inp => inp.addEventListener("change", updateLaunchModelSummary));
  } else {
    bundleBlock.style.display = "none";
    bundleCheckList.innerHTML = "";
  }

  const modelCheckList = document.getElementById("modelCheckList");
  modelCheckList.innerHTML = models.length === 0
    ? `<span class="sub">暂无模型，点击右上方「管理模型库 →」添加</span>`
    : models.map(m => {
        const isChk = useDefaults ? !!m.default : prevCheckedModels.has(m.filename);
        return `<label class="model-chip"><input type="checkbox" value="${esc(m.filename)}" ${isChk ? "checked" : ""}/><span>${esc(m.filename)}</span><span class="pill">${esc(m.subdir)}</span></label>`;
      }).join("");
  modelCheckList.querySelectorAll("input").forEach(inp => inp.addEventListener("change", updateLaunchModelSummary));
  updateLaunchModelSummary();

  const bundlesBox = document.getElementById("bundlesContainer");
  if (bundles.length === 0) {
    bundlesBox.innerHTML = `<div class="sub">尚未创建组合包。先在上方把各组件权重加入模型库，再点击「+ 新建组合包」打包成一键开机套餐。</div>`;
  } else {
    bundlesBox.innerHTML = `<div class="bundle-grid">` + bundles.map(b => {
      const members = (b.models || []).map(fn => {
        const matched = modelMap.get(String(fn).toLowerCase());
        const subTag = matched ? `<span style="opacity:0.7;margin-left:4px;">${esc(matched.subdir)}</span>` : `<span style="color:var(--warn);margin-left:4px;">已移除</span>`;
        return `<span class="pill">${esc(fn)}${subTag}</span>`;
      }).join("");
      return `<div class="bundle-card">
        <div class="row" style="align-items:flex-start;">
          <div style="min-width:0;">
            <div style="display:flex;align-items:center;gap:6px;flex-wrap:wrap;">
              <strong style="font-size:13.5px;">${esc(b.name)}</strong>
              <span class="pill pill-accent">${(b.models || []).length} 个文件</span>
            </div>
            ${b.description ? `<div class="sub" style="margin-top:2px;">${esc(b.description)}</div>` : ""}
          </div>
          <div class="actions">
            <button type="button" class="btn btn-ghost" data-edit-bundle="${esc(b.id)}">编辑</button>
            <button type="button" class="btn btn-danger-soft" data-del-bundle="${esc(b.id)}" data-del-bundle-name="${esc(b.name)}" style="padding:4px 10px;font-size:11.5px;">删除</button>
          </div>
        </div>
        <div class="bundle-members">${members}</div>
      </div>`;
    }).join("") + `</div>`;
    bundlesBox.querySelectorAll("[data-edit-bundle]").forEach(btn => btn.addEventListener("click", () => {
      const target = bundles.find(x => x.id === btn.getAttribute("data-edit-bundle"));
      if (target) handlers.openBundleModal?.(target);
    }));
    bundlesBox.querySelectorAll("[data-del-bundle]").forEach(btn => btn.addEventListener("click", () => {
      handlers.removeBundle?.(btn.getAttribute("data-del-bundle"), btn.getAttribute("data-del-bundle-name"));
    }));
  }

  const mt = document.getElementById("modelsTable");
  mt.innerHTML = models.length === 0
    ? `<div class="empty-state"><div class="empty-title">私有模型库为空</div><div class="sub">在上方填入 HuggingFace 或直链地址，并自由填写目标子目录（如 diffusion_models / text_encoders / vae / checkpoints）即可添加</div></div>`
    : `<table><thead><tr><th>文件名</th><th>存放子目录</th><th>下载源</th><th>操作</th></tr></thead><tbody>` +
      models.map(m => `<tr>
        <td><strong>${esc(m.filename)}</strong></td>
        <td class="nowrap"><span class="pill">${esc(m.subdir)}</span></td>
        <td style="word-break:break-all; color:var(--muted);">${esc(m.url)}</td>
        <td class="nowrap"><button type="button" class="btn btn-danger-soft" data-del-model="${esc(m.filename)}">移除</button></td>
      </tr>`).join("") + `</tbody></table>`;
  mt.querySelectorAll("[data-del-model]").forEach(btn => btn.addEventListener("click", () => handlers.removeModel?.(btn.getAttribute("data-del-model"))));
}

export function fmtInstanceState(stateName) {
  switch (String(stateName || "").toLowerCase()) {
    case "starting": return "启动准备中";
    case "ready": return "运行中";
    case "stopping": return "停止中";
    case "stopped": return "已停止";
    case "failed":
    case "error": return "启动失败";
    default: return stateName || "未知";
  }
}

export function fmtModelDlStatus(st) {
  switch (String(st || "").toLowerCase()) {
    case "queued": return { text: "排队中", cls: "pill" };
    case "downloading": return { text: "下载中", cls: "pill pill-accent" };
    case "cached": return { text: "已缓存", cls: "pill pill-ok" };
    case "done": return { text: "已就绪", cls: "pill pill-ok" };
    case "failed": return { text: "失败", cls: "pill pill-danger" };
    default: return { text: st || "处理中", cls: "pill" };
  }
}

function renderModelDownloadsHtml(it) {
  const list = it.model_downloads || [];
  if (list.length === 0) return "";
  const doneCnt = list.filter(d => d.status === "done" || d.status === "cached").length;
  const activeCnt = list.filter(d => d.status === "queued" || d.status === "downloading").length;
  const headerNote = activeCnt > 0
    ? `后台异步下载中 · ${doneCnt}/${list.length} 已落位`
    : `模型全部处理完成 · ${doneCnt}/${list.length} 已就绪（在 ComfyUI 按 R 刷新即可选用）`;
  const rows = list.map(d => {
    const badge = fmtModelDlStatus(d.status);
    const pct = Math.max(0, Math.min(100, Number(d.percent || 0)));
    const sizeText = d.total_bytes > 0
      ? `${fmtSize(d.downloaded_bytes)} / ${fmtSize(d.total_bytes)}`
      : (d.downloaded_bytes > 0 ? fmtSize(d.downloaded_bytes) : "");
    const speedText = d.status === "downloading" && d.speed_mbps > 0 ? `${fmtFixed(d.speed_mbps, 1)} MB/s` : "";
    const statParts = [];
    if (d.status === "downloading") statParts.push(`${pct}%`);
    if (sizeText) statParts.push(sizeText);
    if (speedText) statParts.push(speedText);
    const barCls = (d.status === "done" || d.status === "cached") ? "ok" : (d.status === "failed" ? "err" : "");
    const retryBtn = d.status === "failed" && d.url
      ? `<button type="button" class="btn btn-ghost" style="padding:2px 8px;font-size:11px;" data-retry-inst="${esc(it.id)}" data-retry-fn="${esc(d.filename)}" data-retry-sub="${esc(d.subdir)}" data-retry-url="${esc(d.url)}">重试</button>`
      : "";
    const errLine = d.status === "failed" && d.error
      ? `<div class="sub" style="color:var(--danger);font-size:11px;">${esc(d.error)}</div>`
      : "";
    const metaLeft = statParts.length > 0
      ? statParts.join(" · ")
      : (d.status === "queued" ? "等待并发下载队列..." : (d.status === "cached" ? "远端已缓存" : (d.status === "done" ? "已完成并落位" : "")));
    return `<div class="dl-item">
      <div class="dl-item-top">
        <div class="dl-item-name">
          <span class="${badge.cls}">${esc(badge.text)}</span>
          <span class="fn" title="${esc(d.subdir)}/${esc(d.filename)}">${esc(d.filename)}</span>
        </div>
        <span class="pill" style="flex-shrink:0;">${esc(d.subdir)}</span>
      </div>
      <div class="dl-bar"><div class="dl-bar-fill ${barCls}" style="width:${pct}%"></div></div>
      <div class="dl-item-meta">
        <span class="dl-item-stat">${esc(metaLeft)}</span>
        ${retryBtn}
      </div>
      ${errLine}
    </div>`;
  }).join("");
  return `<div class="dl-panel">
    <div class="dl-head">
      <strong>后台模型下载进度</strong>
      <span class="sub">${esc(headerNote)}</span>
    </div>
    <div class="dl-list">${rows}</div>
  </div>`;
}

export function renderInstances() {
  if (!state.overview) return;
  const insts = state.overview.instances || [];
  const outCount = (state.overview.outputs || []).length;
  const instEl = document.getElementById("instContainer");
  if (insts.length === 0) {
    instEl.innerHTML = `
      <div class="empty-state">
        <div class="empty-title">当前没有运行中的 Colab 实例</div>
        <div class="sub" style="max-width:300px;">选好左侧算力档位与模型后点击「启动 ComfyUI 实例」即可开机；未开机时不消耗任何 CU 算力。</div>
        <div class="actions" style="margin-top:4px;">
          <button type="button" class="btn" id="btnEmptyGoGallery">浏览成品画廊 (${outCount})</button>
          <button type="button" class="btn" id="btnEmptyGoHw">查看算力评分</button>
        </div>
      </div>`;
    document.getElementById("btnEmptyGoGallery")?.addEventListener("click", () => switchView("gallery"));
    document.getElementById("btnEmptyGoHw")?.addEventListener("click", () => switchView("hardware"));
    return;
  }

  instEl.innerHTML = insts.map(it => {
    const limit = it.local_idle_limit_seconds || 540;
    const rem = Math.max(0, limit - (it.idle_seconds || 0));
    const pct = Math.min(100, Math.round(((it.idle_seconds || 0) / limit) * 100));
    const isReady = it.state === "ready";
    const isStopping = it.state === "stopping";
    const stateLabel = fmtInstanceState(it.state);
    const openBtn = it.local_url
      ? (isReady
          ? `<button type="button" class="btn btn-primary" data-open="${esc(it.local_url)}">打开 ComfyUI</button>`
          : `<button type="button" class="btn" disabled title="实例正在准备中，就绪后自动开放打开">${isStopping ? "正在退卡..." : "启动准备中..."}</button>`)
      : "";
    const pullBtn = isReady
      ? `<button type="button" class="btn" data-pull-models="${esc(it.id)}">追加下载模型</button>`
      : "";
    return `<div class="inst-card">
      <div class="row">
        <div>
          <div style="display:flex;align-items:center;gap:6px;flex-wrap:wrap;">
            <strong>${esc(it.id)}</strong>
            <span class="pill ${isReady ? "pill-ok" : "pill-warn"}">${esc(stateLabel)}</span>
            ${it.account_label ? `<span class="pill pill-ultra">${esc(it.account_label)}</span>` : ""}
            <span class="pill pill-accent">${esc(it.hardware)}</span>
            ${it.high_mem ? `<span class="pill">高内存</span>` : ""}
            ${(it.region_label || it.region) ? `<span class="pill" title="Google Cloud 机房区域">${esc(it.region_label || it.region)}</span>` : ""}
            <span class="pill">${esc(it.profile)}</span>
          </div>
          <div class="sub" style="margin-top:4px;">${esc(it.local_url)} · 已运行 ${fmtDur(it.uptime_seconds)} · 空闲退卡 ${fmtDur(rem)} · 预计 ${fmtFixed(it.estimated_cost, 2)} CU · 队列 ${it.active_jobs || 0}</div>
        </div>
        <div class="actions">
          ${openBtn}
          ${pullBtn}
          <button type="button" class="btn btn-danger" data-stop="${esc(it.id)}">退卡停机</button>
        </div>
      </div>
      ${renderModelDownloadsHtml(it)}
      <div class="bar"><div class="bar-fill" style="width:${pct}%"></div></div>
    </div>`;
  }).join("");
  instEl.querySelectorAll("[data-open]").forEach(btn => btn.addEventListener("click", () => openExternal(btn.getAttribute("data-open"))));
  instEl.querySelectorAll("[data-pull-models]").forEach(btn => btn.addEventListener("click", () => handlers.openPullModelsModal?.(btn.getAttribute("data-pull-models"))));
  instEl.querySelectorAll("[data-stop]").forEach(btn => btn.addEventListener("click", () => handlers.stopInstance?.(btn.getAttribute("data-stop"))));
  instEl.querySelectorAll("[data-retry-inst]").forEach(btn => btn.addEventListener("click", () => {
    void handlers.submitRuntimeModelPull?.(btn.getAttribute("data-retry-inst"), {
      models: [{
        filename: btn.getAttribute("data-retry-fn"),
        subdir: btn.getAttribute("data-retry-sub"),
        url: btn.getAttribute("data-retry-url"),
      }],
    });
  }));
}

function renderDriveConfig() {
  if (!state.overview) return;
  const cfg = state.overview.drive_config || {};
  const oauthPill = document.getElementById("driveOAuthPill");
  const rescuePill = document.getElementById("driveRescuePill");
  const sshPill = document.getElementById("driveSSHPill");
  const rootPill = document.getElementById("driveRootPill");
  const subEl = document.getElementById("driveConfigSub");
  const clearBtn = document.getElementById("btnClearDriveConfig");

  if (cfg.drive_configured) {
    const srcLabel = cfg.drive_source === "plugin_data" ? "已存插件数据 · 换机便携" : "来自宿主配置";
    oauthPill.textContent = `网盘 OAuth：${srcLabel}`;
    oauthPill.className = "pill pill-ok";
  } else {
    oauthPill.textContent = "网盘 OAuth：未配置";
    oauthPill.className = "pill pill-warn";
  }

  if (cfg.rescue_configured) {
    rescuePill.textContent = cfg.rescue_remote_path ? `加密抢救：已就绪 (${cfg.rescue_remote_path})` : "加密抢救：已就绪";
    rescuePill.className = "pill pill-ok";
  } else {
    rescuePill.textContent = "加密抢救：未配置";
    rescuePill.className = "pill";
  }

  if (cfg.ssh_key_configured) {
    sshPill.textContent = cfg.ssh_key_source === "plugin_data" ? "SSH 密钥：插件便携已就绪" : "SSH 密钥：宿主配置";
    sshPill.className = "pill pill-ok";
  } else {
    sshPill.textContent = "SSH 密钥：首次开机自动生成";
    sshPill.className = "pill";
  }

  rootPill.textContent = `根目录：${cfg.drive_root || state.overview.drive_root || "ComfyUI_Colab"}`;
  rootPill.className = "pill pill-accent";

  const details = [];
  if (cfg.drive_remote_name) details.push(`远端：${cfg.drive_remote_name}`);
  if (cfg.refresh_token_masked) details.push(`Token：${cfg.refresh_token_masked}`);
  if (cfg.ssh_public_key_preview) details.push(`公钥：${cfg.ssh_public_key_preview}`);
  subEl.textContent = details.length > 0
    ? `保存在插件专属数据目录，换机零配置迁移 · ${details.join(" · ")}`
    : "全部网盘凭证、加密抢救密钥与 SSH 隧道密钥均保存在插件专属数据目录，换机随数据迁移、运行期零依赖本机 rclone。";

  const canClear = cfg.drive_source === "plugin_data" || cfg.rescue_source === "plugin_data";
  clearBtn.style.display = canClear ? "" : "none";
}

export function renderDrive() {
  if (!state.overview) return;
  renderDriveConfig();
  const dc = state.overview.drive_cache;
  const cfg = state.overview.drive_config || {};
  const dcEl = document.getElementById("driveContainer");
  if (!dc) {
    if (!cfg.drive_configured) {
      dcEl.innerHTML = `<div class="empty-state">
        <div class="empty-title">尚未绑定 Google Drive 网盘整合包</div>
        <div class="sub" style="max-width:480px;">点击下方按钮可自动只读导入本机已有的 rclone 配置（同步提取 Google Drive OAuth、加密抢救密钥并生成便携 SSH 密钥），之后直接扫描你的整合包目录。</div>
        <div class="actions" style="margin-top:4px;">
          <button type="button" class="btn btn-primary" id="btnEmptyImportDrive">一键导入本机 rclone 配置</button>
          <button type="button" class="btn" id="btnEmptyManualDrive">手动填写 OAuth 凭证</button>
        </div>
      </div>`;
      document.getElementById("btnEmptyImportDrive")?.addEventListener("click", () => void handlers.importRcloneDriveConfig?.({}));
      document.getElementById("btnEmptyManualDrive")?.addEventListener("click", () => handlers.openDriveConfigModal?.());
    } else {
      dcEl.innerHTML = `<div class="empty-state"><div class="empty-title">网盘已就绪，尚未扫描整合包</div><div class="sub">点击右上角「扫描网盘整合包」读取 Google Drive 上的环境快照与私有 LoRA 清单。</div></div>`;
    }
    return;
  }
  let html = `<div class="sub" style="margin-bottom:10px;">目录：${esc(dc.drive_root)} · 最近扫描：${esc(dc.scanned_at)}</div>`;
  for (const p of (dc.profiles || [])) {
    html += `<h3 style="margin:10px 0 4px;font-size:13px;">Profile: ${esc(p.profile)}</h3>`;
    html += `<table><thead><tr><th>环境整合包</th><th>大小</th><th>更新时间</th><th>标记</th></tr></thead><tbody>` +
      (p.bundles || []).map(b => `<tr>
        <td><strong>${esc(b.name)}</strong></td>
        <td class="nowrap">${fmtSize(b.size_bytes)}</td>
        <td style="color:var(--muted);">${esc(b.modified_at || "-")}</td>
        <td class="nowrap">${b.is_latest ? `<span class="pill pill-ok">latest</span>` : `<span class="pill">历史版本</span>`}</td>
      </tr>`).join("") + `</tbody></table>`;
  }
  if ((dc.private_loras || []).length > 0) {
    html += `<h3 style="margin:12px 0 8px;font-size:13px;">私有 LoRA 文件</h3><div class="model-checks">` +
      dc.private_loras.map(l => `<span class="pill">${esc(l.name)} (${fmtSize(l.size_bytes)})</span>`).join("") + `</div>`;
  }
  dcEl.innerHTML = html;
}

export function renderLedger() {
  if (!state.overview) return;
  const recs = state.overview.records || [];
  document.getElementById("ledgerContainer").innerHTML = recs.length === 0
    ? `<div class="empty-state"><div class="empty-title">暂无启动与花费记录</div><div class="sub">每次启动并释放 Colab 实例后，系统会自动对账记录真实消耗的 CU 算力。</div></div>`
    : `<table><thead><tr><th>实例</th><th>账号</th><th>算力</th><th>机房</th><th>状态</th><th>时长</th><th>消耗 CU</th><th>开始时间</th><th>原因</th></tr></thead><tbody>` +
      recs.map(r => {
        const cu = r.actual_cost != null ? `${fmtFixed(r.actual_cost, 2)} (实测)` : `${fmtFixed(r.estimated_cost, 2)} (估算)`;
        const cls = r.status === "running" ? "pill-ok" : r.status === "failed" ? "pill-danger" : "";
        const accText = r.account_label || "系统默认";
        const regionText = r.region_label || r.region || "-";
        return `<tr>
          <td><strong>${esc(r.instance_id)}</strong></td>
          <td class="nowrap"><span class="pill">${esc(accText)}</span></td>
          <td class="nowrap">${esc(r.hardware || "-")}${r.high_mem ? " (高内存)" : ""}</td>
          <td class="nowrap">${regionText !== "-" ? `<span class="pill">${esc(regionText)}</span>` : `<span style="color:var(--muted);">-</span>`}</td>
          <td class="nowrap"><span class="pill ${cls}">${esc(r.status)}</span></td>
          <td class="nowrap">${fmtDur(r.duration_sec)}</td>
          <td class="nowrap"><strong>${cu}</strong></td>
          <td style="color:var(--muted);">${esc(r.started_at || "-")}</td>
          <td style="color:var(--muted);">${esc(r.reason || "-")}</td>
        </tr>`;
      }).join("") + `</tbody></table>`;
}

/* 成品画廊增量渲染 + 黑底自由缩放灯箱联动 */
function filteredOutputs() {
  const outs = (state.overview && state.overview.outputs) || [];
  if (!state.galleryQuery) return outs;
  return outs.filter(o => String(o.filename || "").toLowerCase().includes(state.galleryQuery));
}

export function renderGallery() {
  if (!state.overview) return;
  const allOuts = state.overview.outputs || [];
  const list = filteredOutputs();
  const visible = list.slice(0, state.galleryVisibleCount);
  const syncHint = isAutoSyncEnabled() ? "自动拉图已开启" : "自动拉图已手动关闭";
  document.getElementById("gallerySummaryText").textContent = state.galleryQuery
    ? `筛选出 ${list.length} / ${allOuts.length} 张（已展示 ${visible.length} 张） · ${syncHint}`
    : `共 ${allOuts.length} 张图片（已展示 ${visible.length} 张） · ${syncHint} · 点击任意图片进入黑底预览`;

  const gal = document.getElementById("galleryContainer");
  const pager = document.getElementById("galleryPager");
  if (list.length === 0) {
    const emptySub = isAutoSyncEnabled()
      ? "出图或点击右上角「拉取加密抢救图」后会自动同步到此处。"
      : "当前已手动关闭自动拉图同步；可开启右上角开关自动拉取，或点击「拉取加密抢救图」。";
    gal.setAttribute("data-sig", "");
    gal.innerHTML = `<div class="empty-state" style="grid-column:1/-1;"><div class="empty-title">${allOuts.length === 0 ? "本地成品目录暂无图片" : "没有匹配该关键词的图片"}</div><div class="sub">${emptySub}</div></div>`;
    pager.style.display = "none";
    pager.innerHTML = "";
    return;
  }

  // 对比现有可视节点签名，相同时零重绘，避免已加载图片闪烁
  const nextSig = `${visible.length}/${list.length}:` + visible.map(o => `${o.filename}:${o.size_bytes || 0}`).join("|");
  if (gal.getAttribute("data-sig") !== nextSig) {
    gal.setAttribute("data-sig", nextSig);
    gal.innerHTML = visible.map((o, idx) => {
      const src = outputUrl(o.filename);
      return `<div class="thumb" data-idx="${idx}" data-filename="${esc(o.filename)}">
        <div class="thumb-img-wrap"><img loading="lazy" src="${src}" alt="${esc(o.filename)}" /></div>
        <div class="thumb-meta">
          <span class="thumb-name" title="${esc(o.filename)}">${esc(o.filename)}</span>
          <span class="thumb-size">${fmtSize(o.size_bytes)}</span>
        </div>
      </div>`;
    }).join("");

    gal.querySelectorAll(".thumb").forEach(el => {
      el.addEventListener("click", () => {
        const idx = Number(el.getAttribute("data-idx") || 0);
        openLightbox(filteredOutputs(), idx);
      });
    });
  }

  const remaining = list.length - visible.length;
  if (remaining > 0) {
    pager.style.display = "flex";
    pager.innerHTML = `
      <button type="button" class="btn btn-primary" id="btnGalleryLoadMore">加载更多（剩余 ${remaining} 张）</button>
      <button type="button" class="btn" id="btnGalleryLoadAll">显示全部 ${list.length} 张</button>`;
    document.getElementById("btnGalleryLoadMore")?.addEventListener("click", () => {
      state.galleryVisibleCount += 60;
      renderGallery();
    });
    document.getElementById("btnGalleryLoadAll")?.addEventListener("click", () => {
      state.galleryVisibleCount = list.length;
      renderGallery();
    });
  } else {
    pager.style.display = "none";
    pager.innerHTML = "";
  }
}

/* 全量与定向数据加载 */
export function renderAll() {
  if (!state.overview) return;
  renderTelemetry();
  renderAccounts();
  renderHardwareSelectAndTable();
  renderProfileAndVersions();
  renderCredentials();
  renderPrefs();
  renderModels();
  renderInstances();
  renderDrive();
  renderLedger();
  renderGallery();
  document.getElementById("logBox").textContent = state.logs.length ? state.logs.join("\n") : "暂无近期日志";
}

export async function loadOverview(scope = "all") {
  try {
    state.overview = await apiFetch(apiBase + "/overview");
    if (scope === "instances") {
      renderTelemetry();
      renderAccounts();
      renderInstances();
      renderLedger();
    } else if (scope === "accounts") {
      renderTelemetry();
      renderAccounts();
    } else if (scope === "outputs") {
      renderTelemetry();
      renderGallery();
      renderInstances();
    } else if (scope === "models") {
      renderTelemetry();
      renderModels();
    } else if (scope === "credentials") {
      renderCredentials();
    } else if (scope === "prefs") {
      renderPrefs();
      renderGallery();
    } else if (scope === "usage") {
      renderTelemetry();
      renderAccounts();
    } else if (scope === "drive") {
      renderProfileAndVersions();
      renderDrive();
    } else {
      renderAll();
    }
  } catch (e) {
    showToast("加载插件数据失败：" + e.message, true);
  }
}
