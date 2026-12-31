import * as API from './wailsjs/wailsjs/go/main/App.js';
import * as RT from './wailsjs/wailsjs/runtime/runtime.js';

const $ = (sel) => document.querySelector(sel);
const $$ = (sel) => Array.from(document.querySelectorAll(sel));
const arr = (v) => (Array.isArray(v) ? v : []);
const setText = (sel, text) => { const el = $(sel); if (el) el.textContent = text; };

const S = {
  boot: null, params: null, axis: null, fonts: [], fontMap: {}, fontMix: [],
  templates: [], templateRows: [], templateTables: {}, presets: [], firmwareDefs: [],
  firmwareGroups: [], firmwareValues: {}, charAdjust: {}, activeFont: null,
  activeTemplate: null, activePanel: 'templates', activeTab: 0, pageIdx: 0, zoom: 1.0,
  preview: null, gcode: null, device: null, text: '', tableLines: [], missing: [], _tmSel: null, curAlign: 0, charSizes: {}, charVAligns: {}, distributeRanges: [],
};

const MM_PX = 3.1;

function toast(msg) {
  const el = $('#toast');
  if (!el) return;
  el.textContent = msg;
  el.classList.remove('hidden');
  clearTimeout(toast._t);
  toast._t = setTimeout(() => el.classList.add('hidden'), 2800);
}
function esc(s) {
  return String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
}
function num(v, def = 0) { const n = Number(v); return Number.isFinite(n) ? n : def; }
function fmt(v, digits = 1) { const n = Number(v); return Number.isFinite(n) ? n.toFixed(digits) : '-'; }

/* ───────────────────────── boot ───────────────────────── */

async function boot() {
  try {
    const b = await API.GetBootstrap();
    S.boot = b;
    S.params = b.settings.write_params;
    S.axis = b.settings.axis_config;
    S.fonts = arr(b.fonts);
    S.fontMap = b.font_map || {};
    S.fontMix = arr(b.font_mix);
    S.templates = arr(b.templates);
    S.templateRows = arr(b.template_rows);
    S.templateTables = b.template_tables || {};
    S.presets = arr(b.presets);
    S.firmwareDefs = arr(b.firmware_defs);
    S.firmwareGroups = arr(b.firmware_groups);
    S.firmwareValues = b.firmware_values || {};
    S.charAdjust = b.char_adjustments || {};
    S.text = b.text || '';
    S.device = b.device || { connected: false };
    S.missing = arr(b.missing_chars);
    S.activeFont = S.fonts.find((f) => f.name === (S.fontMix[0] && S.fontMix[0].font_name)) || S.fonts[0] || null;
    S.activeTemplate = S.templates.find((t) => t.name === b.settings.template_name) || S.templates[0] || null;
    S.preview = b.preview;
    S.charSizes = b.char_sizes || {};
    S.charVAligns = b.char_valigns || {};
    S.distributeRanges = arr(b.distribute_ranges);
    syncPaperInput(0, 0);
    syncQuickBar();
    rebuildTableLines();
    bindShell();
    bindDeviceEvents();
    renderPanel(); renderStrip(); renderPreview(); renderTableDock(); renderDeviceBadge();
  } catch (e) { console.error(e); toast('初始化失败: ' + e); }
}

function bindShell() {
  $$('.rail-btn[data-panel]').forEach((b) => b.addEventListener('click', () => {
    $$('.rail-btn[data-panel]').forEach((x) => x.classList.remove('active'));
    b.classList.add('active'); S.activePanel = b.dataset.panel; renderPanel();
  }));
  $$('.pill').forEach((b) => b.addEventListener('click', () => {
    $$('.pill').forEach((x) => x.classList.remove('active'));
    b.classList.add('active'); S.activeTab = Number(b.dataset.tab); renderStrip();
  }));
  $('#btnMenu').addEventListener('click', showAppMenu);
  $('#btnSettings').addEventListener('click', () => openSettingsCenter('font'));
  $('#btnHelp').addEventListener('click', showAbout);
  $('#winMin').addEventListener('click', () => RT.WindowMinimise());
  $('#winMax').addEventListener('click', () => { RT.WindowToggleMaximise(); $('#shell').classList.toggle('maximized'); });
  $('#winClose').addEventListener('click', () => RT.Quit());
  $('#connBadge').addEventListener('click', () => openDeviceDialog());
  bindTextEditor($('#paperInput'));
  $('#zoomIn').addEventListener('click', () => setZoom(S.zoom + 0.2));
  $('#zoomOut').addEventListener('click', () => setZoom(S.zoom - 0.2));
  $('#zoomReset').addEventListener('click', () => setZoom(1.0));
  $('#paperScroll').addEventListener('wheel', (e) => {
    if (!e.ctrlKey) return;
    e.preventDefault();
    setZoom(S.zoom + (e.deltaY < 0 ? 0.1 : -0.1));
  }, { passive: false });
  const applyQuickParams = async () => {
    S.params.font_size = num($('#qFontSize').value, S.params.font_size);
    S.params.line_spacing = num($('#qLineSpacing').value, S.params.line_spacing);
    try { S.preview = await API.SetWriteParams(S.params); renderPreview(); } catch (e) { toast(String(e)); }
  };
  $('#qFontSize').addEventListener('change', applyQuickParams);
  $('#qLineSpacing').addEventListener('change', applyQuickParams);
  $$('#qAlign button').forEach((b) => b.addEventListener('click', () => setAlign(Number(b.dataset.align))));
  $('#qRows').addEventListener('change', applyRowsPerPage);
  $('#qSelSize').addEventListener('change', () => applySelectedSize());
  $('#qSelSizeApply').addEventListener('click', () => applySelectedSize());
  $('#qSelSizeClear').addEventListener('click', () => applySelectedSize(0));
  $$('#qSelAlign button').forEach((b) => b.addEventListener('click', () => applySelectedAlign(b.dataset.va)));
}

function bindDeviceEvents() {
  RT.EventsOn('grbl:status', (status) => {
    if (typeof status === 'string') S.device = { ...(S.device || {}), status };
    else S.device = { ...(S.device || {}), ...(status || {}) };
    renderDeviceBadge();
  });
  RT.EventsOn('grbl:progress', (p) => { setText('#stStatus', `发送中 ${p.sent}/${p.total}`); });
  RT.EventsOn('grbl:position', (p) => {
    if (p && typeof p === 'object') {
      S.device = { ...(S.device || {}), ...p };
      const pos = $('#devPos');
      if (pos) pos.textContent = `X ${fmt(p.x, 2)} · Y ${fmt(p.y, 2)} · Z ${fmt(p.z, 2)}`;
    }
  });
  RT.EventsOn('grbl:error', (msg) => toast('设备错误: ' + msg));
  RT.EventsOn('grbl:finished', (st) => {
    toast('书写完成'); setText('#stStatus', '发送完成');
    S.device = { ...(S.device || {}), ...(st || {}) }; renderDeviceBadge();
  });
  RT.EventsOn('grbl:stopped', (st) => {
    toast('已停止'); setText('#stStatus', '已停止');
    S.device = { ...(S.device || {}), ...(st || {}) }; renderDeviceBadge();
  });
}


/* ───────────────────────── paper-style text editing ───────────────────────── */

let _textBusy = false, _textSeq = 0, _textPending = false, _composing = false;
let _dragSelect = false, _dragAnchor = 0;

// Immediate, latest-wins text flush: no debounce starvation while typing, and
// stale Go responses are discarded if newer keystrokes arrived in flight.
async function flushText() {
  if (_textBusy) { _textPending = true; return; }
  _textBusy = true;
  const seq = ++_textSeq;
  const text = S.text;
  try {
    const pv = await API.SetText(text);
    if (seq === _textSeq) { S.preview = pv; renderPreview(); renderTableDock(); }
  } catch (e) { toast('排版失败: ' + e); }
  finally {
    _textBusy = false;
    if (_textPending || seq !== _textSeq) { _textPending = false; flushText(); }
  }
}

function bindTextEditor(el, isSidePanel = false) {
  if (!el) return;
  if (el === $('#paperInput')) syncPaperInput(); else el.value = S.text || '';
  el.addEventListener('input', () => {
    if (el === $('#paperInput')) {
      const { start, end } = pageTextBounds();
      const full = Array.from(S.text || '');
      S.text = full.slice(0, start).join('') + el.value + full.slice(end).join('');
    } else {
      S.text = el.value;
      if ($('#paperInput')) syncPaperInput();
    }
    if (S.preview?.mode === 'table') { S.tableLines = null; renderTableDock(); }
    if (!_composing) { _textSeq++; flushText(); }
    if (el === $('#paperInput')) updatePaperOverlay();
  });
  if (el === $('#paperInput')) {
    el.addEventListener('focus', updatePaperOverlay);
    el.addEventListener('blur', () => { _dragSelect = false; clearPaperCaretOnly(); });
    el.addEventListener('keyup', updatePaperOverlay);
    el.addEventListener('select', () => { updatePaperOverlay(); syncSelectedSize(); });
    el.addEventListener('mouseup', syncSelectedSize);
    el.addEventListener('keyup', syncSelectedSize);
    el.addEventListener('keydown', (e) => {
      if (e.key === 'Tab') {
        e.preventDefault();
        insertAtSelection(el, '\t');
      }
    });
    el.addEventListener('compositionstart', () => { _composing = true; });
    el.addEventListener('compositionend', () => {
      _composing = false;
      el.dispatchEvent(new Event('input', { bubbles: true }));
    });
  }
}

function insertAtSelection(el, text) {
  const a = el.selectionStart ?? el.value.length, b = el.selectionEnd ?? a;
  el.value = el.value.slice(0, a) + text + el.value.slice(b);
  el.selectionStart = el.selectionEnd = a + text.length;
  el.dispatchEvent(new Event('input', { bubbles: true }));
}

// UTF-16 <-> rune index conversion (Go reports rune indices in PreviewChar.index).
function utf16ToRune(text, u16) {
  let rune = 0, i = 0;
  for (const ch of text) {
    if (i >= u16) break;
    i += ch.length; rune++;
  }
  return rune;
}
function runeToUtf16(text, runeIdx) {
  let u16 = 0, r = 0;
  for (const ch of text) {
    if (r >= runeIdx) break;
    u16 += ch.length; r++;
  }
  return u16;
}

// #paperInput is only one page tall. Feeding it the whole multi-page document
// makes Chromium scroll-into-view the transparent caret on later pages, which
// drags #paperScroll down. Keep just the displayed page in the textarea and map
// its offsets to/from full-document rune offsets.
function pageTextBounds() {
  const starts = arr(S.preview?.row_starts);
  const total = Array.from(S.text || '').length;
  const cur = starts.filter((rs) => rs.page_idx === S.pageIdx);
  const next = starts.find((rs) => rs.page_idx > S.pageIdx);
  // A page with no row starts lies past the end of the text: typing there
  // continues at the document end, and the textarea stays empty (never全文).
  const start = Math.max(0, Math.min(cur.length ? cur[0].offset : total, total));
  const end = Math.max(start, Math.min(next ? next.offset : total, total));
  return { start, end };
}
function pageTextSlice() {
  const { start, end } = pageTextBounds();
  return Array.from(S.text || '').slice(start, end).join('');
}
function taToFullRune(ta, u16) {
  const { start } = pageTextBounds();
  return start + utf16ToRune(ta.value || '', u16);
}
function fullRuneToTa(fullRune) {
  const { start, end } = pageTextBounds();
  const local = Math.max(0, Math.min(fullRune - start, end - start));
  return runeToUtf16(pageTextSlice(), local);
}
function syncPaperInput(fullCaretRune = null, fullEndRune = null) {
  const ta = $('#paperInput');
  if (!ta) return;
  // Keep the textarea's own line stack shorter than its box at any zoom/row
  // count so Chromium never scroll-into-views the transparent caret.
  const rows = Math.max(1, num(S.preview?.rows_per_page, arr(S.preview?.row_defs).length));
  const lh = Math.max(3, Math.min(16, Math.floor((ta.clientHeight || 600) / (rows + 1))));
  ta.style.fontSize = lh + 'px';
  ta.style.lineHeight = lh + 'px';
  const slice = pageTextSlice();
  const valueChanged = ta.value !== slice;
  if (valueChanged) {
    // Only replace the textarea content when the displayed page really changed
    // (page switch / external edit). Never rewrite it while the user is typing
    // or pressing Enter, which would reset the caret and eat newlines.
    ta.value = slice;
  }
  if (fullCaretRune !== null) {
    ta.selectionStart = fullRuneToTa(fullCaretRune);
    ta.selectionEnd = fullEndRune !== null ? fullRuneToTa(fullEndRune) : ta.selectionStart;
  } else if (valueChanged) {
    const { start } = pageTextBounds();
    ta.selectionStart = fullRuneToTa(start);
    ta.selectionEnd = ta.selectionStart;
  } else {
    const len = ta.value.length;
    if (ta.selectionStart > len) ta.selectionStart = len;
    if (ta.selectionEnd > len) ta.selectionEnd = len;
  }
}

function laidOutChars() {
  return arr(S.preview?.chars).filter((c) => c.type === 'char' || c.type === 'space' || c.type === 'tab');
}

// Group page chars by line for accurate row-first hit testing.
function paperClickOffset(e) {
  const svg = $('#paperSvg');
  const chars = laidOutChars();
  const starts = arr(S.preview?.row_starts);
  if (!svg) return null;
  const rect = svg.getBoundingClientRect();
  const scale = MM_PX * S.zoom;
  const mx = (e.clientX - rect.left) / scale;
  const my = (e.clientY - rect.top) / scale;

  const perPage = Math.max(1, num(S.preview?.rows_per_page, arr(S.preview?.row_defs).length));
  const lo = S.pageIdx * perPage, hi = lo + perPage;
  let rs = null, bestDy = 1e18;
  for (const row of starts) {
    if (row.page_idx !== undefined) {
      if (row.page_idx !== S.pageIdx) continue;
    } else if (row.line < lo || row.line >= hi) continue;
    const dy = Math.abs(row.y - my);
    if (dy < bestDy) { bestDy = dy; rs = row; }
  }
  if (!rs) return null;
  const rowChars = chars.filter((c) => c.line === rs.line).sort((a, b) => a.x - b.x);
  if (!rowChars.length) return rs.offset;
  let best = null, bestDx = 1e18;
  for (const c of rowChars) {
    const mid = c.x + (c.width || 5) / 2;
    const dx = Math.abs(mid - mx);
    if (dx < bestDx) { bestDx = dx; best = c; }
  }
  if (!best) return rs.offset;
  return best.index + (mx >= best.x + (best.width || 5) / 2 ? 1 : 0);
}

function setPaperSelection(startRune, endRune) {
  const el = $('#paperInput');
  if (!el) return;
  const a = fullRuneToTa(startRune);
  const b = fullRuneToTa(endRune);
  el.selectionStart = Math.min(a, b);
  el.selectionEnd = Math.max(a, b);
  updatePaperOverlay();
}

const paperInput = $('#paperInput');
if (paperInput) {
  paperInput.addEventListener('pointerdown', async (e) => {
    if (e.button !== 0 && e.button !== 2) return;
    const svg = $('#paperSvg');
    const defs = arr(S.preview?.row_defs);
    if (!svg || !defs.length) return;
    // Right click with an existing selection keeps it (so 复制/剪切 work on it);
    // right click elsewhere moves the insertion point like Word does.
    if (e.button === 2 && paperInput.selectionEnd > paperInput.selectionStart) {
      e.preventDefault(); // Chromium's default right-mousedown collapses the selection
      paperInput.focus();
      return;
    }
    const rect = svg.getBoundingClientRect();
    const my = (e.clientY - rect.top) / (MM_PX * S.zoom);
    const perPage = Math.max(1, num(S.preview?.rows_per_page, defs.length));
    let local = 0, bestDy = 1e18;
    for (let i = 0; i < defs.length; i++) {
      const cy = (defs[i][0] + defs[i][1]) / 2;
      const dy = Math.abs(cy - my);
      if (dy < bestDy) { bestDy = dy; local = i; }
    }
    const targetLine = S.pageIdx * perPage + local;
    const starts = arr(S.preview?.row_starts);
    const maxLine = starts.length ? starts[starts.length - 1].line : -1;
    e.preventDefault();
    paperInput.focus(); // focus immediately; async padding below must not lose it
    // Allow clicking any empty row below the existing text: pad newlines so
    // the caret really lands on that row (Word-like click-anywhere typing).
    if (targetLine > maxLine) {
      S.text += '\n'.repeat(targetLine - maxLine);
      try {
        S.preview = await API.SetText(S.text);
        renderPreview(); renderTableDock();
      } catch (_) {}
    }
    const off = paperClickOffset(e);
    if (off === null) return;
    syncPaperInput(off, off);
    paperInput.focus();
    if (e.button === 0) {
      _dragSelect = true;
      _dragAnchor = off;
    }
    setPaperSelection(off, off);
  });
  paperInput.addEventListener('pointermove', (e) => {
    if (!_dragSelect) return;
    const off = paperClickOffset(e);
    if (off === null) return;
    setPaperSelection(_dragAnchor, off);
  });
  window.addEventListener('pointerup', () => { _dragSelect = false; });
  paperInput.addEventListener('dblclick', () => {
    const el = paperInput, a = el.selectionStart, b = el.selectionEnd;
    if (b > a) return; // drag already selected a range
    const chars = laidOutChars();
    const roff = taToFullRune(el, a);
    const cur = chars.find((c) => c.index === roff) || chars.filter((c) => c.index < roff).pop();
    if (!cur) return;
    const line = chars.filter((c) => c.line === cur.line);
    setPaperSelection(line[0].index, line[line.length - 1].index + 1);
  });
  paperInput.addEventListener('contextmenu', (e) => {
    e.preventDefault();
    showPaperCtxMenu(e.clientX, e.clientY);
  });
  const stage = $('#paperStage');
  if (stage) stage.addEventListener('contextmenu', (e) => {
    if (e.target && e.target.id === 'paperInput') return;
    e.preventDefault();
    showPaperCtxMenu(e.clientX, e.clientY);
  });
}

/* ───────────────────────── paper right-click menu ───────────────────────── */

function paperCtxEl() {
  let menu = document.getElementById('paperCtxMenu');
  if (!menu) {
    menu = document.createElement('div');
    menu.id = 'paperCtxMenu';
    menu.className = 'ctx-menu hidden';
    document.body.appendChild(menu);
  }
  return menu;
}

function hidePaperCtxMenu() {
  const menu = document.getElementById('paperCtxMenu');
  if (menu) menu.classList.add('hidden');
}

async function clipWriteText(text) {
  try {
    if (window.runtime && typeof window.runtime.ClipboardSetText === 'function') {
      await RT.ClipboardSetText(text);
      return true;
    }
  } catch (_) {}
  try {
    if (navigator.clipboard && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText(text);
      return true;
    }
  } catch (_) {}
  return false;
}

async function clipReadText() {
  try {
    if (window.runtime && typeof window.runtime.ClipboardGetText === 'function') {
      const t = await RT.ClipboardGetText();
      if (typeof t === 'string') return t;
    }
  } catch (_) {}
  try {
    if (navigator.clipboard && navigator.clipboard.readText) {
      const t = await navigator.clipboard.readText();
      if (typeof t === 'string') return t;
    }
  } catch (_) {}
  return null;
}

function paperCtxReplaceSelection(text) {
  const el = $('#paperInput');
  if (!el) return;
  el.focus();
  insertAtSelection(el, text);
}

