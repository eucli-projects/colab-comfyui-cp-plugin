import {
  apiBase,
  apiFetch,
  esc,
  fmtFixed,
  handlers,
  initCoreNavigation,
  isAutoSyncEnabled,
  openExternal,
  pluginId,
  showToast,
  state,
  switchAssetSubTab,
  token,
} from "./ui-core.js";
import { initLightbox } from "./ui-lightbox.js";
import {
  loadOverview,
  renderGallery,
  renderHardwareTable,
  renderInstances,
  renderPrefs,
  renderProfileAndVersions,
  renderSelectedHardwareSpec,
} from "./ui-render.js";

/* ================= 多账号池 OAuth 授权、只读导入与管理 ================= */
async function generateOAuthUrl() {
  const preview = document.getElementById("oauthUrlPreview");
  const btnOpen = document.getElementById("btnOpenOAuthUrl");
  const btnCopy = document.getElementById("btnCopyOAuthUrl");
  state.oauthState = { flowId: "", authUrl: "" };
  preview.textContent = "正在向本地插件申请官方 Google OAuth 授权链接...";
  btnOpen.disabled = true;
  btnCopy.disabled = true;
  try {
    const res = await apiFetch(apiBase + "/accounts/oauth/start", { method: "POST" });
    state.oauthState = { flowId: res.flow_id || "", authUrl: res.auth_url || "" };
    btnOpen.disabled = !state.oauthState.authUrl;
    btnCopy.disabled = !state.oauthState.authUrl;
    preview.textContent = state.oauthState.authUrl;
    preview.title = state.oauthState.authUrl;
  } catch (e) {
    preview.textContent = "生成失败：" + e.message;
    showToast("生成授权链接失败：" + e.message, true);
  }
}

function openOAuthModal() {
  document.getElementById("inpOAuthCode").value = "";
  document.getElementById("inpOAuthLabel").value = "";
  document.getElementById("selOAuthTier").value = "";
  document.getElementById("oauthModal").classList.add("open");
  void generateOAuthUrl();
}

function closeOAuthModal() {
  document.getElementById("oauthModal").classList.remove("open");
}

async function submitOAuthCode() {
  const code = document.getElementById("inpOAuthCode").value.trim();
  const label = document.getElementById("inpOAuthLabel").value.trim();
  const tier = document.getElementById("selOAuthTier").value;
  if (!state.oauthState.flowId) {
    showToast("授权链接尚未就绪，请先点击「重新生成」", true);
    return;
  }
  if (!code) {
    showToast("请先粘贴浏览器页面返回的 Google 授权码", true);
    return;
  }
  const btn = document.getElementById("btnSubmitOAuth");
  btn.disabled = true;
  showToast("正在换取独立 OAuth 凭证并检测账号余额...");
  try {
    const res = await apiFetch(apiBase + "/accounts/oauth/complete", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ flow_id: state.oauthState.flowId, code, label, tier }),
    });
    closeOAuthModal();
    const acc = res.account || {};
    const bal = acc.last_usage && acc.last_usage.has_balance ? `（余额 ${fmtFixed(acc.last_usage.balance, 2)} CU）` : "";
    showToast(`${res.updated ? "已刷新账号凭证" : "已加入账号池"}：${acc.label || acc.email || "新账号"}${bal}`);
    await loadOverview("accounts");
  } catch (e) {
    showToast("授权失败：" + e.message, true);
  } finally {
    btn.disabled = false;
  }
}

async function importSystemAccount() {
  const btn = document.getElementById("btnImportSystemAccount");
  btn.disabled = true;
  showToast("正在只读复制系统当前 Colab CLI 凭证（不会改动系统登录态）...");
  try {
    const res = await apiFetch(apiBase + "/accounts/import-system", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({}),
    });
    const acc = res.account || {};
    const bal = acc.last_usage && acc.last_usage.has_balance ? `（余额 ${fmtFixed(acc.last_usage.balance, 2)} CU）` : "";
    showToast(`已只读导入账号：${acc.label || acc.email || "系统账号"}${bal}`);
    await loadOverview("accounts");
  } catch (e) {
    showToast("导入系统账号失败：" + e.message, true);
  } finally {
    btn.disabled = false;
  }
}

