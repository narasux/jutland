#!/usr/bin/env python3
"""Local browser tool for manually marking helicopter landing spots on a top-view image."""

from __future__ import annotations

import argparse
import json
import mimetypes
import webbrowser
from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import urlparse

from PIL import Image


HTML = r"""<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Jutland 直升机起降位标注</title>
  <style>
    :root {
      color-scheme: dark;
      --bg: #111318;
      --panel: #1b1f27;
      --line: #343b48;
      --text: #e8edf5;
      --muted: #9ba7b8;
      --accent: #65b7ff;
      --danger: #ff7272;
    }
    * { box-sizing: border-box; }
    body {
      margin: 0;
      background: var(--bg);
      color: var(--text);
      font: 14px/1.45 -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif;
    }
    header {
      padding: 13px 18px;
      border-bottom: 1px solid var(--line);
      background: var(--panel);
    }
    h1 { margin: 0 0 4px; font-size: 18px; }
    .subtitle { color: var(--muted); font-size: 13px; }
    main {
      display: grid;
      grid-template-columns: minmax(0, 1fr) 330px;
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
    .toolbar {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 8px;
      margin-bottom: 10px;
    }
    button, input[type="range"] {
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
    button.danger { border-color: #70404a; color: #ffb4b4; }
    button:disabled { cursor: default; opacity: .45; }
    input[type="range"] { padding: 0; width: 150px; accent-color: var(--accent); }
    .status { color: var(--muted); font-size: 12px; min-height: 18px; }
    #stageScroll {
      position: relative;
      max-height: calc(100vh - 260px);
      overflow: auto;
      border: 1px solid var(--line);
      border-radius: 5px;
      background:
        linear-gradient(45deg, #202631 25%, transparent 25%) 0 0 / 18px 18px,
        linear-gradient(-45deg, #202631 25%, transparent 25%) 0 9px / 18px 18px,
        linear-gradient(45deg, transparent 75%, #202631 75%) 9px -9px / 18px 18px,
        linear-gradient(-45deg, transparent 75%, #202631 75%) -9px 0 / 18px 18px,
        #171b23;
    }
    #stage {
      position: relative;
      display: inline-block;
      line-height: 0;
    }
    #ship {
      display: block;
      max-width: none;
      height: auto;
      cursor: crosshair;
      user-select: none;
      -webkit-user-drag: none;
    }
    #overlay {
      position: absolute;
      inset: 0;
      pointer-events: none;
    }
    .centerline {
      position: absolute;
      top: 0;
      bottom: 0;
      left: 50%;
      border-left: 1px dashed rgba(101, 183, 255, .55);
      pointer-events: none;
    }
    .bow-label, .stern-label {
      position: absolute;
      left: calc(50% + 6px);
      padding: 1px 5px;
      border-radius: 3px;
      background: rgba(0, 0, 0, .6);
      color: #cfe6ff;
      font-size: 11px;
      line-height: 1.4;
      pointer-events: none;
      white-space: nowrap;
    }
    .bow-label { top: 4px; }
    .stern-label { bottom: 4px; }
    .marker {
      position: absolute;
      display: flex;
      align-items: center;
      justify-content: center;
      width: 26px;
      height: 26px;
      border: 2px solid #fff;
      border-radius: 50%;
      background: var(--danger);
      box-shadow: 0 0 0 2px rgba(0, 0, 0, .7), 0 0 10px rgba(255, 114, 114, .6);
      color: #fff;
      font-size: 12px;
      font-weight: 700;
      line-height: 1;
      transform: translate(-50%, -50%);
      pointer-events: auto;
      cursor: grab;
      touch-action: none;
      user-select: none;
    }
    .marker.selected {
      background: var(--accent);
      box-shadow: 0 0 0 2px rgba(0, 0, 0, .7), 0 0 0 4px rgba(101, 183, 255, .55);
    }
    .marker:active { cursor: grabbing; }
    h2 { margin: 0 0 8px; font-size: 15px; }
    .hint { margin: 0 0 8px; color: var(--muted); font-size: 12px; }
    #markerList { list-style: none; margin: 0 0 12px; padding: 0; display: grid; gap: 6px; }
    #markerList li {
      display: flex;
      flex-direction: column;
      gap: 2px;
      padding: 6px 8px;
      border: 1px solid var(--line);
      border-radius: 5px;
      background: #202530;
      cursor: pointer;
    }
    #markerList li.selected { border-color: var(--accent); }
    #markerList .marker-title { font-weight: 600; }
    #markerList .marker-coords { color: var(--muted); font: 12px/1.4 ui-monospace, SFMono-Regular, Menlo, monospace; }
    .actions { display: flex; flex-wrap: wrap; gap: 8px; margin-top: 8px; }
    .formula {
      margin-top: 12px;
      padding: 8px 10px;
      border-left: 2px solid var(--line);
      color: var(--muted);
      font-size: 12px;
    }
    code { color: #cfe6ff; font-size: 12px; }
  </style>
</head>
<body>
<header>
  <h1 id="title">直升机起降位标注</h1>
  <div class="subtitle" id="subtitle"></div>
</header>
<main>
  <section class="panel">
    <div class="toolbar">
      <label>缩放 <input id="zoom" type="range" min="0.3" max="2" step="0.05" value="0.55"><span id="zoomLabel"></span></label>
      <button id="zoomOut" type="button">－</button>
      <button id="zoomIn" type="button">＋</button>
      <button id="deleteMarker" type="button" class="danger">删除选中</button>
      <button id="resetMarkers" type="button">重置为初始位置</button>
      <button id="saveMarkers" type="button" class="primary">保存标注</button>
    </div>
    <div class="status" id="status"></div>
    <div id="stageScroll">
      <div id="stage">
        <img id="ship" alt="ship top view">
        <div id="overlay">
          <div class="centerline"></div>
          <div class="bow-label">舰艏 / forward 0</div>
          <div class="stern-label">舰艉 / forward 1</div>
        </div>
      </div>
    </div>
  </section>
  <aside class="panel">
    <h2>起降位坐标</h2>
    <p class="hint">
      拖动圆点到甲板上的起降位置；点击图片空白处可新增标记；选中圆点后按
      <code>Delete</code>/<code>Backspace</code> 删除，方向键微调（按住 Shift 每次 10 px）。
    </p>
    <ul id="markerList"></ul>
    <div class="formula">
      坐标口径（与游戏一致）：<br>
      <code>forward = y / 图像高度</code>（0=舰艏，1=舰艉）<br>
      <code>lateral = (x - 图像宽度/2) / 图像高度</code>（正=右舷）<br>
      注意横向也以舰长归一化，不是舰宽。
    </div>
  </aside>
</main>
<script>
const state = {meta: null, markers: [], selected: null, nextId: 1, saving: false, saveTimer: null, dragging: null};
const ship = document.getElementById("ship");
const stage = document.getElementById("stage");
const stageScroll = document.getElementById("stageScroll");
const overlay = document.getElementById("overlay");
const markerList = document.getElementById("markerList");
const statusEl = document.getElementById("status");
const zoomInput = document.getElementById("zoom");
const zoomLabel = document.getElementById("zoomLabel");
const saveButton = document.getElementById("saveMarkers");

function clamp(value, low, high) { return Math.max(low, Math.min(high, value)); }
function fmt(value, digits = 6) { return Number(value).toFixed(digits); }

function pixelsToForwardLateral(x, y) {
  return {forward: y / state.meta.height, lateral: (x - state.meta.width / 2) / state.meta.height};
}

function markerFromPixel(x, y) {
  return {id: state.nextId++, x: clamp(x, 0, state.meta.width), y: clamp(y, 0, state.meta.height)};
}

function setZoom(zoom) {
  const value = clamp(Number(zoom), 0.3, 2);
  zoomInput.value = value;
  ship.style.width = `${state.meta.width * value}px`;
  zoomLabel.textContent = `${Math.round(value * 100)}%`;
  renderMarkers();
}

function selectedMarker() {
  return state.markers.find(marker => marker.id === state.selected) ?? null;
}

function setStatus(text, isError = false) {
  statusEl.textContent = text;
  statusEl.style.color = isError ? "#ff9b9b" : "";
}

function renderMarkers() {
  for (const node of [...overlay.querySelectorAll(".marker")]) node.remove();
  for (const [index, marker] of state.markers.entries()) {
    const node = document.createElement("div");
    node.className = `marker${marker.id === state.selected ? " selected" : ""}`;
    node.style.left = `${(marker.x / state.meta.width) * 100}%`;
    node.style.top = `${(marker.y / state.meta.height) * 100}%`;
    node.textContent = String(index + 1);
    node.dataset.id = String(marker.id);
    node.addEventListener("pointerdown", event => {
      event.preventDefault();
      event.stopPropagation();
      state.selected = marker.id;
      for (const other of overlay.querySelectorAll(".marker")) {
        other.classList.toggle("selected", other === node);
      }
      renderMarkerList();
      state.dragging = {id: marker.id, pointerId: event.pointerId};
      node.setPointerCapture(event.pointerId);
    });
    node.addEventListener("pointermove", event => {
      if (!state.dragging || state.dragging.id !== marker.id) return;
      const point = eventToImagePoint(event);
      marker.x = point.x;
      marker.y = point.y;
      updateMarkerStyle(node, marker);
      renderMarkerList();
    });
    node.addEventListener("pointerup", event => {
      if (state.dragging && state.dragging.id === marker.id) {
        state.dragging = null;
        scheduleSave("拖动结束");
      }
      event.stopPropagation();
    });
    node.addEventListener("pointercancel", () => { state.dragging = null; });
    node.addEventListener("click", event => event.stopPropagation());
    overlay.appendChild(node);
  }
  renderMarkerList();
}

function updateMarkerStyle(node, marker) {
  node.style.left = `${(marker.x / state.meta.width) * 100}%`;
  node.style.top = `${(marker.y / state.meta.height) * 100}%`;
}

function renderMarkerList() {
  markerList.innerHTML = "";
  if (state.markers.length === 0) {
    const empty = document.createElement("li");
    empty.textContent = "还没有起降位标记，请点击甲板上的位置。";
    markerList.appendChild(empty);
    return;
  }
  state.markers.forEach((marker, index) => {
    const coords = pixelsToForwardLateral(marker.x, marker.y);
    const item = document.createElement("li");
    if (marker.id === state.selected) item.className = "selected";
    item.innerHTML = `<span class="marker-title">起降位 ${index + 1}</span>
      <span class="marker-coords">forward ${fmt(coords.forward)}<br>lateral ${fmt(coords.lateral)}</span>`;
    item.addEventListener("click", () => selectMarker(marker.id));
    markerList.appendChild(item);
  });
}

function selectMarker(id) {
  state.selected = id;
  renderMarkers();
  const marker = selectedMarker();
  if (marker) {
    const node = overlay.querySelector(`.marker[data-id="${marker.id}"]`);
    if (node) node.scrollIntoView({block: "nearest", inline: "nearest"});
  }
}

function eventToImagePoint(event) {
  const rect = ship.getBoundingClientRect();
  return {
    x: clamp(((event.clientX - rect.left) / rect.width) * state.meta.width, 0, state.meta.width),
    y: clamp(((event.clientY - rect.top) / rect.height) * state.meta.height, 0, state.meta.height),
  };
}

function deleteSelected() {
  if (state.selected == null) {
    setStatus("先点击一个标记再删除。");
    return;
  }
  state.markers = state.markers.filter(marker => marker.id !== state.selected);
  state.selected = state.markers.length ? state.markers[Math.min(state.markers.length - 1, 0)].id : null;
  renderMarkers();
  scheduleSave("删除后");
}

function scheduleSave(reason) {
  window.clearTimeout(state.saveTimer);
  state.saveTimer = window.setTimeout(() => saveMarkers(reason), 350);
}

async function saveMarkers(reason = "手动保存") {
  if (!state.meta || state.saving) return;
  state.saving = true;
  saveButton.disabled = true;
  setStatus("正在保存…");
  try {
    const response = await fetch("/save", {
      method: "POST",
      headers: {"Content-Type": "application/json"},
      body: JSON.stringify({markers: state.markers}),
    });
    const result = await response.json();
    if (!response.ok || !result.ok) throw new Error(result.error || "保存失败");
    setStatus(`已保存（${reason}） → ${result.output}`);
  } catch (error) {
    setStatus(`保存失败：${error.message}`, true);
  } finally {
    state.saving = false;
    saveButton.disabled = false;
  }
}

ship.addEventListener("click", event => {
  if (event.target !== ship) return;
  if (state.markers.length >= state.meta.maxMarkers) {
    setStatus(`最多标注 ${state.meta.maxMarkers} 个起降位。`, true);
    return;
  }
  const point = eventToImagePoint(event);
  const marker = markerFromPixel(point.x, point.y);
  state.markers.push(marker);
  state.selected = marker.id;
  renderMarkers();
  scheduleSave("新增后");
});

document.addEventListener("keydown", event => {
  const marker = selectedMarker();
  if (!marker) return;
  if (event.key === "Delete" || event.key === "Backspace") {
    event.preventDefault();
    deleteSelected();
    return;
  }
  const step = event.shiftKey ? 10 : 1;
  const deltas = {ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step]};
  const delta = deltas[event.key];
  if (!delta) return;
  event.preventDefault();
  marker.x = clamp(marker.x + delta[0], 0, state.meta.width);
  marker.y = clamp(marker.y + delta[1], 0, state.meta.height);
  renderMarkers();
  scheduleSave("微调后");
});

document.getElementById("deleteMarker").addEventListener("click", deleteSelected);
document.getElementById("resetMarkers").addEventListener("click", () => {
  state.markers = state.meta.initial.map(marker => markerFromPixel(marker.x, marker.y));
  state.selected = state.markers.length ? state.markers[0].id : null;
  renderMarkers();
  scheduleSave("重置后");
});
document.getElementById("zoomOut").addEventListener("click", () => setZoom(Number(zoomInput.value) - 0.1));
document.getElementById("zoomIn").addEventListener("click", () => setZoom(Number(zoomInput.value) + 0.1));
zoomInput.addEventListener("input", () => setZoom(zoomInput.value));
saveButton.addEventListener("click", () => saveMarkers());

async function boot() {
  const response = await fetch("/meta");
  const meta = await response.json();
  state.meta = meta;
  document.getElementById("title").textContent = meta.title;
  document.getElementById("subtitle").textContent =
    `${meta.imageName} · ${meta.width}×${meta.height} · 保存到 ${meta.output}`;
  ship.src = `/image?v=${Date.now()}`;
  const starting = meta.saved?.length ? meta.saved : meta.initial;
  state.markers = starting.map(marker => markerFromPixel(marker.x, marker.y));
  state.selected = state.markers.length ? state.markers[0].id : null;
  ship.onload = () => {
    setZoom(Math.min(1, Math.max(0.3, (window.innerHeight - 300) / meta.height)));
    requestAnimationFrame(() => {
      const marker = selectedMarker() ?? state.markers[0];
      if (marker) {
        stageScroll.scrollTop = Math.max(0, marker.y * Number(zoomInput.value) - 160);
      }
    });
  };
  renderMarkers();
  setStatus(meta.saved?.length ? "已载入上次保存的标注。" : "已载入当前配置的初始位置，请拖动修正。");
}
boot().catch(error => setStatus(`载入失败：${error.message}`, true));
</script>
</body>
</html>
"""


