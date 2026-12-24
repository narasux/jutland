#!/usr/bin/env python3
"""Local browser tool for marking ship weapon positions on a top view."""

from __future__ import annotations

import argparse
import io
import json
import mimetypes
import webbrowser
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import urlparse

from PIL import Image


HTML = r"""<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <title>Jutland 炮位标记</title>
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
      padding: 14px 18px;
      border-bottom: 1px solid var(--line);
      background: var(--panel);
    }
    h1 { margin: 0 0 4px; font-size: 18px; }
    .subtitle { color: var(--muted); }
    #shipPickerRow {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 8px;
      margin-top: 8px;
    }
    button, select, input:not([type="range"]):not([type="checkbox"]) {
      border: 1px solid var(--line);
      border-radius: 5px;
      background: #222834;
      color: var(--text);
      padding: 6px 9px;
      font: inherit;
    }
    button { cursor: pointer; }
    button:hover { border-color: var(--accent); }
    button:disabled { cursor: default; opacity: .45; }
    button.primary { background: #1d4f78; border-color: #2c76ad; }
    button.active { background: #285f8d; border-color: var(--accent); }
    .type-buttons { display: inline-flex; flex-wrap: wrap; gap: 6px; }
    .type { display: inline-flex; align-items: center; gap: 5px; }
    .type-dot {
      flex: none;
      width: 8px;
      height: 8px;
      border: 1px solid rgba(255, 255, 255, .3);
      border-radius: 50%;
    }
    input[type="checkbox"] { accent-color: var(--accent); }
    main {
      display: grid;
      grid-template-columns: minmax(0, 1fr);
      gap: 14px;
      padding: 14px 18px 24px;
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
      display: block;
      width: 100%;
      background:
        linear-gradient(45deg, #202631 25%, transparent 25%) 0 0 / 18px 18px,
        linear-gradient(-45deg, #202631 25%, transparent 25%) 0 9px / 18px 18px,
        linear-gradient(45deg, transparent 75%, #202631 75%) 9px -9px / 18px 18px,
        linear-gradient(-45deg, transparent 75%, #202631 75%) -9px 0 / 18px 18px,
        #171b23;
    }
    #ship {
      display: block;
      width: 100%;
      max-width: none;
      height: auto;
      cursor: crosshair;
      user-select: none;
    }
    #overlay {
      position: absolute;
      inset: 0;
      pointer-events: none;
    }
    #arcPreview {
      position: absolute;
      inset: 0;
      width: 100%;
      height: 100%;
      overflow: visible;
    }
    .arc-circle {
      fill: none;
      stroke: rgba(255, 255, 255, .38);
      stroke-width: 1;
      stroke-dasharray: 4 4;
      vector-effect: non-scaling-stroke;
    }
    .arc-sector {
      stroke-width: 1.5;
      vector-effect: non-scaling-stroke;
    }
    .arc-sector.starboard {
      fill: rgba(98, 214, 167, .18);
      stroke: rgba(98, 214, 167, .95);
    }
    .arc-sector.port {
      fill: rgba(101, 183, 255, .18);
      stroke: rgba(101, 183, 255, .95);
    }
    .cal-line {
      position: absolute;
      top: 0;
      bottom: 0;
      width: 1px;
      background: var(--accent);
      box-shadow: 0 0 0 1px rgba(101, 183, 255, .25);
    }
    .marker {
      position: absolute;
      width: 15px;
      height: 15px;
      background: #d0d0d0;
      border: 2px solid #fff;
      border-radius: 50%;
      transform: translate(-50%, -50%);
      box-shadow: 0 0 0 2px #111, 0 0 8px rgba(255,255,255,.55);
      cursor: pointer;
      pointer-events: auto;
    }
    .marker.selected { z-index: 2; outline: 2px solid var(--accent); outline-offset: 3px; }
    .status {
      margin: 0 0 6px;
      color: var(--muted);
      font-size: 12px;
    }
    .status:empty { display: none; }
    .shortcut-hint {
      color: var(--muted);
      font-size: 12px;
    }
    .control-grid {
      display: grid;
      grid-template-columns: minmax(0, 1fr) minmax(0, 1.55fr) 190px;
      gap: 12px;
      align-items: start;
    }
    .control-col {
      display: flex;
      flex-direction: column;
      gap: 12px;
      min-width: 0;
    }
    .copy-col { align-items: stretch; }
    .copy-button { width: 100%; padding: 10px 12px; }
    .type-picker { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }
    .mark-options {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: 6px 14px;
      margin-top: 10px;
    }
    .mark-options label { color: var(--muted); }
    .mark-options .shortcut-hint { margin-left: auto; }
    .heading-actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 6px; }
    .heading-actions button { padding: 4px 8px; font-size: 12px; }
    h2 { margin: 0 0 8px; font-size: 15px; }
    .hint { color: var(--muted); margin: 0 0 8px; }
    #markerList {
      max-height: 420px;
      overflow: auto;
      margin: 0;
      padding: 0;
      list-style: none;
    }
    #markerList li {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 8px;
      padding: 3px 5px;
      border-radius: 4px;
    }
    #markerList li.selected { background: #1f2d3d; color: var(--accent); }
    #markerList li.empty { color: var(--muted); }
    .marker-pick {
      display: inline-flex;
      align-items: center;
      gap: 7px;
      flex: 1;
      min-width: 0;
      padding: 3px 4px;
      border: 0;
      background: transparent;
      color: inherit;
      text-align: left;
    }
    .marker-pick:hover { color: var(--text); }
    .marker-pick span:last-child {
      overflow: hidden;
      text-overflow: ellipsis;
      white-space: nowrap;
    }
    .marker-dot {
      flex: none;
      width: 10px;
      height: 10px;
      border: 1px solid rgba(255, 255, 255, .35);
      border-radius: 50%;
    }
    .marker-actions { display: flex; align-items: center; gap: 4px; flex: none; }
    .marker-actions button { padding: 2px 7px; }
    .marker-actions .center { color: var(--accent); }
    .marker-actions .center:disabled { color: var(--muted); cursor: default; }
    .remove-marker { color: var(--danger); }
    .panel-heading {
      display: flex;
      align-items: center;
      justify-content: space-between;
      gap: 10px;
      margin-bottom: 8px;
    }
    .panel-heading h2 { margin: 0; }
    #arcTarget { color: var(--muted); font-size: 13px; font-weight: 400; }
    .arc-grid {
      display: grid;
      grid-template-columns: repeat(2, minmax(0, 1fr));
      gap: 14px 18px;
    }
    .arc-field {
      display: flex;
      flex-direction: column;
      gap: 7px;
      min-width: 0;
    }
    .arc-head {
      display: flex;
      align-items: baseline;
      justify-content: space-between;
    }
    .arc-field label {
      color: var(--muted);
    }
    .arc-value {
      color: var(--text);
      font-weight: 600;
      font-variant-numeric: tabular-nums;
    }
    .range-slider {
      --range-color: var(--accent);
      position: relative;
      height: 26px;
    }
    .range-slider[data-side="right"] { --range-color: #62d6a7; }
    .range-slider[data-side="left"] { --range-color: #65b7ff; }
    .range-slider.disabled { opacity: .45; }
    .range-track {
      position: absolute;
      left: 8px;
      right: 8px;
      top: 50%;
      height: 6px;
      margin-top: -3px;
      border-radius: 3px;
      background: #2b3342;
      pointer-events: none;
    }
    .range-fill {
      position: absolute;
      top: 0;
      bottom: 0;
      border-radius: 3px;
      background: var(--range-color);
    }
    .range-slider input[type="range"] {
      position: absolute;
      inset: 0;
      width: 100%;
      height: 100%;
      margin: 0;
      padding: 0;
      border: 0;
      background: transparent;
      pointer-events: none;
      -webkit-appearance: none;
      appearance: none;
    }
    .range-slider input[type="range"]::-webkit-slider-runnable-track {
      height: 6px;
      background: transparent;
    }
    .range-slider input[type="range"]::-webkit-slider-thumb {
      -webkit-appearance: none;
      appearance: none;
      pointer-events: auto;
      width: 16px;
      height: 16px;
      margin-top: -5px;
      border: 2px solid #0f1722;
      border-radius: 50%;
      background: var(--range-color);
      box-shadow: 0 0 0 1px rgba(255, 255, 255, .3);
      cursor: pointer;
    }
    .range-slider input[type="range"]::-moz-range-track {
      height: 6px;
      background: transparent;
    }
    .range-slider input[type="range"]::-moz-range-thumb {
      pointer-events: auto;
      width: 14px;
      height: 14px;
      border: 2px solid #0f1722;
      border-radius: 50%;
      background: var(--range-color);
      cursor: pointer;
    }
    .range-slider input[type="range"]:focus-visible::-webkit-slider-thumb {
      box-shadow: 0 0 0 3px rgba(101, 183, 255, .55);
    }
    .range-slider input[type="range"]:disabled { cursor: default; }
    .range-slider.disabled input[type="range"]::-webkit-slider-thumb { cursor: default; }
    .angle-presets {
      display: flex;
      flex-wrap: wrap;
      gap: 4px;
    }
    .angle-presets button {
      padding: 3px 6px;
      color: var(--muted);
      background: #1d222c;
      font-size: 12px;
      line-height: 1.25;
      white-space: nowrap;
    }
    .angle-presets button:hover { color: var(--text); }
    .angle-presets button.current {
      color: var(--text);
      border-color: var(--accent);
      background: #22405a;
    }
    .angle-presets button:disabled { cursor: default; opacity: .45; }
    .footnote { color: var(--muted); font-size: 12px; }
    @media (max-width: 1100px) {
      .control-grid { grid-template-columns: minmax(0, 1fr) minmax(0, 1.4fr) 170px; }
      .arc-grid { grid-template-columns: 1fr; }
    }
    @media (max-width: 860px) {
      .control-grid { grid-template-columns: 1fr; }
    }
  </style>
</head>
<body>
  <header>
    <h1>Jutland 炮位标记</h1>
    <div class="subtitle">选武器类型后点击俯视图添加标记；选中后可调射界。</div>
    <div id="shipPickerRow" style="display: none;">
      <label>当前舰船：<select id="shipPicker"></select></label>
      <span id="shipPickerHint" class="footnote">切换舰船只换图片，标注按图片分别保存在本机浏览器里。</span>
      <button id="copyAll" type="button">复制全部舰船 JSON</button>
    </div>
  </header>

  <main>
    <section class="panel canvas-panel">
      <div id="stage">
        <img id="ship" alt="ship top view">
        <div id="overlay"></div>
      </div>
    </section>

    <div class="control-grid">
      <div class="control-col">
        <section class="panel" id="markedPanel">
          <h2>已标记</h2>
          <div id="status" class="status">正在加载图片...</div>
          <ol id="markerList"></ol>
        </section>
      </div>

      <div class="control-col">
        <section class="panel" id="markPanel">
          <h2>标记</h2>
          <div class="type-picker">
            <span id="typeButtons" class="type-buttons" role="group" aria-label="武器类型"></span>
          </div>
          <div class="mark-options">
            <label title="同类型近距离重复点击会吸附到已有纵向位置，并按对侧镜像射界">
              <input id="snap" type="checkbox" checked> 对称吸附
            </label>
            <span class="shortcut-hint">1–9 选类型 · Delete 删除 · Esc 取消 · Ctrl/⌘+Z 撤销</span>
          </div>
        </section>

        <section class="panel" id="arcPanel">
          <div class="panel-heading">
            <h2>射界 <span id="arcTarget"></span></h2>
            <div class="heading-actions">
              <button id="noArc" type="button">没有射界</button>
              <button id="recommendArc" type="button">重置为推荐值</button>
            </div>
          </div>
          <p class="hint">拖动两端圆点调整，每格 5°。</p>
          <div class="arc-grid">
            <div class="arc-field">
              <div class="arc-head">
                <label for="rightStart">右舷射界</label>
                <output id="rightRangeValue" class="arc-value" for="rightStart rightEnd">—</output>
              </div>
              <div class="range-slider" id="rightSlider" data-side="right" role="group" aria-label="右舷射界">
                <div class="range-track"><div class="range-fill" id="rightFill"></div></div>
                <input id="rightStart" type="range" min="0" max="360" step="5" value="0" aria-label="右舷起点">
                <input id="rightEnd" type="range" min="0" max="360" step="5" value="0" aria-label="右舷止点">
              </div>
              <div class="angle-presets" aria-label="右舷常用射界">
                <button type="button" data-side="right" data-start="0" data-end="90">0°–90°</button>
                <button type="button" data-side="right" data-start="0" data-end="135">0°–135°</button>
                <button type="button" data-side="right" data-start="0" data-end="150">0°–150°</button>
                <button type="button" data-side="right" data-start="0" data-end="180">0°–180°</button>
                <button type="button" data-side="right" data-start="30" data-end="150">30°–150°</button>
                <button type="button" data-side="right" data-start="30" data-end="180">30°–180°</button>
                <button type="button" data-side="right" data-start="45" data-end="180">45°–180°</button>
                <button type="button" data-side="right" data-start="90" data-end="180">90°–180°</button>
              </div>
            </div>
            <div class="arc-field">
              <div class="arc-head">
                <label for="leftStart">左舷射界</label>
                <output id="leftRangeValue" class="arc-value" for="leftStart leftEnd">—</output>
              </div>
              <div class="range-slider" id="leftSlider" data-side="left" role="group" aria-label="左舷射界">
                <div class="range-track"><div class="range-fill" id="leftFill"></div></div>
                <input id="leftStart" type="range" min="0" max="360" step="5" value="0" aria-label="左舷起点">
                <input id="leftEnd" type="range" min="0" max="360" step="5" value="0" aria-label="左舷止点">
              </div>
              <div class="angle-presets" aria-label="左舷常用射界">
                <button type="button" data-side="left" data-start="180" data-end="270">180°–270°</button>
                <button type="button" data-side="left" data-start="180" data-end="315">180°–315°</button>
                <button type="button" data-side="left" data-start="180" data-end="330">180°–330°</button>
                <button type="button" data-side="left" data-start="180" data-end="360">180°–360°</button>
                <button type="button" data-side="left" data-start="210" data-end="330">210°–330°</button>
                <button type="button" data-side="left" data-start="210" data-end="360">210°–360°</button>
                <button type="button" data-side="left" data-start="225" data-end="360">225°–360°</button>
                <button type="button" data-side="left" data-start="270" data-end="360">270°–360°</button>
              </div>
            </div>
          </div>
        </section>
      </div>

      <div class="control-col copy-col">
        <button id="copyProject" class="primary copy-button" type="button">复制项目 JSON</button>
      </div>
    </div>
  </main>

  <script>
    const meta = __META__;
    const typeDefs = meta.types;
    const storageKey = `jutland-turret-marker:${meta.key}:${meta.bow}:${meta.width}x${meta.height}`;
    const arcRulesVersion = 2;
    const DECIMALS = 2;
    const ARC_STEP = 5;
    const SNAP_TOLERANCE = 0.03;
    const NO_ARC = {rightStart: 0, rightEnd: 0, leftStart: 360, leftEnd: 360};
    const state = {
      markers: [],
      type: typeDefs[0]?.name ?? "main",
      selected: null,
      start: meta.start,
      end: meta.end
    };
    const ship = document.getElementById("ship");
    const overlay = document.getElementById("overlay");
    const status = document.getElementById("status");
    const markerList = document.getElementById("markerList");
    const typeButtons = document.getElementById("typeButtons");
    const snap = document.getElementById("snap");
    const noArcButton = document.getElementById("noArc");
    const recommendArcButton = document.getElementById("recommendArc");
    const arcInputs = {
      rightStart: document.getElementById("rightStart"),
      rightEnd: document.getElementById("rightEnd"),
      leftStart: document.getElementById("leftStart"),
      leftEnd: document.getElementById("leftEnd")
    };
    const rangeSliders = {
      right: document.getElementById("rightSlider"),
      left: document.getElementById("leftSlider")
    };
    const rangeFills = {
      right: document.getElementById("rightFill"),
      left: document.getElementById("leftFill")
    };
    const rangeOutputs = {
      right: document.getElementById("rightRangeValue"),
      left: document.getElementById("leftRangeValue")
    };
    const undoStack = [];
    let arcGestureActive = false;
    let arcGestureTimer = null;

    // 批量模式下图片要带上索引，否则切舰后仍取第 0 张。
    ship.src = `/image?i=${meta.index ?? 0}`;
    ship.alt = meta.name;

    // 批量模式：多张图时给一个舰船下拉框，切换只改 URL 查询参数，重新载入本页。
    if (meta.ships && meta.ships.length > 1) {
      const row = document.getElementById("shipPickerRow");
      const picker = document.getElementById("shipPicker");
      meta.ships.forEach(item => {
        const opt = document.createElement("option");
        opt.value = String(item.index);
        opt.textContent = `${item.index + 1}/${meta.ships.length}　${item.name}`;
        if (item.index === meta.index) opt.selected = true;
        picker.appendChild(opt);
      });
      row.style.display = "";
      picker.addEventListener("change", () => {
        window.location.search = `?i=${picker.value}`;
      });
    }

    function fmt(value) {
      return Number(value).toFixed(DECIMALS);
    }

    function normalizeAngle(value) {
      const angle = Number(value);
      if (!Number.isFinite(angle)) return 0;
      return Math.max(0, Math.min(360, Math.round(angle / ARC_STEP) * ARC_STEP));
    }

    function normalizeArcs(arcs = {}) {
      const normalized = {};
      for (const side of ["right", "left"]) {
        const start = normalizeAngle(arcs[`${side}Start`]);
        const end = normalizeAngle(arcs[`${side}End`]);
        normalized[`${side}Start`] = Math.min(start, end);
        normalized[`${side}End`] = Math.max(start, end);
      }
      return normalized;
    }

    function sameArcs(left, right) {
      return ["rightStart", "rightEnd", "leftStart", "leftEnd"].every(key => left[key] === right[key]);
    }

    function isNoArc(arcs) {
      return sameArcs(arcs, NO_ARC);
    }

    function calcPos(x) {
      const center = (state.start + state.end) / 2;
      const half = Math.max(1, (state.end - state.start) / 2);
      return Math.max(-1, Math.min(1, (x - center) / half));
    }

    function typeDefinition(name) {
      return typeDefs.find(item => item.name === name) ?? {name, label: name, expected: null};
    }

    function colorForType(name) {
      if (name === "main") return "#ff5f6d";
      if (name === "secondary") return "#ffbd59";
      if (name === "torpedo") return "#7aa7ff";
      if (name === "rocket") return "#c68cff";
      if (name === "missile" || name === "vls" || name === "trident" || name === "ram") return "#ff9f43";
      if (name.startsWith("aa") || name.startsWith("uk") || name.startsWith("us")) return "#62d6a7";
      if (name === "custom") return "#f1f1f1";
      return "#d0d0d0";
    }

    function markerCount(name) {
      return state.markers.filter(marker => marker.type === name).length;
    }

    function transverseCoord(x, y) {
      return meta.axis === "y" ? x : y;
    }

    function withTransverse(x, y, value) {
      return meta.axis === "y" ? [value, y] : [x, value];
    }

    function beamBounds() {
      const start = Number(meta.beamStart ?? 0);
      const end = Number(meta.beamEnd ?? (meta.axis === "y" ? meta.width : meta.height));
      return {
        center: (start + end) / 2,
        half: Math.max(1, (end - start) / 2),
        lowSideIsPort: meta.axis === "y" ? meta.bow === "top" : meta.bow === "right"
      };
    }

    function sideFor(x, y) {
      const transverse = transverseCoord(x, y);
      const bounds = beamBounds();
      const tolerance = Math.max(2, bounds.half * 0.05);
      if (Math.abs(transverse - bounds.center) <= tolerance) return "center";
      return (transverse < bounds.center) === bounds.lowSideIsPort ? "port" : "starboard";
    }

    // lateralFor 把点击位置换算成 pos.lateral：舰体全宽比例，0 中线、±0.5 舷边。
    // 分母用 Alpha 边界算出的可见舰体全宽，和游戏的 BattleShip.HullBeam 口径一致。
    function lateralFor(x, y) {
      const transverse = transverseCoord(x, y);
      const bounds = beamBounds();
      const ratio = Math.abs((transverse - bounds.center) / bounds.half);
      const isPort = (transverse < bounds.center) === bounds.lowSideIsPort;
      const lateral = (isPort ? -0.5 : 0.5) * ratio;
      return Math.abs(lateral) < 0.0005 ? 0 : lateral;
    }

    function projectData() {
      return {
        image: meta.name,
        imagePath: meta.path,
        bow: meta.bow,
        axis: meta.axis,
        bounds: {start: state.start, end: state.end},
        precision: DECIMALS,
        types: typeDefs.map(item => ({
          ...item,
          actual: markerCount(item.name)
        })),
        markers: state.markers.map((marker, index) => ({
          index: index + 1,
          id: marker.id,
          type: marker.type,
          side: marker.side,
          x: Number(marker.x.toFixed(2)),
          y: Number(marker.y.toFixed(2)),
          posPercent: Number(fmt(marker.pos)),
          lateral: Number(lateralFor(marker.x, marker.y).toFixed(DECIMALS)),
          lateralPercent: Number((lateralFor(marker.x, marker.y) * 100).toFixed(DECIMALS)),
          arcs: marker.arcs,
          snapped: marker.snapped
        }))
      };
    }

    function saveState() {
      try {
        localStorage.setItem(storageKey, JSON.stringify({
          markers: state.markers,
          start: state.start,
          end: state.end,
          type: state.type,
          snap: snap.checked,
          arcRulesVersion
        }));
      } catch {
        status.textContent = "浏览器无法保存标注状态。";
      }
    }

    function pushUndo() {
      undoStack.push(JSON.stringify({markers: state.markers, selected: state.selected}));
      if (undoStack.length > 50) undoStack.shift();
      arcGestureActive = false;
    }

    function undo() {
      const saved = undoStack.pop();
      if (!saved) {
        status.textContent = "没有可撤销的操作";
        return;
      }
      const restored = JSON.parse(saved);
      state.markers = restored.markers;
      state.selected = restored.selected;
      arcGestureActive = false;
      clearTimeout(arcGestureTimer);
      status.textContent = "已撤销";
      render();
      saveState();
    }

    function noteArcGesture() {
      if (!arcGestureActive) {
        pushUndo();
        arcGestureActive = true;
      }
      clearTimeout(arcGestureTimer);
      arcGestureTimer = setTimeout(() => { arcGestureActive = false; }, 600);
    }

    function readSavedState(key) {
      if (!key) return null;
      try {
        const saved = JSON.parse(localStorage.getItem(key));
        return saved && Array.isArray(saved.markers) ? saved : null;
      } catch {
        return null;
      }
    }

    function findLegacyStorageKey() {
      const prefix = `jutland-turret-marker:${meta.key}:`;
      for (let i = 0; i < localStorage.length; i += 1) {
        const key = localStorage.key(i);
        if (!key || !key.startsWith(prefix) || key === storageKey) continue;
        if (readSavedState(key)) return key;
      }
      return null;
    }

    function restoreState() {
      try {
        let restoredKey = storageKey;
        let saved = readSavedState(restoredKey);
        if (!saved) {
          restoredKey = findLegacyStorageKey();
          saved = readSavedState(restoredKey);
        }
        if (!saved) return;
        const legacy = restoredKey !== storageKey;
        state.markers = saved.markers.map(marker => {
          const side = marker.side ?? "center";
          const arcs = normalizeArcs(saved.arcRulesVersion === arcRulesVersion
            ? marker.arcs
            : recommendArc(marker.type, marker.pos ?? 0, side));
          if (!legacy) {
            return {...marker, side: marker.side ?? sideFor(marker.x, marker.y), arcs};
          }
          // 旧版可能以舰艏朝上保存：按 posPercent / lateral 换算到舰艏朝右的像素坐标。
          const raw = Math.max(-1, Math.min(1, Number(marker.raw ?? marker.pos) || 0));
          const pos = Number(fmt(Number(marker.pos ?? raw)));
          const center = (state.start + state.end) / 2;
          const half = Math.max(1, (state.end - state.start) / 2);
          const x = center + raw * half;
          const beamStart = Number(meta.beamStart ?? 0);
          const beamEnd = Number(meta.beamEnd ?? meta.height);
          const beamCenter = (beamStart + beamEnd) / 2;
          const beamHalf = Math.max(1, (beamEnd - beamStart) / 2);
          const storedLateral = Number(marker.lateral);
          const lateral = Number.isFinite(storedLateral)
            ? Math.max(-0.5, Math.min(0.5, storedLateral))
            : 0;
          const y = beamCenter + lateral * 2 * beamHalf;
          return {
            ...marker,
            x,
            y,
            raw,
            pos,
            side: marker.side ?? sideFor(x, y),
            lateral: lateralFor(x, y),
            arcs
          };
        });
        if (!legacy) {
          state.start = Number(saved.start ?? meta.start);
          state.end = Number(saved.end ?? meta.end);
        }
        for (const marker of state.markers) {
          if (!typeDefs.some(item => item.name === marker.type)) {
            typeDefs.push({name: marker.type, label: marker.type, expected: null});
          }
        }
        if (typeDefs.some(item => item.name === saved.type)) state.type = saved.type;
        if (typeof saved.snap === "boolean") snap.checked = saved.snap;
        if (legacy) localStorage.removeItem(restoredKey);
        saveState();
      } catch {
        localStorage.removeItem(storageKey);
      }
    }

    // 预载旧项目 JSON：按当前图片尺寸把 posPercent / side / lateral 换算成像素坐标，
    // 让用户在已有标注上继续修改；本机已有保存记录时不覆盖。
    function applyPreload() {
      if (!Array.isArray(meta.preload) || meta.preload.length === 0) return;
      if (state.markers.length > 0) return;
      const center = (state.start + state.end) / 2;
      const half = Math.max(1, (state.end - state.start) / 2);
      const beam = beamBounds();
      state.markers = meta.preload.map((item, index) => {
        const pos = Math.max(-1, Math.min(1, Number(item.posPercent) || 0));
        const side = item.side === "port" || item.side === "starboard" ? item.side : "center";
        const fallbackLateral = side === "port" ? -0.22 : side === "starboard" ? 0.22 : 0;
        const parsedLateral = Number(item.lateral);
        const lateral = Number.isFinite(parsedLateral)
          ? Math.max(-0.5, Math.min(0.5, parsedLateral))
          : fallbackLateral;
        const transverse = beam.center + lateral * 2 * beam.half;
        const longitudinal = center + pos * half;
        const x = longitudinal;
        const y = transverse;
        return {
          id: item.id || `preload-${index}`,
          type: item.type,
          x,
          y,
          raw: pos,
          pos,
          side,
          lateral: lateralFor(x, y),
          snapped: Boolean(item.snapped),
          arcs: normalizeArcs(item.arcs ?? recommendArc(item.type, pos, side)),
        };
      });
      for (const marker of state.markers) {
        if (!typeDefs.some(def => def.name === marker.type)) {
          typeDefs.push({name: marker.type, label: marker.type, expected: null});
        }
      }
      saveState();
    }

    function renderTypeButtons() {
      typeButtons.innerHTML = "";
      typeDefs.forEach((definition, index) => {
        const count = markerCount(definition.name);
        const button = document.createElement("button");
        button.className = `type${state.type === definition.name ? " active" : ""}`;
        button.dataset.type = definition.name;
        button.textContent = definition.expected == null
          ? `${definition.label} ${count}`
          : `${definition.label} ${count}/${definition.expected}`;
        const dot = document.createElement("span");
        dot.className = "type-dot";
        dot.style.background = colorForType(definition.name);
        button.prepend(dot);
        if (index < 9) button.title = `快捷键 ${index + 1}`;
        typeButtons.appendChild(button);
      });
    }

    function recommendArc(type, pos, side = "center") {
      let arcs;
      if (type === "missile") {
        // 导弹发射装置可全向回转（如 Mk 10 双臂发射架），默认整圈覆盖；
        // 上层建筑遮挡的扇区再人工修正，不按舷侧拆成单边。
        arcs = { rightStart: 0, rightEnd: 180, leftStart: 180, leftEnd: 360 };
      } else if (type === "torpedo") {
        arcs = { rightStart: 30, rightEnd: 150, leftStart: 210, leftEnd: 330 };
      } else if (type === "main") {
        if (side !== "center") {
          arcs = { rightStart: 0, rightEnd: 180, leftStart: 180, leftEnd: 360 };
        } else if (pos > 0.25) {
          arcs = { rightStart: 0, rightEnd: 150, leftStart: 210, leftEnd: 360 };
        } else if (pos < -0.25) {
          arcs = { rightStart: 30, rightEnd: 180, leftStart: 180, leftEnd: 330 };
        } else {
          arcs = { rightStart: 45, rightEnd: 135, leftStart: 225, leftEnd: 315 };
        }
      } else if (pos > 0.25) {
        arcs = { rightStart: 30, rightEnd: 150, leftStart: 210, leftEnd: 330 };
      } else if (pos < -0.25) {
        arcs = { rightStart: 45, rightEnd: 180, leftStart: 180, leftEnd: 315 };
      } else {
        arcs = { rightStart: 0, rightEnd: 180, leftStart: 180, leftEnd: 360 };
      }
      if (side === "starboard") {
        return { ...arcs, leftStart: 360, leftEnd: 360 };
      }
      if (side === "port") {
        return { ...arcs, rightStart: 0, rightEnd: 0 };
      }
      return arcs;
    }

    function nearestSameType(raw) {
      if (!snap.checked) return null;
      const tolerance = SNAP_TOLERANCE;
      let best = null;
      let bestDistance = Infinity;
      for (const marker of state.markers) {
        if (marker.type !== state.type) continue;
        const distance = Math.abs(marker.raw - raw);
        if (distance <= tolerance && distance < bestDistance) {
          best = marker;
          bestDistance = distance;
        }
      }
      return best;
    }

    function nearestOppositeSameType(raw, side) {
      if (!snap.checked || side === "center") return null;
      const tolerance = SNAP_TOLERANCE;
      let best = null;
      let bestDistance = Infinity;
      for (const marker of state.markers) {
        if (marker.type !== state.type || marker.side === side || marker.side === "center") continue;
        const distance = Math.abs(marker.raw - raw);
        if (distance <= tolerance && distance < bestDistance) {
          best = marker;
          bestDistance = distance;
        }
      }
      return best;
    }

    function mirrorArc(start, end) {
      if (start === 0 && end === 0) return [360, 360];
      if (start === 360 && end === 360) return [0, 0];
      // 按舰体艏艉轴镜像：舰艏/舰艉方向不变，左右舷互换。
      return [360 - end, 360 - start];
    }

    function mirrorArcs(arcs) {
      const [rightStart, rightEnd] = mirrorArc(arcs.leftStart, arcs.leftEnd);
      const [leftStart, leftEnd] = mirrorArc(arcs.rightStart, arcs.rightEnd);
      return { rightStart, rightEnd, leftStart, leftEnd };
    }

    // normalizeSymmetry 把中轴标记归零，并把同一类型、同一纵向位置的左右挂点精确镜像。
    // 正常添加时已经会吸附；这里兜底旧本地数据、预载项目和切换吸附开关后的标记。
    function normalizeSymmetry() {
      const bounds = beamBounds();
      for (const marker of state.markers) {
        marker.side = marker.side ?? sideFor(marker.x, marker.y);
        if (marker.side === "center") {
          [marker.x, marker.y] = withTransverse(marker.x, marker.y, bounds.center);
        }
      }
      if (snap.checked) {
        const groups = new Map();
        for (const marker of state.markers) {
          if (marker.side === "center") continue;
          const key = `${marker.type}|${fmt(marker.pos)}`;
          if (!groups.has(key)) groups.set(key, []);
          groups.get(key).push(marker);
        }
        const portSign = bounds.lowSideIsPort ? -1 : 1;
        for (const group of groups.values()) {
          const port = group.filter(marker => marker.side === "port");
          const starboard = group.filter(marker => marker.side === "starboard");
          if (port.length === 0 || port.length !== starboard.length) continue;
          const distanceFromCenter = marker =>
            Math.abs(transverseCoord(marker.x, marker.y) - bounds.center);
          port.sort((a, b) => distanceFromCenter(a) - distanceFromCenter(b));
          starboard.sort((a, b) => distanceFromCenter(a) - distanceFromCenter(b));
          for (let i = 0; i < port.length; i += 1) {
            const distance = (distanceFromCenter(port[i]) + distanceFromCenter(starboard[i])) / 2;
            [port[i].x, port[i].y] = withTransverse(
              port[i].x, port[i].y, bounds.center + portSign * distance,
            );
            [starboard[i].x, starboard[i].y] = withTransverse(
              starboard[i].x, starboard[i].y, bounds.center - portSign * distance,
            );
            port[i].side = sideFor(port[i].x, port[i].y);
            starboard[i].side = sideFor(starboard[i].x, starboard[i].y);
          }
        }
      }
      for (const marker of state.markers) {
        marker.lateral = lateralFor(marker.x, marker.y);
      }
    }

    function addMarker(x, y) {
      const raw = calcPos(x);
      const nearest = nearestSameType(raw);
      const side = sideFor(x, y);
      const opposite = nearestOppositeSameType(raw, side);
      const reference = opposite ?? nearest;
      const pos = reference ? reference.pos : Number(raw.toFixed(DECIMALS));
      let arcs = recommendArc(state.type, pos, side);
      if (opposite) {
        arcs = mirrorArcs(opposite.arcs);
      } else if (nearest && nearest.side === side) {
        arcs = { ...nearest.arcs };
      }
      let markerX = x;
      let markerY = y;
      if (side === "center") {
        [markerX, markerY] = withTransverse(x, y, beamBounds().center);
      } else if (opposite) {
        const mirrored = 2 * beamBounds().center - transverseCoord(opposite.x, opposite.y);
        [markerX, markerY] = withTransverse(x, y, mirrored);
      }
      const marker = {
        id: crypto.randomUUID(),
        type: state.type,
        x: markerX,
        y: markerY,
        raw,
        pos,
        side: sideFor(markerX, markerY),
        lateral: lateralFor(markerX, markerY),
        snapped: Boolean(reference),
        arcs
      };
      pushUndo();
      state.markers.push(marker);
      state.selected = marker.id;
      normalizeSymmetry();
      const label = typeDefinition(state.type).label;
      const note = side === "center" ? "（居中）" : opposite ? "（对侧镜像）" : reference ? "（已吸附）" : "";
      status.textContent = `已添加 ${label}${note}`;
      render();
      saveState();
    }

    function deleteMarker(id) {
      const index = state.markers.findIndex(marker => marker.id === id);
      if (index < 0) return;
      pushUndo();
      state.markers.splice(index, 1);
      if (state.selected === id) {
        state.selected = state.markers[Math.min(index, state.markers.length - 1)]?.id ?? null;
      }
      status.textContent = "已删除标记";
      render();
      saveState();
    }

    function renderOverlay() {
      overlay.innerHTML = "";
      const marker = selectedMarker();
      if (marker) {
        const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
        svg.id = "arcPreview";
        svg.setAttribute("viewBox", `0 0 ${meta.width} ${meta.height}`);
        svg.setAttribute("preserveAspectRatio", "none");

        // 射界圆周至少延伸到离当前炮位最远的画布角落。
        const radius = Math.max(
          Math.hypot(marker.x, marker.y),
          Math.hypot(meta.width - marker.x, marker.y),
          Math.hypot(marker.x, meta.height - marker.y),
          Math.hypot(meta.width - marker.x, meta.height - marker.y),
        );
        const circle = document.createElementNS("http://www.w3.org/2000/svg", "circle");
        circle.setAttribute("cx", marker.x);
        circle.setAttribute("cy", marker.y);
        circle.setAttribute("r", radius);
        circle.setAttribute("class", "arc-circle");
        svg.appendChild(circle);

        const point = angle => {
          const radians = angle * Math.PI / 180;
          return [marker.x + radius * Math.cos(radians), marker.y + radius * Math.sin(radians)];
        };
        const addSector = (start, end, side) => {
          start = Math.max(0, Math.min(360, Number(start)));
          end = Math.max(0, Math.min(360, Number(end)));
          if (end <= start) return;
          const [startX, startY] = point(start);
          const [endX, endY] = point(end);
          const largeArc = end - start > 180 ? 1 : 0;
          const path = document.createElementNS("http://www.w3.org/2000/svg", "path");
          path.setAttribute(
            "d",
            `M ${marker.x} ${marker.y} L ${startX} ${startY} A ${radius} ${radius} 0 ${largeArc} 1 ${endX} ${endY} Z`,
          );
          path.setAttribute("class", `arc-sector ${side}`);
          svg.appendChild(path);
        };
        addSector(marker.arcs.rightStart, marker.arcs.rightEnd, "starboard");
        addSector(marker.arcs.leftStart, marker.arcs.leftEnd, "port");
        overlay.appendChild(svg);
      }
      for (const [coord, className] of [[state.start, "start"], [state.end, "end"]]) {
        const line = document.createElement("div");
        line.className = "cal-line";
        line.style.left = `${(coord / meta.width) * 100}%`;
        line.dataset.side = className;
        overlay.appendChild(line);
      }
      state.markers.forEach((marker, index) => {
        const node = document.createElement("div");
        node.className = `marker ${marker.type}${marker.id === state.selected ? " selected" : ""}`;
        node.style.left = `${(marker.x / meta.width) * 100}%`;
        node.style.top = `${(marker.y / meta.height) * 100}%`;
        node.style.background = colorForType(marker.type);
        node.title = `${index + 1}. ${typeDefinition(marker.type).label}`;
        node.addEventListener("click", event => {
          event.stopPropagation();
          selectMarker(marker.id);
        });
        overlay.appendChild(node);
      });
    }

    function renderList() {
      markerList.innerHTML = "";
      if (state.markers.length === 0) {
        const empty = document.createElement("li");
        empty.className = "empty";
        empty.textContent = "暂无标记";
        markerList.appendChild(empty);
        return;
      }
      state.markers.forEach((marker, index) => {
        const item = document.createElement("li");
        if (marker.id === state.selected) item.classList.add("selected");
        const pick = document.createElement("button");
        pick.type = "button";
        pick.className = "marker-pick";
        const dot = document.createElement("span");
        dot.className = "marker-dot";
        dot.style.background = colorForType(marker.type);
        const label = document.createElement("span");
        label.textContent = `${index + 1}. ${typeDefinition(marker.type).label}`;
        pick.append(dot, label);
        pick.addEventListener("click", () => selectMarker(marker.id));
        const actions = document.createElement("span");
        actions.className = "marker-actions";
        const centerButton = document.createElement("button");
        centerButton.type = "button";
        centerButton.className = "center";
        centerButton.textContent = marker.side === "center" ? "已居中" : "设为中轴";
        centerButton.disabled = marker.side === "center";
        centerButton.title = "把该挂点吸附到舰体中轴，lateral=0";
        centerButton.addEventListener("click", event => {
          event.stopPropagation();
          pushUndo();
          const [x, y] = withTransverse(marker.x, marker.y, beamBounds().center);
          marker.x = x;
          marker.y = y;
          marker.side = "center";
          state.selected = marker.id;
          normalizeSymmetry();
          status.textContent = "已设为中轴";
          render();
          saveState();
        });
        const remove = document.createElement("button");
        remove.type = "button";
        remove.className = "remove-marker";
        remove.textContent = "删除";
        remove.title = "删除 (Delete)";
        remove.addEventListener("click", event => {
          event.stopPropagation();
          deleteMarker(marker.id);
        });
        actions.append(centerButton, remove);
        item.append(pick, actions);
        markerList.appendChild(item);
      });
      const selectedItem = markerList.querySelector("li.selected");
      if (selectedItem) {
        const itemRect = selectedItem.getBoundingClientRect();
        const listRect = markerList.getBoundingClientRect();
        if (itemRect.top < listRect.top) markerList.scrollTop -= listRect.top - itemRect.top;
        else if (itemRect.bottom > listRect.bottom) markerList.scrollTop += itemRect.bottom - listRect.bottom;
      }
    }

    function refreshAnglePresets() {
      const marker = selectedMarker();
      document.querySelectorAll(".angle-presets button").forEach(button => {
        const side = button.dataset.side;
        button.classList.toggle(
          "current",
          Boolean(marker) &&
            Number(button.dataset.start) === marker.arcs[`${side}Start`] &&
            Number(button.dataset.end) === marker.arcs[`${side}End`]
        );
      });
    }

    function refreshNoArcState() {
      const marker = selectedMarker();
      noArcButton.classList.toggle("active", Boolean(marker) && isNoArc(marker.arcs));
    }

    function syncRangeSlider(side) {
      const startInput = arcInputs[`${side}Start`];
      const endInput = arcInputs[`${side}End`];
      const start = Number(startInput.value);
      const end = Number(endInput.value);
      rangeFills[side].style.left = `${(start / 360) * 100}%`;
      rangeFills[side].style.width = `${((end - start) / 360) * 100}%`;
      // 两端重合时让滑出区间的那一端在上层：低角度可向右拖出，高角度可向左拖出。
      const endOnTop = start !== end || start <= 180;
      startInput.style.zIndex = endOnTop ? "1" : "2";
      endInput.style.zIndex = endOnTop ? "2" : "1";
      rangeOutputs[side].textContent = `${start}° – ${end}°`;
    }

    function fillArcs(marker) {
      const disabled = !marker;
      Object.values(arcInputs).forEach(input => { input.disabled = disabled; });
      Object.values(rangeSliders).forEach(slider => {
        slider.classList.toggle("disabled", disabled);
      });
      document.querySelectorAll(".angle-presets button").forEach(button => {
        button.disabled = disabled;
      });
      noArcButton.disabled = disabled;
      recommendArcButton.disabled = disabled;
      if (!marker) {
        Object.values(arcInputs).forEach(input => { input.value = "0"; });
        Object.keys(rangeSliders).forEach(side => syncRangeSlider(side));
        Object.values(rangeOutputs).forEach(output => { output.textContent = "—"; });
        document.getElementById("arcTarget").textContent = "";
        refreshAnglePresets();
        refreshNoArcState();
        return;
      }
      marker.arcs = normalizeArcs(marker.arcs);
      Object.entries(arcInputs).forEach(([key, input]) => {
        input.value = String(marker.arcs[key]);
      });
      Object.keys(rangeSliders).forEach(side => syncRangeSlider(side));
      document.getElementById("arcTarget").textContent = `· ${typeDefinition(marker.type).label}`;
      refreshAnglePresets();
      refreshNoArcState();
    }

    function syncArcInputs(event) {
      const marker = selectedMarker();
      if (!marker) return;
      noteArcGesture();
      marker.arcs = {
        rightStart: normalizeAngle(arcInputs.rightStart.value),
        rightEnd: normalizeAngle(arcInputs.rightEnd.value),
        leftStart: normalizeAngle(arcInputs.leftStart.value),
        leftEnd: normalizeAngle(arcInputs.leftEnd.value)
      };
      for (const side of ["right", "left"]) {
        const startKey = `${side}Start`;
        const endKey = `${side}End`;
        if (marker.arcs[startKey] > marker.arcs[endKey]) {
          if (event?.target?.id === startKey) marker.arcs[startKey] = marker.arcs[endKey];
          else marker.arcs[endKey] = marker.arcs[startKey];
        }
      }
      Object.entries(arcInputs).forEach(([key, input]) => {
        input.value = String(marker.arcs[key]);
      });
      Object.keys(rangeSliders).forEach(side => syncRangeSlider(side));
      refreshAnglePresets();
      refreshNoArcState();
      renderOverlay();
      saveState();
    }

    function selectedMarker() {
      return state.markers.find(marker => marker.id === state.selected) ?? null;
    }

    function selectMarker(id) {
      state.selected = id;
      status.textContent = "";
      render();
    }

    function render() {
      renderTypeButtons();
      renderOverlay();
      renderList();
      fillArcs(selectedMarker());
      syncArcPanel();
    }

    // 射界面板只针对选中的标记；弹射器的射出方向由配置统一给，不需要射界。
    function syncArcPanel() {
      const marker = selectedMarker();
      document.getElementById("arcPanel").style.display =
        marker && marker.type !== "catapult" ? "" : "none";
    }

    ship.addEventListener("click", event => {
      const rect = ship.getBoundingClientRect();
      const x = (event.clientX - rect.left) * meta.width / rect.width;
      const y = (event.clientY - rect.top) * meta.height / rect.height;
      addMarker(x, y);
    });

    function selectType(name) {
      if (!typeDefs.some(item => item.name === name)) return;
      if (state.type !== name) state.selected = null;
      state.type = name;
      status.textContent = `当前类型：${typeDefinition(state.type).label}`;
      render();
      saveState();
    }

    typeButtons.addEventListener("click", event => {
      const button = event.target.closest(".type");
      if (!button) return;
      selectType(button.dataset.type);
    });

    recommendArcButton.addEventListener("click", () => {
      const marker = selectedMarker();
      if (!marker) return;
      const arcs = normalizeArcs(recommendArc(marker.type, marker.pos, marker.side));
      if (sameArcs(marker.arcs, arcs)) return;
      pushUndo();
      marker.arcs = arcs;
      fillArcs(marker);
      renderOverlay();
      saveState();
    });

    noArcButton.addEventListener("click", () => {
      const marker = selectedMarker();
      if (!marker) return;
      const arcs = normalizeArcs(NO_ARC);
      if (sameArcs(marker.arcs, arcs)) return;
      pushUndo();
      marker.arcs = arcs;
      status.textContent = "已设为没有射界";
      fillArcs(marker);
      renderOverlay();
      saveState();
    });

    Object.values(arcInputs).forEach(input => {
      input.addEventListener("input", syncArcInputs);
    });

    document.querySelector(".arc-grid").addEventListener("click", event => {
      const button = event.target.closest("button[data-start]");
      const marker = selectedMarker();
      if (!button || !marker) return;
      const side = button.dataset.side;
      const arcs = normalizeArcs({
        ...marker.arcs,
        [`${side}Start`]: button.dataset.start,
        [`${side}End`]: button.dataset.end
      });
      if (sameArcs(marker.arcs, arcs)) return;
      pushUndo();
      marker.arcs = arcs;
      fillArcs(marker);
      renderOverlay();
      saveState();
    });

    async function copyText(text, label) {
      try {
        await navigator.clipboard.writeText(text);
        status.textContent = `${label}已复制。`;
      } catch {
        const helper = document.createElement("textarea");
        helper.value = text;
        helper.style.position = "fixed";
        helper.style.opacity = "0";
        document.body.appendChild(helper);
        helper.focus();
        helper.select();
        document.execCommand("copy");
        helper.remove();
        status.textContent = `${label}已尝试复制。`;
      }
    }

    document.getElementById("copyProject").addEventListener("click", () => {
      const mismatches = typeDefs
        .filter(item => item.expected != null && markerCount(item.name) !== item.expected)
        .map(item => `${item.label} ${markerCount(item.name)}/${item.expected}`);
      const label = mismatches.length > 0
        ? `项目 JSON（数量提示：${mismatches.join("，")}）`
        : "项目 JSON";
      copyText(JSON.stringify(projectData(), null, 2), label);
    });

    document.getElementById("copyAll").addEventListener("click", () => {
      const prefix = "jutland-turret-marker:";
      const out = {};
      for (let i = 0; i < localStorage.length; i += 1) {
        const key = localStorage.key(i);
        if (!key || !key.startsWith(prefix)) continue;
        try {
          out[key.slice(prefix.length)] = JSON.parse(localStorage.getItem(key));
        } catch {
          out[key.slice(prefix.length)] = null;
        }
      }
      copyText(
        JSON.stringify(out, null, 2),
        `全部舰船 JSON（本机已标 ${Object.keys(out).length} 张图）`
      );
    });

    function isTextField(target) {
      if (!(target instanceof HTMLElement)) return false;
      if (target.isContentEditable) return true;
      if (target.tagName === "TEXTAREA" || target.tagName === "SELECT") return true;
      return target.tagName === "INPUT" &&
        !["range", "checkbox", "radio", "button", "submit"].includes(target.type);
    }

    document.addEventListener("keydown", event => {
      if ((event.ctrlKey || event.metaKey) && !event.altKey && event.key.toLowerCase() === "z") {
        if (isTextField(event.target)) return;
        event.preventDefault();
        undo();
        return;
      }
      if (event.ctrlKey || event.metaKey || event.altKey) return;
      if (isTextField(event.target)) return;
      if (event.key === "Escape") {
        if (state.selected === null) return;
        state.selected = null;
        status.textContent = "";
        render();
        event.preventDefault();
        return;
      }
      if (event.key === "Delete" || event.key === "Backspace") {
        if (!state.selected) return;
        deleteMarker(state.selected);
        event.preventDefault();
        return;
      }
      if (/^[1-9]$/.test(event.key)) {
        const definition = typeDefs[Number(event.key) - 1];
        if (!definition) return;
        selectType(definition.name);
        event.preventDefault();
      }
    });

    snap.addEventListener("change", () => {
      normalizeSymmetry();
      saveState();
      render();
    });
    restoreState();
    applyPreload();
    normalizeSymmetry();
    saveState();
    status.textContent = meta.edgeWarning ? `警告：${meta.edgeWarning}` : "";
    render();
  </script>
</body>
</html>
"""


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(description="Mark ship weapon posPercent values in a browser.")
    parser.add_argument("image", type=Path, nargs="*", help="one or more top-view PNG paths")
    parser.add_argument(
        "--batch",
        type=Path,
        help="JSON manifest with an image list and per-image expected counts",
    )
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--port", type=int, default=8765)
    parser.add_argument(
        "--bow",
        choices=("auto", "top", "bottom", "left", "right"),
        default="auto",
        help="source image bow direction; auto treats portrait as top and landscape as right",
    )
    parser.add_argument(
        "--types",
        default="main,secondary,aa,torpedo,rocket,missile,custom",
        help="comma-separated type names with optional expected counts, e.g. main:5,aa75:8",
    )
    parser.add_argument(
        "--markers",
        type=Path,
        help="optional exported project JSON used to preload markers for editing",
    )
    parser.add_argument("--check", action="store_true", help="print image metadata and exit")
    parser.add_argument("--no-open", action="store_true", help="do not open the browser automatically")
    return parser.parse_args()