async function refreshAllAccounts() {
  showToast("正在并发刷新全部 Colab 账号余额...");
  try {
    const res = await apiFetch(apiBase + "/accounts/refresh", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({}),
    });
    const errCount = res.errors ? Object.keys(res.errors).length : 0;
    showToast(errCount > 0 ? `余额刷新完成（有 ${errCount} 个账号刷新异常）` : "全部账号余额已刷新。", errCount > 0);
    await loadOverview("accounts");
  } catch (e) {
    showToast("刷新余额失败：" + e.message, true);
  }
}

async function refreshOneAccount(id) {
  showToast("正在刷新该账号实时余额...");
  try {
    await apiFetch(apiBase + "/accounts/refresh", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ id }),
    });
    showToast("账号余额已更新。");
    await loadOverview("accounts");
  } catch (e) {
    showToast("刷新失败：" + e.message, true);
  }
}

async function setDefaultAccount(id) {
  try {
    await apiFetch(apiBase + "/accounts/update", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ id, set_default: true }),
    });
    showToast("已切换默认计费账号。");
    await loadOverview("accounts");
  } catch (e) {
    showToast("切换失败：" + e.message, true);
  }
}

function openEditAccountModal(acc) {
  document.getElementById("inpEditAccId").value = acc.id || "";
  document.getElementById("inpEditAccLabel").value = acc.label || "";
  document.getElementById("selEditAccTier").value = acc.tier || "auto";
  document.getElementById("chkEditAccDefault").checked = !!acc.is_default;
  document.getElementById("editAccountModal").classList.add("open");
}

function closeEditAccountModal() {
  document.getElementById("editAccountModal").classList.remove("open");
}

async function saveEditAccount() {
  const id = document.getElementById("inpEditAccId").value;
  const label = document.getElementById("inpEditAccLabel").value.trim();
  const tier = document.getElementById("selEditAccTier").value;
  const setDefault = document.getElementById("chkEditAccDefault").checked;
  try {
    await apiFetch(apiBase + "/accounts/update", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ id, label, tier, set_default: setDefault }),
    });
    closeEditAccountModal();
    showToast("账号信息已更新。");
    await loadOverview("accounts");
  } catch (e) {
    showToast("保存失败：" + e.message, true);
  }
}

async function removeAccount(id, label) {
  try {
    await apiFetch(`${apiBase}/accounts?id=${encodeURIComponent(id)}`, { method: "DELETE" });
    showToast(`已从插件账号池移除「${label || id}」（不影响系统 CLI）。`);
    await loadOverview("accounts");
  } catch (e) {
    showToast("移除失败：" + e.message, true);
  }
}

/* ================= 实例启停、组合包、模型库与网盘配置 ================= */
async function startInstance() {
  const btn = document.getElementById("btnStart");
  btn.disabled = true;
  try {
    const selectedBundles = Array.from(document.querySelectorAll('#bundleCheckList input:checked')).map(i => i.value);
    const selected = Array.from(document.querySelectorAll('#modelCheckList input:checked')).map(i => i.value);
    const portRaw = parseInt(document.getElementById("inpPort").value, 10);
    const res = await apiFetch(apiBase + "/instances/start", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        instance_id: document.getElementById("inpInstance").value.trim(),
        account_id: document.getElementById("selAccount").value,
        hardware: document.getElementById("selHardware").value,
        high_mem: document.getElementById("chkHighMem").checked,
        profile: document.getElementById("selProfile").value,
        version: document.getElementById("selVersion").value,
        local_port: Number.isFinite(portRaw) && portRaw > 0 ? portRaw : 0,
        selected_bundles: selectedBundles,
        selected_models: selected,
      }),
    });
    await loadOverview("instances");
    if (res && res.state === "ready") {
      showToast("ComfyUI 实例已在运行中，可直接打开！");
    } else {
      showToast("已提交后台开机：ComfyUI 就绪后将立刻通知进入，勾选的模型随后在后台异步下载并展示进度。");
    }
  } catch (e) {
    showToast("提交启动失败：" + e.message, true);
  } finally {
    btn.disabled = false;
  }
}