def parse_initial(value: str) -> list[tuple[float, float]]:
    """Parse semicolon-separated \"forward,lateral\" pairs."""
    pairs: list[tuple[float, float]] = []
    for item in value.split(";"):
        item = item.strip()
        if not item:
            continue
        forward_text, lateral_text = item.split(",", 1)
        pairs.append((float(forward_text), float(lateral_text)))
    return pairs


def clamp(value: float, low: float, high: float) -> float:
    return max(low, min(high, value))


def image_size(path: Path) -> tuple[int, int]:
    with Image.open(path) as img:
        return img.size


def initial_pixels(width: int, height: int, initial: list[tuple[float, float]]) -> list[dict]:
    return [
        {
            "x": clamp(width / 2 + lateral * height, 0, width),
            "y": clamp(forward * height, 0, height),
        }
        for forward, lateral in initial
    ]


def load_saved(
    path: Path, image: str, width: int, height: int
) -> list[dict] | None:
    if not path.exists():
        return None
    try:
        data = json.loads(path.read_text())
    except (OSError, json.JSONDecodeError):
        return None
    if data.get("image") != image:
        return None
    markers: list[dict] = []
    for item in data.get("helipads", []):
        pixel = item.get("pixel") or {}
        try:
            x = float(pixel.get("x", width / 2 + item["lateral"] * height))
            y = float(pixel.get("y", item["forward"] * height))
        except (KeyError, TypeError, ValueError):
            continue
        markers.append({"x": clamp(x, 0, width), "y": clamp(y, 0, height)})
    return markers or None


