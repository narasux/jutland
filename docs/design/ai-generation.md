# AI 关卡生成（AI Mission Generator）设计与实现

> 状态：已实现（2026-11-29）；支持任意 OpenAI 兼容端点，模型列表可从服务端拉取。最后更新：2026-11-29。
> 关联文档：[配置文件说明](../../configs/Readme.md)（`game_settings.json5`、`missions_ai.json5`）、[任务配置 missions.json5](../../configs/Readme.md)。
>
> 一句话：把玩家的自然语言需求 + 地图/国家/规模等硬约束拼成提示词交给大模型，要求它只输出一个 JSON 关卡；
> 本地做解析、自动修复、配置校验和约 4 秒无头冒烟，全部通过后才注册进任务列表、允许保存。

## 1. 用户可见流程

1. 任务选择页 → 分类下拉 →「AI 生成」；该分类还没有关卡时直接进入生成页，已有 AI 关卡时从右侧详情卡底部的「生成」进入。
2. 表单字段：
   - 地图、我方国家、敌方国家、舰队规模（小 / 中 / 大）；
   - `API 端点`、`API Key`、`模型`：端点与模型默认 DeepSeek 官方，Key 启动时从 `DEEPSEEK_API_KEY` 读取，读不到就由玩家填写；
     三个值只存在内存，不写 `game_settings.json5`；模型框右侧的列表图标会请求 `GET <端点同源>/models` 并弹出可选模型；
   - 关卡需求描述：游戏内可直接键入 ASCII；非英文文字用「多行输入」在系统编辑器里写，保存后自动读回，上限 1000 字符；
     内容超过可视高度时显示滚动条，鼠标在框内滚动滚轮即可翻阅，继续输入会自动跟到底部。
3. 点「生成」后状态行显示进度；成功后关卡出现在选关页的 AI 分类里，可「保存到本地」写入 `configs/missions_ai.json5`，或「删除」。
4. 未保存的关卡只在本次运行内可玩；重启后只剩已保存的关卡。
5. 失败时状态行显示原因（缺 Key/端点、HTTP 错误、校验失败等），修改后可再次生成。

## 2. 代码结构

| 文件 | 职责 |
|---|---|
| `pkg/game/aigen.go` | 生成界面的状态机、输入、异步结果回收、保存/删除、模型列表拉取 |
| `pkg/game/draw_aigen.go` | 手绘表单、热区、模型弹层、Key 遮罩与剪贴板图标 |
| `pkg/game/clipboard.go` | 读取系统剪贴板（`pbpaste` / `Get-Clipboard` / `wl-paste` / `xclip`） |
| `pkg/mission/aigen/aigen.go` | `Options` / `Result` / `Scale` 等对外类型 |
| `pkg/mission/aigen/prompt.go` | `systemPrompt` 常量与 `buildUserPrompt`（提示词组装） |
| `pkg/mission/aigen/catalog.go` | 可选国家、压缩地形图、舰船/机型目录 |
| `pkg/mission/aigen/client.go` | OpenAI 兼容 HTTP 客户端、`APIConfig`、`response_format` 降级 |
| `pkg/mission/aigen/models.go` | `/models` 地址推导与模型列表拉取 |
| `pkg/mission/aigen/generate.go` | 生成主循环、两次尝试、留档 |
| `pkg/mission/aigen/parse.go` | 从模型文本中截取 JSON 对象 |
| `pkg/mission/aigen/spec.go` | 宽松 `missionSpec` → 规范化 `missionJSON` |
| `pkg/mission/aigen/repair.go` | 自动修复规则（地形、编队、相机、机场、文本等） |
| `pkg/mission/aigen/save.go` | `missions_ai.json5` 的保存/删除（临时文件 + rename） |
| `pkg/mission/aigen/load.go` | 启动时读取并静态校验已保存的 AI 关卡 |
| `pkg/mission/aigen/smoke.go` | 240 拍无头冒烟运行 |

## 3. 请求与生成流程