async function stopInstance(id) {
  showToast(isAutoSyncEnabled() ? `正在扫尾拉图并释放实例 ${id}...` : `自动拉图已关闭，正在直接释放实例 ${id}...`);
  try {
    await apiFetch(apiBase + "/instances/stop", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ instance_id: id, reason: "plugin_ui_stop" }),
    });
    showToast(`实例 ${id} 已安全退卡释放。`);
    await loadOverview("instances");
  } catch (e) {
    showToast("停止失败：" + e.message, true);
  }
}

function openBundleModal(bundle = null) {
  const models = (state.overview && state.overview.models) || [];
  const selectedSet = new Set((bundle && bundle.models ? bundle.models : []).map(fn => String(fn).toLowerCase()));
  document.getElementById("bundleModalTitle").textContent = bundle ? "编辑模型组合包" : "新建模型组合包";
  document.getElementById("inpBundleId").value = bundle ? (bundle.id || "") : "";
  document.getElementById("inpBundleName").value = bundle ? (bundle.name || "") : "";
  document.getElementById("inpBundleDesc").value = bundle ? (bundle.description || "") : "";
  const listBox = document.getElementById("bundleModalModelList");
  if (models.length === 0) {
    listBox.innerHTML = `<div class="sub">模型库暂无模型，请先在模型库中添加权重文件。</div>`;
  } else {
    listBox.innerHTML = models.map(m => {
      const chk = selectedSet.has(String(m.filename || "").toLowerCase());
      return `<label class="modal-model-item">
        <span style="display:flex;align-items:center;gap:8px;min-width:0;">
          <input type="checkbox" value="${esc(m.filename)}" ${chk ? "checked" : ""} />
          <span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${esc(m.filename)}</span>
        </span>
        <span class="pill">${esc(m.subdir)}</span>
      </label>`;
    }).join("");
  }
  document.getElementById("bundleModal").classList.add("open");
}

function closeBundleModal() {
  document.getElementById("bundleModal").classList.remove("open");
}

async function saveBundle() {
  const id = document.getElementById("inpBundleId").value.trim();
  const name = document.getElementById("inpBundleName").value.trim();
  const description = document.getElementById("inpBundleDesc").value.trim();
  const models = Array.from(document.querySelectorAll('#bundleModalModelList input:checked')).map(i => i.value);
  if (!name) {
    showToast("请填写组合包名称", true);
    return;
  }
  if (models.length === 0) {
    showToast("请至少勾选 1 个模型文件", true);
    return;
  }
  try {
    await apiFetch(apiBase + "/model-bundles", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ id, name, description, models }),
    });
    closeBundleModal();
    showToast(id ? `已更新组合包「${name}」` : `已创建组合包「${name}」`);
    await loadOverview("models");
  } catch (e) {
    showToast("保存组合包失败：" + e.message, true);
  }
}

async function removeBundle(id, name) {
  try {
    await apiFetch(`${apiBase}/model-bundles?id=${encodeURIComponent(id)}`, { method: "DELETE" });
    showToast(`已删除组合包「${name || id}」`);
    await loadOverview("models");
  } catch (e) {
    showToast("删除组合包失败：" + e.message, true);
  }
}

async function removeModel(filename) {
  try {
    await apiFetch(`${apiBase}/models?filename=${encodeURIComponent(filename)}`, { method: "DELETE" });
    showToast(`已移除模型 ${filename}`);
    await loadOverview("models");
  } catch (e) {
    showToast("移除失败：" + e.message, true);
  }
}

async function runRescue() {
  try {
    showToast("正在拉取并解密断网抢救目录...");
    const res = await apiFetch(apiBase + "/rescue", { method: "POST" });
    showToast(res.message || "加密抢救同步完成。");
    await loadOverview("outputs");
  } catch (e) {
    showToast("抢救拉取失败：" + e.message, true);
  }
}

