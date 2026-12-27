import { fmtSize, handlers, openExternal, outputUrl } from "./ui-core.js";

/* ================= 纯黑底自由缩放 + 拖拽平移灯箱 ================= */
const lb = {
  open: false,
  items: [],
  index: 0,
  scale: 1,
  fitScale: 1,
  panX: 0,
  panY: 0,
  dragging: false,
  moved: false,
  startX: 0,
  startY: 0,
  originPanX: 0,
  originPanY: 0,
};

let lbEl = null;
let lbStage = null;
let lbImg = null;

function applyLightboxTransform() {
  lbImg.style.transform = `translate3d(${lb.panX}px, ${lb.panY}px, 0) scale(${lb.scale})`;
  document.getElementById("lbZoomLabel").textContent = `${Math.round(lb.scale * 100)}%`;
}

function computeFitScale() {
  const nw = lbImg.naturalWidth || 1;
  const nh = lbImg.naturalHeight || 1;
  const rect = lbStage.getBoundingClientRect();
  const availW = Math.max(160, rect.width - 96);
  const availH = Math.max(160, rect.height - 140);
  // 小尺寸测试图或小图标默认按合适可视尺寸展示，大图按窗口自适应留边展示
  const rawFit = Math.min(availW / nw, availH / nh);
  return Math.max(0.1, Math.min(rawFit, nw < 128 && nh < 128 ? 4 : 1));
}

function fitLightboxImage() {
  lb.fitScale = computeFitScale();
  lb.scale = lb.fitScale;
  lb.panX = 0;
  lb.panY = 0;
  applyLightboxTransform();
}

function zoomLightboxAt(nextScale, anchorOffsetX = 0, anchorOffsetY = 0) {
  const clamped = Math.max(0.1, Math.min(12, nextScale));
  const ratio = clamped / lb.scale;
  lb.panX = anchorOffsetX - (anchorOffsetX - lb.panX) * ratio;
  lb.panY = anchorOffsetY - (anchorOffsetY - lb.panY) * ratio;
  lb.scale = clamped;
  applyLightboxTransform();
}

function showLightboxIndex(idx) {
  if (!lb.items.length) return;
  lb.index = (idx + lb.items.length) % lb.items.length;
  const item = lb.items[lb.index];
  const src = outputUrl(item.filename);
  document.getElementById("lbCounter").textContent = `${lb.index + 1} / ${lb.items.length}`;
  document.getElementById("lbTitle").textContent = item.filename;
  document.getElementById("lbMeta").textContent = fmtSize(item.size_bytes);
  document.getElementById("lbBtnPrev").disabled = lb.items.length <= 1;
  document.getElementById("lbBtnNext").disabled = lb.items.length <= 1;

  lbImg.onload = () => {
    document.getElementById("lbMeta").textContent = `${lbImg.naturalWidth} × ${lbImg.naturalHeight} px · ${fmtSize(item.size_bytes)}`;
    fitLightboxImage();
  };
  lbImg.src = src;
}

export function openLightbox(items, idx) {
  if (!items || !items.length) return;
  lb.items = items;
  lb.open = true;
  lbEl.classList.add("open");
  showLightboxIndex(idx);
}

export function closeLightbox() {
  lb.open = false;
  lb.dragging = false;
  lbStage.classList.remove("dragging");
  lbEl.classList.remove("open");
}

