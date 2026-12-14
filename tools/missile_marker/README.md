# Missile Split Marker

这是一个本地浏览器工具，用于在导弹**俯视图**上点击标记“弹头 / 各级助推器”的分离点，并生成 `configs/bullets.json5` 里的 `sections`。支持 1~3 条分离线，对应 2~4 段：两段导弹标 1 条，三叉戟 D5 这种“弹头 + 三级助推”标 3 条。

## 依赖

- Python 3
- Pillow
- 现代浏览器

## 启动

在仓库根目录执行，默认加载 `resources/images/bullets/missiles/` 下全部导弹贴图：

```bash
python3 tools/missile_marker/server.py
```

也可以只加载指定图片：

```bash
python3 tools/missile_marker/server.py \
  resources/images/bullets/missiles/RIM-2D.png \
  resources/images/bullets/missiles/ASROC.png
```

或通过 Makefile：

```bash
make missile-marker
make missile-marker IMAGE=resources/images/bullets/missiles/RIM-2D.png
```

浏览器会自动打开 `http://127.0.0.1:8766/`；不想自动打开时加 `--no-open`。

只打印图片元数据、不启动服务：

```bash
python3 tools/missile_marker/server.py --check
```

## 使用流程

1. 在上方下拉框选择导弹；所有图片共用同一套“弹头方向”和倍率设置。
2. 默认弹头在上方（现有导弹贴图都是机头朝上）。如果某张图弹头朝下，把“弹头方向”改成“在下方”。
3. 在弹体上点击要切断的位置；每条红线是一级分离线，最多 3 条。已有 3 条时，点击会替换离点击位置最近的一条。
4. 右侧会显示每条线的物理 y、从弹头到弹尾的分段比例，以及第一段 / 最后一段裁切预览；`分离 1/2/3` 数字框可直接改精确位置，`↑` / `↓` 微调最后一条线（`Shift` 5 像素）。
5. 点“删除最后一条线”可撤销一条；整弹飞行点“不需要标记”。
6. 全部标完后点“复制全部 JSON”，一次拿到所有导弹的结果；也可以只复制当前导弹。

标记和“不需要标记”状态按图片路径保存在浏览器本地存储里，刷新或重启服务后仍在；换浏览器 / 清缓存会丢失。

## 输出格式

“复制全部 JSON”输出一个对象，键是导弹型号名，值是这张图的标记结果：

```json
{
  "RIM-2D": {
    "image": "RIM-2D.png",
    "imagePath": ".../resources/images/bullets/missiles/RIM-2D.png",
    "width": 31,
    "height": 162,
    "bow": "top",
    "noSplit": false,
    "splitY": 86,
    "splitYs": [86],
    "sections": [0.531, 0.469]
  },
  "ASROC": {
    "image": "ASROC.png",
    "imagePath": "...",
    "width": 36,
    "height": 160,
    "bow": "top",
    "noSplit": true
  }
}
```

- `noSplit: false`：`sections` 是从弹头到弹尾的长度比例，必须相加为 1；`splitYs` 是每条分离线的像素 y（1~3 个），`sections` 长度 = `splitYs` 长度 + 1。
- `noSplit: true`：整弹飞行，`configs/bullets.json5` 里不要写 `sections`。
- 工具只负责“切在哪里”；所有导弹都必须在 `configs/bullets.json5` 配置 `launchSpeedRatio` / `accelerationTime`。多级导弹的第一级在到速时抛离，后续级按航程铺开，最后一级在 MIRV 释放半径之前抛离；近距离射击可能到命中都不分离。

## 与运行时裁切的关系

游戏里直接按 `sections` 对同一张贴图做 `SubImage` 裁切，不需要额外素材：

- 分离前画整弹；
- 每抛一级只画剩下的前段，弹头位置不变、弹尾逐级缩短；
- 每一级抛掉的助推段作为独立物体继续飞行、偏转、减速，落水时激起水花。