function openDriveConfigModal() {
  const cfg = (state.overview && state.overview.drive_config) || {};
  document.getElementById("inpDriveRoot").value = cfg.drive_root || (state.overview && state.overview.drive_root) || "ComfyUI_Colab";
  document.getElementById("inpRclonePath").value = "";
  document.getElementById("inpRcloneDriveRemote").value = cfg.drive_remote_name && cfg.drive_remote_name !== "manual" ? cfg.drive_remote_name : "";
  document.getElementById("inpRcloneRescueRemote").value = cfg.rescue_remote_name && cfg.rescue_remote_name !== "manual" ? cfg.rescue_remote_name : "";
  document.getElementById("inpDriveClientId").value = "";
  document.getElementById("inpDriveClientSecret").value = "";
  document.getElementById("inpDriveRefreshToken").value = "";
  document.getElementById("inpRescuePath").value = cfg.rescue_remote_path || "";
  document.getElementById("inpRescuePass").value = "";
  document.getElementById("driveConfigModal").classList.add("open");
}

function closeDriveConfigModal() {
  document.getElementById("driveConfigModal").classList.remove("open");
}

async function importRcloneDriveConfig(payload = {}, fromModal = false) {
  const btnMain = document.getElementById("btnImportRcloneDrive");
  const btnModal = document.getElementById("btnModalImportRclone");
  if (btnMain) btnMain.disabled = true;
  if (btnModal) btnModal.disabled = true;
  showToast("正在只读导入本机 rclone 配置并扫描 Google Drive 整合包...");
  try {
    const res = await apiFetch(apiBase + "/drive/import-rclone", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload || {}),
    });
    if (fromModal) closeDriveConfigModal();
    const imp = res.import || {};
    const rescueText = imp.selected_rescue ? ` + 加密抢救 (${imp.selected_rescue})` : "";
    if (res.scan_error) {
      showToast(`已导入 ${imp.selected_drive || "Drive"}${rescueText}，但扫描网盘失败：${res.scan_error}`, true);
    } else if (res.snapshot) {
      const profCount = Array.isArray(res.snapshot.profiles) ? res.snapshot.profiles.length : 0;
      showToast(`导入成功（${imp.selected_drive || "Drive"}${rescueText}），已扫描到 ${profCount} 个整合包分组。`);
    } else {
      showToast(`导入成功（${imp.selected_drive || "Drive"}${rescueText}），便携网盘配置已就绪。`);
    }
    await loadOverview("drive");
  } catch (e) {
    showToast("导入 rclone 配置失败：" + e.message, true);
  } finally {
    if (btnMain) btnMain.disabled = false;
    if (btnModal) btnModal.disabled = false;
  }
}

async function saveManualDriveConfig() {
  const body = {
    drive_root: document.getElementById("inpDriveRoot").value.trim(),
    client_id: document.getElementById("inpDriveClientId").value.trim(),
    client_secret: document.getElementById("inpDriveClientSecret").value.trim(),
    refresh_token: document.getElementById("inpDriveRefreshToken").value.trim(),
    rescue_remote_path: document.getElementById("inpRescuePath").value.trim(),
    rescue_passphrase: document.getElementById("inpRescuePass").value.trim(),
  };
  const btn = document.getElementById("btnSaveDriveConfig");
  btn.disabled = true;
  try {
    await apiFetch(apiBase + "/drive/config", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    });
    closeDriveConfigModal();
    showToast("Google Drive 便携配置已保存。");
    await loadOverview("drive");
  } catch (e) {
    showToast("保存网盘配置失败：" + e.message, true);
  } finally {
    btn.disabled = false;
  }
}

async function clearDriveConfig() {
  try {
    await apiFetch(apiBase + "/drive/config", { method: "DELETE" });
    showToast("已清除插件保存的 Google Drive 与加密抢救凭证。");
    await loadOverview("drive");
  } catch (e) {
    showToast("清除配置失败：" + e.message, true);
  }
}

async function ensurePortableSSHKey() {
  try {
    const res = await apiFetch(apiBase + "/drive/ssh/ensure", { method: "POST" });
    showToast(res.created ? "已生成插件专属便携 Ed25519 SSH 密钥。" : "插件便携 SSH 密钥已存在并校验通过。");
    await loadOverview("drive");
  } catch (e) {
    showToast("生成便携 SSH 密钥失败：" + e.message, true);
  }
}