export function initLightbox() {
  lbEl = document.getElementById("lightbox");
  lbStage = document.getElementById("lbStage");
  lbImg = document.getElementById("lbImg");

  // 鼠标滚轮围绕光标焦点自由无级缩放
  lbStage.addEventListener("wheel", e => {
    if (!lb.open) return;
    e.preventDefault();
    const rect = lbStage.getBoundingClientRect();
    const mx = e.clientX - (rect.left + rect.width / 2);
    const my = e.clientY - (rect.top + rect.height / 2);
    const factor = e.deltaY < 0 ? 1.18 : 1 / 1.18;
    zoomLightboxAt(lb.scale * factor, mx, my);
  }, { passive: false });

  // 按住左键自由拖拽平移；单击纯黑空白处（未发生拖拽）关闭灯箱
  lbStage.addEventListener("pointerdown", e => {
    if (!lb.open || e.button !== 0) return;
    lb.dragging = true;
    lb.moved = false;
    lb.startX = e.clientX;
    lb.startY = e.clientY;
    lb.originPanX = lb.panX;
    lb.originPanY = lb.panY;
    lbStage.classList.add("dragging");
    lbStage.setPointerCapture(e.pointerId);
  });

  lbStage.addEventListener("pointermove", e => {
    if (!lb.dragging) return;
    const dx = e.clientX - lb.startX;
    const dy = e.clientY - lb.startY;
    if (Math.hypot(dx, dy) > 4) lb.moved = true;
    lb.panX = lb.originPanX + dx;
    lb.panY = lb.originPanY + dy;
    applyLightboxTransform();
  });

  lbStage.addEventListener("pointerup", e => {
    if (!lb.dragging) return;
    lb.dragging = false;
    lbStage.classList.remove("dragging");
    try { lbStage.releasePointerCapture(e.pointerId); } catch {}
    // 未拖动且点击在画布黑底（非图片内），则快速关闭预览
    if (!lb.moved) {
      const imgRect = lbImg.getBoundingClientRect();
      const insideImg = e.clientX >= imgRect.left && e.clientX <= imgRect.right &&
                        e.clientY >= imgRect.top && e.clientY <= imgRect.bottom;
      if (!insideImg) closeLightbox();
    }
  });

  // 双击在「1:1 原始尺寸」与「适应窗口」之间切换
  lbStage.addEventListener("dblclick", e => {
    if (!lb.open) return;
    const rect = lbStage.getBoundingClientRect();
    const mx = e.clientX - (rect.left + rect.width / 2);
    const my = e.clientY - (rect.top + rect.height / 2);
    if (Math.abs(lb.scale - 1) > 0.05) {
      zoomLightboxAt(1, mx, my);
    } else {
      fitLightboxImage();
    }
  });

  document.getElementById("lbBtnClose").addEventListener("click", closeLightbox);
  document.getElementById("lbBtnPrev").addEventListener("click", () => showLightboxIndex(lb.index - 1));
  document.getElementById("lbBtnNext").addEventListener("click", () => showLightboxIndex(lb.index + 1));
  document.getElementById("lbBtnZoomIn").addEventListener("click", () => zoomLightboxAt(lb.scale * 1.25));
  document.getElementById("lbBtnZoomOut").addEventListener("click", () => zoomLightboxAt(lb.scale / 1.25));
  document.getElementById("lbBtnFit").addEventListener("click", fitLightboxImage);
  document.getElementById("lbZoomLabel").addEventListener("click", fitLightboxImage);
  document.getElementById("lbBtnActual").addEventListener("click", () => {
    lb.scale = 1;
    lb.panX = 0;
    lb.panY = 0;
    applyLightboxTransform();
  });
  document.getElementById("lbBtnExternal").addEventListener("click", () => {
    const item = lb.items[lb.index];
    if (item) openExternal(location.origin + outputUrl(item.filename));
  });
  document.getElementById("lbBtnDownload").addEventListener("click", () => {
    const item = lb.items[lb.index];
    if (!item) return;
    const a = document.createElement("a");
    a.href = outputUrl(item.filename);
    a.download = item.filename;
    document.body.appendChild(a);
    a.click();
    a.remove();
  });

  window.addEventListener("keydown", e => {
    if (e.key === "Escape" && handlers.closeAnyOpenModal?.()) {
      return;
    }
    if (!lb.open) return;
    if (e.key === "Escape") closeLightbox();
    else if (e.key === "ArrowLeft") showLightboxIndex(lb.index - 1);
    else if (e.key === "ArrowRight") showLightboxIndex(lb.index + 1);
    else if (e.key === "+" || e.key === "=") zoomLightboxAt(lb.scale * 1.25);
    else if (e.key === "-") zoomLightboxAt(lb.scale / 1.25);
    else if (e.key === "0") fitLightboxImage();
    else if (e.key === "1") { lb.scale = 1; lb.panX = 0; lb.panY = 0; applyLightboxTransform(); }
  });

  window.addEventListener("resize", () => {
    if (lb.open) fitLightboxImage();
  });
}