```text
界面 options()
  └─ aigen.Generate(ctx, opts)                      [goroutine]
       ├─ buildUserPrompt(opts)                     ← 地图 / 地形 / 国家 / 目录 / 玩家描述
       ├─ 写 reports/ai-missions/<时间>_<地图>/prompt.md
       ├─ messages = [systemPrompt, userPrompt]
       └─ for attempt := 1..2                       ← 最多两次请求
            ├─ chatCompletion  POST <endpoint>      ← model / temperature 0.6 / max_tokens 8192
            ├─ 写 response-<attempt>.txt
            ├─ decodeMissionSpec                    ← 截取并解析 JSON
            ├─ repairSpec                           ← 自动修复，返回 fixes
            ├─ specToJSON + metadata.ParseMissions  ← 与手写关卡同一套校验
            └─ 成功 → 写 mission.json5 / meta.json，返回 Result
               失败 → 追加「上一次输出未通过校验：…」并重试
主线程 pollAIGenResult
  ├─ Smoke(metadata, P1)                            ← 240 拍无头运行，约 4 秒游戏内时间
  ├─ metadata.Register                              ← 注册进运行期任务表
  └─ aiGen.pending[mission] = result                ← 保存前不落盘
```

- 请求体：`{"model", "messages", "temperature": 0.6, "max_tokens": 8192, "stream": false, "response_format": {"type": "json_object"}}`。
- 游戏侧单次生成上下文超时 5 分钟；HTTP 客户端超时 240 秒；`/models` 请求超时 20 秒。
- 生成 goroutine 负责网络请求、解析、修复与写留档；冒烟与 `metadata.Register` 必须回主线程
  （`NewMissionStateWithMetadata` 会读 `ebiten.Monitor()`）。

## 4. 提示词

### 4.1 系统提示词（全文）

位置：`pkg/mission/aigen/prompt.go:11` 的 `systemPrompt` 常量，由 `pkg/mission/aigen/generate.go` 作为 `messages[0]`（role=system）发送。
修改它等于修改生成策略，会直接影响输出格式与关卡质量；改动后请至少跑一次真实生成并检查留档。
下方是 2026-11-29 的代码副本，若与 `prompt.go` 不一致，以代码为准。

```text
你是《Jutland》这款 2D 海战即时战略游戏的关卡设计师。请根据玩家的关卡需求描述，以及给定的地图、双方国家、舰队规模，设计一个可以直接运行的关卡，并只输出一个 JSON 对象。

硬性规则：
1. 只输出 JSON 对象本身，不要 markdown 代码块、注释或解释文字。
2. 坐标使用地图网格坐标 [x, y]，x 向右、y 向下；必须位于地图范围内。
3. rotation 是舰首朝向：0=北、90=东、180=南、270=西；请使用 0~359 的整数。
4. 舰船必须放在开阔水域：离岸至少 3 格，优先深海/开阔海（. 或 O）；不要放在浅海（S）、窄水道或岸边，否则小地图上会看起来像压在陆地上。
5. 按舰种编队：航母、战列舰、巡洋舰、驱逐舰、护卫舰/鱼雷艇、潜艇、辅助舰各自成队；每队排成 2 排以上的梯队或矩阵（每排 2~3 艘，间距约 3 格），不同编队之间至少间隔 8 格。严禁把整支舰队排成单行或单列，也不要把所有舰堆在一个点上。
6. 舰船、飞机只能使用给定目录里的 name，大小写必须一致；P1 只能使用"我方"国家的单位，P2 只能使用"敌方"国家的单位。
7. 双方都必须有初始舰船；每方初始舰船数量控制在给定区间内。
8. 开局双方最近舰船距离至少 40 格；主力/航母编队之间尽量保持 70 格以上，除非玩家明确要求近距离遭遇。
9. 增援点 pos / rallyPos、油井 pos 必须在可航行格；机场 pos 必须在陆地格，跑道不得越出地图。
10. 每关必须提供五种语言的名称与描述：displayName(简体中文)、displayNameZhHant(繁体中文)、displayNameEn(英文)、displayNameRu(俄文)、displayNameJa(日文)；描述对应 description / descriptionZhHant / descriptionEn / descriptionRu / descriptionJa。
11. 关卡要像一个可玩的战术场景：双方有明确起点、合理的编队间距、与规模匹配的初始资金；不要堆砌无关单位。
12. initCameraPos 会被系统按双方舰队质心重新计算，可以先填 [[0,0],[0,0]]。
13. initFunds 与规模匹配：小船队 3000~8000，中等 5000~15000，大舰队 8000~30000。
14. 所有数值字段必须写成数字，不要写成字符串或数组：initFunds、maxShipCount、rotation、runwayLength、runwayWidth、takeOffTime、takeoffPoints、radius、yield、maxCount、initCount；坐标字段一律写成 [x, y] 两元素数组，不要写成 {x, y} 对象。

输出字段：
- name: 内部标识（英文 slug，可被系统覆盖）
- category: "ai"
- displayName / displayNameZhHant / displayNameEn / displayNameRu / displayNameJa
- description / descriptionZhHant / descriptionEn / descriptionRu / descriptionJa
- initFunds, initCameraPos, mapName, maxShipCount
- initShips: [{name, pos:[x,y], rotation, belongPlayer:"P1"|"P2"}]
- initReinforcePoints: [{pos, rotation, rallyPos, belongPlayer, maxOncomingShip, providedShipNames:[...]}]（可为空数组）
- initOilPlatforms: [{pos, radius, yield}]（可为空数组）
- initAirfields: [{pos, rotation, runwayLength, runwayWidth, belongPlayer, takeOffTime, takeoffPoints, planeGroups:[{name,maxCount,initCount}]}]（可为空数组）

只输出 JSON。
```

