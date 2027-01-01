# Helicopter Landing Spot Marker

本地浏览器工具，用于在舰船俯视图上手动标注直升机起降位并导出 `carrier_decks.json5` 的 `helipads` 坐标。

## 启动

在仓库根目录执行：

```bash
python3 tools/helipad_marker/server.py
```

默认打开 `resources/images/ships/top/aircraft_carrier/america.png`，载入当前配置的两个初始位置，
并将保存结果写到 `raw_resources/helipad_annotation.json`。浏览器默认打开 `http://127.0.0.1:8767/`；
加 `--no-open` 可只启动服务。

```bash
python3 tools/helipad_marker/server.py \
  --image resources/images/ships/top/aircraft_carrier/america.png \
  --initial "0.96,-0.06;0.96,0.06" \
  --out raw_resources/helipad_annotation.json
```

## 操作

- 拖动红色圆点标记起降位；点击舰船图片空白处新增标记。
- 点击标记或右侧列表选中；`Delete` / `Backspace` 删除选中标记；方向键每次微调 1 px，按住 Shift 为 10 px。
- 工具栏支持缩放、重置为 `--initial` 和保存。每次修改也会自动保存到 `--out` 指定的 JSON。
- 选中标记后在右侧查看换算结果；保存后让开发助手读取该 JSON 并写回 `configs/carrier_decks.json5`。

## 坐标口径

图像必须机头朝上、以舰体中心为图像中心。标注页将点击的像素位置换算为：

- `forward = y / 图片高度`：`0` 为舰艏，`1` 为舰艉。
- `lateral = (x - 图片宽度 / 2) / 图片高度`：正值向右舷；横向同样按舰长归一化，不是舰宽。

结果 JSON 同时保存 `forward`、`lateral` 和原图像素坐标 `pixel`。本工具只负责生成标注；
写入配置前请确认起降位数量、顺序以及是否落在甲板可用区域内。
