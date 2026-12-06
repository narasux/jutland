# Missile Split Marker

这是一个本地浏览器工具，用于在导弹**俯视图**上点击标记“续航弹体 / 助推器”的分离点，并生成 `configs/bullets.json5` 里的 `sections`。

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
3. 在弹体上点击要切断的位置；红线就是分离线，红色半透明区域是**会被抛掉的后段（助推器）**。
4. 右侧会显示前段 / 后段占比和两段裁切预览；用 `↑` / `↓` 微调 1 像素，按住 `Shift` 微调 5 像素。
5. 整弹飞行、不需要分离的导弹，点“不需要标记”；再点一次可取消。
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

- `noSplit: false`：`sections` 是从弹头到弹尾的长度比例，必须相加为 1；前段是续航弹体，后段是抛离的助推器。
- `noSplit: true`：整弹飞行，`configs/bullets.json5` 里不要写 `sections`。
- 工具只负责“切在哪里”；所有导弹都必须在 `configs/bullets.json5` 配置 `launchSpeedRatio` / `accelerationTime`，分体导弹的助推段固定在这一加速段结束、刚到巡航速度的那一刻抛离；近距离射击可能到命中都不分离。

## 与运行时裁切的关系

游戏里直接按 `sections` 对同一张贴图做 `SubImage` 裁切，不需要额外素材：

- 分离前画整弹；
- 分离后只画前段，弹头位置不变、弹尾缩短；
- 抛掉的助推段作为独立物体继续飞行、偏转、减速，落水时激起水花。