### 4.2 用户提示词（`buildUserPrompt` 拼接）

按顺序包含以下内容，任何一段都不含 API Key 或端点：

1. 地图名与网格尺寸：`宽 W、高 H（x: 0~W-1，y: 0~H-1）`。
2. 4x4 压缩地形图：`#` 陆地/海岸、`s` 浅海、`.` 深海/开阔海；随后提醒坐标必须使用原始网格，不能用压缩图行列号。
3. 双方国家：中文名 + 英文名（`nationEnglishName`，避免跟随界面语言漂移）。
4. 舰队规模与数量区间：`Scale.ShipRange()`（小 4~8、中 10~18、大 20~32），以及双方合计上限。
5. 玩家的关卡需求描述（可空，来自界面，最多 1000 字符）。
6. 可用舰船目录：只列 P1/P2 国家的舰船，按名字排序，格式
   `- name | 国家 | 类型 | 年份 | 长度 | 吨位 | cost`。
7. 可用机型目录：只列双方国家的机型，格式 `- name | 国家 | 类型 | 年份 | cost`。
8. 一段示例 JSON 结构（数值仅示意，明确要求按目录和地形重新设计）。

目录只包含双方国家且按名字排序，保证同一输入下 prompt 稳定、方便复现问题。提示词原文会落到
`reports/ai-missions/<时间>_<地图>/prompt.md`，排查生成质量时先看这份文件。

## 5. 输出解析、修复与校验

### 5.1 解析

- `extractJSONObject`：从第一个 `{` 起按花括号深度截取，正确处理字符串内的 `{`/`}` 与转义；
  兼容 markdown 代码块围栏（json 标注）和前后解释文字。
- `decodeMissionSpec`：先按 JSON5 宽松解析成对象，再按字段逐项转换：数字字符串（`"8000"`）、单元素数组（`[12]`）、
  `{x, y}` 坐标、拍平或只给一对的相机坐标都会归一化；无法识别的值按零值交给修复逻辑。
  这样模型偶尔的类型漂移不会让整次生成失败（旧实现会直接报 `cannot unmarshal array into ...` 并重试）。

### 5.2 自动修复（`repairSpec`）

