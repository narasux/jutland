#!/usr/bin/env python3
"""Local browser tool for marking where a missile sprite splits into sustainer + booster."""

from __future__ import annotations

import argparse
import json
import mimetypes
import webbrowser
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import urlparse

from PIL import Image

DEFAULT_DIR = Path("resources/images/bullets/missiles")

HTML = r"""<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Jutland 导弹分离点标记</title>
  <style>
    :root {
      color-scheme: dark;
      --bg: #111318;
      --panel: #1b1f27;
      --line: #343b48;
      --text: #e8edf5;
      --muted: #9ba7b8;
      --accent: #65b7ff;
      --warn: #ffb454;
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      background: var(--bg);
      color: var(--text);
      font: 14px/1.45 -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
    }
    header {
      padding: 14px 18px;
      border-bottom: 1px solid var(--line);
      background: var(--panel);
    }
    h1 { margin: 0 0 4px; font-size: 18px; }
    .subtitle { color: var(--muted); }
    .toolbar {
      display: flex;
      flex-wrap: wrap;
      gap: 10px;
      align-items: center;
      padding: 12px 18px;
      border-bottom: 1px solid var(--line);
      background: #151922;
    }
    .toolbar label { color: var(--muted); }
    button, select, input {
      border: 1px solid var(--line);
      border-radius: 5px;
      background: #222834;
      color: var(--text);
      padding: 6px 9px;
      font: inherit;
    }
    button { cursor: pointer; }
    button:hover { border-color: var(--accent); }
    button.primary { background: #1d4f78; border-color: #2c76ad; }
    input[type="range"] { width: 120px; padding: 0; }
    main {
      display: grid;
      grid-template-columns: minmax(0, 1fr) 360px;
      gap: 14px;
      padding: 14px 18px 24px;
    }
    @media (max-width: 980px) {
      main { grid-template-columns: minmax(0, 1fr); }
    }
    .panel {
      min-width: 0;
      border: 1px solid var(--line);
      border-radius: 7px;
      background: var(--panel);
      padding: 12px;
    }
    .canvas-panel { overflow: auto; }
    #stage {
      position: relative;
      display: inline-block;
      line-height: 0;
      background:
        linear-gradient(45deg, #202631 25%, transparent 25%) 0 0 / 18px 18px,
        linear-gradient(-45deg, #202631 25%, transparent 25%) 0 9px / 18px 18px,
        linear-gradient(45deg, transparent 75%, #202631 75%) 9px -9px / 18px 18px,
        linear-gradient(-45deg, transparent 75%, #202631 75%) -9px 0 / 18px 18px,
        #171b23;
    }
    #sprite {
      display: block;
      image-rendering: pixelated;
      cursor: crosshair;
      user-select: none;
    }
    #rearShade {
      position: absolute;
      left: 0;
      right: 0;
      background: rgba(255, 114, 114, 0.22);
      pointer-events: none;
      display: none;
    }
    #splitLines {
      position: absolute;
      inset: 0;
      pointer-events: none;
    }
    .split-line {
      position: absolute;
      left: 0;
      right: 0;
      height: 0;
      border-top: 2px dashed #ff7272;
    }
    .split-line span {
      position: absolute;
      right: 4px;
      top: -20px;
      padding: 1px 6px;
      border-radius: 4px;
      background: rgba(0, 0, 0, 0.72);
      color: #ffb4b4;
      font-size: 12px;
      white-space: nowrap;
    }
    .split-inputs { display: grid; gap: 6px; margin: 8px 0 12px; }
    .split-inputs label { display: flex; align-items: center; gap: 6px; color: var(--muted); }
    .split-inputs input { width: 80px; }
    .rows { display: grid; gap: 6px; margin-bottom: 12px; }
    .rows b { color: var(--accent); font-variant-numeric: tabular-nums; }
    .previews { display: grid; grid-template-columns: 1fr 1fr; gap: 10px; margin-bottom: 12px; }
    figure { margin: 0; }
    figcaption { color: var(--muted); font-size: 12px; margin-bottom: 4px; }
    canvas {
      display: block;
      max-width: 100%;
      border: 1px solid var(--line);
      border-radius: 4px;
      background: #0d1015;
    }
    .list-head { color: var(--muted); margin: 10px 0 6px; }
    #markedList { list-style: none; margin: 0 0 12px; padding: 0; display: grid; gap: 5px; }
    #markedList li {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 8px;
      padding: 5px 8px;
      border: 1px solid var(--line);
      border-radius: 5px;
      background: #202530;
      cursor: pointer;
    }
    #markedList li.current { border-color: var(--accent); }
    #markedList li .value { color: var(--muted); font-variant-numeric: tabular-nums; }
    #markedList li button {
      padding: 1px 7px;
      color: var(--muted);
      background: transparent;
    }
    textarea {
      width: 100%;
      min-height: 150px;
      resize: vertical;
      border: 1px solid var(--line);
      border-radius: 5px;
      background: #0d1015;
      color: #cfe6ff;
      padding: 8px;
      font: 12px/1.5 ui-monospace, SFMono-Regular, Menlo, monospace;
    }
    .status { color: var(--muted); }
    .status.warn { color: var(--warn); }
  </style>
</head>
<body>
<header>
  <h1>导弹分离点标记</h1>
  <div class="subtitle">
    点击弹体上要切断的位置（最多 3 条分离线），导出 <code>configs/bullets.json5</code> 的 <code>sections</code>。
    上方是弹头，下方是助推器；三级导弹标 3 条线，得到 4 段。
  </div>
</header>
<div class="toolbar">
  <label>导弹 <select id="picker"></select></label>
  <label>倍率 <input id="zoom" type="range" min="2" max="12" step="1" value="6"><span id="zoomLabel">6x</span></label>
  <label>弹头方向
    <select id="bow">
      <option value="top">在上方</option>
      <option value="bottom">在下方</option>
    </select>
  </label>
  <button id="copyAll" class="primary">复制全部 JSON</button>
  <button id="copyOne">复制当前 JSON</button>
  <button id="noSplit">不需要标记</button>
  <button id="removeSplit">删除最后一条线</button>
  <button id="clearOne">清除当前</button>
  <span id="status" class="status"></span>
</div>
<main>
  <section class="panel canvas-panel">
    <div id="stage">
      <img id="sprite" alt="" />
      <div id="rearShade"></div>
      <div id="splitLines"></div>
    </div>
  </section>
  <aside class="panel">
    <div class="rows">
      <div>尺寸：<b id="metaSize">-</b></div>
      <div>分离线：<b id="metaSplit">未标记</b></div>
      <div>分段：<b id="metaSections">-</b></div>
      <div>第一段：<b id="metaFront">-</b></div>
      <div>最后一段：<b id="metaRear">-</b></div>
    </div>
    <div id="splitInputs" class="split-inputs"></div>
    <div class="previews">
      <figure>
        <figcaption id="frontCaption">第一段（弹头）</figcaption>
        <canvas id="frontPreview"></canvas>
      </figure>
      <figure>
        <figcaption id="rearCaption">最后一段（第一级）</figcaption>
        <canvas id="rearPreview"></canvas>
      </figure>
    </div>
    <div class="list-head">已处理 <span id="markedCount">0/0</span></div>
    <ul id="markedList"></ul>
    <textarea id="export" readonly placeholder="标记后这里生成全部导弹的 JSON"></textarea>
  </aside>
</main>
<script>
const meta = __META__;
const storageKey = "jutland-missile-split-marker:v1";
const images = meta.images;
const state = { index: 0, zoom: 6, bow: "top", marks: {}, noSplit: {} };
const MAX_SPLITS = 3;
try {
  const saved = JSON.parse(localStorage.getItem(storageKey) || "{}");
  if (Number.isInteger(saved.index)) state.index = saved.index;
  if (Number.isFinite(saved.zoom)) state.zoom = saved.zoom;
  if (saved.bow === "top" || saved.bow === "bottom") state.bow = saved.bow;
  if (saved.marks && typeof saved.marks === "object") state.marks = saved.marks;
  if (saved.noSplit && typeof saved.noSplit === "object") state.noSplit = saved.noSplit;
} catch (err) {
  console.warn("failed to restore local marks", err);
}
state.index = Math.max(0, Math.min(state.index, images.length - 1));

const picker = document.getElementById("picker");
const zoom = document.getElementById("zoom");
const zoomLabel = document.getElementById("zoomLabel");
const bow = document.getElementById("bow");
const sprite = document.getElementById("sprite");
const stage = document.getElementById("stage");
const rearShade = document.getElementById("rearShade");
const splitLines = document.getElementById("splitLines");
const splitInputs = document.getElementById("splitInputs");
const metaSections = document.getElementById("metaSections");
const frontCaption = document.getElementById("frontCaption");
const rearCaption = document.getElementById("rearCaption");
const metaSize = document.getElementById("metaSize");
const metaSplit = document.getElementById("metaSplit");
const metaFront = document.getElementById("metaFront");
const metaRear = document.getElementById("metaRear");
const markedCount = document.getElementById("markedCount");
const markedList = document.getElementById("markedList");
const exportBox = document.getElementById("export");
const status = document.getElementById("status");
const frontPreview = document.getElementById("frontPreview");
const rearPreview = document.getElementById("rearPreview");
const noSplitButton = document.getElementById("noSplit");

function current() {
  return images[state.index];
}

function save() {
  localStorage.setItem(storageKey, JSON.stringify(state));
}

function fmt(value) {
  return Number(value.toFixed(3));
}

// marksOf 返回该贴图的分离线像素 y，兼容旧版保存的单个数字。
function marksOf(image) {
  const raw = state.marks[image.path];
  const values = Array.isArray(raw) ? raw : Number.isFinite(raw) ? [raw] : [];
  return values.filter(Number.isFinite).sort((a, b) => a - b).slice(0, MAX_SPLITS);
}

function isNoSplit(image) {
  return state.noSplit[image.path] === true;
}

function isProcessed(image) {
  return marksOf(image).length > 0 || isNoSplit(image);
}

// cutData 返回物理 y、鼻到尾的分段比例，以及每段的像素区间。
// 弹头在下方时，鼻到尾的顺序与 y 升序相反，所以边界从图片底部往回排。
function cutData(image) {
  const marks = marksOf(image);
  const boundaries = state.bow === "top"
    ? [0, ...marks, image.height]
    : [image.height, ...marks.slice().sort((a, b) => b - a), 0];
  const sections = [];
  const segments = [];
  for (let i = 0; i < boundaries.length - 1; i++) {
    const a = boundaries[i];
    const b = boundaries[i + 1];
    sections.push(fmt(Math.abs(b - a) / image.height));
    segments.push({ y: Math.min(a, b), h: Math.abs(b - a) });
  }
  return { marks, sections, segments };
}

function setMark(y) {
  const image = current();
  const clamped = Math.max(1, Math.min(image.height - 1, Math.round(y)));
  const marks = marksOf(image);
  if (marks.length < MAX_SPLITS) {
    marks.push(clamped);
  } else {
    // 已有三条线时，点击替换离点击位置最近的一条，避免无限叠加。
    let nearest = 0;
    for (let i = 1; i < marks.length; i++) {
      if (Math.abs(marks[i] - clamped) < Math.abs(marks[nearest] - clamped)) nearest = i;
    }
    marks[nearest] = clamped;
  }
  marks.sort((a, b) => a - b);
  state.marks[image.path] = marks;
  delete state.noSplit[image.path];
  save();
  render();
}

function removeLastSplit() {
  const image = current();
  const marks = marksOf(image);
  marks.pop();
  if (marks.length) state.marks[image.path] = marks;
  else delete state.marks[image.path];
  save();
  render();
}

function setNoSplit() {
  const image = current();
  if (isNoSplit(image)) {
    delete state.noSplit[image.path];
  } else {
    state.noSplit[image.path] = true;
    delete state.marks[image.path];
  }
  save();
  render();
}

function clearCurrent() {
  const image = current();
  delete state.marks[image.path];
  delete state.noSplit[image.path];
  save();
  render();
}

function setStatus(text, warn = false) {
  status.textContent = text;
  status.className = warn ? "status warn" : "status";
  if (text) {
    window.clearTimeout(setStatus.timer);
    setStatus.timer = window.setTimeout(() => {
      status.textContent = "";
      status.className = "status";
    }, 4000);
  }
}

function itemData(image) {
  const noSplit = isNoSplit(image);
  const data = {
    image: image.file,
    imagePath: image.path,
    width: image.width,
    height: image.height,
    bow: state.bow,
    noSplit,
  };
  const { marks, sections } = cutData(image);
  if (!noSplit && marks.length > 0) {
    data.splitY = marks[0];
    data.splitYs = marks;
    data.sections = sections;
  }
  return data;
}

function allData() {
  const out = {};
  for (const image of images) {
    if (!isProcessed(image)) continue;
    out[image.name] = itemData(image);
  }
  return out;
}

function currentJSON() {
  return JSON.stringify(itemData(current()), null, 2);
}

function allJSON() {
  return JSON.stringify(allData(), null, 2);
}

function renderPicker() {
  picker.innerHTML = "";
  images.forEach((image, index) => {
    const option = document.createElement("option");
    let suffix = "";
    if (isNoSplit(image)) suffix = "（不需要标记）";
    else if (marksOf(image).length > 0) suffix = " ✓";
    option.value = String(index);
    option.textContent = image.file + suffix;
    picker.appendChild(option);
  });
  picker.value = String(state.index);
}

function renderStage() {
  const image = current();
  if (sprite.dataset.index !== String(state.index)) {
    sprite.dataset.index = String(state.index);
    sprite.src = `/image?i=${state.index}`;
  }
  sprite.style.width = `${image.width * state.zoom}px`;
}

function renderSplitInputs(image, marks) {
  splitInputs.innerHTML = "";
  marks.forEach((y, index) => {
    const label = document.createElement("label");
    label.textContent = `分离 ${index + 1} `;
    const input = document.createElement("input");
    input.type = "number";
    input.min = "1";
    input.max = String(image.height - 1);
    input.step = "1";
    input.value = String(Math.round(y));
    input.addEventListener("change", () => {
      const next = marksOf(image);
      next[index] = Math.max(1, Math.min(image.height - 1, Number(input.value) || 1));
      next.sort((a, b) => a - b);
      state.marks[image.path] = next;
      delete state.noSplit[image.path];
      save();
      render();
    });
    label.appendChild(input);
    splitInputs.appendChild(label);
  });
}

function renderOverlay() {
  const image = current();
  const { marks, sections } = cutData(image);
  const hasMark = marks.length > 0 && !isNoSplit(image);
  splitLines.innerHTML = "";
  rearShade.style.display = hasMark ? "block" : "none";
  if (isNoSplit(image)) {
    metaSplit.textContent = "整弹飞行（不需要标记）";
    metaSections.textContent = "-";
    metaFront.textContent = "-";
    metaRear.textContent = "-";
    splitInputs.innerHTML = "";
    return;
  }
  if (!hasMark) {
    metaSplit.textContent = "未标记";
    metaSections.textContent = "-";
    metaFront.textContent = "-";
    metaRear.textContent = "-";
    splitInputs.innerHTML = "";
    return;
  }
  metaSplit.textContent = marks.map(y => `${y}px`).join(" / ");
  metaSections.textContent = sections.map(value => `${(value * 100).toFixed(1)}%`).join(" / ");
  metaFront.textContent = `${(sections[0] * 100).toFixed(1)}%`;
  metaRear.textContent = `${(sections[sections.length - 1] * 100).toFixed(1)}%`;
  renderSplitInputs(image, marks);

  // 每条红线是一级分离点；红色半透明区域表示最终会被抛掉的尾段。
  marks.forEach((y, index) => {
    const line = document.createElement("div");
    line.className = "split-line";
    line.style.top = `${(y / image.height) * 100}%`;
    const label = document.createElement("span");
    label.textContent = `分离 ${index + 1}`;
    line.appendChild(label);
    splitLines.appendChild(line);
  });
  if (state.bow === "top") {
    const top = marks[marks.length - 1];
    rearShade.style.top = `${(top / image.height) * 100}%`;
    rearShade.style.height = `${((image.height - top) / image.height) * 100}%`;
  } else {
    const top = marks[0];
    rearShade.style.top = "0";
    rearShade.style.height = `${(top / image.height) * 100}%`;
  }
}

function drawPart(canvas, sourceY, sourceH) {
  const image = current();
  const maxH = 180;
  const scale = Math.max(1, Math.min(3, maxH / sourceH));
  canvas.width = Math.max(1, Math.round(image.width * scale));
  canvas.height = Math.max(1, Math.round(sourceH * scale));
  const ctx = canvas.getContext("2d");
  ctx.imageSmoothingEnabled = false;
  ctx.clearRect(0, 0, canvas.width, canvas.height);
  if (!sprite.complete || !sprite.naturalWidth) return;
  ctx.drawImage(sprite, 0, sourceY, image.width, sourceH, 0, 0, canvas.width, canvas.height);
}

function clearCanvas(canvas) {
  canvas.width = 1;
  canvas.height = 1;
}

function renderPreviews() {
  const image = current();
  const { marks, sections, segments } = cutData(image);
  if (marks.length === 0 || isNoSplit(image)) {
    clearCanvas(frontPreview);
    clearCanvas(rearPreview);
    frontCaption.textContent = "第一段（弹头）";
    rearCaption.textContent = "最后一段（第一级）";
    return;
  }
  const first = segments[0];
  const last = segments[segments.length - 1];
  drawPart(frontPreview, first.y, first.h);
  drawPart(rearPreview, last.y, last.h);
  frontCaption.textContent = `第一段（弹头，${(sections[0] * 100).toFixed(1)}%）`;
  rearCaption.textContent = `最后一段（第一级，${(sections[sections.length - 1] * 100).toFixed(1)}%）`;
}

function renderList() {
  markedList.innerHTML = "";
  let processed = 0;
  images.forEach((image, index) => {
    const noSplit = isNoSplit(image);
    if (isProcessed(image)) processed += 1;
    const item = document.createElement("li");
    if (index === state.index) item.className = "current";
    const label = document.createElement("span");
    label.textContent = image.file;
    const value = document.createElement("span");
    value.className = "value";
    if (noSplit) {
      value.textContent = "不需要标记";
    } else if (marksOf(image).length > 0) {
      const { marks, sections } = cutData(image);
      value.textContent = `${marks.length} 条线 · ${sections.map(v => `${(v * 100).toFixed(1)}%`).join(" / ")}`;
    } else {
      value.textContent = "未标记";
    }
    const remove = document.createElement("button");
    remove.textContent = "×";
    remove.title = "清除该导弹的标记";
    remove.disabled = !isProcessed(image);
    remove.addEventListener("click", (event) => {
      event.stopPropagation();
      delete state.marks[image.path];
      delete state.noSplit[image.path];
      save();
      render();
    });
    item.addEventListener("click", () => {
      state.index = index;
      save();
      render();
    });
    item.append(label, value, remove);
    markedList.appendChild(item);
  });
  markedCount.textContent = `${processed}/${images.length}`;
}

async function copyText(text, okMessage) {
  if (!text) {
    setStatus("还没有任何已处理的导弹", true);
    return;
  }
  try {
    await navigator.clipboard.writeText(text);
    setStatus(okMessage);
  } catch (err) {
    exportBox.focus();
    exportBox.select();
    document.execCommand("copy");
    setStatus(okMessage + "（已回退到手动复制）");
  }
}

function renderExport() {
  exportBox.value = allJSON();
}

function render() {
  renderPicker();
  renderStage();
  renderOverlay();
  renderPreviews();
  renderList();
  renderExport();
  zoomLabel.textContent = `${state.zoom}x`;
  const image = current();
  metaSize.textContent = `${image.width} × ${image.height}`;
  noSplitButton.textContent = isNoSplit(image) ? "取消不需要标记" : "不需要标记";
}

sprite.addEventListener("load", () => {
  renderPreviews();
});

sprite.addEventListener("click", (event) => {
  const rect = sprite.getBoundingClientRect();
  if (!rect.height) return;
  const y = ((event.clientY - rect.top) / rect.height) * current().height;
  setMark(y);
});

picker.addEventListener("change", () => {
  state.index = Number(picker.value);
  save();
  render();
});

zoom.addEventListener("input", () => {
  state.zoom = Number(zoom.value);
  save();
  render();
});

bow.addEventListener("change", () => {
  state.bow = bow.value;
  save();
  render();
});

document.getElementById("copyOne").addEventListener("click", () => {
  if (!isProcessed(current())) {
    setStatus("当前导弹还没有标记", true);
    return;
  }
  copyText(currentJSON(), "已复制当前导弹 JSON");
});

document.getElementById("copyAll").addEventListener("click", () => {
  copyText(allJSON(), "已复制全部导弹 JSON");
});

document.getElementById("noSplit").addEventListener("click", setNoSplit);

document.getElementById("removeSplit").addEventListener("click", removeLastSplit);

document.getElementById("clearOne").addEventListener("click", clearCurrent);

window.addEventListener("keydown", (event) => {
  if (event.target.tagName === "INPUT" || event.target.tagName === "SELECT") return;
  if (event.key !== "ArrowUp" && event.key !== "ArrowDown") return;
  if (isNoSplit(current())) return;
  const image = current();
  const marks = marksOf(image);
  if (marks.length === 0) return;
  event.preventDefault();
  const step = event.shiftKey ? 5 : 1;
  marks[marks.length - 1] = Math.max(1, Math.min(image.height - 1, marks[marks.length - 1] + (event.key === "ArrowUp" ? -step : step)));
  marks.sort((a, b) => a - b);
  state.marks[image.path] = marks;
  save();
  render();
});

bow.value = state.bow;
zoom.value = String(state.zoom);
render();
</script>
</body>
</html>
"""


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(description="Mark missile sprite split points in a browser.")
    parser.add_argument("image", type=Path, nargs="*", help="PNG paths; default: all missiles")
    parser.add_argument("--dir", type=Path, default=DEFAULT_DIR, help="directory scanned when no image is given")
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--port", type=int, default=8766)
    parser.add_argument("--no-open", action="store_true", help="do not open the browser automatically")
    parser.add_argument("--check", action="store_true", help="print image metadata and exit")
    return parser.parse_args()