function showPaperCtxMenu(x, y) {
  const el = $('#paperInput');
  const menu = paperCtxEl();
  const hasSel = !!(el && el.selectionEnd > el.selectionStart);
  const items = [
    { id: 'cut', label: '剪切', key: 'Ctrl+X', disabled: !hasSel },
    { id: 'copy', label: '复制', key: 'Ctrl+C', disabled: !hasSel },
    { id: 'paste', label: '粘贴', key: 'Ctrl+V', disabled: false },
    { id: 'delete', label: '删除', key: 'Del', disabled: !hasSel },
    { sep: true },
    { id: 'selectAll', label: '全选', key: 'Ctrl+A', disabled: false },
  ];
  menu.innerHTML = items.map((it) => {
    if (it.sep) return '<div class="ctx-sep"></div>';
    return `<button data-ctx="${it.id}" ${it.disabled ? 'disabled' : ''}><span>${it.label}</span><span class="key">${it.key}</span></button>`;
  }).join('');
  menu.querySelectorAll('button[data-ctx]').forEach((btn) => {
    btn.addEventListener('click', async (ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      const act = btn.dataset.ctx;
      hidePaperCtxMenu();
      const inp = $('#paperInput');
      if (!inp) return;
      inp.focus();
      if (act === 'copy' || act === 'cut') {
        const text = inp.value.slice(inp.selectionStart ?? 0, inp.selectionEnd ?? 0);
        if (!text) return;
        const ok = await clipWriteText(text);
        if (!ok) { toast('复制失败：无法访问剪贴板'); return; }
        if (act === 'cut') paperCtxReplaceSelection('');
      } else if (act === 'paste') {
        const text = await clipReadText();
        if (text === null) { toast('粘贴失败：无法读取剪贴板，请用 Ctrl+V'); return; }
        paperCtxReplaceSelection(String(text).replace(/\r\n?/g, '\n'));
      } else if (act === 'delete') {
        paperCtxReplaceSelection('');
      } else if (act === 'selectAll') {
        inp.select();
        updatePaperOverlay();
        syncSelectedSize();
      }
    });
  });
  menu.classList.remove('hidden');
  const w = menu.offsetWidth || 150, h = menu.offsetHeight || 180;
  const left = Math.max(4, Math.min(x, window.innerWidth - w - 4));
  const top = Math.max(4, Math.min(y, window.innerHeight - h - 4));
  menu.style.left = left + 'px';
  menu.style.top = top + 'px';
  updatePaperOverlay();
}

document.addEventListener('pointerdown', (e) => {
  const menu = document.getElementById('paperCtxMenu');
  if (menu && !menu.classList.contains('hidden') && !menu.contains(e.target)) hidePaperCtxMenu();
}, true);
document.addEventListener('keydown', (e) => { if (e.key === 'Escape') hidePaperCtxMenu(); });
window.addEventListener('blur', hidePaperCtxMenu);
$('#paperScroll')?.addEventListener('scroll', hidePaperCtxMenu, { passive: true });

function clearPaperCaretOnly() {
  const old = $('#paperCaret');
  if (old) old.remove();
}

function clearPaperSelection() {
  const sel = $('#paperSel');
  if (sel) sel.remove();
}

function clearPaperCaret() {
  clearPaperCaretOnly();
  clearPaperSelection();
}

function previewRuneLimit() {
  const t = S.preview?.text;
  return typeof t === 'string' ? Array.from(t).length : Infinity;
}

function caretCoords(roff, chars, fontSize) {
  // RowStarts carries the original-text rune offset of every physical row,
  // including empty rows and soft wraps, so the caret lands on the right line.
  // Clamp to the text the current preview was laid out from: IME composition
  // text and in-flight keystrokes must never push the caret onto later blank rows.
  roff = Math.min(roff, previewRuneLimit());
  // Only row starts of the displayed page may place the caret; global line
  // indices must never drag it onto a different page's row.
  const starts = arr(S.preview?.row_starts).filter(
    (rs) => rs.page_idx === undefined || rs.page_idx === S.pageIdx);
  // The row that owns `roff` is the last row whose start offset <= roff.
  // Previously any position past the last typed glyph (Enter at line end, or a
  // click on an empty row) fell back to the previous character's coordinates,
  // which pinned the caret to the last written row — it looked like Enter and
  // click-anywhere were dead once the document had text.
  let row = null;
  for (const rs of starts) {
    if (rs.offset <= roff) row = rs;
    else break;
  }
  if (row) {
    const rowChars = chars.filter((c) => c.line === row.line);
    if (!rowChars.length || roff <= row.offset) return { x: row.x - 0.6, y: row.y };
    const next = rowChars.find((c) => c.index === roff);
    if (next) return { x: next.x - 0.6, y: next.y };
    const prev = rowChars.filter((c) => c.index < roff).pop();
    if (prev) return { x: prev.x + (prev.width || fontSize) + 0.6, y: prev.y };
    return { x: row.x - 0.6, y: row.y };
  }
  return { x: 25, y: 25 };
}

// Selection highlight is independent of focus: clicking another control or
// changing font size keeps the blue selection visible (like Word's inactive selection).
function updatePaperSelection() {
  clearPaperSelection();
  const el = $('#paperInput'), svg = $('#paperSvg');
  if (!el || !svg || !S.preview) return;
  const a = taToFullRune(el, el.selectionStart ?? 0);
  const b = taToFullRune(el, el.selectionEnd ?? (el.selectionStart ?? 0));
  const lo = Math.min(a, b), hi = Math.max(a, b);
  if (hi <= lo) return;
  const chars = laidOutChars();
  if (!chars.length) return;
  const NS = 'http://www.w3.org/2000/svg';
  const baseSize = num(S.params?.font_size, 10);
  const g = document.createElementNS(NS, 'g');
  g.setAttribute('id', 'paperSel');
  for (const c of chars) {
    if (c.index < lo || c.index >= hi) continue;
    const sz = (S.charSizes && S.charSizes[c.index]) || baseSize;
    const r = document.createElementNS(NS, 'rect');
    const w = c.width || sz;
    r.setAttribute('x', (c.x - 0.4).toFixed(2));
    r.setAttribute('y', (c.y - sz * 0.62).toFixed(2));
    r.setAttribute('width', (w + 0.8).toFixed(2));
    r.setAttribute('height', (sz * 1.24).toFixed(2));
    r.setAttribute('fill', 'rgba(0,153,255,0.22)');
    r.setAttribute('rx', '0.5');
    g.appendChild(r);
  }
  // Insert below the glyph strokes only; never target the origin-axis <path>
  // nested inside its own <g> (insertBefore requires a direct child).
  const glyphPath = svg.querySelector('#paperGlyph');
  if (glyphPath && glyphPath.parentNode === svg) svg.insertBefore(g, glyphPath);
  else svg.appendChild(g);
}

function updatePaperCaret() {
  clearPaperCaretOnly();
  const el = $('#paperInput');
  const svg = $('#paperSvg');
  if (!el || !svg || document.activeElement !== el) return;
  const NS = 'http://www.w3.org/2000/svg';
  const chars = laidOutChars();
  const fontSize = num(S.params?.font_size, 10);
  const hi = Math.min(taToFullRune(el, el.selectionEnd ?? (el.selectionStart ?? 0)), previewRuneLimit());
  const pos = caretCoords(hi, chars, fontSize);
  const h = fontSize * 1.1;
  const line = document.createElementNS(NS, 'line');
  line.setAttribute('id', 'paperCaret');
  line.setAttribute('class', 'paper-caret');
  line.setAttribute('x1', pos.x.toFixed(2)); line.setAttribute('x2', pos.x.toFixed(2));
  line.setAttribute('y1', (pos.y - h / 2).toFixed(2)); line.setAttribute('y2', (pos.y + h / 2).toFixed(2));
  line.setAttribute('stroke', '#0099FF'); line.setAttribute('stroke-width', '0.45');
  svg.appendChild(line);
}

function updatePaperOverlay() {
  // While an IME composition is active or a layout pass is still in flight,
  // the textarea leads the preview by temporary pinyin / new keystrokes.
  // Re-mapping that offset against the stale row_starts would march the caret
  // down into blank rows, so keep the last correct caret/selection until the
  // fresh preview arrives (renderPreview calls updatePaperOverlay again).
  if (_composing) return;
  updatePaperSelection();
  updatePaperCaret();
}

function renderDeviceBadge() {
  const badge = $('#connBadge');
  if (!badge) return;
  const on = !!S.device?.connected;
  badge.classList.toggle('on', on);
  const label = badge.querySelector('span');
  if (label) label.textContent = on ? (S.device.port || '已连接') : '未连接';
}

function setZoom(z) {
  S.zoom = Math.max(0.4, Math.min(2.2, Math.round(z * 10) / 10));
  $('#zoomLabel').textContent = Math.round(S.zoom * 100) + '%';
  renderPreview();
}

/* ───────────────────────── side panel ───────────────────────── */

function renderPanel() {
  const titles = { templates: ['模板库', 'SQLite 模板库'], pages: ['页面与文本', '多页书写'], pen: ['笔迹参数', '速度与预设'] };
  const [title, sub] = titles[S.activePanel];
  $('#panelTitle').textContent = title; $('#panelSub').textContent = sub;
  const body = $('#panelBody');
  if (S.activePanel === 'templates') body.innerHTML = renderTemplatesPanel();
  else if (S.activePanel === 'pages') body.innerHTML = renderPagesPanel();
  else body.innerHTML = renderPenPanel();
  bindPanelEvents();
}

function thumbSVG(t) {
  let items = [];
  if (t.table_data) {
    const td = t.table_data;
    const cols = arr(td.cols), rows = arr(td.rows);
    const totW = cols.reduce((a, b) => a + b, 0) || 1, totH = rows.reduce((a, b) => a + b, 0) || 1;
    let x = 4;
    for (let i = 0; i <= cols.length; i++) {
      items.push(`<line x1="${x.toFixed(1)}" y1="3" x2="${x.toFixed(1)}" y2="37" stroke="#B8C0CC" stroke-width="0.4"/>`);
      if (i < cols.length) x += (cols[i] / totW) * 22;
    }
    let y = 3;
    for (let i = 0; i <= rows.length; i++) {
      items.push(`<line x1="4" y1="${y.toFixed(1)}" x2="26" y2="${y.toFixed(1)}" stroke="#B8C0CC" stroke-width="0.4"/>`);
      if (i < rows.length) y += (rows[i] / totH) * 34;
    }
  } else if (t.template_type === 'custom' && arr(t.custom_lines_data).length) {
    for (const cl of arr(t.custom_lines_data)) {
      if (cl._table_data) continue;
      const x1 = 4 + (num(cl.start_x) / Math.max(1, t.paper_width)) * 22;
      const y1 = 3 + (num(cl.start_y) / Math.max(1, t.paper_height)) * 34;
      const x2 = 4 + (num(cl.end_x) / Math.max(1, t.paper_width)) * 22;
      const y2 = 3 + (num(cl.end_y) / Math.max(1, t.paper_height)) * 34;
      items.push(`<line x1="${x1.toFixed(1)}" y1="${y1.toFixed(1)}" x2="${x2.toFixed(1)}" y2="${y2.toFixed(1)}" stroke="${cl.writable ? '#8FB3E0' : '#B8C0CC'}" stroke-width="0.4"/>`);
    }
  } else {
    for (const l of arr(t.lines).filter((l) => l.line_type !== 'vertical').slice(0, 14)) {
      const y = 3 + ((l.y - (t.margin_top || 0)) / Math.max(1, t.paper_height - (t.margin_top || 0) - (t.margin_bottom || 0))) * 34;
      items.push(`<line x1="4" y1="${Math.max(3, Math.min(37, y)).toFixed(1)}" x2="26" y2="${Math.max(3, Math.min(37, y)).toFixed(1)}" stroke="#B8C0CC" stroke-width="0.5"/>`);
    }
  }
  return `<svg class="tmpl-thumb" viewBox="0 0 30 40">${items.join('')}</svg>`;
}

function renderTemplatesPanel() {
  const items = S.templates.map((t) => {
    const row = S.templateRows.find((r) => r.name === t.name);
    const tag = t.table_data ? '表格' : t.template_type === 'custom' ? '自绘' : row?.is_builtin ? '内置' : '自定义';
    return `<div class="tmpl-item ${S.activeTemplate?.name === t.name ? 'active' : ''}" data-template="${esc(t.name)}">
      ${thumbSVG(t)}
      <div style="min-width:0"><div class="tmpl-name">${esc(t.name)}</div>
      <div class="tmpl-meta">${t.paper_width}×${t.paper_height} mm · ${tag}</div></div>
    </div>`;
  }).join('');
  const fonts = S.fonts.map((f) => `
    <div class="font-item ${(S.fontMix[0] && S.fontMix[0].font_name === f.name) ? 'active' : ''}" data-font="${esc(f.path)}">
      <div class="n">${esc(f.name || f.path)}</div>
      <div class="m">v${f.version} · em=${f.em_size} · ${f.num_chars} 字</div>
    </div>`).join('');
  const miss = S.missing.length;
  return `
    <div class="card"><div class="card-title">纸张模板 <span class="hint">${S.templates.length} 项</span></div>${items || '<div class="hint">无模板</div>'}
      <button class="btn primary" id="btnOpenTmplMgr" style="width:100%;margin-top:8px">模板管理（新建 / 自绘 / 表格）</button>
    </div>
    <div class="card"><div class="card-title">字体库 <span class="hint">.gfont</span></div>${fonts || '<div class="hint">未发现字体，点击下方加载</div>'}
      <div style="display:flex;gap:6px;margin-top:8px"><button class="btn" id="btnPickFont" style="flex:1">＋ 加载字体</button><button class="btn" id="btnFontMix" style="flex:1">字体混用</button></div>
    </div>
    ${miss ? `<div class="card" style="border-color:#FFD9A6;background:#FFFBF3"><div class="card-title" style="color:#B45309">缺字提醒 <span class="hint">${miss} 个</span></div><button class="btn" id="btnMissingQuick" style="width:100%">处理缺失字符</button></div>` : ''}`;
}

function renderPagesPanel() {
  const count = S.preview?.page_count || 1;
  let pages = '';
  for (let i = 0; i < count; i++) pages += `<div class="page-item ${i === S.pageIdx ? 'active' : ''}" data-page="${i}"><span>第 ${i + 1} 页</span><span>${i === S.pageIdx ? '当前' : ''}</span></div>`;
  return `
    <div class="card"><div class="card-title">页面管理 <span class="hint">${count} 页</span></div>
      <div class="page-list">${pages}</div>
      <div class="field" style="margin-top:10px"><label>页面数量</label>
        <div style="display:flex;gap:4px"><button class="btn" id="btnPageMinus">−</button><span style="min-width:20px;text-align:center">${count}</span><button class="btn" id="btnPagePlus">＋</button></div>
      </div>
      <div style="display:flex;gap:6px;margin-top:8px">
        <button class="btn" id="btnDelPage" style="flex:1">删除当前页</button>
        <button class="btn" id="btnClearBlank" style="flex:1">清空空白页</button>
      </div>
    </div>
    <div class="card"><div class="card-title">行对齐</div>
      <div class="seg" id="segAlign"><button data-align="0" class="${S.curAlign === 0 ? 'active' : ''}">左对齐</button><button data-align="1" class="${S.curAlign === 1 ? 'active' : ''}">居中</button><button data-align="2" class="${S.curAlign === 2 ? 'active' : ''}">右对齐</button></div>
    </div>`;
}

function renderPenPanel() {
  const p = S.params, a = S.axis;
  const f = (k) => `<div class="field"><label>${k[1]}</label><input type="number" step="${k[3] || 0.1}" data-param="${k[0]}" value="${k[2]}"></div>`;
  return `
    <div class="card"><div class="card-title">基础参数</div>
      ${f(['speed', '书写速度 mm/min', p.speed, 100])}
      ${f(['pen_down_z', '落笔 Z', p.pen_down_z, 0.1])}
      ${f(['pen_up_z', '抬笔 Z', p.pen_up_z, 0.1])}
      ${f(['z_speed', 'Z 轴速度', p.z_speed, 10])}
      <div class="field"><label>启用 Z 轴速度</label><input type="checkbox" data-param="z_speed_enabled" ${p.z_speed_enabled ? 'checked' : ''}></div>
      ${f(['font_size', '字号 mm', p.font_size, 0.5])}
      ${f(['line_spacing', '行距 mm', p.line_spacing, 0.5])}
      <div class="field"><label>统一字体大小</label><input type="checkbox" data-param="unified_font_size" ${p.unified_font_size ? 'checked' : ''}></div>
    </div>
    <div class="card"><div class="card-title">手写随机感</div>
      ${f(['tilt_angle_min', '倾斜最小 °', p.tilt_angle_min, 0.1])}
      ${f(['tilt_angle_max', '倾斜最大 °', p.tilt_angle_max, 0.1])}
      ${f(['layout.vertical_offset_min', '垂直偏移最小', p.layout.vertical_offset_min, 0.01])}
      ${f(['layout.vertical_offset_max', '垂直偏移最大', p.layout.vertical_offset_max, 0.01])}
      <button class="btn" id="btnBumpSeed" style="width:100%;margin-top:6px">🔄 刷新手写随机效果</button>
    </div>
    <div class="card"><div class="card-title">路径与预设</div>
      <div class="field"><label>路径规划</label><select id="selPathMode">
        ${['bow', 'zigzag', 'smart'].map((m) => `<option value="${m}" ${p.layout.path_mode === m ? 'selected' : ''}>${({ bow: '弓字型', zigzag: '之字型', smart: '智能' })[m]}</option>`).join('')}
      </select></div>
      <div class="field"><label>当前预设</label><select id="selPreset">${S.presets.map((x) => `<option ${S.boot?.settings?.preset_name === x.name ? 'selected' : ''}>${esc(x.name)}</option>`).join('')}</select></div>
      <div style="display:flex;gap:6px"><button class="btn" id="btnApplyPreset" style="flex:1">应用预设</button><button class="btn" id="btnSavePreset" style="flex:1">保存预设</button></div>
      <div style="display:flex;gap:6px;margin-top:6px"><button class="btn" id="btnQuickAxis">坐标轴设置</button><button class="btn" id="btnQuickLayout">排版与变形</button></div>
    </div>`;
}

function bindPanelEvents() {
  const body = $('#panelBody');
  body.querySelectorAll('[data-template]').forEach((el) => el.addEventListener('click', async () => {
    try {
      S.preview = await API.SetTemplate(el.dataset.template);
      S.activeTemplate = S.templates.find((t) => t.name === el.dataset.template);
      S.pageIdx = 0; S.text = S.preview.text || S.text;
      rebuildTableLines(); renderPanel(); renderPreview(); renderTableDock();
    } catch (e) { toast(String(e)); }
  }));
  body.querySelectorAll('[data-font]').forEach((el) => el.addEventListener('click', () => loadFontByPath(el.dataset.font)));
  const pick = $('#btnPickFont'); if (pick) pick.addEventListener('click', pickFont);
  const mixBtn = $('#btnFontMix'); if (mixBtn) mixBtn.addEventListener('click', () => openSettingsCenter('mix'));
  const mgr = $('#btnOpenTmplMgr'); if (mgr) mgr.addEventListener('click', () => openTemplateManager());
  const missBtn = $('#btnMissingQuick'); if (missBtn) missBtn.addEventListener('click', openMissingChars);
  body.querySelectorAll('[data-page]').forEach((el) => el.addEventListener('click', () => switchPage(Number(el.dataset.page))));
  const minus = $('#btnPageMinus'), plus = $('#btnPagePlus');
  if (minus) minus.addEventListener('click', () => changePageCount(-1));
  if (plus) plus.addEventListener('click', () => changePageCount(1));
  const delPage = $('#btnDelPage'); if (delPage) delPage.addEventListener('click', deleteCurrentPage);
  const clearBlank = $('#btnClearBlank'); if (clearBlank) clearBlank.addEventListener('click', clearBlankPages);
  body.querySelectorAll('#segAlign button').forEach((el) => el.addEventListener('click', async () => {
    S.curAlign = Number(el.dataset.align);
    S.preview = await API.SetLineAlignment(currentLineIndex(), S.curAlign);
    renderPreview();
  }));
  body.querySelectorAll('[data-param]').forEach((el) => el.addEventListener('change', async () => {
    const key = el.dataset.param;
    const val = el.type === 'checkbox' ? el.checked : num(el.value);
    if (key.includes('.')) { const [grp, k] = key.split('.'); S.params[grp][k] = val; } else S.params[key] = val;
    S.preview = await API.SetWriteParams(S.params); renderPreview();
  }));
  const bump = $('#btnBumpSeed'); if (bump) bump.addEventListener('click', bumpRefresh);
  const pathSel = $('#selPathMode');
  if (pathSel) pathSel.addEventListener('change', async () => {
    S.params.layout.path_mode = pathSel.value;
    S.preview = await API.SetWriteParams(S.params);
  });
  const applyPreset = $('#btnApplyPreset');
  if (applyPreset) applyPreset.addEventListener('click', async () => {
    try {
      const name = $('#selPreset').value;
      await API.ApplyPreset(name);
      const b = await API.GetBootstrap();
      S.params = b.settings.write_params; S.boot = b; S.activeTemplate = S.templates.find((t) => t.name === b.settings.template_name) || S.activeTemplate;
      S.preview = await API.SetWriteParams(S.params);
      renderPanel(); renderPreview();
      toast('已应用预设: ' + name);
    } catch (e) { toast(String(e)); }
  });
  const savePreset = $('#btnSavePreset');
  if (savePreset) savePreset.addEventListener('click', async () => {
    const name = prompt('预设名称：', '我的预设');
    if (!name || !name.trim()) return;
    try { S.presets = arr(await API.SavePreset(name.trim())); renderPanel(); toast('预设已保存: ' + name.trim()); }
    catch (e) { toast(String(e)); }
  });
  const qa = $('#btnQuickAxis'); if (qa) qa.addEventListener('click', () => openSettingsCenter('axis'));
  const ql = $('#btnQuickLayout'); if (ql) ql.addEventListener('click', () => openSettingsCenter('layout'));
}