| 问题 | 处理 |
|---|---|
| `category` / `mapName` 与玩家选择不一致 | 强制改为 `ai` 与玩家选的地图 |
| `initFunds` 越界（<1000 或 >50000） | 夹到 5000~30000 |
| 未知舰名（先做大小写不敏感匹配） | 丢弃该舰并记一条 fix |
| 舰船不属于该方国家，或超出规模上限 | 丢弃并记一条 fix |
| 舰船落在陆地 | 吸附到最近可航行格（浅海仍算可航行，保留模型给的近岸位置） |
| 所有舰船坐标（不论模型怎么排） | 按舰种重新编队：每组 2~3 列块状、组内间距 3 格、组间 ≥12 格，锚点优先开阔深水 |
| 某一方完全没有初始舰船 | 无法修复，返回错误触发重试 |
| 每方舰船少于规模下限 | 保留但记一条 fix（不阻断） |
| 相机位置 | 按双方舰队质心重算，忽略模型填的值 |
| 增援点 | 舰名过滤、落水吸附、朝向归一化，`maxOncomingShip` 夹在 1~20（缺省 10） |
| 油井 | 吸附到最近水面 |
| 机场 | 吸附到最近陆地；机队只保留该方国家的机型、数量夹在 1~24；跑道过长会逐步缩短到不出界，仍放不下则丢弃；`takeOffTime` 1~8、`takeoffPoints` 0~2 |
| 五语言名称/描述 | 去空白并截断（名称 40/60、描述 600/900 字符）；简中缺失时用英文，繁中缺失用简中补，俄/日缺失回退英文 |
| 内部名 | 不采用模型给的 `name`，系统生成唯一 `AI_YYYYMMDD_HHMMSS`（冲突加 `_2` 后缀） |
| `maxShipCount` | 重算为实际初始舰船数 |

修复结果会以 `fixes` 列表返回并写进留档；数量只记日志，不在界面打扰玩家。

### 5.3 配置校验

修复后的 JSON 交给 `metadata.ParseMissions`，与手写 `missions.json5` 共用同一套校验：
任务名、分类、地图存在、`belongPlayer` 合法、机场落在陆地、跑道不出界、机队数量等。
任一条不通过都会把错误反馈给模型重试。

### 5.4 重试策略

- 最多 2 次请求（`maxAttempts = 2`）。解析、修复、`ParseMissions` 任一失败都算一次失败，
  第二次会把模型原文与「上一次输出未通过校验：<原因>」一起回填，要求只输出完整 JSON。
- HTTP 层失败（401、网络、超时）不重试，直接返回错误，由状态行提示。

## 6. 冒烟验证（`smoke.go`）

- 通过配置校验后，用默认游戏设置跑 240 拍无头更新（约 4 秒游戏内时间），覆盖开局生成、AI 指令与首次交火路径。
- 期间：`SimTick` 归零、寻路切同步模式、`config.G` 换成默认设置，结束后全部恢复。
- 用 `recover` 捕获 panic 并转成错误；冒烟不通过就不会注册关卡。

## 7. 落盘、加载与删除

- **独立文件**：`configs/missions_ai.json5`（`.gitignore` 已忽略），避免重写手写 `missions.json5` 与注释。
- **保存**：按内部名覆盖或追加；写入走 `.tmp` + `os.Rename`，整体重写文件（保留其他 AI 条目，但不保留手写注释）。
- **删除**：界面二次确认；删除文件条目并从运行期任务表反注册。
- **启动加载**：`aigen.LoadSaved()` 逐条静态校验（地图、双方舰船、舰名、落陆、机场机型、增援舰名），
  坏关卡打印 `WARN` 并跳过，不影响正常启动。
- **运行期**：生成成功的关卡先放 `aiGen.pending`；`aiGen.saved` 记录已在文件里的关卡，避免重复保存。

## 8. 端点、模型列表与兼容性

- `APIConfig{Endpoint, APIKey, Model}` 只在内存中传递；默认 `https://api.deepseek.com/chat/completions` 与 `deepseek-chat`。
- 请求：`POST <endpoint>` + `Authorization: Bearer <key>`。
- 不支持 `response_format=json_object` 的服务：返回 400/422/501 且响应体提到 `response_format` 或 `json_object` 时，
  自动去掉该字段重试一次（解析层能清理纯文本输出）。
