# Turret Position Marker

这是一个本地浏览器工具，用于在战舰**俯视图**上点击标记火炮的纵向位置，并生成 `posPercent`。

## 依赖

- Python 3
- Pillow
- 现代浏览器

当前实现使用 Python 标准库启动本地 HTTP 服务，不依赖 `tkinter` 或 PyQt。

## 启动

在仓库根目录执行：

```bash
python3 tools/turret_marker/server.py resources/images/ships/top/battleship/bretagne.png
```

也可以通过 Makefile：

```bash
make turret-marker IMAGE=resources/images/ships/top/battleship/bretagne.png
```

浏览器会自动打开类似 `http://127.0.0.1:8765/` 的地址。若不想自动打开浏览器：

```bash
python3 tools/turret_marker/server.py path/to/top.png --no-open
```

如果纵向俯视图过长，可以在浏览器中顺时针横置预览，源图片不会被改写：

```bash
make turret-marker IMAGE=path/to/top.png ROTATE=90
```

推荐在启动时同时给出武器类型和预期数量，界面会显示“已标/应有”，并阻止靠肉眼漏项：

```bash
make turret-marker \
  IMAGE=path/to/top.png \
  ROTATE=90 \
  TYPES='main:5,secondary:14,aa75:8,aa132:4,aa20:7,aa20d:2'
```

只检查图片边界，不启动服务：

```bash
python3 tools/turret_marker/server.py path/to/top.png --check
```

换素材后想在旧标注上继续修改，可以把旧的项目 JSON 预载进来（按 `posPercent`、左右舷与 `lateral` 换算到当前图片尺寸，旧像素坐标不参与；缺少 `lateral` 时才按左右舷估算）：

```bash
python3 tools/turret_marker/server.py path/to/new_top.png --markers old-project.json
```

预载只在当前图片没有本地保存记录时生效，避免覆盖已有的浏览器内标注。

## 使用流程

1. 使用**俯视图**，不要使用侧视图或上下两张合图。默认舰艏在图片上方。
2. 图片会按原始比例放大到画布最大宽度，舰体长轴随之拉到最长；超出画布的部分可滚动查看。
3. 舰体画布占满页面宽度，标记列表和射界/导出面板排列在画布下方。
4. 工具会根据 Alpha 边界自动识别舰体首尾端点；如识别不准，点击“手动校准”，分别点击两个端点，顺序不限。
5. 选择武器类型，然后点击炮塔位置。
6. 列表显示每个标记的 `posPercent`，可删除错误标记；需要严格居中的挂点可点击“设为中轴”。
7. 点击“复制项目 JSON”导出包含类型、左右舷、像素坐标、两位小数 `posPercent`、射界和数量校验的结构化结果。
8. 选中某个标记时，地图会以半透明圆周扇区显示其射界，并延伸至当前预览画布边缘；绿色表示右舷，蓝色表示左舷。

`posPercent` 的计算与运行时一致：以校准中心为 `0`，向舰艏为正、向舰艉为负，范围约为 `-1..1`。默认舰艏在上方；如果舰艏在下方，启动时增加 `--bow bottom`。

每个标记同时导出 `lateral`：舰体全宽比例，`0` 为中线，`0.5` 为右舷边缘，`-0.5` 为左舷边缘；分母取图片 Alpha 边界的可见舰体全宽，和游戏的 `BattleShip.HullBeam()` 口径一致。导出里另有 `lateralPercent`（百分数）便于核对。

```bash
# 只标通用垂发和三叉戟井
python3 tools/turret_marker/server.py resources/images/ships/top/aircraft_carrier/america.png \
  --types vls:8,trident:2
```

标记状态会自动保存在当前浏览器的本地存储中，刷新页面不会丢失。若图片的长轴端点贴边，页面顶部状态栏会显示裁切警告。

## 导弹发射装置

导弹用 `missile` 类型（默认类型列表里已包含，也可以在 `--types` 里写 `missile:2`）。它和火炮的区别：

- 发射装置可以全向回转（例如长滩的 Mk 10 双臂发射架），推荐射界是整圈
  `right [0, 180]` + `left [180, 360]`，不要按舷侧拆成单边；被上层建筑遮挡的扇区再人工改。
- 导弹有射程，但工具**不画射程圈**：俯视图是“舰长 ≈ 200px”的局部比例，长滩的 18 格射程
  约等于十个舰长，画在图上只会跑到画布外；射程统一写在
  `configs/missile_launchers.json5` 的 `range` 字段（配置值 ÷2 = 格数）。