TYPE_LABELS = {
    "main": "主炮",
    "secondary": "副炮",
    "aa": "防空炮",
    "catapult": "弹射器",
    "aa75": "75mm 高炮",
    "aa37": "37mm 高炮",
    "aa37q": "37mm 四联装高炮",
    "aa37t": "37mm 双联装高炮",
    "aa65": "65mm 高炮",
    "aa135": "135mm 高平炮",
    "aa90": "90mm 高炮",
    "aa100": "100mm 高炮",
    "aa40": "40mm 高炮",
    "aa132": "13.2mm 机枪",
    "aa132q": "13.2mm 四联装机枪",
    "aa132t": "13.2mm 双联装机枪",
    "aa20": "20mm 机炮",
    "aa20d": "20mm 双联",
    "aa20q": "20mm 四联",
    "aa25d": "25mm 双联",
    "aa25t": "25mm 三联",
    "aa25s": "25mm 单装",
    "aa127": "127mm 双联高平炮",
    "aa40d": "40mm 双联",
    "aa12d": "12.7mm 双联",
    "uk102d": "双联 102mm 高平炮",
    "uk20s": "20mm 厄利孔单装",
    "uk20d": "20mm 厄利孔双联",
    "uk20q": "20mm 厄利孔四联",
    "uk40s": "2磅砰砰炮单装",
    "uk40q": "2磅砰砰炮四联",
    "uk40e": "2磅砰砰炮八联",
    "uk40b": "40mm 博福斯四联",
    "uk50q": ".5 四联机枪",
    "uk50d": ".5 双联机枪",
    "us40q": "40mm 博福斯四联",
    "us40d": "40mm 博福斯双联",
    "us20s": "20mm 厄利孔单装",
    "us20d": "20mm 厄利孔双联",
    "us12q": ".5 四联机枪",
    "us12d": ".5 双联机枪",
    "us28q": "1.1英寸四联",
    "torpedo": "鱼雷",
    "rocket": "火箭炮",
    "missile": "导弹",
    "vls": "通用垂发",
    "trident": "三叉戟垂发",
    "ram": "海拉姆 RAM",
    "custom": "自定义",
}