def load_entry(path: Path, index: int) -> dict:
    path = path.resolve()
    if not path.is_file():
        raise FileNotFoundError(path)
    if path.suffix.lower() != ".png":
        raise ValueError(f"{path} is not a PNG")
    with Image.open(path) as opened:
        if opened.format != "PNG":
            raise ValueError(f"{path} is not a PNG")
        width, height = opened.size
    return {
        "meta": {
            "index": index,
            "name": path.stem,
            "file": path.name,
            "path": str(path),
            "width": width,
            "height": height,
        },
        "bytes": path.read_bytes(),
        "type": mimetypes.guess_type(path.name)[0] or "application/octet-stream",
    }


def make_handler(entries: list[dict]) -> type[BaseHTTPRequestHandler]:
    class Handler(BaseHTTPRequestHandler):
        def query_index(self) -> int:
            query = urlparse(self.path).query
            params = dict(pair.split("=", 1) for pair in query.split("&") if "=" in pair)
            try:
                index = int(params.get("i", "0"))
            except ValueError:
                index = 0
            return index if 0 <= index < len(entries) else 0

        def do_GET(self) -> None:
            path = urlparse(self.path).path
            if path == "/":
                payload = HTML.replace(
                    "__META__",
                    json.dumps({"images": [entry["meta"] for entry in entries]}, ensure_ascii=False),
                ).encode("utf-8")
                content_type = "text/html; charset=utf-8"
            elif path == "/image":
                entry = entries[self.query_index()]
                payload = entry["bytes"]
                content_type = entry["type"]
            else:
                self.send_error(404)
                return
            self.send_response(200)
            self.send_header("Content-Type", content_type)
            self.send_header("Content-Length", str(len(payload)))
            self.send_header("Cache-Control", "no-store")
            self.end_headers()
            self.wfile.write(payload)

        def log_message(self, format: str, *args: object) -> None:
            return

    return Handler


def main() -> None:
    args = parse_args()
    image_paths = list(args.image)
    if not image_paths:
        if not args.dir.is_dir():
            raise SystemExit(f"missile image directory not found: {args.dir}")
        image_paths = sorted(args.dir.glob("*.png"))
    if not image_paths:
        raise SystemExit("no missile PNG found")

    entries = [load_entry(path, index) for index, path in enumerate(image_paths)]

    if args.check:
        print(json.dumps([entry["meta"] for entry in entries], ensure_ascii=False, indent=2))
        return

    server = ThreadingHTTPServer((args.host, args.port), make_handler(entries))
    actual_port = server.server_address[1]
    display_host = "127.0.0.1" if args.host in ("0.0.0.0", "::") else args.host
    url = f"http://{display_host}:{actual_port}/"
    print(f"Open {url}")
    if not args.no_open:
        webbrowser.open(url)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()


if __name__ == "__main__":
    main()