function currentLineIndex() {
  const perPage = Math.max(1, num(S.preview?.rows_per_page, arr(S.preview?.row_defs).length));
  const ta = $('#paperInput');
  const perPageTotal = Math.round(perPage * Math.max(1, S.preview?.page_count || 1));
  if (ta && typeof ta.selectionStart === 'number') {
    const offset = Math.min(taToFullRune(ta, ta.selectionStart), previewRuneLimit());
    const starts = arr(S.preview?.row_starts).filter(
      (rs) => rs.page_idx === undefined || rs.page_idx === S.pageIdx);
    let line = S.pageIdx * perPage;
    for (const rs of starts) {
      if (rs.offset <= offset) line = rs.local_line !== undefined ? S.pageIdx * perPage + rs.local_line : rs.line;
      else break;
    }
    return Math.max(0, Math.min(perPageTotal - 1, line));
  }
  return S.pageIdx * perPage;
}

/* ───────────────────────── pages & text ───────────────────────── */

function rebuildTableLines() {
  const td = S.preview?.table_data;
  if (!td) { S.tableLines = []; return; }
  const rowCount = arr(td.rows).length, colCount = arr(td.cols).length;
  const total = rowCount * (S.preview.page_count || 1);
  const raw = (S.text || '').split('\n');
  const lines = [];
  for (let r = 0; r < total; r++) {
    const cells = (raw[r] ?? '').split('\t');
    for (let c = 0; c < colCount; c++) if (cells[c] === undefined) cells[c] = '';
    lines.push(cells.slice(0, Math.max(colCount, 1)));
  }
  S.tableLines = lines;
}
function tableTextFromLines() { return S.tableLines.map((cells) => cells.join('\t')).join('\n'); }
async function applyTableText(text) { S.text = text; S.preview = await API.SetText(text); renderTableDock(); renderPreview(); }

async function switchPage(i) {
  S.pageIdx = Math.max(0, Math.min((S.preview?.page_count || 1) - 1, i));
  await API.SetCurrentPage(S.pageIdx);
  await refreshPreview(); renderPanel(); renderTableDock();
}
async function changePageCount(delta) {
  const cur = S.preview?.page_count || 1;
  const n = Math.max(1, Math.min(30, cur + delta));
  if (n === cur) return;
  S.preview = await API.SetPageCount(n);
  if (S.activeTemplate) S.activeTemplate = { ...S.activeTemplate, page_count: n };
  S.pageIdx = Math.min(S.pageIdx, n - 1);
  await API.SetCurrentPage(S.pageIdx);
  if (S.preview.mode === 'table') { S.tableLines = null; rebuildTableLines(); }
  renderPanel(); renderPreview(); renderTableDock();
}
async function deleteCurrentPage() {
  try {
    S.preview = await API.DeleteCurrentPage(S.pageIdx);
    S.text = S.preview.text || '';
    S.pageIdx = Math.max(0, Math.min(S.pageIdx, (S.preview.page_count || 1) - 1));
    rebuildTableLines(); renderPanel(); renderPreview(); renderTableDock();
    toast('已删除当前页');
  } catch (e) { toast(String(e)); }
}
async function clearBlankPages() {
  try {
    S.preview = await API.ClearBlankPages();
    S.text = S.preview.text || '';
    S.pageIdx = Math.max(0, Math.min(S.pageIdx, (S.preview.page_count || 1) - 1));
    rebuildTableLines(); renderPanel(); renderPreview(); renderTableDock();
    toast('已清空空白页');
  } catch (e) { toast(String(e)); }
}

/* ───────────────────────── command strip ───────────────────────── */

const STRIPS = [
  [
    ['加载字体', '📖', pickFont, 'primary'],
    ['字体设置', '🔤', () => openSettingsCenter('mix'), ''],
    ['字符微调', '✎', () => openSettingsCenter('adjust'), ''],
    ['缺字替换', '⚠', openMissingChars, ''],
    ['模板管理', '▤', () => openTemplateManager(), ''],
    ['预设', '★', () => openSettingsCenter('presets'), ''],
    ['刷新渲染', '🔄', bumpRefresh, ''],
    ['笔迹预览', '🔍', openWritePreview, 'primary'],
    ['导出G-code', '💾', openExportGCodeDialog, ''],
  ],
  [
    ['插入回车', '↵', () => insertText('\r'), ''],
    ['整页回车', '⇥', insertPageBreak, ''],
    ['左对齐', '⬅', () => setAlign(0), ''],
    ['居中', '↔', () => setAlign(1), ''],
    ['右对齐', '➡', () => setAlign(2), ''],
    ['首行缩进', '¶', toggleIndent, ''],
  ],
  [
    ['连接设备', '🔌', openDeviceDialog, 'primary'],
    ['手动控制', '🕹', openManualControl, ''],
    ['固件参数', '⚙', openFirmwareDialog, ''],
    ['断开连接', '⏏', disconnectDevice, 'danger'],
    ['回设备原点', '⌂', homeDevice, ''],
    ['设设备原点', '⌖', setDeviceOrigin, ''],
    ['复位解除', '$X', resetAlarm, ''],
    ['紧急停止', '🛑', emergencyStop, 'danger'],
  ],
  [
    ['书写此页', '✍', startWriting, 'primary'],
    ['续写选中', '✂', () => continueWriting('selected'), ''],
    ['续写选中及后', '➡', () => continueWriting('selected_after'), ''],
    ['续写当前及后', '↪', () => continueWriting('cursor_after'), ''],
    ['继续', '▶', resumeWriting, ''],
    ['停止', '⏹', stopWriting, 'danger'],
    ['不旋转', '0°', () => setRotateMode(0), 'r0'],
    ['整体旋转', '↻', () => setRotateMode(1), 'r1'],
    ['奇数页', '1·3', () => setRotateMode(2), 'r2'],
    ['偶数页', '2·4', () => setRotateMode(3), 'r3'],
    ['收笔归位', '⌂', () => setFinishAction('home'), 'fh'],
    ['原地收笔', '■', () => setFinishAction('stay'), 'fs'],
  ],
];

function renderStrip() {
  const strip = $('#commandStrip');
  const groups = STRIPS[S.activeTab];
  const chunks = [];
  for (let i = 0; i < groups.length; i += 5) chunks.push(groups.slice(i, i + 5));
  strip.innerHTML = chunks.map((chunk, ci) => `
    <div class="strip-group">${chunk.map(([label, ico, fn, cls], idx) => {
      const gi = ci * 5 + idx;
      let extra = '';
      if (cls === `r${S.params.rotate_mode}`) extra = 'checked';
      const finishAct = S.boot?.settings?.finish_action || 'home';
      if (cls === 'fh' && finishAct !== 'stay') extra = 'checked';
      if (cls === 'fs' && finishAct === 'stay') extra = 'checked';
      if (['primary', 'danger'].includes(cls)) extra = cls;
      return `<button class="cmd-btn ${extra}" data-cmd="${S.activeTab}-${gi}"><span class="ico">${ico}</span><span>${label}</span></button>`;
    }).join('')}</div>`).join('');
  groups.forEach((item, gi) => {
    const btn = strip.querySelector(`[data-cmd="${S.activeTab}-${gi}"]`);
    if (btn) btn.addEventListener('click', item[2]);
  });
}

async function pickFont() {
  try { const path = await API.PickFontFile(); if (path) await loadFontByPath(path); }
  catch (e) { toast('加载字体失败: ' + e); }
}
async function loadFontByPath(path) {
  try {
    await API.LoadFont(path);
    const b = await API.GetBootstrap();
    S.fonts = arr(b.fonts); S.fontMap = b.font_map || {}; S.fontMix = arr(b.font_mix);
    S.activeFont = S.fonts.find((x) => x.name === S.fontMix[0]?.font_name) || S.fonts[0] || null;
    S.preview = b.preview || S.preview;
    renderPanel(); renderPreview();
    const existed = S.fonts.some((f) => f.path && path && String(f.path).toLowerCase() === String(path).toLowerCase());
    toast((existed ? '已切换字体: ' : '已加载并复制到 font 目录: ') + (S.activeFont?.name || ''));
  } catch (e) { toast('加载字体失败: ' + e); }
}

async function deleteFont(name) {
  if (!confirm(`确定删除字体「${name}」吗？将从软件目录 font 中移除该文件。`)) return;
  try {
    await API.DeleteFont(name);
    const b = await API.GetBootstrap();
    S.fonts = arr(b.fonts); S.fontMap = b.font_map || {}; S.fontMix = arr(b.font_mix);
    S.activeFont = S.fonts.find((x) => x.name === S.fontMix[0]?.font_name) || S.fonts[0] || null;
    S.preview = b.preview || S.preview;
    renderPanel(); renderPreview();
    toast('已删除字体: ' + name);
  } catch (e) { toast('删除字体失败: ' + e); }
}
async function bumpRefresh() { S.preview = await API.BumpRefreshSeed(); renderPreview(); }
async function insertText(t) {
  S.text += t;
  syncPaperInput();
  S.preview = await API.SetText(S.text);
  S.missing = arr(await API.ScanMissingChars(S.text));
  if (S.preview.mode === 'table') { S.tableLines = null; rebuildTableLines(); }
  renderPreview(); renderTableDock();
}
async function insertPageBreak() {
  try {
    S.preview = await API.InsertFormFeed();
    S.text = S.preview.text || '';
    syncPaperInput();
    if (S.preview.mode === 'table') { S.tableLines = null; rebuildTableLines(); }
    renderPanel(); renderPreview(); renderTableDock(); toast('已插入整页回车');
  } catch (e) { toast(String(e)); }
}
async function setAlign(align) {
  S.curAlign = align;
  S.preview = await API.SetLineAlignment(currentLineIndex(), align);
  renderPreview();
}
async function toggleIndent() {
  S.params.layout.first_line_indent_enabled = !S.params.layout.first_line_indent_enabled;
  S.preview = await API.SetWriteParams(S.params); renderPreview();
  toast('首行缩进: ' + (S.params.layout.first_line_indent_enabled ? '开' : '关'));
}
async function setRotateMode(mode) {
  S.params.rotate_mode = mode;
  S.params.rotate_180 = mode === 1; S.params.rotate_odd_pages = mode === 2; S.params.rotate_even_pages = mode === 3;
  S.preview = await API.SetWriteParams(S.params);
  renderStrip(); renderPreview();
  toast('旋转模式: ' + ['不旋转', '整体旋转180°', '奇数页旋转180°', '偶数页旋转180°'][mode]);
}

/* ───────────────────────── paper rendering ───────────────────────── */

function pageIsRotated(pageIdx) {
  const mode = num(S.params?.rotate_mode, 0);
  if (mode === 1) return true;
  if (mode === 2) return pageIdx % 2 === 0;
  if (mode === 3) return pageIdx % 2 === 1;
  return !!S.params?.rotate_180;
}

// Origin indicators on the paper (mm coordinates in the SVG viewBox):
// blue cross + axis arrows at the true (0,0) corner, and a red/orange circle
// with crosshair marking where the pen head must be placed (G92 writing origin).
function originMarkup(preview) {
  const sameOrigin = !!(S.boot?.settings?.same_origin_for_rotation);
  const rotated = pageIsRotated(S.pageIdx || 0) && !sameOrigin;
  const hLines = arr(preview.template_lines)
    .filter((l) => l.line_type !== 'vertical')
    .slice()
    .sort((a, b) => a.y - b.y);
  let ox = 20, oy = 20;
  if (hLines.length) {
    const line = rotated ? hLines[hLines.length - 1] : hLines[0];
    ox = rotated ? line.x_end : line.x_start;
    oy = line.y;
  }
  const color = rotated ? '#FFA500' : '#DC3232';
  const fill = rotated ? 'rgba(255,165,0,0.24)' : 'rgba(220,50,50,0.24)';
  const tip = rotated ? '旋转页起点，笔尖放置位置' : '起点，笔尖放置位置';
  const label = rotated ? '旋转起点' : '起点';
  const r = 2.0;

  const up = S.axis?.up || 'Y+', right = S.axis?.right || 'X+';
  const down = up[0] + (up[1] === '+' ? '-' : '+');
  const rx = 6, ry = 6, ax = 20, ay = 20;
  const real = `<g opacity="0.75" font-family="sans-serif">
    <line x1="${rx - 3}" y1="${ry}" x2="${rx + ax}" y2="${ry}" stroke="#0064FF" stroke-width="0.45"/>
    <line x1="${rx}" y1="${ry - 3}" x2="${rx}" y2="${ry + ay}" stroke="#0064FF" stroke-width="0.45"/>
    <path d="M${rx + ax} ${ry}L${rx + ax - 2.5} ${ry - 1.4}L${rx + ax - 2.5} ${ry + 1.4}Z" fill="#0064FF"/>
    <path d="M${rx} ${ry + ay}L${rx - 1.4} ${ry + ay - 2.5}L${rx + 1.4} ${ry + ay - 2.5}Z" fill="#0064FF"/>
    <text x="${rx + ax + 1.2}" y="${ry + 1}" fill="#0064FF" font-size="3">${esc(right)}</text>
    <text x="${rx + 1.2}" y="${ry + ay + 3}" fill="#0064FF" font-size="3">${esc(down)}</text>
  </g>`;
  const writing = `<g class="writing-origin"><title>${esc(tip)}</title>
    <circle cx="${ox}" cy="${oy}" r="${r}" fill="${fill}" stroke="${color}" stroke-width="0.55"/>
    <line x1="${ox - 1.4}" y1="${oy}" x2="${ox + 1.4}" y2="${oy}" stroke="${color}" stroke-width="0.45"/>
    <line x1="${ox}" y1="${oy - 1.4}" x2="${ox}" y2="${oy + 1.4}" stroke="${color}" stroke-width="0.45"/>
    <text x="${ox}" y="${oy - 5}" fill="${color}" font-size="2.8" text-anchor="middle" font-family="sans-serif">${label}</text>
  </g>`;
  return real + writing;
}