def load_batch(path: Path) -> tuple[list[Path], dict[str, dict[str, int]], str]:
    """读取批量清单：图片路径、每张图的类型预期数量、类型名。

    清单形如：
        {"types": "catapult",
         "ships": [{"image": "a.png", "catapult": 2, "_note": "舰尾两舷"}]}
    以 "_" 开头的字段是给人看的备注，不进预期数量。图片相对路径按当前工作目录解析。
    预览方向由图片尺寸和 --bow 自动决定，始终保证舰艏朝右。
    """
    data = json.loads(path.read_text(encoding="utf-8"))
    if not isinstance(data, dict):
        raise ValueError("--batch 需要一个 JSON 对象")
    images: list[Path] = []
    expectations: dict[str, dict[str, int]] = {}
    for item in data.get("ships", []):
        if isinstance(item, str):
            images.append(Path(item))
            continue
        rel = item.get("image")
        if not rel:
            raise ValueError("--batch 里每一项都要有 image")
        image = Path(rel)
        images.append(image)
        counts = {
            key: int(value)
            for key, value in item.items()
            if key != "image" and not key.startswith("_")
        }
        if counts:
            expectations[image.stem] = counts
    return images, expectations, data.get("types", "catapult")


def parse_types(value: str) -> list[dict]:
    """Parse comma-separated marker types and optional expected counts."""
    result: list[dict] = []
    seen: set[str] = set()
    for raw_item in value.split(","):
        item = raw_item.strip()
        if not item:
            continue
        name, separator, count_text = item.partition(":")
        name = name.strip()
        if not name or name in seen:
            continue
        expected = None
        if separator:
            try:
                expected = int(count_text)
            except ValueError as exc:
                raise ValueError(f"invalid expected count for type {name!r}: {count_text!r}") from exc
            if expected < 0:
                raise ValueError(f"expected count for type {name!r} must be non-negative")
        seen.add(name)
        result.append({
            "name": name,
            "label": TYPE_LABELS.get(name, name),
            "expected": expected,
        })
    if not result:
        raise ValueError("--types must include at least one type")
    return result