function openPullModelsModal(instId) {
  const bundles = (state.overview && state.overview.model_bundles) || [];
  const models = (state.overview && state.overview.models) || [];
  const inst = ((state.overview && state.overview.instances) || []).find(i => i.id === instId);
  const doneSet = new Set(
    ((inst && inst.model_downloads) || [])
      .filter(d => d.status === "done" || d.status === "cached" || d.status === "downloading" || d.status === "queued")
      .map(d => `${String(d.subdir || "").toLowerCase()}/${String(d.filename || "").toLowerCase()}`),
  );
  document.getElementById("inpPullInstId").value = instId || "";
  document.getElementById("pullModelsTargetSub").textContent = `目标实例：${instId} · 后台异步下载并实时回传进度，下完后在 ComfyUI 按 R 刷新即可选用`;
  document.getElementById("inpPullAdhocName").value = "";
  document.getElementById("inpPullAdhocUrl").value = "";

  const bBox = document.getElementById("pullModalBundleList");
  bBox.innerHTML = bundles.length === 0
    ? `<div class="sub">暂无模型组合包</div>`
    : bundles.map(b => `<label class="modal-model-item">
        <span style="display:flex;align-items:center;gap:8px;min-width:0;">
          <input type="checkbox" value="${esc(b.id)}" />
          <span style="font-weight:700;">${esc(b.name)}</span>
        </span>
        <span class="pill">${(b.models || []).length} 件</span>
      </label>`).join("");

  const mBox = document.getElementById("pullModalModelList");
  mBox.innerHTML = models.length === 0
    ? `<div class="sub">模型库暂无模型，可使用下方临时直链下载。</div>`
    : models.map(m => {
        const key = `${String(m.subdir || "checkpoints").toLowerCase()}/${String(m.filename || "").toLowerCase()}`;
        const already = doneSet.has(key);
        return `<label class="modal-model-item">
          <span style="display:flex;align-items:center;gap:8px;min-width:0;">
            <input type="checkbox" value="${esc(m.filename)}" ${already ? "disabled" : ""} />
            <span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap;">${esc(m.filename)}</span>
          </span>
          <span class="pill ${already ? "pill-ok" : ""}">${already ? "已在队列/已就绪" : esc(m.subdir)}</span>
        </label>`;
      }).join("");

  document.getElementById("pullModelsModal").classList.add("open");
}

function closePullModelsModal() {
  document.getElementById("pullModelsModal").classList.remove("open");
}

async function submitRuntimeModelPull(instId, payload) {
  try {
    const res = await apiFetch(apiBase + "/instances/models/pull", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ instance_id: instId, ...payload }),
    });
    if (state.overview && Array.isArray(state.overview.instances)) {
      const target = state.overview.instances.find(i => i.id === res.instance_id);
      if (target && Array.isArray(res.model_downloads)) {
        target.model_downloads = res.model_downloads;
        renderInstances();
      }
    }
    const enq = (res.enqueued || []).length;
    const skip = (res.skipped || []).length;
    showToast(enq > 0
      ? `已下发 ${enq} 个模型到后台异步下载${skip > 0 ? `（跳过 ${skip} 个已有项）` : ""}。`
      : "所选模型均已在队列或已落位。");
    return true;
  } catch (e) {
    showToast("追加下载模型失败：" + e.message, true);
    return false;
  }
}

function closeAnyOpenModal() {
  if (document.getElementById("oauthModal").classList.contains("open")) {
    closeOAuthModal();
    return true;
  }
  if (document.getElementById("editAccountModal").classList.contains("open")) {
    closeEditAccountModal();
    return true;
  }
  if (document.getElementById("bundleModal").classList.contains("open")) {
    closeBundleModal();
    return true;
  }
  if (document.getElementById("driveConfigModal").classList.contains("open")) {
    closeDriveConfigModal();
    return true;
  }
  if (document.getElementById("pullModelsModal").classList.contains("open")) {
    closePullModelsModal();
    return true;
  }
  return false;
}

Object.assign(handlers, {
  importSystemAccount,
  openOAuthModal,
  refreshOneAccount,
  setDefaultAccount,
  openEditAccountModal,
  removeAccount,
  openBundleModal,
  removeBundle,
  removeModel,
  openPullModelsModal,
  stopInstance,
  submitRuntimeModelPull,
  importRcloneDriveConfig,
  openDriveConfigModal,
  closeAnyOpenModal,
});