function paperSVG(preview, opts = {}) {
  const inkSegments = opts.ink || null, overlay = !!opts.overlay;
  const w = preview.paper_width || 210, h = preview.paper_height || 297;
  const scale = overlay ? 2.6 : MM_PX * S.zoom;
  const tl = arr(preview.template_lines).map((l) => {
    const dash = l.line_type === 'dashed' ? ' stroke-dasharray="2,1.5"' : l.line_type === 'dotted' ? ' stroke-dasharray="0.4,0.8"' : '';
    if (l.line_type === 'vertical') return `<line x1="${l.y}" y1="${l.x_start}" x2="${l.y}" y2="${l.x_end}" stroke="#DCE1E8" stroke-width="0.22"${dash}/>`;
    return `<line x1="${l.x_start}" y1="${l.y}" x2="${l.x_end}" y2="${l.y}" stroke="#DCE1E8" stroke-width="0.22"${dash}/>`;
  }).join('');
  const cl = arr(preview.custom_lines).map((l) => {
    if (preview.mode === 'table') return `<line x1="${l.start_x}" y1="${l.start_y}" x2="${l.end_x}" y2="${l.end_y}" stroke="#C9D1DD" stroke-width="0.25"/>`;
    const dash = l.writable ? '' : ' stroke-dasharray="2,1.2"';
    return `<line x1="${l.start_x}" y1="${l.start_y}" x2="${l.end_x}" y2="${l.end_y}" stroke="${l.writable ? '#B4C8E6' : '#A0A0A0'}" stroke-width="${l.writable ? 0.35 : 0.25}${dash}"/>`;
  }).join('');
  const segs = arr(preview.segments);
  const d = segs.map((s) => `M${s.x1.toFixed(2)} ${s.y1.toFixed(2)}L${s.x2.toFixed(2)} ${s.y2.toFixed(2)}`).join('');
  const glyph = d ? `<path id="paperGlyph" d="${d}" fill="none" stroke="#1A1A1A" stroke-width="0.28" stroke-linecap="round" stroke-linejoin="round"/>` : '';
  let ink = '', inkOverlay = '';
  if (inkSegments && arr(inkSegments).length) {
    const id = arr(inkSegments).map((s) => `M${s.x1.toFixed(2)} ${s.y1.toFixed(2)}L${s.x2.toFixed(2)} ${s.y2.toFixed(2)}`).join('');
    ink = `<path d="${id}" fill="none" stroke="#111827" stroke-width="0.34" stroke-linecap="round" stroke-linejoin="round"/>`;
  }
  if (overlay && d) inkOverlay = `<path d="${d}" fill="none" stroke="#EF4444" stroke-width="0.16" stroke-linecap="round" opacity="0.75"/>`;
  const rowBand = opts.showRows ? arr(preview.row_defs).map((r) => `<rect x="${r[2]}" y="${r[0]}" width="${r[3] - r[2]}" height="${r[1] - r[0]}" fill="none" stroke="#93C5FD" stroke-width="0.15" stroke-dasharray="1,1"/>`).join('') : '';
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${(w * scale).toFixed(0)}" height="${(h * scale).toFixed(0)}" viewBox="0 0 ${w} ${h}">
    <rect width="${w}" height="${h}" fill="#FFFFFF"/>
    <rect x="12" y="12" width="${w - 24}" height="${h - 24}" fill="none" stroke="#F3F4F6" stroke-width="0.2"/>
    ${tl}${cl}${rowBand}${originMarkup(preview)}${glyph}${ink}${inkOverlay}
  </svg>`;
}

async function refreshPreview() {
  try {
    S.preview = await API.GeneratePreview(S.pageIdx);
    if (S.preview.mode === 'table' && !S.tableLines.length) rebuildTableLines();
    renderPreview();
  } catch (e) { toast(String(e)); }
}

async function applyRowsPerPage() {
  const n = Math.round(num($('#qRows').value, 20));
  try {
    S.preview = await API.SetRowsPerPage(n);
    if (S.preview.mode === 'table') { S.tableLines = null; rebuildTableLines(); }
    renderPanel(); renderPreview(); renderTableDock();
    toast('已设为每页 ' + n + ' 行');
  } catch (e) { toast(String(e)); }
}

function selectionRuneRange() {
  const el = $('#paperInput');
  if (!el || el.selectionStart === el.selectionEnd) return null;
  return [taToFullRune(el, el.selectionStart), taToFullRune(el, el.selectionEnd)];
}

function syncSelectedSize() {
  const el = $('#qSelSize');
  if (!el || document.activeElement === el) return;
  const r = selectionRuneRange();
  if (!r) return;
  el.value = S.charSizes[r[0]] || S.params.font_size;
}

async function applySelectedSize(sizeOverride = null) {
  const r = selectionRuneRange();
  if (!r) { toast('请先在纸面上框选要设置字号的文字'); return; }
  const size = sizeOverride === 0 ? 0 : (sizeOverride !== null ? sizeOverride : num($('#qSelSize').value, S.params.font_size));
  const entries = [];
  for (let off = r[0]; off < r[1]; off++) entries.push({ offset: off, size });
  try {
    S.preview = await API.SetCharSizes(entries);
    for (const e of entries) {
      if (e.size <= 0) delete S.charSizes[e.offset]; else S.charSizes[e.offset] = e.size;
    }
    renderPreview();
    toast(size <= 0 ? '已清除所选字号' : '已将所选 ' + (r[1] - r[0]) + ' 字设为 ' + size + ' mm');
  } catch (e) { toast(String(e)); }
}

async function applySelectedAlign(mode) {
  const r = selectionRuneRange();
  if (!r) { toast('请先在纸面上框选要设置对齐的文字'); return; }
  try {
    if (mode === 'dist') {
      S.preview = await API.SetDistributeRange(r[0], r[1]);
      S.distributeRanges = (S.distributeRanges || []).filter((x) => x[1] <= r[0] || x[0] >= r[1]);
      S.distributeRanges.push([r[0], r[1]]);
      toast('已分散对齐所选 ' + (r[1] - r[0]) + ' 字');
    } else if (mode === 'clear') {
      const entries = [];
      for (let off = r[0]; off < r[1]; off++) entries.push({ offset: off, v_align: -1 });
      S.preview = await API.SetCharVAlign(entries);
      S.preview = await API.SetDistributeRange(-1, -1);
      for (let off = r[0]; off < r[1]; off++) delete S.charVAligns[off];
      S.distributeRanges = [];
      toast('已清除所选对齐');
    } else {
      const va = Number(mode);
      const entries = [];
      for (let off = r[0]; off < r[1]; off++) entries.push({ offset: off, v_align: va });
      S.preview = await API.SetCharVAlign(entries);
      for (let off = r[0]; off < r[1]; off++) S.charVAligns[off] = va;
      toast('已将所选 ' + (r[1] - r[0]) + ' 字' + (va === 2 ? '靠上' : va === 0 ? '靠下' : '垂直居中'));
    }
    renderPreview();
  } catch (e) { toast(String(e)); }
}

function syncQuickBar() {
  if (!S.params) return;
  const fs = $('#qFontSize'), ls = $('#qLineSpacing');
  if (fs && document.activeElement !== fs && String(fs.value) !== String(S.params.font_size)) fs.value = S.params.font_size;
  if (ls && document.activeElement !== ls && String(ls.value) !== String(S.params.line_spacing)) ls.value = S.params.line_spacing;
  $$('#qAlign button, #segAlign button').forEach((b) => b.classList.toggle('active', Number(b.dataset.align) === S.curAlign));
  const sf = $('#setFontSize'), sl = $('#setLineSpacing');
  if (sf && document.activeElement !== sf && String(sf.value) !== String(S.params.font_size)) sf.value = S.params.font_size;
  if (sl && document.activeElement !== sl && String(sl.value) !== String(S.params.line_spacing)) sl.value = S.params.line_spacing;
  const qr = $('#qRows');
  if (qr && document.activeElement !== qr && S.preview?.rows_per_page) qr.value = S.preview.rows_per_page;
  syncSelectedSize();
}

function renderPreview() {
  if (!S.preview) return;
  syncQuickBar();
  const svg = paperSVG(S.preview);
  const oldSvg = $('#paperSvg');
  if (oldSvg) oldSvg.outerHTML = svg.replace('<svg ', '<svg id="paperSvg" ');
  else $('#paperStage').insertAdjacentHTML('afterbegin', svg.replace('<svg ', '<svg id="paperSvg" '));
  syncPaperInput();
  updatePaperOverlay();
  setText('#pageChip', `第 ${S.pageIdx + 1} / ${S.preview.page_count || 1} 页`);
  const fontName = S.activeFont?.name || S.fontMix?.[0]?.font_name || '—';
  setText('#stFont', '字体: ' + fontName);
  setText('#stChars', '字符: ' + (S.preview.visible_chars || 0));
  setText('#stSegments', '笔画段: ' + arr(S.preview.segments).length);
  setText('#stInk', '墨迹: ' + (S.gcode?.ink_length?.toFixed(1) || '0.0') + ' mm');
}

/* ───────────────────────── table dock ───────────────────────── */

function renderTableDock() {
  const dock = $('#tableDock');
  if (!dock) return;
  const td = S.preview?.table_data;
  if (S.preview?.mode !== 'table' || !td) { dock.classList.add('hidden'); dock.innerHTML = ''; return; }
  dock.classList.remove('hidden');
  if (!S.tableLines || !S.tableLines.length) rebuildTableLines();
  const rows = arr(td.rows), cols = arr(td.cols), merged = arr(td.merged_cells), aligns = td.cell_alignments || {};
  const rowsPerPage = rows.length;
  const totalPages = S.preview.page_count || 1;
  const startRow = S.pageIdx * rowsPerPage, endRow = Math.min(startRow + rowsPerPage, S.tableLines.length);
  const hidden = (r, c) => merged.some((mc) => mc.row <= r && r < mc.row + mc.row_span && mc.col <= c && c < mc.col + mc.col_span && !(mc.row === r && mc.col === c));
  const anchor = (r, c) => merged.find((mc) => mc.row === r && mc.col === c);
  let htmlRows = '';
  for (let r = startRow; r < endRow; r++) {
    const localR = r - startRow;
    let cellsHtml = '';
    for (let c = 0; c < cols.length; c++) {
      if (hidden(localR, c)) continue;
      const mc = anchor(localR, c);
      const rs = mc ? mc.row_span : 1, cs = mc ? mc.col_span : 1;
      const align = aligns[`${localR},${c}`] || 0;
      const cls = align === 1 ? 'align-center' : align === 2 ? 'align-right' : '';
      const val = (S.tableLines[r] && S.tableLines[r][c]) || '';
      cellsHtml += `<td class="${cls}" rowspan="${rs}" colspan="${cs}"><input data-row="${r}" data-col="${c}" value="${esc(val)}"></td>`;
    }
    htmlRows += `<tr><th style="width:26px">${localR + 1}</th>${cellsHtml}</tr>`;
  }
  dock.innerHTML = `
    <div class="dock-head"><span>表格内容 · 第 ${S.pageIdx + 1}/${totalPages} 页（表格行 ${startRow + 1}-${endRow}）· 单元格内按 Tab 切换</span><span class="chip">模板: ${esc(S.activeTemplate?.name || '')}</span></div>
    <table><thead><tr><th></th>${cols.map((_, i) => `<th>${String.fromCharCode(65 + (i % 26))}</th>`).join('')}</tr></thead><tbody>${htmlRows}</tbody></table>`;
  const inputs = Array.from(dock.querySelectorAll('input'));
  inputs.forEach((inp) => {
    inp.addEventListener('keydown', (e) => {
      if (e.key === 'Tab') {
        e.preventDefault();
        const idx = inputs.indexOf(inp), next = inputs[idx + (e.shiftKey ? -1 : 1)];
        if (next) { next.focus(); next.select(); }
      }
    });
    inp.addEventListener('change', () => {
      const r = Number(inp.dataset.row), c = Number(inp.dataset.col);
      if (!S.tableLines[r]) S.tableLines[r] = [];
      S.tableLines[r][c] = inp.value;
      applyTableText(tableTextFromLines());
    });
  });
}

/* ───────────────────────── writing / device actions ───────────────────────── */

function disconnectDevice() { API.DisconnectDevice().then(() => { S.device.connected = false; renderDeviceBadge(); toast('已断开'); }); }
async function homeDevice() { try { S.device = await API.Home(); toast('已回设备原点'); } catch (e) { toast(String(e)); } }
async function setDeviceOrigin() { try { S.device = await API.SetDeviceOrigin(); toast('设备原点已设置 (G92)'); } catch (e) { toast(String(e)); } }
async function resetAlarm() { try { S.device = await API.ResetAlarm(); toast('已发送复位解除 ($X)'); } catch (e) { toast(String(e)); } }
async function emergencyStop() { try { S.device = await API.EmergencyStop(); toast('紧急停止'); } catch (e) { toast(String(e)); } }

async function setWritingOrigin() {
  try { await API.SetCurrentPage(S.pageIdx); const r = await API.SetWritingOrigin(); toast(`书写原点已设置: G92 X${fmt(r.x, 2)} Y${fmt(r.y, 2)}`); }
  catch (e) { toast(String(e)); }
}
async function gotoWritingOrigin() {
  try { await API.SetCurrentPage(S.pageIdx); const r = await API.GotoWritingOrigin(); toast(`回书写原点: (${fmt(r.x, 2)}, ${fmt(r.y, 2)})`); }
  catch (e) { toast(String(e)); }
}
async function startWriting() {
  try { await API.SetCurrentPage(S.pageIdx); await API.StartWriting(S.pageIdx); toast('开始书写'); }
  catch (e) { toast(String(e)); }
}
async function stopWriting() { try { await API.StopWriting(); toast('已停止'); } catch (e) { toast(String(e)); } }
async function resumeWriting() {
  try {
    await API.ResumeWriting();
    S.device = { ...(S.device || {}), paused: false, sending: true };
    toast('继续书写');
  } catch (e) { toast(String(e)); }
}
async function setFinishAction(act) {
  try {
    await API.SetAppSetting('finish_action', act);
    if (S.boot?.settings) S.boot.settings.finish_action = act;
    renderStrip();
    toast(act === 'stay' ? '收笔方式：原地收笔' : '收笔方式：收笔归位');
  } catch (e) { toast(String(e)); }
}

function countNonNewline(str) { return str.replace(/[\r\n]/g, '').length; }
async function continueWriting(mode) {
  const ta = $('#paperInput');
  const selStart = ta && typeof ta.selectionStart === 'number' ? ta.selectionStart : (S.text || '').length;
  const selEnd = ta && typeof ta.selectionEnd === 'number' ? ta.selectionEnd : (S.text || '').length;
  if (mode === 'selected' && selStart === selEnd) { toast('请先在文本框中选中要续写的文字'); return; }
  try {
    await API.StartWritingSelection(S.pageIdx, mode, selStart, selEnd);
    toast('开始续写');
  } catch (e) { toast(String(e)); }
}

/* ───────────────────────── modal utilities ───────────────────────── */

function closeModal() { $('#modalRoot').classList.add('hidden'); $('#modalRoot').innerHTML = ''; }
function modal(html, cls = '') {
  const root = $('#modalRoot');
  root.innerHTML = `<div class="modal ${cls}">${html}</div>`;
  root.classList.remove('hidden');
  root.querySelectorAll('[data-close-modal]').forEach((b) => b.addEventListener('click', closeModal));
  root.onclick = (e) => { if (e.target === root) closeModal(); };
  return root;
}

/* ───────────────────────── app menu / about ───────────────────────── */

function showAbout() {
  modal(`<div class="modal-head"><h3>关于 写字机器人 · Go 版</h3><button class="modal-close" data-close-modal>×</button></div>
    <div class="modal-body" style="padding:20px;display:block;line-height:1.8">
      <p><b>写字机器人 Go/Wails 完整复刻版</b></p>
      <p>整链路：.gfont 解析 → 行式/表格排版 → 机器坐标映射 → GRBL G-code → 串口书写；含模板管理、自由绘制、表格模板、字体混用、字符微调、缺字替换、预设、固件参数、手动控制、续写与多格式导入导出。</p>
      <p style="color:var(--text-muted)">配置: ${esc(S.boot?.data_dirs?.settings || '')}<br>数据库: ${esc(S.boot?.data_dirs?.database || '')}</p>
    </div>
    <div class="modal-foot"><button class="btn primary" data-close-modal>知道了</button></div>`, 'small');
}

function showAppMenu() {
  modal(`<div class="modal-head"><h3>应用菜单</h3><button class="modal-close" data-close-modal>×</button></div>
    <div class="modal-body" style="padding:14px;display:block">
      <div class="card-title" style="padding:4px 4px">文件</div>
      <button class="btn" style="width:100%;margin:4px 0;text-align:left" id="mNew">🗋 新建文档</button>
      <button class="btn" style="width:100%;margin:4px 0;text-align:left" id="mOpen">📂 打开文档…</button>
      <button class="btn" style="width:100%;margin:4px 0;text-align:left" id="mSave">💾 保存</button>
      <button class="btn" style="width:100%;margin:4px 0;text-align:left" id="mSaveAs">💾 另存为…</button>
      <button class="btn" style="width:100%;margin:4px 0;text-align:left" id="mExportDoc">📄 导出文档 (.wrd)</button>
      <button class="btn" style="width:100%;margin:4px 0;text-align:left" id="mExportGcode">📤 导出 G-code…</button>
      <button class="btn" style="width:100%;margin:4px 0;text-align:left" id="mExportTraj">📈 导出轨迹坐标 JSON</button>
      <button class="btn" style="width:100%;margin:4px 0;text-align:left" id="mExportLog">📝 导出日志</button>
      <button class="btn" style="width:100%;margin:4px 0;text-align:left" id="mExportDiag">🧪 导出行诊断信息</button>
      <div class="card-title" style="padding:8px 4px 4px">设置</div>
      <button class="btn" style="width:100%;margin:4px 0;text-align:left" id="mLoadFont">📖 加载 gfont 字体</button>
      <button class="btn" style="width:100%;margin:4px 0;text-align:left" id="mSettings">⚙ 设置中心</button>
      <button class="btn" style="width:100%;margin:4px 0;text-align:left" id="mSaveCfg">✓ 保存当前设置</button>
      <button class="btn" style="width:100%;margin:4px 0;text-align:left" id="mAbout">? 关于</button>
    </div>`, 'small');
  $('#mNew').onclick = () => { closeModal(); newDocument(); };
  $('#mOpen').onclick = () => { closeModal(); openDocumentFlow(); };
  $('#mSave').onclick = () => { closeModal(); saveDocumentFlow(false); };
  $('#mSaveAs').onclick = () => { closeModal(); saveDocumentFlow(true); };
  $('#mExportDoc').onclick = () => { closeModal(); exportDocumentFlow(); };
  $('#mExportGcode').onclick = () => { closeModal(); openExportGCodeDialog(); };
  $('#mExportTraj').onclick = () => { closeModal(); exportTrajectoryFlow(); };
  $('#mExportLog').onclick = () => { closeModal(); exportLogFlow(); };
  $('#mExportDiag').onclick = () => { closeModal(); exportDiagnosticsFlow(); };
  $('#mLoadFont').onclick = () => { closeModal(); pickFont(); };
  $('#mSettings').onclick = () => { closeModal(); openSettingsCenter('font'); };
  $('#mSaveCfg').onclick = async () => { await API.SaveSettings(); toast('设置已保存'); closeModal(); };
  $('#mAbout').onclick = () => { closeModal(); showAbout(); };
}

/* ───────────────────────── file actions ───────────────────────── */

async function newDocument() {
  S.text = ''; S._currentPath = ''; S.pageIdx = 0; S.missing = [];
  S.preview = await API.SetText('');
  rebuildTableLines(); renderPanel(); renderPreview(); renderTableDock();
  toast('已新建文档');
}
async function openDocumentFlow() {
  try {
    const path = await API.PickOpenDocumentPath();
    if (!path) return;
    const res = await API.OpenDocument(path);
    S._currentPath = path;
    S.text = res.text || '';
    S.preview = res.preview;
    S.pageIdx = 0;
    const b = await API.GetBootstrap();
    S.boot = b; S.params = b.settings.write_params; S.axis = b.settings.axis_config;
    S.templates = arr(b.templates); S.templateRows = arr(b.template_rows); S.templateTables = b.template_tables || {};
    S.activeTemplate = S.templates.find((t) => t.name === b.settings.template_name) || S.activeTemplate;
    S.missing = arr(b.missing_chars);
    rebuildTableLines(); renderPanel(); renderPreview(); renderTableDock();
    toast('已打开: ' + path);
  } catch (e) { toast('打开失败: ' + e); }
}
async function saveDocumentFlow(saveAs) {
  try {
    let path = S._currentPath;
    if (saveAs || !path) {
      path = await API.PickSaveDocumentPath();
      if (!path) return;
    }
    const saved = await API.SaveDocument(path);
    S._currentPath = saved;
    toast('已保存: ' + saved);
  } catch (e) { toast('保存失败: ' + e); }
}
async function exportDocumentFlow() {
  try { const path = await API.PickWRDExportPath(); if (!path) return; await API.ExportDocument(path); toast('已导出文档: ' + path); }
  catch (e) { toast('导出失败: ' + e); }
}
function openExportGCodeDialog() {
  modal(`<div class="modal-head"><h3>导出 G-code</h3><button class="modal-close" data-close-modal>×</button></div>
    <div class="modal-body" style="padding:18px;display:block">
      <div class="field"><label>固件格式</label><select id="expFmt"><option value="grbl">GRBL</option><option value="marlin">Marlin</option></select></div>
      <p style="font-size:11px;color:var(--text-muted);line-height:1.7">GRBL 仅在文件头加一行注释；Marlin 会额外写入 G28 回零指令。导出包含全部页面（全局多页坐标）。</p>
    </div>
    <div class="modal-foot"><button class="btn primary" id="expGo">选择保存路径并导出</button></div>`, 'small');
  $('#expGo').onclick = async () => {
    const format = $('#expFmt') ? $('#expFmt').value : 'grbl';
    closeModal();
    try { const path = await API.PickExportGCodePath(); if (!path) return; await API.ExportGCodeTo(path, format); toast('G-code 已导出: ' + path); }
    catch (e) { toast('导出失败: ' + e); }
  };
}
async function exportTrajectoryFlow() {
  try { const path = await API.PickTrajectorySavePath(); if (!path) return; await API.ExportTrajectoryJSON(path); toast('轨迹坐标已导出: ' + path); }
  catch (e) { toast('导出失败: ' + e); }
}
async function exportLogFlow() {
  try { const path = await API.PickLogSavePath(); if (!path) return; await API.ExportLog(path); toast('日志已导出: ' + path); }
  catch (e) { toast('导出失败: ' + e); }
}
async function exportDiagnosticsFlow() {
  try { const path = await API.PickDiagnosticsSavePath(); if (!path) return; await API.ExportDiagnostics(path); toast('诊断信息已导出: ' + path); }
  catch (e) { toast('导出失败: ' + e); }
}

/* ───────────────────────── write preview ───────────────────────── */

async function openWritePreview() {
  let g;
  try { S.gcode = g = await API.GenerateGCode(S.pageIdx); renderPreview(); }
  catch (e) { toast('生成预览失败: ' + e); return; }
  modal(`<div class="modal-head"><h3>🔍 笔迹预览 · 离线模拟</h3><button class="modal-close" data-close-modal>×</button></div>
    <div class="stats-row">
      <div class="stat"><div class="k">墨迹总长</div><div class="v">${(g.ink_length || 0).toFixed(1)} mm</div></div>
      <div class="stat"><div class="k">落笔次数</div><div class="v">${g.lifts}</div></div>
      <div class="stat"><div class="k">越界点</div><div class="v" style="color:${g.outside_count ? 'var(--danger)' : 'var(--success)'}">${g.outside_count}</div></div>
      <div class="stat"><div class="k">最大偏差</div><div class="v">${(g.max_deviation || 0).toFixed(4)} mm</div></div>
      <div class="stat"><div class="k">G-code 行</div><div class="v">${g.line_count}</div></div>
    </div>
    <div class="preview-canvas">${paperSVG(S.preview, { ink: g.ink_segments, overlay: true })}</div>
    <div class="modal-foot"><span style="margin-right:auto;font-size:11px;color:var(--text-muted)">黑色 = 实际笔迹，红色 = 屏幕预览（阈值 0.01mm，旋转页按旋转后比对）</span>
      <button class="btn" id="pvExport">导出 G-code</button><button class="btn primary" data-close-modal>关闭</button></div>`, 'preview');
  $('#pvExport').onclick = () => { closeModal(); openExportGCodeDialog(); };
}

/* ───────────────────────── device & manual control ───────────────────────── */

async function openDeviceDialog() {
  let ports = [];
  try { ports = arr(await API.ListPorts()); } catch (_) {}
  const d = S.device || {};
  const cur = d.port || ports[0] || '';
  const curWifi = d.connected && String(d.port || '').toLowerCase().startsWith('tcp://') ? String(d.port).slice(6).replace(/:\d+$/, '') : '';
  modal(`<div class="modal-head"><h3>设备连接 · GRBL</h3><button class="modal-close" data-close-modal>×</button></div>
    <div class="modal-body" style="padding:18px;display:block">
      <div class="card"><div class="card-title">WiFi 连接（TCP 23 · GRBL 协议）</div>
        <div class="field"><label>写字机 IP</label><input id="wifiHost" type="text" value="${esc(curWifi)}" placeholder="192.168.0.1"></div>
        <div class="field"><label>端口</label><input id="wifiPort" type="number" value="23" min="1" max="65535" style="width:90px"></div>
        <div style="display:flex;gap:8px;margin-top:10px">
          <button class="btn primary" id="wifiConnect" style="flex:1">连接 WiFi</button>
          <button class="btn" id="wifiScan" style="flex:1">扫描局域网</button>
        </div>
        <div id="wifiScanList" class="wifi-list" style="margin-top:8px"></div>
        <div class="chip" style="display:block;margin-top:8px;white-space:normal;line-height:1.7">电脑先连写字机热点 GRBL_ESP（密码 12345678）或与写字机连同一路由器；默认地址 192.168.0.1:23。扫描会查找当前局域网 23 端口的 GRBL 设备。</div>
      </div>
      <div class="card"><div class="card-title">串口</div>
        <div class="field"><label>端口</label><select id="devPort">${ports.map((p) => `<option ${p === cur ? 'selected' : ''}>${esc(p)}</option>`).join('') || '<option value="">未检测到端口</option>'}</select></div>
        <div class="field"><label>波特率</label><select id="devBaud">${[115200, 57600, 38400, 9600].map((b) => `<option ${b === 115200 ? 'selected' : ''}>${b}</option>`).join('')}</select></div>
        <div style="display:flex;gap:8px;margin-top:10px">
          <button class="btn primary" id="devConnect" style="flex:1">连接</button>
          <button class="btn danger" id="devDisconnect" style="flex:1">断开</button>
        </div>
        <button class="btn" id="devConnectSim" style="width:100%;margin-top:6px">连接本机串口模拟器 (127.0.0.1:2323)</button>
      </div>
      <div class="card"><div class="card-title">手动指令</div>
        <div style="display:flex;gap:6px"><input id="devCmd" type="text" placeholder="如 G92 X0 Y0 Z0" style="flex:1;height:30px;padding:0 8px;border:1px solid var(--border);border-radius:6px">
        <button class="btn" id="devSend">发送</button></div>
        <div class="field" style="margin-top:8px"><label>当前位置</label><span id="devPos">X ${fmt(d.x ?? 0, 2)} · Y ${fmt(d.y ?? 0, 2)} · Z ${fmt(d.z ?? 0, 2)}</span></div>
      </div>
    </div>
    <div class="modal-foot"><button class="btn" id="devRefresh">刷新端口</button><button class="btn" id="devOpenManual">手动控制</button><button class="btn primary" data-close-modal>完成</button></div>`, 'small');
  $('#devConnect').onclick = async () => {
    const p = $('#devPort').value;
    if (!p) { toast('没有可用串口'); return; }
    try { await API.ConnectDevice(p, num($('#devBaud').value, 115200)); S.device = await API.GetDeviceStatus(); renderDeviceBadge(); toast('已连接 ' + p); }
    catch (e) { toast('连接失败: ' + e); }
  };
  $('#devConnectSim').onclick = async () => {
    try {
      await API.ConnectDevice('tcp://127.0.0.1:2323', 115200);
      S.device = await API.GetDeviceStatus(); renderDeviceBadge();
      toast('已连接本机串口模拟器 127.0.0.1:2323');
    } catch (e) { toast('连接模拟器失败: ' + e + '（请先启动 serialsim.exe）'); }
  };
  const connectWifi = async (host, port) => {
    const h = String(host || '').trim();
    if (!h) { toast('请输入写字机 IP 地址'); return; }
    const p = Math.round(num(port, 23)) || 23;
    toast(`正在连接 WiFi ${h}:${p} …`);
    try {
      await API.ConnectWifi(h, p);
      S.device = await API.GetDeviceStatus(); renderDeviceBadge();
      toast(`已连接 WiFi ${h}:${p}`);
    } catch (e) { toast('WiFi 连接失败: ' + e); }
  };
  $('#wifiConnect').onclick = () => connectWifi($('#wifiHost').value, $('#wifiPort').value);
  $('#wifiHost').addEventListener('keydown', (e) => { if (e.key === 'Enter') connectWifi($('#wifiHost').value, $('#wifiPort').value); });
  $('#wifiScan').onclick = async () => {
    const btn = $('#wifiScan'), box = $('#wifiScanList');
    btn.disabled = true; btn.textContent = '扫描中…';
    box.innerHTML = '<div class="chip" style="display:block;white-space:normal">正在扫描当前局域网 23 端口，请稍候…</div>';
    try {
      const list = arr(await API.ScanWifiDevices());
      if (!list.length) {
        box.innerHTML = '<div class="chip" style="display:block;white-space:normal;line-height:1.6">未发现写字机。请确认电脑已连接热点 GRBL_ESP（密码 12345678）或与写字机连同一路由器，也可直接输入 IP 连接。</div>';
      } else {
        box.innerHTML = list.map((x) => `<button class="btn wifi-dev" data-wip="${esc(x.ip)}" data-wport="${x.port}">${esc(x.ip)}:${x.port}${x.status ? ' · ' + esc(x.status) : ''}</button>`).join('');
        box.querySelectorAll('.wifi-dev').forEach((wb) => wb.onclick = () => {
          $('#wifiHost').value = wb.dataset.wip;
          $('#wifiPort').value = wb.dataset.wport;
          connectWifi(wb.dataset.wip, wb.dataset.wport);
        });
      }
    } catch (e) { box.innerHTML = ''; toast('扫描失败: ' + e); }
    btn.disabled = false; btn.textContent = '扫描局域网';
  };
  $('#devDisconnect').onclick = async () => { await API.DisconnectDevice(); S.device = await API.GetDeviceStatus(); renderDeviceBadge(); toast('已断开'); };
  $('#devSend').onclick = async () => { try { const r = await API.SendGCode($('#devCmd').value); toast(r || 'ok'); } catch (e) { toast(String(e)); } };
  $('#devRefresh').onclick = () => { closeModal(); openDeviceDialog(); };
  $('#devOpenManual').onclick = () => { closeModal(); openManualControl(); };
}

async function openManualControl() {
  const d = S.device || {};
  modal(`<div class="modal-head"><h3>🎛 手动控制</h3><button class="modal-close" data-close-modal>×</button></div>
    <div class="modal-body" style="padding:16px 20px;display:block">
      <div class="grid2">
        <div class="field"><label>XY 步长 mm</label><input type="number" id="mXy" value="10" step="1"></div>
        <div class="field"><label>Z 步长 mm</label><input type="number" id="mZ" value="1" step="0.5"></div>
        <div class="field"><label>进给速度 F</label><input type="number" id="mFeed" value="1000" step="100"></div>
        <div class="field"><label>笔状态</label><span id="mPen">—</span></div>
      </div>
      <div class="jog-grid">
        <div></div><button data-jog="0,1,0">▲ Y+</button><div></div>
        <button data-jog="-1,0,0">◀ X−</button><button class="home" id="mHome">⌂ 回原点</button><button data-jog="1,0,0">X+ ▶</button>
        <div></div><button data-jog="0,-1,0">▼ Y−</button><div></div>
      </div>
      <div style="display:flex;gap:8px;justify-content:center;margin-bottom:10px">
        <button class="btn" data-jog="0,0,-1">Z− 上移</button>
        <button class="btn" data-jog="0,0,1">Z+ 下移</button>
        <button class="btn" id="mSetOrigin">⊕ 设原点</button>
      </div>
      <div style="display:flex;gap:8px;justify-content:center;margin-bottom:12px">
        <button class="btn" id="mPenUp">抬笔 Z=${fmt(S.params.pen_up_z, 0)}</button>
        <button class="btn primary" id="mPenDown">落笔 Z=${fmt(S.params.pen_down_z, 0)}</button>
      </div>
      <div class="card"><div class="card-title">手动指令</div>
        <div style="display:flex;gap:6px"><input id="mCmd" type="text" placeholder="输入 GCode，如 G0 X10 Y20" style="flex:1;height:30px;padding:0 8px;border:1px solid var(--border);border-radius:6px">
        <button class="btn" id="mSend">发送</button>
        <button class="btn" id="mG0">G0</button><button class="btn" id="mG1">G1</button><button class="btn" id="mG28">G28</button><button class="btn" id="mUnlock">$X</button></div>
        <div class="field" style="margin-top:8px"><label>位置</label><span id="mPos">X ${fmt(d.x ?? 0, 2)} · Y ${fmt(d.y ?? 0, 2)} · Z ${fmt(d.z ?? 0, 2)}</span></div>
      </div>
      <button class="btn danger" id="mEstop" style="width:100%;height:40px;margin-top:12px">紧急停止</button>
    </div>`, 'small');
  const jog = async (sx, sy, sz) => {
    if (!S.device?.connected) { toast('请先连接设备'); return; }
    try {
      S.device = await API.Jog(sx * num($('#mXy').value, 10), sy * num($('#mXy').value, 10), sz * num($('#mZ').value, 1), num($('#mFeed').value, 1000));
      setText('#mPos', `X ${fmt(S.device.x, 2)} · Y ${fmt(S.device.y, 2)} · Z ${fmt(S.device.z, 2)}`);
    } catch (e) { toast(String(e)); }
  };
  $$('#modalRoot [data-jog]').forEach((b) => b.onclick = () => {
    const [sx, sy, sz] = b.dataset.jog.split(',').map(Number);
    jog(sx, sy, sz);
  });
  $('#mHome').onclick = async () => { try { S.device = await API.Home(); setText('#mPos', 'X 0.00 · Y 0.00 · Z 0.00'); } catch (e) { toast(String(e)); } };
  $('#mSetOrigin').onclick = async () => { try { S.device = await API.SetDeviceOrigin(); toast('设备原点已设置'); } catch (e) { toast(String(e)); } };
  $('#mPenUp').onclick = async () => { try { S.device = await API.PenUp(); setText('#mPen', '笔: 抬起'); toast('抬笔'); } catch (e) { toast(String(e)); } };
  $('#mPenDown').onclick = async () => { try { S.device = await API.PenDown(); setText('#mPen', '笔: 落下'); toast('落笔'); } catch (e) { toast(String(e)); } };
  $('#mSend').onclick = async () => { try { const r = await API.SendGCode($('#mCmd').value); toast(r || 'ok'); $('#mCmd').value = ''; } catch (e) { toast(String(e)); } };
  $('#mG0').onclick = () => { $('#mCmd').value = 'G0 '; $('#mCmd').focus(); };
  $('#mG1').onclick = () => { $('#mCmd').value = 'G1 '; $('#mCmd').focus(); };
  $('#mG28').onclick = () => API.SendGCode('G28').then((r) => toast(r || 'G28 ok')).catch((e) => toast(String(e)));
  $('#mUnlock').onclick = () => API.SendGCode('$X').then((r) => toast(r || '$X ok')).catch((e) => toast(String(e)));
  $('#mEstop').onclick = () => API.EmergencyStop().then(() => toast('紧急停止')).catch((e) => toast(String(e)));
}

async function openFirmwareDialog() {
  const defs = S.firmwareDefs, vals = {};
  for (const d of defs) {
    const stored = S.firmwareValues[String(d.key)];
    vals[d.key] = stored !== undefined ? num(stored, d.default) : d.default;
  }
  let groupsHtml = '';
  for (const g of S.firmwareGroups) {
    groupsHtml += `<div class="fw-group-title">${esc(g)}</div>`;
    for (const d of defs.filter((x) => x.group === g)) {
      const v = vals[d.key];
      const ctl = d.value_type === 'bool'
        ? `<input type="checkbox" data-fw="${d.key}" ${v ? 'checked' : ''}>`
        : `<input type="number" data-fw="${d.key}" value="${v}" min="${d.min_val}" max="${d.max_val}" step="${d.step}">`;
      groupsHtml += `<div class="fw-row"><span style="color:var(--text-muted)">$${d.key}</span>
        <span>${esc(d.name)}<div class="desc">${esc(d.description)}</div></span>
        <span>${ctl}</span><span class="chip">${esc(d.suffix || (d.value_type === 'bool' ? '开/关' : ''))}</span></div>`;
    }
  }
  modal(`<div class="modal-head"><h3>⚙ 固件参数 (GRBL)</h3><button class="modal-close" data-close-modal>×</button></div>
    <div class="modal-body" style="padding:8px 18px;display:block"><div class="fw-groups">${groupsHtml}</div></div>
    <div class="modal-foot">
      <button class="btn" id="fwRead">从设备读取</button>
      <button class="btn" id="fwDefaults">恢复默认值</button>
      <button class="btn" id="fwWrite">写入设备</button>
      <button class="btn primary" data-close-modal>关闭</button>
    </div>`, 'small');
  $('#fwRead').onclick = async () => {
    try {
      const data = await API.ReadFirmwareParams();
      const keys = Object.keys(data || {});
      if (!keys.length) { toast('未读取到固件参数，请检查设备连接'); return; }
      for (const k of keys) {
        S.firmwareValues[k] = String(data[k]);
        const el = document.querySelector(`[data-fw="${k}"]`);
        if (!el) continue;
        if (el.type === 'checkbox') el.checked = !!data[k]; else el.value = data[k];
      }
      toast(`已读取 ${keys.length} 个固件参数`);
    } catch (e) { toast('读取失败: ' + e); }
  };
  $('#fwDefaults').onclick = () => {
    if (!confirm('确定要将所有参数恢复为默认值吗？\n（需点击“写入设备”才会实际生效）')) return;
    for (const d of defs) {
      const el = document.querySelector(`[data-fw="${d.key}"]`);
      if (!el) continue;
      if (el.type === 'checkbox') el.checked = !!d.default; else el.value = d.default;
    }
  };
  $('#fwWrite').onclick = async () => {
    const changed = {};
    for (const d of defs) {
      const el = document.querySelector(`[data-fw="${d.key}"]`);
      if (!el) continue;
      const val = el.type === 'checkbox' ? (el.checked ? 1 : 0) : num(el.value, d.default);
      if (val !== vals[d.key]) changed[d.key] = val;
    }
    if (!Object.keys(changed).length) { toast('没有参数被修改'); return; }
    if (!confirm('确定要将修改后的参数写入设备吗？\n写入后设备将自动重启。')) return;
    try {
      await API.WriteFirmwareParams(changed);
      toast(`已发送 ${Object.keys(changed).length} 个参数写入指令`);
      for (const k of Object.keys(changed)) S.firmwareValues[k] = String(changed[k]);
    } catch (e) { toast('写入失败: ' + e); }
  };
}

/* ───────────────────────── missing chars ───────────────────────── */

async function openMissingChars() {
  let list;
  try { list = await API.ScanMissingChars(S.text); } catch (e) { toast(String(e)); return; }
  S.missing = arr(list);
  if (!S.missing.length) { toast('当前文本没有缺失字符'); return; }
  const allFonts = Array.from(new Set(S.missing.flatMap((m) => arr(m.available_fonts)))).sort();
  const rows = S.missing.map((m, i) => {
    const punctOpts = arr(m.similar_puncts).map((p) => `<option value="${esc(p)}">${esc(p)}</option>`).join('');
    const fontList = ['（不替换）', ...arr(m.available_fonts)];
    const fontOpts = fontList.map((f) => `<option value="${esc(f)}">${esc(f)}</option>`).join('');
    const hasPunct = m.is_punct && arr(m.similar_puncts).length;
    const modeSel = hasPunct
      ? `<select data-mmode="${i}" style="width:96px"><option value="0">替换标点</option><option value="1">换字体</option></select>`
      : '<span class="chip">换字体</span>';
    return `<tr>
      <td style="font-size:16px;width:40px;text-align:center">${esc(m.char)}</td>
      <td>${m.is_punct ? '标点' : '普通字符'}<div class="chip">U+${Number(m.code_point).toString(16).toUpperCase()}</div></td>
      <td>${modeSel}</td>
      <td>${hasPunct ? `<select data-mpunct="${i}" style="width:100px">${punctOpts}</select>` : ''}
          <select data-mfont="${i}" style="width:130px;${hasPunct ? 'display:none' : ''}">${fontOpts}</select></td>
    </tr>`;
  }).join('');
  modal(`<div class="modal-head"><h3>缺失字符替换 <span class="chip">${S.missing.length} 个</span></h3><button class="modal-close" data-close-modal>×</button></div>
    <div class="modal-body" style="padding:14px 18px;display:block">
      <div class="tool-row"><span class="chip">全部应用换字体：</span><select id="mcBatch" style="height:28px;border:1px solid var(--border);border-radius:6px;padding:0 6px">${['（不替换）', ...allFonts].map((f) => `<option>${esc(f)}</option>`).join('')}</select>
        <button class="btn" id="mcBatchApply">全部应用</button></div>
      <div style="max-height:250px;overflow:auto;border:1px solid var(--border);border-radius:6px">
        <table class="adj-table"><thead><tr><th>字符</th><th>类型</th><th>方式</th><th>替换为</th></tr></thead><tbody>${rows}</tbody></table>
      </div>
      <p style="font-size:11px;color:var(--text-muted)">标点可选“替换标点”或“换字体”；换字体写入字符微调（font.json）。</p>
    </div>
    <div class="modal-foot"><button class="btn" data-close-modal>取消</button><button class="btn primary" id="mcApply">应用</button></div>`, 'small');
  document.querySelectorAll('[data-mmode]').forEach((sel) => sel.onchange = () => {
    const i = sel.dataset.mmode;
    const punctSel = document.querySelector(`[data-mpunct="${i}"]`), fontSel = document.querySelector(`[data-mfont="${i}"]`);
    if (!punctSel || !fontSel) return;
    if (sel.value === '0') { punctSel.style.display = ''; fontSel.style.display = 'none'; }
    else { punctSel.style.display = 'none'; fontSel.style.display = ''; }
  });
  $('#mcBatchApply').onclick = () => {
    const val = $('#mcBatch').value;
    document.querySelectorAll('[data-mfont]').forEach((sel) => {
      if (Array.from(sel.options).some((o) => o.value === val)) sel.value = val;
    });
  };
  $('#mcApply').onclick = async () => {
    const subs = {}, overrides = {};
    S.missing.forEach((m, i) => {
      const modeSel = document.querySelector(`[data-mmode="${i}"]`);
      const punctSel = document.querySelector(`[data-mpunct="${i}"]`);
      const fontSel = document.querySelector(`[data-mfont="${i}"]`);
      if (modeSel && modeSel.value === '0' && punctSel) {
        if (punctSel.value && punctSel.value !== m.char) subs[m.char] = punctSel.value;
        return;
      }
      if (fontSel && fontSel.value && fontSel.value !== '（不替换）') overrides[m.char] = fontSel.value;
    });
    try {
      const res = await API.ApplyMissingChars(subs, overrides);
      S.text = res.text; S.preview = res.preview;
      const b = await API.GetBootstrap();
      S.charAdjust = b.char_adjustments || {}; S.missing = arr(b.missing_chars);
      closeModal(); rebuildTableLines(); renderPanel(); renderPreview(); renderTableDock();
      toast(`已应用：标点替换 ${Object.keys(subs).length} 条，字体替换 ${Object.keys(overrides).length} 条`);
    } catch (e) { toast(String(e)); }
  };
}

/* ───────────────────────── template manager ───────────────────────── */

async function openTemplateManager() {
  modal(`<div class="modal-head"><h3>模板管理</h3><button class="modal-close" data-close-modal>×</button></div>
    <div class="tmpl-manage">
      <div class="tmpl-list" id="tmList"></div>
      <div class="tmpl-edit" id="tmEdit"></div>
    </div>
    <div class="modal-foot"><span class="chip" style="margin-right:auto">模板存入 SQLite（与 Python 版共用 ~/.write_robot/write_robot.db）</span><button class="btn primary" data-close-modal>关闭</button></div>`, 'preview');
  renderTmList(); renderTmInfo();
}

function renderTmList() {
  const list = $('#tmList'); if (!list) return;
  list.innerHTML = S.templates.map((t) => {
    const row = S.templateRows.find((r) => r.name === t.name);
    const tag = t.table_data ? '<span class="tag table">表格</span>' : t.template_type === 'custom' ? '<span class="tag">自绘</span>' : row?.is_builtin ? '<span class="tag">内置</span>' : '<span class="tag">自定义</span>';
    return `<div class="tmpl-row ${S._tmSel === t.name ? 'active' : ''}" data-tm="${esc(t.name)}"><span style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap">${esc(t.name)}</span>${tag}</div>`;
  }).join('');
  list.querySelectorAll('[data-tm]').forEach((el) => el.onclick = () => { S._tmSel = el.dataset.tm; renderTmList(); renderTmInfo(); });
}