- 工具只导出 `posPercent`、左右舷和射界；导弹的装填、速度、制导、近炸半径仍在
  `missile_launchers.json5` / `bullets.json5` 里配置。

## 对称火炮

“对称吸附”默认开启。连续点击同一类型的两个对称炮塔时，如果两次换算结果的差值小于吸附阈值，第二次会复用第一次的精确 `posPercent`；若找到对侧同型炮位，`lateral` 会按舰体中轴精确镜像，射界也按舰体艏艉轴镜像复制，即角度 `a -> 360° - a` 并交换左右舷（例如右舷 `[0, 90]` 生成左舷 `[270, 360]`）。

标记落在中轴吸附带内时，横向坐标会直接落到中轴，`lateral=0`；中轴带之外但实际应居中的挂点，可在标记行点“设为中轴”强制归零。载入、添加以及切换吸附开关后，工具还会整理本机已保存的标记：中轴标记统一归零，同类型、同 `posPercent` 的左右配对统一为到中轴等距，避免把点击误差带进项目 JSON。

需要独立记录两个相近位置时，可以取消勾选，或调低吸附阈值。

## 射界参考

射界面板会根据武器类型和当前位置给出常见射界推荐，例如主炮前向、后向和中段射界，也可以人工修正。修正后的角度会写入“复制项目 JSON”的导出结果，并实时显示在地图扇区上。

每个角度输入框下方提供常用角度按钮。右舷使用 `0°`、`30°`、`45°`、`90°`、`135°`、`150°`、`180°`；左舷使用 `180°`、`210°`、`225°`、`270°`、`315°`、`330°`、`360°`。选中标记后点击按钮即可填入对应角度，无需键盘输入。

推荐值参考了 `configs/ships.json5` 中同类舰船的常见写法：

- 前向主炮：`right [0, 150]`、`left [210, 360]`
- 后向主炮：`right [30, 180]`、`left [180, 330]`
- 中段/两舷武器：`right [0, 180]`、`left [180, 360]`
- 鱼雷：`right [30, 150]`、`left [210, 330]`

具体数值仍应以同型舰和实际炮位为准。
炮廓炮和其他舷侧武器会按标记的左右舷只保留一侧射界；另一侧以 `[0, 0]` 或 `[360, 360]` 禁用。

## 批量标注

一次加载多张俯视图时，页面顶部会出现舰船下拉框；切换舰船只改 URL 上的 `?i=`，**标注按图片路径分别存在本机浏览器里**，切回来还在。全部标完后点“复制全部舰船 JSON”，一次导出所有已标图片。

也可以用清单文件批量启动，顺带给每张图各自的预期数量（界面显示“已标/应有”）：

```bash
python3 tools/turret_marker/server.py --batch tools/turret_marker/catapult_batch.json
```

清单格式（严格 JSON，不含注释；`_` 开头的字段只作备注，不计入预期数量；图片相对路径按当前工作目录解析）：

```json
{
  "types": "catapult",
  "rotate": 90,
  "ships": [
    { "image": "resources/images/ships/top/battleship/lowa.png", "catapult": 2, "_note": "舰尾两舷" }
  ]
}
```

`rotate` 是清单里的默认预览旋转（顺时针），命令行显式给 `--rotate` 时以命令行为准。舰船俯视图长轴朝上时，用 `"rotate": 90` 横置预览、舰艏朝右，标注时不用上下滚动。**只旋转预览，源图片不会被改写**（游戏里的贴图必须保持舰艏朝上）。

`--batch` 和位置参数可以同时给，会按顺序合并。

## 命令行参数

```text
--host HOST                 默认 127.0.0.1
--port PORT                 默认 8765
--bow top|bottom|left|right 舰艏方向，默认 top
--rotate 0|90|180|270       浏览器预览顺时针旋转角度，默认 0
--types TYPE[:COUNT],...     武器类型及预期数量，默认 main,secondary,aa,torpedo,rocket,missile,custom
--batch FILE                JSON 清单：图片列表 + 每张图的预期数量
--markers FILE              预载旧项目 JSON 的标注，便于在既有标记上修改
--check                     只打印图片边界并退出
--no-open                   不自动打开浏览器
```

`--check` 在多图/批量模式下打印一个 JSON 数组。