function bindActionListeners() {
  document.getElementById("btnStart").addEventListener("click", startInstance);
  document.getElementById("btnReload").addEventListener("click", () => loadOverview("all"));
  document.getElementById("selProfile").addEventListener("change", renderProfileAndVersions);
  document.getElementById("selHardware").addEventListener("change", renderSelectedHardwareSpec);

  document.getElementById("btnOpenAddAccount").addEventListener("click", openOAuthModal);
  document.getElementById("btnImportSystemAccount").addEventListener("click", importSystemAccount);
  document.getElementById("btnRefreshAllAccounts").addEventListener("click", refreshAllAccounts);
  document.getElementById("btnCloseOAuthModal").addEventListener("click", closeOAuthModal);
  document.getElementById("btnCancelOAuthModal").addEventListener("click", closeOAuthModal);
  document.getElementById("btnRegenOAuthUrl").addEventListener("click", () => void generateOAuthUrl());
  document.getElementById("btnOpenOAuthUrl").addEventListener("click", () => {
    if (state.oauthState.authUrl) openExternal(state.oauthState.authUrl);
  });
  document.getElementById("btnCopyOAuthUrl").addEventListener("click", async () => {
    if (!state.oauthState.authUrl) return;
    try {
      await navigator.clipboard.writeText(state.oauthState.authUrl);
      showToast("已复制 Google 授权链接到剪贴板。");
    } catch {
      showToast("自动复制受限，可直接点击「在浏览器中打开授权页」。");
    }
  });
  document.getElementById("btnSubmitOAuth").addEventListener("click", submitOAuthCode);
  document.getElementById("oauthModal").addEventListener("click", e => {
    if (e.target === document.getElementById("oauthModal")) closeOAuthModal();
  });

  document.getElementById("btnCloseEditModal").addEventListener("click", closeEditAccountModal);
  document.getElementById("btnCancelEditModal").addEventListener("click", closeEditAccountModal);
  document.getElementById("btnSaveEditAccount").addEventListener("click", saveEditAccount);
  document.getElementById("editAccountModal").addEventListener("click", e => {
    if (e.target === document.getElementById("editAccountModal")) closeEditAccountModal();
  });

  document.getElementById("btnRefreshUsage").addEventListener("click", async () => {
    try {
      showToast("正在刷新 Colab 算力余额...");
      await apiFetch(apiBase + "/usage/refresh", { method: "POST" });
      showToast("余额刷新成功。");
      await loadOverview("usage");
    } catch (e) {
      showToast("刷新余额失败：" + e.message, true);
    }
  });

  document.getElementById("btnImportRcloneDrive").addEventListener("click", () => void importRcloneDriveConfig({}));
  document.getElementById("btnOpenDriveConfigModal").addEventListener("click", openDriveConfigModal);
  document.getElementById("btnCloseDriveConfigModal").addEventListener("click", closeDriveConfigModal);
  document.getElementById("btnCancelDriveConfigModal").addEventListener("click", closeDriveConfigModal);
  document.getElementById("btnClearDriveConfig").addEventListener("click", () => void clearDriveConfig());
  document.getElementById("btnSaveDriveConfig").addEventListener("click", () => void saveManualDriveConfig());
  document.getElementById("btnEnsureSSHKey").addEventListener("click", () => void ensurePortableSSHKey());
  document.getElementById("btnModalImportRclone").addEventListener("click", () => {
    void importRcloneDriveConfig({
      rclone_config: document.getElementById("inpRclonePath").value.trim(),
      drive_remote: document.getElementById("inpRcloneDriveRemote").value.trim(),
      rescue_remote: document.getElementById("inpRcloneRescueRemote").value.trim(),
      drive_root: document.getElementById("inpDriveRoot").value.trim(),
    }, true);
  });
  document.getElementById("driveConfigModal").addEventListener("click", e => {
    if (e.target === document.getElementById("driveConfigModal")) closeDriveConfigModal();
  });

  document.getElementById("btnScanDrive").addEventListener("click", async () => {
    try {
      showToast("正在扫描 Google Drive 整合包...");
      await apiFetch(apiBase + "/drive/scan", { method: "POST" });
      showToast("网盘整合包扫描完成。");
      switchAssetSubTab("drive");
      await loadOverview("drive");
    } catch (e) {
      showToast("网盘扫描失败：" + e.message, true);
    }
  });

  document.getElementById("btnRescue").addEventListener("click", runRescue);
  document.getElementById("btnRescueQuick").addEventListener("click", runRescue);

  document.getElementById("btnSaveHFToken").addEventListener("click", async () => {
    const inp = document.getElementById("inpHFToken");
    const val = inp.value.trim();
    if (!val) {
      showToast("请先输入 HuggingFace Access Token", true);
      return;
    }
    try {
      await apiFetch(apiBase + "/credentials", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ hf_token: val }),
      });
      inp.value = "";
      showToast("HuggingFace 令牌已保存到插件专属数据目录。");
      await loadOverview("credentials");
    } catch (e) {
      showToast("保存令牌失败：" + e.message, true);
    }
  });

  document.getElementById("btnClearHFToken").addEventListener("click", async () => {
    try {
      await apiFetch(apiBase + "/credentials", { method: "DELETE" });
      showToast("已清除插件保存的 HuggingFace 令牌。");
      await loadOverview("credentials");
    } catch (e) {
      showToast("清除令牌失败：" + e.message, true);
    }
  });

  document.getElementById("btnAddModel").addEventListener("click", async () => {
    try {
      await apiFetch(apiBase + "/models", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          filename: document.getElementById("mFilename").value.trim(),
          subdir: document.getElementById("mSubdir").value.trim() || "checkpoints",
          url: document.getElementById("mUrl").value.trim(),
          profile: document.getElementById("selProfile").value,
          default: true,
        }),
      });
      document.getElementById("mFilename").value = "";
      document.getElementById("mUrl").value = "";
      showToast("已加入模型库。");
      await loadOverview("models");
    } catch (e) {
      showToast("添加失败：" + e.message, true);
    }
  });

  document.getElementById("btnClosePullModelsModal").addEventListener("click", closePullModelsModal);
  document.getElementById("btnCancelPullModelsModal").addEventListener("click", closePullModelsModal);
  document.getElementById("pullModelsModal").addEventListener("click", e => {
    if (e.target === document.getElementById("pullModelsModal")) closePullModelsModal();
  });
  document.getElementById("btnSubmitPullModels").addEventListener("click", async () => {
    const instId = document.getElementById("inpPullInstId").value.trim();
    const selectedBundles = Array.from(document.querySelectorAll('#pullModalBundleList input:checked')).map(i => i.value);
    const selectedModels = Array.from(document.querySelectorAll('#pullModalModelList input:checked')).map(i => i.value);
    const adhocName = document.getElementById("inpPullAdhocName").value.trim();
    const adhocSubdir = document.getElementById("inpPullAdhocSubdir").value.trim() || "loras";
    const adhocUrl = document.getElementById("inpPullAdhocUrl").value.trim();
    const models = [];
    if (adhocName || adhocUrl) {
      if (!adhocName || !adhocUrl) {
        showToast("临时直链下载需同时填写文件名与 URL", true);
        return;
      }
      models.push({ filename: adhocName, subdir: adhocSubdir, url: adhocUrl });
    }
    if (selectedBundles.length === 0 && selectedModels.length === 0 && models.length === 0) {
      showToast("请至少勾选一个组合包、模型或填写直链", true);
      return;
    }
    const ok = await submitRuntimeModelPull(instId, {
      selected_bundles: selectedBundles,
      selected_models: selectedModels,
      models,
    });
    if (ok) closePullModelsModal();
  });

  document.getElementById("btnOpenBundleModal").addEventListener("click", () => openBundleModal(null));
  document.getElementById("btnCloseBundleModal").addEventListener("click", closeBundleModal);
  document.getElementById("btnCancelBundleModal").addEventListener("click", closeBundleModal);
  document.getElementById("btnSaveBundle").addEventListener("click", saveBundle);
  document.getElementById("bundleModal").addEventListener("click", e => {
    if (e.target === document.getElementById("bundleModal")) closeBundleModal();
  });

  document.getElementById("selIdleMinutes")?.addEventListener("change", async e => {
    const mins = parseInt(e.target.value, 10) || 0;
    try {
      const updated = await apiFetch(apiBase + "/prefs", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ idle_timeout_minutes: mins }),
      });
      if (state.overview) state.overview.prefs = updated;
      renderPrefs();
      await loadOverview("instances");
      showToast(mins > 0 ? `已将闲置自动退卡调整为 ${mins} 分钟（无单次时长硬上限）。` : "已恢复默认 9 分钟闲置自动退卡（无单次时长硬上限）。");
    } catch (err) {
      renderPrefs();
      showToast("更新闲置退卡时间失败：" + err.message, true);
    }
  });

  document.getElementById("chkAutoSyncOutputs").addEventListener("change", async e => {
    const nextVal = !!e.target.checked;
    try {
      const updated = await apiFetch(apiBase + "/prefs", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ auto_sync_outputs: nextVal }),
      });
      if (state.overview) state.overview.prefs = updated;
      renderPrefs();
      renderGallery();
      showToast(nextVal ? "已开启自动拉图同步。" : "已关闭自动拉图同步：运行期与停机前均不自动拉图。");
    } catch (err) {
      e.target.checked = !nextVal;
      renderPrefs();
      showToast("更新拉图开关失败：" + err.message, true);
    }
  });

  document.getElementById("btnClearLedger").addEventListener("click", async () => {
    try {
      await apiFetch(apiBase + "/ledger", { method: "DELETE" });
      showToast("账本已清空。");
      await loadOverview("instances");
    } catch (e) {
      showToast("清空失败：" + e.message, true);
    }
  });

  document.getElementById("btnClearLogs").addEventListener("click", () => {
    state.logs = [];
    document.getElementById("logBox").textContent = "日志显示已清空";
  });

  document.querySelectorAll("#hwSortBar .sort-btn").forEach(btn => {
    btn.addEventListener("click", () => {
      state.hwSortMode = btn.getAttribute("data-sort") || "perf";
      document.querySelectorAll("#hwSortBar .sort-btn").forEach(b => b.classList.toggle("active", b === btn));
      renderHardwareTable();
    });
  });
}