function renderTmInfo() {
  const box = $('#tmEdit'); if (!box) return;
  const t = S.templates.find((x) => x.name === S._tmSel);
  if (!t) {
    box.innerHTML = tmplNewFormHtml(); bindTmNewForm(); return;
  }
  const hLines = arr(t.lines).filter((l) => l.line_type !== 'vertical');
  const isTable = !!t.table_data, isCustom = t.template_type === 'custom';
  box.innerHTML = `
    <div class="card" style="margin-bottom:10px"><div class="card-title">${esc(t.name)}</div>
      <div class="grid2" style="font-size:12px;color:var(--text-sub)">
        <div>类型：${isTable ? '表格模板' : isCustom ? '自由绘制模板' : '横线/方格模板'}</div>
        <div>纸张：${t.paper_width} × ${t.paper_height} mm</div>
        <div>页边距：上 ${t.margin_top} · 下 ${t.margin_bottom}</div>
        <div>左右：${t.margin_left} / ${t.margin_right} mm</div>
        <div>${isTable ? '表格：' + arr(t.table_data.rows).length + ' 行 × ' + arr(t.table_data.cols).length + ' 列' : isCustom ? '自定义线条：' + arr(t.custom_lines_data).filter((c) => !c._table_data).length + ' 条' : '横线 ' + Math.max(hLines.length - 1, 0) + ' 行'}</div>
        <div>${t.col_spacing ? '列间距：' + t.col_spacing + ' mm' : ''}</div>
      </div>
      <div style="display:flex;gap:8px;margin-top:12px;flex-wrap:wrap">
        <button class="btn primary" id="tmApply">应用此模板</button>
        ${isTable ? '<button class="btn" id="tmEditTable">编辑表格</button>' : ''}
        ${isCustom && !isTable ? '<button class="btn" id="tmEditCustom">编辑线条</button>' : ''}
        <button class="btn danger" id="tmDelete">删除</button>
      </div>
    </div>` + tmplNewFormHtml();
  bindTmNewForm();
  $('#tmApply').onclick = async () => {
    try {
      S.preview = await API.SetTemplate(t.name);
      S.activeTemplate = S.templates.find((x) => x.name === t.name) || t;
      S.pageIdx = 0; S.text = S.preview.text || S.text;
      rebuildTableLines(); closeModal(); renderPanel(); renderPreview(); renderTableDock();
      toast('已应用模板: ' + t.name);
    } catch (e) { toast(String(e)); }
  };
  const edT = $('#tmEditTable'); if (edT) edT.onclick = () => openTableDesigner(t.name, t.table_data, t);
  const edC = $('#tmEditCustom'); if (edC) edC.onclick = () => openCustomCanvas(t);
  $('#tmDelete').onclick = async () => {
    if (!confirm(`确定删除模板“${t.name}”吗？`)) return;
    try {
      S.templates = arr(await API.DeleteTemplate(t.name));
      S.templateRows = arr((await API.GetBootstrap()).template_rows);
      S._tmSel = null; renderTmList(); renderTmInfo(); renderPanel(); toast('已删除');
    } catch (e) { toast(String(e)); }
  };
}