BOW_DIRECTIONS = ("top", "right", "bottom", "left")


def bow_rotation(bow: str) -> int:
    """Return clockwise degrees needed to turn a source bow direction to the right."""
    return ((BOW_DIRECTIONS.index("right") - BOW_DIRECTIONS.index(bow)) % 4) * 90


def load_image(path: Path, bow: str = "auto") -> tuple[Image.Image, str, int]:
    """Load a PNG as RGBA and rotate its preview clockwise until the bow faces right."""
    if path.suffix.lower() != ".png":
        raise ValueError("image must be a PNG")
    with Image.open(path) as opened:
        if opened.format != "PNG":
            raise ValueError("image must be a PNG")
        image = opened.convert("RGBA")
    source_bow = ("top" if image.height >= image.width else "right") if bow == "auto" else bow
    rotation = bow_rotation(source_bow)
    if rotation:
        image = image.rotate(-rotation, expand=True)
    return image, source_bow, rotation


def load_meta(image: Image.Image, name: str) -> dict:
    """Calculate the longitudinal bounds for the bow-right preview."""
    bbox = image.getchannel("A").getbbox()
    if bbox is None:
        raise ValueError("image has no visible pixels")
    left, top, right, bottom = bbox
    right -= 1
    bottom -= 1
    start, end = left, right
    if end <= start:
        raise ValueError("image has no usable longitudinal extent")
    edge_warnings = []
    if start <= 1:
        edge_warnings.append("舰艉或首个端点贴边")
    if end >= image.width - 2:
        edge_warnings.append("舰艏或末端端点贴边")
    # 横向范围取图片上下边界；
    # 页面用它在标注时实时换算 pos.lateral（舰体全宽比例，0 中线、±0.5 舷边）。
    return {
        "name": name,
        "width": image.width,
        "height": image.height,
        "axis": "x",
        "start": start,
        "end": end,
        "beamStart": top,
        "beamEnd": bottom,
        "bow": "right",
        "edgeWarning": "；".join(edge_warnings),
    }