function connectWS() {
  const proto = location.protocol === "https:" ? "wss:" : "ws:";
  const ws = new WebSocket(`${proto}//${location.host}/ws?token=${encodeURIComponent(token)}`);
  ws.onmessage = ev => {
    try {
      const msg = JSON.parse(ev.data);
      if (msg.type === "event" && msg.event === "instances.updated") {
        void loadOverview("instances");
      } else if (msg.type === "event" && msg.event === "plugin.log" && msg.payload) {
        const p = msg.payload;
        if (!p.plugin_id || p.plugin_id === pluginId) {
          state.logs.push(`[${p.time || ""}] ${p.line || ""}`);
          if (state.logs.length > 250) state.logs = state.logs.slice(-250);
          const box = document.getElementById("logBox");
          const nearBottom = box.scrollHeight - box.scrollTop - box.clientHeight < 48;
          box.textContent = state.logs.join("\n");
          if (nearBottom) box.scrollTop = box.scrollHeight;
        }
      } else if (msg.type === "event" && msg.event === "models.progress" && msg.payload) {
        const p = msg.payload;
        if ((!p.plugin_id || p.plugin_id === pluginId) && state.overview && Array.isArray(state.overview.instances)) {
          const target = state.overview.instances.find(i => i.id === p.instance_id);
          if (target && Array.isArray(p.model_downloads)) {
            target.model_downloads = p.model_downloads;
            renderInstances();
          } else {
            void loadOverview("instances");
          }
        }
      } else if (msg.type === "event" && msg.event === "artifact.synced") {
        void loadOverview("outputs");
      } else if (msg.type === "event" && msg.event === "instance.start_failed" && msg.payload) {
        const p = msg.payload;
        if (!p.plugin_id || p.plugin_id === pluginId) {
          showToast("实例启动失败：" + (p.error || "请在账本与日志查看详情"), true);
          void loadOverview("all");
        }
      }
    } catch {}
  };
  ws.onclose = () => {
    setTimeout(connectWS, 2000);
  };
}

initCoreNavigation(renderGallery);
initLightbox();
bindActionListeners();
void loadOverview("all");
connectWS();