function tmplNewFormHtml() {
  return `<div class="card"><div class="card-title">新建横线 / 方格模板</div>
    <div class="grid2">
      <div class="field"><label>名称</label><input type="text" id="ntName" value="自定义模板"></div>
      <div class="field"><label>行数</label><input type="number" id="ntLines" value="20" min="2" max="200"></div>
      <div class="field"><label>纸张宽 mm</label><input type="number" id="ntW" value="210"></div>
      <div class="field"><label>纸张高 mm</label><input type="number" id="ntH" value="297"></div>
      <div class="field"><label>上边距</label><input type="number" id="ntMt" value="20"></div>
      <div class="field"><label>下边距</label><input type="number" id="ntMb" value="20"></div>
      <div class="field"><label>左边距</label><input type="number" id="ntMl" value="25"></div>
      <div class="field"><label>右边距</label><input type="number" id="ntMr" value="25"></div>
      <div class="field"><label>列间距 mm</label><input type="number" id="ntCol" value="0" step="1"></div>
      <div class="field"><label>说明</label><span class="chip">列间距 &gt; 0 生成方格</span></div>
    </div>
    <div style="display:flex;gap:8px;margin-top:10px">
      <button class="btn primary" id="ntCreate" style="flex:1">创建模板</button>
      <button class="btn" id="ntTable" style="flex:1">新建表格模板</button>
      <button class="btn" id="ntCustom" style="flex:1">自由绘制模板</button>
    </div>
  </div>`;
}
function bindTmNewForm() {
  const create = $('#ntCreate'); if (!create) return;
  create.onclick = async () => {
    try {
      const name = $('#ntName').value.trim();
      if (!name) { toast('请输入模板名称'); return; }
      if (S.templates.some((t) => t.name === name)) { toast('模板名称已存在'); return; }
      S.templates = arr(await API.CreateLinedTemplate(name, num($('#ntW').value, 210), num($('#ntH').value, 297),
        num($('#ntMt').value, 20), num($('#ntMb').value, 20), num($('#ntMl').value, 25), num($('#ntMr').value, 25),
        Math.round(num($('#ntLines').value, 20)), num($('#ntCol').value, 0)));
      S.templateRows = arr((await API.GetBootstrap()).template_rows);
      S._tmSel = name; renderTmList(); renderTmInfo(); renderPanel(); toast('模板已创建: ' + name);
    } catch (e) { toast(String(e)); }
  };
  const tb = $('#ntTable'); if (tb) tb.onclick = () => openTableDesigner('', null, null);
  const cu = $('#ntCustom'); if (cu) cu.onclick = () => openCustomCanvas(null);
}

/* ───────────────────────── table designer ───────────────────────── */

async function openTableDesigner(editName, tableData, tpl) {
  const td = tableData ? JSON.parse(JSON.stringify(tableData)) : {
    rows: Array.from({ length: 25 }, () => 10.0), cols: [53.3, 53.3, 53.3],
    margin_top: 20.0, margin_left: 25.0, merged_cells: [], cell_alignments: {},
  };
  td.rows = arr(td.rows).map((v) => Number(v)); td.cols = arr(td.cols).map((v) => Number(v));
  if (!td.rows.length) td.rows = Array.from({ length: 25 }, () => 10.0);
  if (!td.cols.length) td.cols = [53.3, 53.3, 53.3];
  td.merged_cells = arr(td.merged_cells); td.cell_alignments = td.cell_alignments || {};
  td.margin_top = num(td.margin_top, 20); td.margin_left = num(td.margin_left, 25);
  const sel = { r0: 0, c0: 0, r1: 0, c1: 0 };
  const hiddenLocal = (r, c) => td.merged_cells.some((mc) => mc.row <= r && r < mc.row + mc.row_span && mc.col <= c && c < mc.col + mc.col_span && !(mc.row === r && mc.col === c));

  modal(`<div class="modal-head"><h3>${editName ? '编辑表格模板' : '新建表格模板'}</h3><button class="modal-close" data-close-modal>×</button></div>
    <div class="modal-body" style="display:block;height:520px;overflow:auto;padding:12px 16px">
      <div class="tool-row">
        <input type="text" id="tdName" placeholder="模板名称" value="${esc(editName || '')}" style="height:28px;border:1px solid var(--border);border-radius:6px;padding:0 8px;width:140px">
        <span class="chip">纸张</span>
        <input type="number" id="tdPW" value="${tpl?.paper_width ?? 210}" style="width:58px;height:28px;border:1px solid var(--border);border-radius:6px;padding:0 4px">
        <span class="chip">×</span>
        <input type="number" id="tdPH" value="${tpl?.paper_height ?? 297}" style="width:58px;height:28px;border:1px solid var(--border);border-radius:6px;padding:0 4px">
        <span class="chip">左上</span>
        <input type="number" id="tdML" value="${td.margin_left}" style="width:52px;height:28px;border:1px solid var(--border);border-radius:6px;padding:0 4px">
        <input type="number" id="tdMT" value="${td.margin_top}" style="width:52px;height:28px;border:1px solid var(--border);border-radius:6px;padding:0 4px">
      </div>
      <div class="tool-row">
        <button class="btn" id="tdAddRow">＋行</button><button class="btn" id="tdAddCol">＋列</button>
        <button class="btn" id="tdDelRow">－行</button><button class="btn" id="tdDelCol">－列</button>
        <button class="btn" id="tdMerge">合并</button><button class="btn" id="tdUnmerge">取消合并</button>
        <span class="seg" style="margin-left:6px"><button id="tdLeft">左</button><button id="tdCenter">中</button><button id="tdRight">右</button></span>
        <button class="btn" id="tdRowH">行高</button><button class="btn" id="tdColW">列宽</button>
      </div>
      <div class="chip" style="margin-bottom:6px">单击选中单元格，按住 Shift 或拖动框选区域；双击行号/列表头也可修改行高/列宽；＋行/＋列 插在选区下方/右侧，－行/－列 删除选区所在行/列。</div>
      <div class="tbl-edit-wrap" id="tdWrap"></div>
    </div>
    <div class="modal-foot"><button class="btn" data-close-modal>取消</button><button class="btn primary" id="tdSave">保存表格模板</button></div>`, 'preview');

  const draw = () => {
    const wrap = $('#tdWrap'); if (!wrap) return;
    const labels = td.cols.map((_, i) => i < 26 ? String.fromCharCode(65 + i) : String.fromCharCode(64 + Math.floor(i / 26)) + String.fromCharCode(65 + (i % 26)));
    let html = `<table><thead><tr><th style="min-width:34px">#</th>${td.cols.map((w, c) => `<th data-colhdr="${c}">${labels[c]}<div style="font-size:9px;color:#7A8699">${w}</div></th>`).join('')}</tr></thead><tbody>`;
    for (let r = 0; r < td.rows.length; r++) {
      html += `<tr><th data-rowhdr="${r}">${r + 1}<span style="font-size:9px;color:#7A8699"> ${td.rows[r]}</span></th>`;
      for (let c = 0; c < td.cols.length; c++) {
        if (hiddenLocal(r, c)) continue;
        const mc = td.merged_cells.find((m) => m.row === r && m.col === c);
        const rs = mc ? mc.row_span : 1, cs = mc ? mc.col_span : 1;
        const inSel = r >= Math.min(sel.r0, sel.r1) && r <= Math.max(sel.r0, sel.r1) && c >= Math.min(sel.c0, sel.c1) && c <= Math.max(sel.c0, sel.c1);
        const al = td.cell_alignments[`${r},${c}`] || 0;
        html += `<td data-r="${r}" data-c="${c}" rowspan="${rs}" colspan="${cs}" class="${inSel ? 'sel' : ''} ${mc ? 'merged' : ''}">${al ? `<span class="al">${['L', 'C', 'R'][al]}</span>` : ''}</td>`;
      }
      html += '</tr>';
    }
    html += '</tbody></table>';
    wrap.innerHTML = html;
    wrap.querySelectorAll('td[data-r]').forEach((el) => {
      el.onmousedown = (e) => {
        const r = Number(el.dataset.r), c = Number(el.dataset.c);
        if (e.shiftKey) { sel.r1 = r; sel.c1 = c; } else { sel.r0 = sel.r1 = r; sel.c0 = sel.c1 = c; }
        draw();
      };
      el.onmouseenter = (e) => { if (e.buttons === 1) { sel.r1 = Number(el.dataset.r); sel.c1 = Number(el.dataset.c); draw(); } };
    });
    wrap.querySelectorAll('[data-rowhdr]').forEach((el) => el.ondblclick = () => {
      const r = Number(el.dataset.rowhdr);
      const v = prompt(`行 ${r + 1} 高度 (mm):`, td.rows[r]);
      if (v !== null) { td.rows[r] = Math.max(0.1, num(v, td.rows[r])); draw(); }
    });
    wrap.querySelectorAll('[data-colhdr]').forEach((el) => el.ondblclick = () => {
      const c = Number(el.dataset.colhdr);
      const v = prompt(`列 ${labels[c]} 宽度 (mm):`, td.cols[c]);
      if (v !== null) { td.cols[c] = Math.max(0.1, num(v, td.cols[c])); draw(); }
    });
  };
  const normSel = () => ({ r: Math.min(sel.r0, sel.r1), c: Math.min(sel.c0, sel.c1), rs: Math.abs(sel.r1 - sel.r0) + 1, cs: Math.abs(sel.c1 - sel.c0) + 1 });
  $('#tdAddRow').onclick = () => {
    const s = normSel(); const at = s.r + s.rs - 1;
    td.rows.splice(at + 1, 0, td.rows[at]);
    for (const mc of td.merged_cells) {
      if (mc.row > at) mc.row++;
      else if (mc.row <= at && at < mc.row + mc.row_span) mc.row_span++;
    }
    sel.r0 = sel.r1 = at + 1; sel.c0 = sel.c1 = s.c; draw();
  };
  $('#tdAddCol').onclick = () => {
    const s = normSel(); const at = s.c + s.cs - 1;
    td.cols.splice(at + 1, 0, td.cols[at] ?? 40);
    for (const mc of td.merged_cells) {
      if (mc.col > at) mc.col++;
      else if (mc.col <= at && at < mc.col + mc.col_span) mc.col_span++;
    }
    sel.c0 = sel.c1 = at + 1; sel.r0 = sel.r1 = s.r; draw();
  };
  $('#tdDelRow').onclick = () => {
    const s = normSel();
    if (td.rows.length <= 1) { toast('至少保留一行'); return; }
    const at = s.r;
    td.merged_cells = td.merged_cells.filter((mc) => !(at >= mc.row && at < mc.row + mc.row_span));
    for (const mc of td.merged_cells) if (mc.row > at) mc.row--;
    td.rows.splice(at, 1);
    sel.r0 = sel.r1 = Math.min(at, td.rows.length - 1); sel.c0 = sel.c1 = Math.min(s.c, td.cols.length - 1); draw();
  };
  $('#tdDelCol').onclick = () => {
    const s = normSel();
    if (td.cols.length <= 1) { toast('至少保留一列'); return; }
    const at = s.c;
    td.merged_cells = td.merged_cells.filter((mc) => !(at >= mc.col && at < mc.col + mc.col_span));
    for (const mc of td.merged_cells) if (mc.col > at) mc.col--;
    td.cols.splice(at, 1);
    sel.c0 = sel.c1 = Math.min(at, td.cols.length - 1); sel.r0 = sel.r1 = Math.min(s.r, td.rows.length - 1); draw();
  };
  $('#tdMerge').onclick = () => {
    const s = normSel();
    if (s.rs <= 1 && s.cs <= 1) { toast('请先框选多个单元格'); return; }
    for (const mc of td.merged_cells) {
      const overlap = mc.row < s.r + s.rs && mc.row + mc.row_span > s.r && mc.col < s.c + s.cs && mc.col + mc.col_span > s.c;
      if (overlap && !(mc.row === s.r && mc.col === s.c && mc.row_span === s.rs && mc.col_span === s.cs)) { toast('所选区域与已有合并重叠'); return; }
    }
    td.merged_cells = td.merged_cells.filter((mc) => !(mc.row >= s.r && mc.row < s.r + s.rs && mc.col >= s.c && mc.col < s.c + s.cs));
    td.merged_cells.push({ row: s.r, col: s.c, row_span: s.rs, col_span: s.cs });
    draw();
  };
  $('#tdUnmerge').onclick = () => {
    const s = normSel();
    td.merged_cells = td.merged_cells.filter((mc) => !(mc.row <= s.r && s.r < mc.row + mc.row_span && mc.col <= s.c && s.c < mc.col + mc.col_span));
    draw();
  };
  const setAlign = (a) => {
    const s = normSel();
    for (let r = s.r; r < s.r + s.rs; r++) for (let c = s.c; c < s.c + s.cs; c++) {
      if (a === 0) delete td.cell_alignments[`${r},${c}`]; else td.cell_alignments[`${r},${c}`] = a;
    }
    draw();
  };
  $('#tdLeft').onclick = () => setAlign(0);
  $('#tdCenter').onclick = () => setAlign(1);
  $('#tdRight').onclick = () => setAlign(2);
  $('#tdRowH').onclick = () => {
    const s = normSel(); const v = prompt(`第 ${s.r + 1} 行高度 (mm):`, td.rows[s.r]);
    if (v !== null) { td.rows[s.r] = Math.max(0.1, num(v, td.rows[s.r])); draw(); }
  };
  $('#tdColW').onclick = () => {
    const s = normSel(); const v = prompt(`第 ${s.c + 1} 列宽度 (mm):`, td.cols[s.c]);
    if (v !== null) { td.cols[s.c] = Math.max(0.1, num(v, td.cols[s.c])); draw(); }
  };
  draw();
  $('#tdSave').onclick = async () => {
    try {
      const name = $('#tdName').value.trim();
      if (!name) { toast('请输入模板名称'); return; }
      if (!editName && S.templates.some((t) => t.name === name)) { toast('模板名称已存在'); return; }
      td.margin_left = num($('#tdML').value, 25); td.margin_top = num($('#tdMT').value, 20);
      const pw = num($('#tdPW').value, 210), ph = num($('#tdPH').value, 297);
      S.templates = arr(await API.SaveTableTemplate(name, td, pw, ph, td.margin_top, 20, td.margin_left, 25));
      S.templateRows = arr((await API.GetBootstrap()).template_rows);
      S._tmSel = name; closeModal(); openTemplateManager(); renderPanel();
      toast('表格模板已保存: ' + name);
    } catch (e) { toast(String(e)); }
  };
}

/* ───────────────────────── free-form custom canvas ───────────────────────── */