- 模型列表：`GET <端点同源>/models`。端点推导支持 `.../chat/completions`、base URL（含 `/v1`）、已带 `/models`、
  查询参数与尾斜杠；结果去重并按字母序排列，弹层里滚轮翻页、点击选中，列表同样只存内存。
- 明确不兼容：Azure OpenAI（`api-key` 头 + deployment 路径）、Anthropic / Gemini 原生协议（需走 OpenAI 兼容代理）。

## 9. 安全与隐私

- API Key 只存在进程内存：不写 `game_settings.json5`，不写留档，不打日志。
- 界面失焦时 Key 只显示末 4 位（`****cdef`），聚焦显示明文；每个输入框都有剪贴板粘贴按钮（也支持 Ctrl/Cmd+V）。
- `meta.json` 只记录模型名、耗时、token 用量、fixes 与错误；端点和 Key 不进入留档。
- `reports/ai-missions/` 会保留提示词与模型原文，排查后注意不要随仓库提交或分享（可能含玩家自定义描述）。

## 10. 留档目录

```text
reports/ai-missions/<20060102-150405>_<地图>/
  prompt.md           用户提示词全文（不含 Key）
  response-1.txt      第 1 次模型原文
  response-2.txt      第 2 次模型原文（有重试时）
  validation-1.json   第 1 次失败原因与 fixes（仅失败时）
  mission.json5       通过校验的规范化关卡（仅成功时）
  meta.json           模型、耗时、token、fixes、error
```

`reports/` 不可写时整目录退回到系统临时目录（`<tmp>/jutland-ai-missions/...`），不阻断生成。

## 11. 测试与手工验证

- `go test ./pkg/mission/aigen/`：提示词组装、JSON 提取、修复规则、保存/加载、`/models` 推导与拉取、`response_format` 降级。
- `go test ./pkg/game/`：生成界面状态、热区布局、模型弹层、Key 缺失拦截、分类持久化。
- 单测不访问外网：HTTP 相关用例用 `httptest` 模拟 `/chat/completions` 与 `/models`。
- 手工验证：设置 `DEEPSEEK_API_KEY`（或界面填 Key）→ 选地图/国家/规模 → 生成 → 查看 `reports/ai-missions/` 留档 →
  保存 → 重启游戏确认关卡仍在；再试一次自定义端点（如本地 vLLM / Ollama）验证兼容性。

## 12. 已知限制与后续

- 只重试一次；复杂的玩法描述仍可能需要人工调整。
- `max_tokens` 固定 8192，尚未利用 `/models` 返回的 `max_output_tokens` 自动收敛上限（部分模型会因此 400）。
- 冒烟只跑 4 秒，验证的是「开局不崩」，不评估平衡性与可玩性。
- 生成是阻塞式请求（5 分钟超时），没有流式进度；长响应期间界面只显示转圈状态。
- 玩家描述上限 1000 字符；需要更长的设定时只能拆到多次生成里。
- 校验连续失败时只会返回「模型输出未通过校验（已重试 1 次）」，详细原因在 `validation-*.json`。

## 13. 常量速查

| 常量 | 值 | 位置 |
|---|---|---|
| 最大请求次数 | 2 | `pkg/mission/aigen/generate.go` |
| 温度 / 最大输出 token | 0.6 / 8192 | `pkg/mission/aigen/generate.go` |
| 无头冒烟拍数 | 240（约 4 秒） | `pkg/mission/aigen/smoke.go` |
| 生成上下文超时 | 5 分钟 | `pkg/game/aigen.go` |
| HTTP 客户端超时 | 240 秒 | `pkg/mission/aigen/client.go` |
| `/models` 超时 | 20 秒 | `pkg/mission/aigen/models.go` |
| 玩家描述上限 | 1000 字符 | `pkg/game/aigen.go` |
| 模型弹层一屏行数 | 8 | `pkg/game/aigen.go` |
| 规模舰船区间 | 小 4~8 / 中 10~18 / 大 20~32 | `pkg/mission/aigen/aigen.go` |