def save_annotation(
    path: Path,
    image: str,
    width: int,
    height: int,
    markers: list[dict],
) -> list[dict]:
    helipads: list[dict] = []
    for marker in markers[:16]:
        try:
            x = clamp(float(marker["x"]), 0, width)
            y = clamp(float(marker["y"]), 0, height)
        except (KeyError, TypeError, ValueError):
            continue
        helipads.append(
            {
                "forward": round(y / height, 6),
                "lateral": round((x - width / 2) / height, 6),
                "pixel": {"x": round(x, 2), "y": round(y, 2)},
            }
        )
    payload = {
        "image": image,
        "width": width,
        "height": height,
        "coordinate_system": "forward=y/height; lateral=(x-width/2)/height",
        "helipads": helipads,
        "saved_at": datetime.now(timezone.utc).isoformat(timespec="seconds"),
    }
    path.parent.mkdir(parents=True, exist_ok=True)
    temporary = path.with_name(path.name + ".tmp")
    temporary.write_text(json.dumps(payload, ensure_ascii=False, indent=2) + "\n")
    temporary.replace(path)
    return helipads


def build_handler(
    image_path: Path,
    image_bytes: bytes,
    image_mime: str,
    output_path: Path,
    title: str,
    initial: list[dict],
    max_markers: int,
):
    image_label = image_path.as_posix()

    class Handler(BaseHTTPRequestHandler):
        def log_message(self, format, *args):  # noqa: A002
            return

        def send_body(self, body: bytes, content_type: str) -> None:
            self.send_response(200)
            self.send_header("Content-Type", content_type)
            self.send_header("Content-Length", str(len(body)))
            self.send_header("Cache-Control", "no-store")
            self.end_headers()
            self.wfile.write(body)

        def send_json(self, payload: dict, status: int = 200) -> None:
            body = json.dumps(payload, ensure_ascii=False).encode("utf-8")
            self.send_response(status)
            self.send_header("Content-Type", "application/json; charset=utf-8")
            self.send_header("Content-Length", str(len(body)))
            self.send_header("Cache-Control", "no-store")
            self.end_headers()
            self.wfile.write(body)

        def do_GET(self):  # noqa: N802
            path = urlparse(self.path).path
            if path == "/":
                self.send_body(HTML.encode("utf-8"), "text/html; charset=utf-8")
                return
            if path == "/image":
                self.send_body(image_bytes, image_mime)
                return
            if path == "/meta":
                width, height = image_size(image_path)
                self.send_json(
                    {
                        "title": title,
                        "imageName": image_path.name,
                        "image": image_label,
                        "width": width,
                        "height": height,
                        "output": output_path.as_posix(),
                        "maxMarkers": max_markers,
                        "initial": initial,
                        "saved": load_saved(output_path, image_label, width, height),
                    }
                )
                return
            self.send_error(404)

        def do_POST(self):  # noqa: N802
            if urlparse(self.path).path != "/save":
                self.send_error(404)
                return
            try:
                length = int(self.headers.get("Content-Length", "0"))
                payload = json.loads(self.rfile.read(length))
                markers = payload.get("markers", [])
                if not isinstance(markers, list):
                    raise ValueError("markers must be a list")
                width, height = image_size(image_path)
                saved = save_annotation(output_path, image_label, width, height, markers)
            except (ValueError, TypeError, json.JSONDecodeError) as error:
                self.send_json({"ok": False, "error": str(error)}, 400)
                return
            self.send_json({"ok": True, "count": len(saved), "output": output_path.as_posix()})

    return Handler


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument(
        "--image",
        type=Path,
        default=Path("resources/images/ships/top/aircraft_carrier/america.png"),
    )
    parser.add_argument(
        "--initial",
        default="0.96,-0.06;0.96,0.06",
        help='initial forward,lateral pairs separated by semicolons; empty for none',
    )
    parser.add_argument(
        "--out",
        type=Path,
        default=Path("raw_resources/helipad_annotation.json"),
    )
    parser.add_argument("--title", default="美利坚号直升机起降位标注")
    parser.add_argument("--max-markers", type=int, default=8)
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--port", type=int, default=8767)
    parser.add_argument("--no-open", action="store_true")
    return parser.parse_args()


def main() -> None:
    args = parse_args()
    width, height = image_size(args.image)
    image_bytes = args.image.read_bytes()
    image_mime = mimetypes.guess_type(args.image.name)[0] or "application/octet-stream"
    default_markers = initial_pixels(width, height, parse_initial(args.initial))
    handler = build_handler(
        args.image,
        image_bytes,
        image_mime,
        args.out,
        args.title,
        default_markers,
        max(1, args.max_markers),
    )
    server = ThreadingHTTPServer((args.host, args.port), handler)
    actual_port = server.server_address[1]
    display_host = "127.0.0.1" if args.host in ("0.0.0.0", "::") else args.host
    url = f"http://{display_host}:{actual_port}/"
    print(f"直升机起降位标注页: {url}", flush=True)
    print(f"保存文件: {args.out}", flush=True)
    if not args.no_open:
        webbrowser.open(url)
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        server.server_close()


if __name__ == "__main__":
    main()