function openCustomCanvas(tpl) {
  const pw = tpl?.paper_width ?? 210, ph = tpl?.paper_height ?? 297;
  const mt = tpl?.margin_top ?? 25.4, mb = tpl?.margin_bottom ?? 25.4, ml = tpl?.margin_left ?? 31.8, mr = tpl?.margin_right ?? 31.8;
  let lines = [];
  if (tpl && arr(tpl.custom_lines_data).length) {
    for (const d of arr(tpl.custom_lines_data)) {
      if (d._table_data) continue;
      lines.push({
        line_id: d.line_id || ('l' + Math.random().toString(36).slice(2)),
        line_type: d.line_type || 'horizontal', writable: !!d.writable,
        start_x: num(d.start_x) - ml, start_y: num(d.start_y) - mt,
        end_x: num(d.end_x) - ml, end_y: num(d.end_y) - mt,
        is_user_drawn: true, style: d.style || 'solid',
      });
    }
  } else {
    const w0 = pw - ml - mr, h0 = ph - mt - mb;
    lines.push({ line_id: 'f1', line_type: 'horizontal', writable: false, start_x: 0, start_y: 0, end_x: w0, end_y: 0, is_user_drawn: true, style: 'solid' });
    lines.push({ line_id: 'f2', line_type: 'horizontal', writable: false, start_x: 0, start_y: h0, end_x: w0, end_y: h0, is_user_drawn: true, style: 'solid' });
    lines.push({ line_id: 'f3', line_type: 'vertical', writable: false, start_x: 0, start_y: 0, end_x: 0, end_y: h0, is_user_drawn: true, style: 'solid' });
    lines.push({ line_id: 'f4', line_type: 'vertical', writable: false, start_x: w0, start_y: 0, end_x: w0, end_y: h0, is_user_drawn: true, style: 'solid' });
    lines.push({ line_id: 'r1', line_type: 'horizontal', writable: true, start_x: 0, start_y: 10, end_x: w0, end_y: 10, is_user_drawn: true, style: 'solid' });
  }
  let mode = 'hline', selected = null;
  const w = pw - ml - mr, h = ph - mt - mb;
  const W = 560, H = Math.round(560 * ph / pw);

  const draw = () => {
    const wrap = $('#ccWrap'); if (!wrap) return;
    let svg = `<svg id="ccSvg" width="${W}" height="${H}" viewBox="0 0 ${pw} ${ph}">`;
    svg += `<rect x="0" y="0" width="${pw}" height="${ph}" fill="#fff"/>`;
    for (let x = 0; x <= pw; x += 10) svg += `<line x1="${x}" y1="0" x2="${x}" y2="${ph}" stroke="#F0F2F5" stroke-width="0.3"/>`;
    for (let y = 0; y <= ph; y += 10) svg += `<line x1="0" y1="${y}" x2="${pw}" y2="${y}" stroke="#F0F2F5" stroke-width="0.3"/>`;
    svg += `<rect x="${ml}" y="${mt}" width="${w}" height="${h}" fill="none" stroke="#646464" stroke-width="0.5"/>`;
    for (const cl of lines) {
      const x1 = cl.start_x + ml, y1 = cl.start_y + mt, x2 = cl.end_x + ml, y2 = cl.end_y + mt;
      const isSel = selected === cl.line_id;
      const stroke = isSel ? '#DC3232' : (cl.line_type === 'horizontal' && cl.writable) ? '#4878C8' : '#8A8A8A';
      const dash = (!cl.writable && !isSel) ? ' stroke-dasharray="2,1.2"' : '';
      svg += `<line x1="${x1}" y1="${y1}" x2="${x2}" y2="${y2}" stroke="${stroke}" stroke-width="${isSel ? 0.9 : 0.5}"${dash} data-line="${esc(cl.line_id)}"/>`;
    }
    svg += '</svg>';
    wrap.innerHTML = svg;
    const svgEl = wrap.querySelector('#ccSvg');
    svgEl.onclick = (e) => {
      const pt = svgEl.createSVGPoint(); pt.x = e.clientX; pt.y = e.clientY;
      const loc = pt.matrixTransform(svgEl.getScreenCTM().inverse());
      const x = Math.max(0, Math.min(w, loc.x - ml)), y = Math.max(0, Math.min(h, loc.y - mt));
      if (mode === 'delete') {
        let best = null, bestD = 2.5;
        for (const cl of lines) {
          const d = cl.line_type === 'horizontal' ? Math.abs(cl.start_y - y) : Math.abs(cl.start_x - x);
          const inRange = cl.line_type === 'horizontal'
            ? (x >= Math.min(cl.start_x, cl.end_x) - 2 && x <= Math.max(cl.start_x, cl.end_x) + 2)
            : (y >= Math.min(cl.start_y, cl.end_y) - 2 && y <= Math.max(cl.start_y, cl.end_y) + 2);
          if (d < bestD && inRange) { bestD = d; best = cl; }
        }
        if (best) { lines = lines.filter((l) => l !== best); selected = null; refreshCount(); draw(); }
        return;
      }
      if (mode === 'hline') {
        const len = Math.max(5, w - Math.min(x, w - 5));
        const ln = { line_id: 'l' + Date.now().toString(36) + Math.random().toString(36).slice(2, 5), line_type: 'horizontal', writable: true, start_x: x, start_y: y, end_x: x + len, end_y: y, is_user_drawn: true, style: 'solid' };
        lines.push(ln); selected = ln.line_id; refreshCount(); draw();
        toast(`添加横线 y=${(y + mt).toFixed(1)}mm 长度 ${len.toFixed(1)}mm`);
      } else if (mode === 'vline') {
        const len = Math.max(5, h - Math.min(y, h - 5));
        const ln = { line_id: 'l' + Date.now().toString(36) + Math.random().toString(36).slice(2, 5), line_type: 'vertical', writable: false, start_x: x, start_y: y, end_x: x, end_y: y + len, is_user_drawn: true, style: 'solid' };
        lines.push(ln); selected = ln.line_id; draw();
        toast(`添加竖线 x=${(x + ml).toFixed(1)}mm 长度 ${len.toFixed(1)}mm`);
      }
    };
  };
  const writableCount = () => lines.filter((l) => l.line_type === 'horizontal' && l.writable).length;
  const refreshCount = () => { const el = $('#ccCount'); if (el) el.textContent = writableCount(); };

  modal(`<div class="modal-head"><h3>${tpl ? '编辑自定义模板' : '自由绘制模板'}</h3><button class="modal-close" data-close-modal>×</button></div>
    <div class="modal-body" style="display:block;padding:12px 16px;overflow:auto">
      <div class="tool-row">
        <input type="text" id="ccName" placeholder="模板名称" value="${esc(tpl?.name || '')}" style="height:28px;border:1px solid var(--border);border-radius:6px;padding:0 8px;width:150px">
        <div class="seg" id="ccMode"><button data-mode="hline" class="active">画横线</button><button data-mode="vline">画竖线</button><button data-mode="delete">删除线条</button></div>
        <span class="chip">单击画布添加线条（蓝色实线 = 可书写横线，灰色虚线 = 边框/分隔线；单击线条选中后可用下方按钮编辑）</span>
      </div>
      <div class="tool-row">
        <span class="chip">可书写行: <b id="ccCount">${writableCount()}</b></span>
        <button class="btn" id="ccToggleWritable">切换选中横线可写</button>
        <button class="btn" id="ccDup">复制选中行</button>
        <button class="btn" id="ccSpacing">按行距铺满书写区</button>
        <span class="chip">行距</span><input type="number" id="ccGap" value="10" step="0.5" style="width:56px;height:26px;border:1px solid var(--border);border-radius:5px;padding:0 4px">
      </div>
      <div class="draw-canvas-wrap" id="ccWrap" style="height:360px;display:block;text-align:center"></div>
    </div>
    <div class="modal-foot"><span class="chip" style="margin-right:auto">纸张 ${pw}×${ph} · 边距 上${mt}/下${mb}/左${ml}/右${mr} · 至少需要一条可书写横线</span>
      <button class="btn" data-close-modal>取消</button><button class="btn primary" id="ccSave">保存模板</button></div>`, 'preview');
  draw();
  $$('#ccMode button').forEach((b) => b.onclick = () => {
    $$('#ccMode button').forEach((x) => x.classList.remove('active'));
    b.classList.add('active'); mode = b.dataset.mode;
  });
  $('#ccToggleWritable').onclick = () => {
    const cl = lines.find((l) => l.line_id === selected);
    if (!cl || cl.line_type !== 'horizontal') { toast('请先单击选中一条横线'); return; }
    cl.writable = !cl.writable; refreshCount(); draw();
  };
  $('#ccDup').onclick = () => {
    const cl = lines.find((l) => l.line_id === selected);
    if (!cl || cl.line_type !== 'horizontal') { toast('请先单击选中一条横线'); return; }
    const gap = num($('#ccGap').value, 10);
    const copy = { ...cl, line_id: 'l' + Date.now().toString(36), start_y: cl.start_y + gap, end_y: cl.end_y + gap };
    if (copy.start_y > h) { toast('超出书写区'); return; }
    lines.push(copy); selected = copy.line_id; refreshCount(); draw();
  };
  $('#ccSpacing').onclick = () => {
    const gap = Math.max(1, num($('#ccGap').value, 10));
    lines = lines.filter((l) => !(l.line_type === 'horizontal' && l.writable));
    for (let y = gap; y <= h + 0.01; y += gap) {
      lines.push({ line_id: 'l' + Date.now().toString(36) + Math.random().toString(36).slice(2, 5), line_type: 'horizontal', writable: true, start_x: 0, start_y: Math.round(y * 100) / 100, end_x: w, end_y: Math.round(y * 100) / 100, is_user_drawn: true, style: 'solid' });
    }
    refreshCount(); draw();
  };
  $('#ccSave').onclick = async () => {
    try {
      const name = $('#ccName').value.trim();
      if (!name) { toast('请输入模板名称'); return; }
      if (!tpl && S.templates.some((t) => t.name === name)) { toast('模板名称已存在'); return; }
      const out = lines.map((cl) => ({
        ...cl,
        start_x: Math.round((cl.start_x + ml) * 1000) / 1000, start_y: Math.round((cl.start_y + mt) * 1000) / 1000,
        end_x: Math.round((cl.end_x + ml) * 1000) / 1000, end_y: Math.round((cl.end_y + mt) * 1000) / 1000,
      }));
      S.templates = arr(await API.SaveCustomTemplate(name, out, pw, ph, mt, mb, ml, mr));
      S.templateRows = arr((await API.GetBootstrap()).template_rows);
      S._tmSel = name; closeModal(); openTemplateManager(); renderPanel();
      toast('自定义模板已保存: ' + name);
    } catch (e) { toast(String(e)); }
  };
}

/* ───────────────────────── settings center ───────────────────────── */

const SETTING_CATS = [
  ['font', '字体'], ['mix', '字体混用'], ['adjust', '字符微调'], ['layout', '排版与变形'],
  ['punct', '标点'], ['pen', '笔迹'], ['axis', '坐标轴'], ['presets', '预设'], ['app', '应用'],
];

function openSettingsCenter(focus = 'font') {
  modal(`<div class="modal-head"><h3>⚙ 设置中心</h3><button class="modal-close" data-close-modal>×</button></div>
    <div class="modal-body">
      <div class="settings-nav">${SETTING_CATS.map(([id, name]) => `<button data-cat="${id}" class="${id === focus ? 'active' : ''}">${name}</button>`).join('')}</div>
      <div class="settings-page" id="settingsPage"></div>
    </div>
    <div class="modal-foot"><button class="btn" id="setSave">保存设置</button><button class="btn primary" data-close-modal>完成</button></div>`, 'preview');
  $$('.settings-nav button').forEach((b) => b.onclick = () => renderSettingsCat(b.dataset.cat));
  $('#setSave').onclick = () => API.SaveSettings().then(() => toast('设置已保存'));
  renderSettingsCat(focus);
}

function renderSettingsCat(cat) {
  $$('.settings-nav button').forEach((b) => b.classList.toggle('active', b.dataset.cat === cat));
  const page = $('#settingsPage');
  if (cat === 'font') renderCatFont(page);
  else if (cat === 'mix') renderCatMix(page);
  else if (cat === 'adjust') renderCatAdjust(page);
  else if (cat === 'layout') renderCatLayout(page);
  else if (cat === 'punct') renderCatPunct(page);
  else if (cat === 'pen') renderCatPen(page);
  else if (cat === 'axis') renderCatAxis(page);
  else if (cat === 'presets') renderCatPresets(page);
  else renderCatApp(page);
}

function renderCatFont(page) {
  page.innerHTML = `
    <div class="card-title">字体库 <span class="hint">绿色版 · 软件目录 font 文件夹</span></div>
    ${S.fonts.map((f) => `<div class="font-item ${(S.fontMix[0] && S.fontMix[0].font_name === f.name) ? 'active' : ''}" data-set-font="${esc(f.path)}">
      <div class="n">${esc(f.name)}</div><div class="m">v${f.version} · em=${f.em_size} · ${f.num_chars} 字</div>
      <button class="btn danger font-del" data-del-font="${esc(f.name)}" title="从 font 目录删除">删除</button></div>`).join('') || '<div class="hint">未发现字体，请从任意位置加载 .gfont</div>'}
    <div style="display:flex;gap:8px;margin-top:10px">
      <button class="btn primary" id="setPickFont">从任意位置加载字体</button>
      <button class="btn" id="setToMix">配置字体混用</button>
    </div>
    <p class="chip" style="margin:8px 0 0">加载后会自动复制一份到 exe 同目录的 font 文件夹；所有配置与字体均保存在 exe 所在目录。</p>
    <div class="card-title" style="margin-top:16px">字号与间距</div>
    <div class="field"><label>默认字号 mm</label><input type="number" id="setFontSize" value="${S.params.font_size}" step="0.5"></div>
    <div class="field"><label>行距 mm</label><input type="number" id="setLineSpacing" value="${S.params.line_spacing}" step="0.5"></div>
    <div class="field"><label>字间距 mm</label><input type="number" id="setCharSpacing" value="${S.params.char_spacing}" step="0.1"></div>`;
  page.querySelectorAll('[data-set-font]').forEach((el) => el.onclick = async () => { await loadFontByPath(el.dataset.setFont); renderCatFont(page); });
  page.querySelectorAll('[data-del-font]').forEach((el) => el.onclick = async (e) => { e.stopPropagation(); await deleteFont(el.dataset.delFont); renderCatFont(page); });
  $('#setPickFont').onclick = async () => { await pickFont(); renderCatFont(page); };
  $('#setToMix').onclick = () => renderSettingsCat('mix');
  const sync = async () => {
    S.params.font_size = num($('#setFontSize').value, 10);
    S.params.line_spacing = num($('#setLineSpacing').value, 15);
    S.params.char_spacing = num($('#setCharSpacing').value, 2);
    S.preview = await API.SetWriteParams(S.params); renderPanel(); renderPreview();
  };
  ['#setFontSize', '#setLineSpacing', '#setCharSpacing'].forEach((id) => $(id).onchange = sync);
}

function recalcRatios(entries) {
  const n = entries.length;
  if (!n) return;
  const base = Math.floor(100 / n), rem = 100 - base * n;
  entries.forEach((e, i) => { e.ratio = base + (i < rem ? 1 : 0); });
}
function adjustRatios(entries, changedIndex, newRatio) {
  const n = entries.length;
  if (!n) return;
  if (n === 1) { entries[0].ratio = 100; return; }
  const maxRatio = 100 - (n - 1);
  newRatio = Math.max(1, Math.min(maxRatio, Math.round(newRatio)));
  entries[changedIndex].ratio = newRatio;
  const others = entries.map((_, i) => i).filter((i) => i !== changedIndex);
  const remaining = 100 - newRatio, base = Math.floor(remaining / others.length), rem = remaining - base * others.length;
  others.forEach((idx, i) => { entries[idx].ratio = base + (i < rem ? 1 : 0); });
}

function renderCatMix(page) {
  const fonts = S.fonts.filter((f) => !S.fontMix.some((m) => m.font_name === f.name));
  page.innerHTML = `
    <div class="card-title">字体混用 <span class="hint">比例合计 100%，同字按比例随机选字体</span></div>
    <div id="mixList"></div>
    <div class="tool-row" style="margin-top:8px">
      <select id="mixAddSel" style="flex:1;height:28px;border:1px solid var(--border);border-radius:6px;padding:0 6px">${fonts.map((f) => `<option value="${esc(f.name)}">${esc(f.name)}</option>`).join('') || '<option value="">（没有更多可用字体）</option>'}</select>
      <button class="btn" id="mixAdd">＋ 添加字体</button>
    </div>
    <div class="tool-row"><span class="chip">单独字号填 0 表示使用全局字号；修改比例时其它字体会自动重新分配。</span></div>
    <div style="display:flex;gap:8px;margin-top:10px"><button class="btn primary" id="mixApply">应用混用设置</button><button class="btn" id="mixSave">应用并保存到配置</button></div>`;
  const drawList = () => {
    const box = $('#mixList');
    box.innerHTML = S.fontMix.map((m, i) => `
      <div class="mix-item">
        <span class="name" title="${esc(m.font_path || '')}">${esc(m.font_name)}</span>
        <input type="range" min="1" max="100" value="${m.ratio}" data-mix-ratio="${i}">
        <b style="width:34px;text-align:right;font-size:11px;color:var(--accent)" data-mix-label="${i}">${m.ratio}%</b>
        <span class="chip">字号</span><input type="number" step="0.5" min="0" value="${m.individual_size || 0}" data-mix-size="${i}">
        <button class="btn" data-mix-remove="${i}" title="移除">✕</button>
      </div>`).join('') || '<div class="hint">尚未配置混用字体</div>';
    box.querySelectorAll('[data-mix-ratio]').forEach((el) => el.oninput = () => {
      const i = Number(el.dataset.mixRatio);
      adjustRatios(S.fontMix, i, Number(el.value));
      box.querySelectorAll('[data-mix-ratio]').forEach((x, j) => { x.value = S.fontMix[j].ratio; });
      box.querySelectorAll('[data-mix-label]').forEach((x, j) => { x.textContent = S.fontMix[j].ratio + '%'; });
    });
    box.querySelectorAll('[data-mix-size]').forEach((el) => el.onchange = () => {
      S.fontMix[Number(el.dataset.mixSize)].individual_size = num(el.value, 0);
    });
    box.querySelectorAll('[data-mix-remove]').forEach((el) => el.onclick = () => {
      S.fontMix.splice(Number(el.dataset.mixRemove), 1);
      recalcRatios(S.fontMix);
      drawList();
    });
  };
  drawList();
  $('#mixAdd').onclick = () => {
    const name = $('#mixAddSel').value;
    if (!name) return;
    const f = S.fonts.find((x) => x.name === name);
    if (!f) return;
    S.fontMix.push({ font_name: f.name, font_path: f.path, ratio: 0, individual_size: 0 });
    recalcRatios(S.fontMix);
    renderCatMix(page);
  };
  const doApply = async (save) => {
    try {
      S.preview = await API.SetFontMix(S.fontMix);
      S.activeFont = S.fonts.find((x) => x.name === S.fontMix[0]?.font_name) || S.activeFont;
      if (save) await API.SaveSettings();
      renderPanel(); renderPreview();
      toast(save ? '混用设置已应用并保存' : '混用设置已应用');
    } catch (e) { toast(String(e)); }
  };
  $('#mixApply').onclick = () => doApply(false);
  $('#mixSave').onclick = () => doApply(true);
}

function renderCatAdjust(page) {
  const keys = Object.keys(S.charAdjust || {});
  const fontNames = S.fonts.map((f) => f.name);
  const rows = keys.map((ch) => {
    const a = S.charAdjust[ch];
    return `<tr data-adj-row="${esc(ch)}">
      <td style="font-size:16px;text-align:center">${esc(ch)}</td>
      <td><select data-adj-field="font_name">${['', ...fontNames].map((n) => `<option value="${esc(n)}" ${(a.font_name || '') === n ? 'selected' : ''}>${esc(n || '（当前字体）')}</option>`).join('')}</select></td>
      <td><input type="number" step="0.5" data-adj-field="font_size" value="${a.font_size || 0}"></td>
      <td><input type="number" step="0.05" data-adj-field="scale_x" value="${a.scale_x || 1}"></td>
      <td><input type="number" step="0.05" data-adj-field="scale_y" value="${a.scale_y || 1}"></td>
      <td><input type="number" step="0.5" data-adj-field="rotation" value="${a.rotation || 0}"></td>
      <td><input type="number" step="0.1" data-adj-field="offset_x" value="${a.offset_x || 0}"></td>
      <td><input type="number" step="0.1" data-adj-field="offset_y" value="${a.offset_y || 0}"></td>
      <td><div style="display:flex;gap:4px;white-space:nowrap"><button class="btn" style="padding:0 7px;font-size:11px" data-adj-save="${esc(ch)}">保存</button><button class="btn danger" style="padding:0 7px;font-size:11px" data-adj-del="${esc(ch)}">删</button></div></td>
    </tr>`;
  }).join('');
  page.innerHTML = `
    <div class="card-title">字符微调 <span class="hint">持久化到 font.json（与 Python 版共用）</span></div>
    <p class="chip" style="margin:0 0 8px">字体=换字体；字号仅在关闭“统一字体大小”后生效；旋转/偏移参与排版；缩放字段按原版管线仅保存不参与排版。</p>
    <div style="max-height:250px;overflow:auto;border:1px solid var(--border);border-radius:6px">
      <table class="adj-table"><thead><tr><th>字</th><th>字体</th><th>字号</th><th>胖瘦</th><th>高矮</th><th>旋转°</th><th>X偏移</th><th>Y偏移</th><th>操作</th></tr></thead>
      <tbody>${rows || '<tr><td colspan="9" style="text-align:center;color:var(--text-muted);padding:14px">暂无字符微调</td></tr>'}</tbody></table>
    </div>
    <div class="card-title" style="margin-top:14px">添加 / 更新微调</div>
    <div class="tool-row">
      <input type="text" id="adjChar" maxlength="2" placeholder="字符" style="width:56px;height:28px;border:1px solid var(--border);border-radius:6px;padding:0 6px;text-align:center">
      <select id="adjFont" style="height:28px;border:1px solid var(--border);border-radius:6px;padding:0 4px">${['', ...fontNames].map((n) => `<option value="${esc(n)}">${esc(n || '（当前字体）')}</option>`).join('')}</select>
      <input type="number" id="adjSize" value="0" step="0.5" title="字号(0=全局)" style="width:62px;height:28px;border:1px solid var(--border);border-radius:6px;padding:0 4px">
      <button class="btn primary" id="adjAdd">添加 / 更新</button>
      <button class="btn danger" id="adjClear">清空全部</button>
    </div>`;
  const collect = (tr) => {
    const ch = tr.dataset.adjRow;
    const out = { char: ch, scale_x: 1, scale_y: 1 };
    tr.querySelectorAll('[data-adj-field]').forEach((el) => {
      const f = el.dataset.adjField;
      if (f === 'font_name') out.font_name = el.value;
      else out[f] = num(el.value, 0);
    });
    if (out.font_name) out.font_path = S.fontMap[out.font_name] || '';
    return out;
  };
  const saveAdj = async (ch, adj) => {
    S.preview = await API.SetCharAdjustment(ch, adj);
    S.charAdjust = (await API.GetCharAdjustments()) || {};
    renderCatAdjust(page); renderPanel(); renderPreview(); renderTableDock();
  };
  page.querySelectorAll('[data-adj-save]').forEach((btn) => btn.onclick = async () => {
    const tr = btn.closest('tr');
    await saveAdj(btn.dataset.adjSave, collect(tr));
    toast('已保存 ' + btn.dataset.adjSave);
  });
  page.querySelectorAll('[data-adj-del]').forEach((btn) => btn.onclick = async () => {
    await saveAdj(btn.dataset.adjDel, null);
    toast('已删除微调');
  });
  $('#adjAdd').onclick = async () => {
    const ch = $('#adjChar').value.trim();
    if (!ch) { toast('请输入字符'); return; }
    const fontName = $('#adjFont').value;
    const adj = { char: ch, font_name: fontName, font_path: S.fontMap[fontName] || '', font_size: num($('#adjSize').value, 0), scale_x: 1, scale_y: 1, rotation: 0, offset_x: 0, offset_y: 0 };
    if (S.charAdjust[ch]) Object.assign(adj, { scale_x: S.charAdjust[ch].scale_x || 1, scale_y: S.charAdjust[ch].scale_y || 1, rotation: S.charAdjust[ch].rotation || 0, offset_x: S.charAdjust[ch].offset_x || 0, offset_y: S.charAdjust[ch].offset_y || 0 });
    await saveAdj(ch, adj);
    toast('已保存微调: ' + ch);
  };
  $('#adjClear').onclick = async () => {
    if (!confirm('确定清空所有字符微调吗？')) return;
    S.preview = await API.ClearCharAdjustments();
    S.charAdjust = {};
    renderCatAdjust(page); renderPanel(); renderPreview();
    toast('已清空');
  };
}