def encode_png(image: Image.Image) -> bytes:
    """Encode the in-memory preview as PNG bytes for the local web server."""
    output = io.BytesIO()
    image.save(output, format="PNG")
    return output.getvalue()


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
            entry = entries[self.query_index()]
            if path == "/":
                html = HTML.replace("__META__", json.dumps(entry["meta"], ensure_ascii=False))
                payload = html.encode("utf-8")
                content_type = "text/html; charset=utf-8"
            elif path == "/meta":
                payload = json.dumps(entry["meta"], ensure_ascii=False).encode("utf-8")
                content_type = "application/json; charset=utf-8"
            elif path == "/image":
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
    images = list(args.image)
    expectations: dict[str, dict[str, int]] = {}
    types_spec = args.types
    if args.batch is not None:
        batch_images, expectations, batch_types = load_batch(args.batch)
        images.extend(batch_images)
        types_spec = batch_types
    if not images:
        raise SystemExit("至少给一张俯视图，或用 --batch 指定清单")

    preload_markers: list[dict] = []
    if args.markers is not None:
        preload_markers = json.loads(args.markers.read_text(encoding="utf-8")).get("markers", [])
        if not isinstance(preload_markers, list):
            raise ValueError(f"{args.markers}: markers must be a list")

    entries: list[dict] = []
    for raw_path in images:
        image_path = raw_path.resolve()
        if not image_path.is_file():
            raise FileNotFoundError(image_path)
        image, source_bow, rotation = load_image(image_path, args.bow)
        meta = load_meta(image, image_path.stem)
        meta["sourceBow"] = source_bow
        meta["rotation"] = rotation
        meta["path"] = str(image_path)
        meta["key"] = str(image_path)
        meta["types"] = parse_types(types_spec)
        meta["preload"] = preload_markers
        # 清单里给了这张图的预期数量就覆盖全局默认值，界面按舰显示「已标/应有」。
        for item in meta["types"]:
            if image_path.stem in expectations and item["name"] in expectations[image_path.stem]:
                item["expected"] = expectations[image_path.stem][item["name"]]
        meta["index"] = len(entries)
        entries.append(
            {
                "meta": meta,
                "bytes": encode_png(image),
                "type": mimetypes.guess_type(image_path.name)[0] or "application/octet-stream",
            }
        )

    # 批量模式下每张图的 meta 都带上完整舰船清单，前端据此生成切换下拉框。
    ships = [{"index": item["meta"]["index"], "name": item["meta"]["name"]} for item in entries]
    for item in entries:
        item["meta"]["ships"] = ships

    if args.check:
        print(json.dumps([item["meta"] for item in entries], ensure_ascii=False, indent=2))
        return

    handler = make_handler(entries)
    server = ThreadingHTTPServer((args.host, args.port), handler)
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