function renderCatLayout(page) {
  const lp = S.params.layout, dp = S.params.deform;
  const numField = (id, label, val, step = 0.1) => `<div class="field"><label>${label}</label><input type="number" id="${id}" value="${val}" step="${step}"></div>`;
  page.innerHTML = `
    <div class="card-title">排版间距</div>
    <div class="grid2">
      ${numField('lpCnMin', '中文字间距最小', lp.cn_char_spacing_min)}
      ${numField('lpCnMax', '中文字间距最大', lp.cn_char_spacing_max)}
      ${numField('lpEnMin', '英文字间距最小', lp.en_char_spacing_min)}
      ${numField('lpEnMax', '英文字间距最大', lp.en_char_spacing_max)}
      ${numField('lpCnSpaceMin', '中文空格宽最小', lp.cn_space_width_min)}
      ${numField('lpCnSpaceMax', '中文空格宽最大', lp.cn_space_width_max)}
      ${numField('lpEnSpaceMin', '英文空格宽最小', lp.en_space_width_min)}
      ${numField('lpEnSpaceMax', '英文空格宽最大', lp.en_space_width_max)}
      ${numField('lpTabMin', 'Tab 宽最小', lp.tab_width_min)}
      ${numField('lpTabMax', 'Tab 宽最大', lp.tab_width_max)}
      ${numField('lpIndent', '首行缩进 mm', lp.first_line_indent, 1)}
      ${numField('lpVoffMin', '垂直偏移最小', lp.vertical_offset_min, 0.01)}
      ${numField('lpVoffMax', '垂直偏移最大', lp.vertical_offset_max, 0.01)}
      ${numField('lpFirstMin', '首字偏移最小', lp.first_char_offset_min)}
      ${numField('lpFirstMax', '首字偏移最大', lp.first_char_offset_max)}
      <div class="field"><label>路径规划</label><select id="lpPathMode">${['bow', 'zigzag', 'smart'].map((m) => `<option value="${m}" ${lp.path_mode === m ? 'selected' : ''}>${({ bow: '弓字型', zigzag: '之字型', smart: '智能' })[m]}</option>`).join('')}</select></div>
    </div>
    <div class="tool-row" style="margin-top:6px">
      <label><input type="checkbox" id="lpIndentEn" ${lp.first_line_indent_enabled ? 'checked' : ''}> 启用首行缩进</label>
      <label><input type="checkbox" id="lpSmart" ${lp.smart_offset_enabled ? 'checked' : ''}> 智能偏移（同向）</label>
      <label><input type="checkbox" id="lpFirstNoAlign" ${lp.first_char_no_align ? 'checked' : ''}> 首字不对齐</label>
    </div>
    <div class="card-title" style="margin-top:14px">字体变形参数 <span class="hint">与原版一致：持久化保存，供后续算法使用</span></div>
    <div class="grid2">
      ${numField('dfFat', '随机胖瘦 %', dp.char_fat_thin, 1)}
      ${numField('dfTall', '随机高矮 %', dp.char_tall_short, 1)}
      ${numField('dfRot', '随机旋转 °', dp.char_rotation, 0.1)}
      ${numField('dfStroke', '笔画变形幅度', dp.stroke_deform, 0.05)}
      ${numField('dfShapeLv', '字形变形幅度(0-7)', dp.shape_deform_level, 1)}
      <div class="field"><label>基础变形开关</label><input type="checkbox" id="dfBasic" ${dp.basic_deform_enabled ? 'checked' : ''}></div>
      <div class="field"><label>字形变形开关</label><input type="checkbox" id="dfShape" ${dp.shape_deform_enabled ? 'checked' : ''}></div>
      <div class="field"><label>随机删除小尾巴</label><input type="checkbox" id="dfTail" ${dp.random_remove_tail ? 'checked' : ''}></div>
    </div>
    <div class="tool-row" style="margin-top:8px"><button class="btn primary" id="lpApply">应用排版与变形参数</button></div>`;
  $('#lpApply').onclick = async () => {
    Object.assign(lp, {
      cn_char_spacing_min: num($('#lpCnMin').value, 0.5), cn_char_spacing_max: num($('#lpCnMax').value, 1.2),
      en_char_spacing_min: num($('#lpEnMin').value, 0.3), en_char_spacing_max: num($('#lpEnMax').value, 1.0),
      cn_space_width_min: num($('#lpCnSpaceMin').value, 5), cn_space_width_max: num($('#lpCnSpaceMax').value, 7),
      en_space_width_min: num($('#lpEnSpaceMin').value, 1.5), en_space_width_max: num($('#lpEnSpaceMax').value, 3.5),
      tab_width_min: num($('#lpTabMin').value, 8), tab_width_max: num($('#lpTabMax').value, 12),
      first_line_indent: num($('#lpIndent').value, 16), first_line_indent_enabled: $('#lpIndentEn').checked,
      smart_offset_enabled: $('#lpSmart').checked, path_mode: $('#lpPathMode').value,
      first_char_no_align: $('#lpFirstNoAlign').checked,
      first_char_offset_min: num($('#lpFirstMin').value, 0), first_char_offset_max: num($('#lpFirstMax').value, 5),
      vertical_offset_min: num($('#lpVoffMin').value, 0), vertical_offset_max: num($('#lpVoffMax').value, 0.15),
    });
    Object.assign(dp, {
      char_fat_thin: num($('#dfFat').value, 100), char_tall_short: num($('#dfTall').value, 100),
      char_rotation: num($('#dfRot').value, 0), stroke_deform: num($('#dfStroke').value, 0),
      shape_deform_level: Math.round(num($('#dfShapeLv').value, 3)),
      basic_deform_enabled: $('#dfBasic').checked, shape_deform_enabled: $('#dfShape').checked,
      random_remove_tail: $('#dfTail').checked,
    });
    S.preview = await API.SetWriteParams(S.params);
    renderPanel(); renderPreview(); renderTableDock();
    toast('排版与变形参数已应用');
  };
}

function renderCatPunct(page) {
  const rules = S.params.punct_settings?.rules || {};
  const keys = Object.keys(rules);
  page.innerHTML = `
    <div class="card-title">标点符号特殊处理 <span class="hint">缩放 + 垂直对齐（横线 / 方格 / 表格均生效，优先于主页所选对齐）</span></div>
    <div class="tool-row">
      <input type="text" id="ptChar" maxlength="2" placeholder="标点" style="width:56px;height:28px;border:1px solid var(--border);border-radius:6px;padding:0 6px;text-align:center">
      <input type="number" id="ptScale" value="1" step="0.05" min="0.1" max="2" style="width:66px;height:28px;border:1px solid var(--border);border-radius:6px;padding:0 4px">
      <select id="ptAlign" style="height:28px;border:1px solid var(--border);border-radius:6px;padding:0 4px">
        <option value="0">底部对齐</option><option value="1">垂直居中</option><option value="2">顶部对齐</option>
      </select>
      <button class="btn primary" id="ptAdd">添加 / 更新规则</button>
    </div>
    <div style="max-height:340px;overflow:auto;border:1px solid var(--border);border-radius:6px">
      <table class="adj-table"><thead><tr><th>标点</th><th>缩放倍数</th><th>对齐方式</th><th></th></tr></thead><tbody>
      ${keys.map((ch) => `<tr data-punct-row="${esc(ch)}">
        <td style="font-size:16px;text-align:center">${esc(ch)}</td>
        <td><input type="number" step="0.05" min="0.1" max="2" data-punct-scale value="${rules[ch].scale}"></td>
        <td><select data-punct-align>${[['0', '底部对齐'], ['1', '垂直居中'], ['2', '顶部对齐']].map(([v, l]) => `<option value="${v}" ${rules[ch].alignment == v ? 'selected' : ''}>${l}</option>`).join('')}</select></td>
        <td style="white-space:nowrap"><button class="btn" data-punct-edit style="margin-right:6px">编辑</button><button class="btn danger" data-punct-del>删除</button></td>
      </tr>`).join('')}
      </tbody></table>
    </div>
    <div class="tool-row" style="margin-top:8px"><button class="btn primary" id="ptApply">应用标点设置</button></div>`;
  page.querySelectorAll('[data-punct-edit]').forEach((btn) => btn.onclick = () => {
    const ch = btn.closest('tr').dataset.punctRow;
    const rule = rules[ch];
    if (!rule) return;
    $('#ptChar').value = ch;
    $('#ptScale').value = rule.scale;
    $('#ptAlign').value = String(rule.alignment ?? 0);
    $('#ptChar').focus();
    toast('已载入「' + ch + '」，修改后点「添加 / 更新规则」保存');
  });
  page.querySelectorAll('[data-punct-del]').forEach((btn) => btn.onclick = async () => {
    const ch = btn.closest('tr').dataset.punctRow;
    delete rules[ch];
    S.params.punct_settings = { rules };
    S.preview = await API.SetWriteParams(S.params); renderCatPunct(page); renderPreview();
  });
  $('#ptAdd').onclick = async () => {
    const ch = $('#ptChar').value.trim();
    if (!ch) { toast('请输入标点字符'); return; }
    rules[ch] = { scale: num($('#ptScale').value, 1), alignment: Number($('#ptAlign').value) };
    S.params.punct_settings = { rules };
    S.preview = await API.SetWriteParams(S.params); renderCatPunct(page); renderPreview();
    toast('已添加标点规则: ' + ch);
  };
  $('#ptApply').onclick = async () => {
    S.params.punct_settings = { rules };
    S.preview = await API.SetWriteParams(S.params);
    renderCatPunct(page); renderPanel(); renderPreview(); renderTableDock();
    toast('标点设置已应用');
  };
}

function renderCatPen(page) {
  const p = S.params, st = S.boot.settings;
  const f = (id, label, val, step = 0.1) => `<div class="field"><label>${label}</label><input type="number" id="${id}" value="${val}" step="${step}"></div>`;
  page.innerHTML = `
    <div class="card-title">笔迹参数</div>
    <div class="grid2">
      ${f('spSpeed', '书写速度 mm/min', p.speed, 100)}
      ${f('spZSpeed', 'Z 轴速度 mm/min', p.z_speed, 10)}
      ${f('spDownZ', '落笔 Z', p.pen_down_z, 0.1)}
      ${f('spUpZ', '抬笔 Z', p.pen_up_z, 0.1)}
      ${f('spTiltMin', '倾斜最小 °', p.tilt_angle_min, 0.1)}
      ${f('spTiltMax', '倾斜最大 °', p.tilt_angle_max, 0.1)}
      ${f('spFontSize', '字号 mm', p.font_size, 0.5)}
      ${f('spLineSpacing', '行距 mm', p.line_spacing, 0.5)}
    </div>
    <div class="tool-row"><label><input type="checkbox" id="spZSpeedEn" ${p.z_speed_enabled ? 'checked' : ''}> 启用 Z 轴速度</label>
      <label><input type="checkbox" id="spUnified" ${p.unified_font_size ? 'checked' : ''}> 统一字体大小</label></div>
    <div class="card-title" style="margin-top:14px">书写与显示</div>
    <div class="grid2">
      <div class="field"><label>垂直对齐</label><select id="spVAlign">${[['0', '底部对齐'], ['1', '垂直居中'], ['2', '顶部对齐']].map(([v, l]) => `<option value="${v}" ${Number(st.vertical_alignment || 0) === Number(v) ? 'selected' : ''}>${l}</option>`).join('')}</select></div>
      <div class="field"><label>自动删除空白页</label><input type="checkbox" id="spAutoDelBlank" ${st.auto_delete_blank_pages ? 'checked' : ''}></div>
      <div class="field"><label>自动设置书写原点</label><input type="checkbox" id="spAutoOrigin" ${st.auto_set_origin ? 'checked' : ''}></div>
      <div class="field"><label>旋转共用同一原点</label><input type="checkbox" id="spSameOrigin" ${st.same_origin_for_rotation ? 'checked' : ''}></div>
    </div>
    <div class="tool-row" style="margin-top:8px"><button class="btn primary" id="spApply">应用笔迹与书写设置</button></div>`;
  $('#spApply').onclick = async () => {
    Object.assign(p, {
      speed: Math.round(num($('#spSpeed').value, 8000)), z_speed: Math.round(num($('#spZSpeed').value, 300)),
      pen_down_z: num($('#spDownZ').value, 5), pen_up_z: num($('#spUpZ').value, 0),
      tilt_angle_min: num($('#spTiltMin').value, 0), tilt_angle_max: num($('#spTiltMax').value, 0),
      font_size: num($('#spFontSize').value, 10), line_spacing: num($('#spLineSpacing').value, 15),
      z_speed_enabled: $('#spZSpeedEn').checked, unified_font_size: $('#spUnified').checked,
    });
    try {
      await API.SetAppSetting('vertical_alignment', num($('#spVAlign').value, 0));
      await API.SetAppSetting('auto_delete_blank_pages', $('#spAutoDelBlank').checked);
      await API.SetAppSetting('auto_set_origin', $('#spAutoOrigin').checked);
      await API.SetAppSetting('same_origin_for_rotation', $('#spSameOrigin').checked);
      const b = await API.GetBootstrap();
      S.boot = b; S.params = b.settings.write_params;
      S.preview = await API.SetWriteParams(S.params);
      renderPanel(); renderPreview(); renderTableDock();
      toast('笔迹与书写设置已应用');
    } catch (e) { toast(String(e)); }
  };
}

function renderCatAxis(page) {
  page.innerHTML = `
    <div class="card-title">坐标轴方向 <span class="hint">映射仅交换/翻转轴，自反</span></div>
    <div class="field"><label>向上轴</label><select id="axUp">${['Y+', 'Y-', 'X+', 'X-'].map((v) => `<option ${S.axis.up === v ? 'selected' : ''}>${v}</option>`).join('')}</select></div>
    <div class="field"><label>向右轴</label><select id="axRight">${['X+', 'X-', 'Y+', 'Y-'].map((v) => `<option ${S.axis.right === v ? 'selected' : ''}>${v}</option>`).join('')}</select></div>
    <div class="field"><label>Z 轴反转</label><input type="checkbox" id="axInvZ" ${S.axis.invert_z ? 'checked' : ''}></div>
    <p class="chip" style="line-height:1.7">默认 Y+ 向上时，纸面 Y 会被取反，导出 G-code 出现负 Y 属正常现象。</p>
    <button class="btn primary" id="axApply">应用坐标轴</button>`;
  $('#axApply').onclick = async () => {
    S.axis = { up: $('#axUp').value, right: $('#axRight').value, invert_z: $('#axInvZ').checked };
    S.preview = await API.SetAxisConfig(S.axis);
    renderPanel(); renderPreview(); renderTableDock();
    toast('坐标轴已应用');
  };
}

function renderCatPresets(page) {
  page.innerHTML = `
    <div class="card-title">笔迹参数预设 <span class="hint">内置预设随启动写入 SQLite</span></div>
    <div class="tool-row">
      <input type="text" id="psName" placeholder="自定义预设名称" style="flex:1;height:28px;border:1px solid var(--border);border-radius:6px;padding:0 8px">
      <button class="btn primary" id="psSave">保存当前参数为预设</button>
    </div>
    <div style="max-height:360px;overflow:auto;border:1px solid var(--border);border-radius:6px">
      <table class="adj-table"><thead><tr><th>名称</th><th>分类</th><th>来源</th><th>操作</th></tr></thead><tbody>
      ${S.presets.map((p) => `<tr><td>${esc(p.name)}</td><td>${esc(p.category)}</td><td>${p.is_builtin ? '内置' : '自定义'}</td>
        <td style="display:flex;gap:4px"><button class="btn" data-ps-apply="${esc(p.name)}">应用</button>${p.is_builtin ? '' : `<button class="btn danger" data-ps-del="${esc(p.name)}">删除</button>`}</td></tr>`).join('')}
      </tbody></table>
    </div>`;
  page.querySelectorAll('[data-ps-apply]').forEach((btn) => btn.onclick = async () => {
    try {
      await API.ApplyPreset(btn.dataset.psApply);
      const b = await API.GetBootstrap();
      S.boot = b; S.params = b.settings.write_params;
      S.preview = await API.SetWriteParams(S.params);
      renderPanel(); renderPreview(); renderTableDock(); renderCatPresets(page);
      toast('已应用预设: ' + btn.dataset.psApply);
    } catch (e) { toast(String(e)); }
  });
  page.querySelectorAll('[data-ps-del]').forEach((btn) => btn.onclick = async () => {
    if (!confirm(`删除预设“${btn.dataset.psDel}”？`)) return;
    try { S.presets = arr(await API.DeletePreset(btn.dataset.psDel)); renderCatPresets(page); renderPanel(); toast('已删除'); }
    catch (e) { toast(String(e)); }
  });
  $('#psSave').onclick = async () => {
    const name = $('#psName').value.trim();
    if (!name) { toast('请输入预设名称'); return; }
    try { S.presets = arr(await API.SavePreset(name)); renderCatPresets(page); renderPanel(); toast('已保存预设: ' + name); }
    catch (e) { toast(String(e)); }
  };
}

function renderCatApp(page) {
  const dirs = S.boot?.data_dirs || {};
  page.innerHTML = `
    <div class="card-title">文件与数据</div>
    <div class="card">
      <div class="field"><label>配置文件</label><span class="chip">${esc(dirs.settings || '')}</span></div>
      <div class="field"><label>字符微调</label><span class="chip">${esc(dirs.char_adjust || '')}</span></div>
      <div class="field"><label>模板/预设库</label><span class="chip">${esc(dirs.database || '')}</span></div>
      <div class="field"><label>字体目录</label><span class="chip">${esc(dirs.fonts || '')}</span></div>
      <div style="display:flex;gap:8px;margin-top:10px;flex-wrap:wrap">
        <button class="btn primary" id="apSaveCfg">保存配置到 setting.ini</button>
        <button class="btn" id="apReloadCfg">重新载入配置</button>
        <button class="btn" id="apMissing">缺字替换</button>
        <button class="btn" id="apLog">导出日志</button>
        <button class="btn" id="apAbout">关于</button>
      </div>
    </div>`;
  $('#apSaveCfg').onclick = () => API.SaveSettings().then(() => toast('设置已保存'));
  $('#apReloadCfg').onclick = async () => { await API.ReloadSettings(); closeModal(); boot(); toast('配置已重载'); };
  $('#apMissing').onclick = openMissingChars;
  $('#apLog').onclick = exportLogFlow;
  $('#apAbout').onclick = showAbout;
}

boot();
