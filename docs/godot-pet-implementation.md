# wordling 桌宠升级最终实施文档

> 版本：v1.0（2026-12-27）  
> 状态：已实施（Phase 0–3 核心完成；下文保留架构设计与计划作为参考）  
> 适用仓库：`wordling`（Windows 桌面端）  
> 关联文档：[`godot-pet/README.md`](../godot-pet/README.md)（Godot 工程结构、运行、测试与动作 DSL 速查）、主 [`README.md`](../README.md)

## 实施进展（2026-12-27，按用户最新决定调整）

已完成的首版实现（对应本文档 Phase 0–3 的核心部分）：

- **Godot 4 桌宠工程** `godot-pet/`：透明无边框置顶的 280×300 2D 窗口（Compatibility 渲染器、`low_processor_mode`、Dummy 音频/物理）；
  `pet_view.gd` 用代码绘制原创简笔桌宠“团子”（待机呼吸/眨眼/鼠标注视，开心、难过、生气、惊讶、困、思考、害羞、被拖动等状态，
  爱心/星星/音符/汗滴/zzz/问号等粒子）；`action_player.gd` 执行声明式动作 DSL v1；`pet_main.gd` 是 WebSocket 客户端 + 状态机。
- **动作 DSL v1**：`internal/actions`（Go，权威校验与钳制）+ Godot 防御性校验；轨道目标 `root`、`bone/arm_l`、`bone/arm_r`、
  `bone/tail`、`bone/ear_l`、`bone/ear_r`、`face`、`face/eyes`、`fx`；属性 `position`、`rotation`、`scale`、`expression`、`emit`。
- **本地“提示词 → 动作”生成器**（`internal/actions/prompt.go`）：解析“转个圈 / 跳一下 / 挥挥手 / 开心 / 难过 / 生气 / 害羞 /
  惊讶 / 比心 / 睡觉 / 跳舞 / 闪亮 / 答对庆祝”等意图，可把多个意图按出现顺序组合成多个动作；无法识别时回退“疑惑”动作。
  返回结构 `{reply, mood, actions}` 与未来 Serverless LLM 一致，`petManager.chatSend()` 就是替换点。
- **Go 主程序** `pet_manager.go`（子进程/窗口）、`pet_ipc.go`（WebSocket/状态/动作）、`pet_bridge.go`（卡片跟随/App 绑定）：启动/监督 Godot 子进程（崩溃自动重启）、本地 WebSocket（127.0.0.1 随机端口 + token + hello 鉴权 +
  3 秒心跳 + 断线重连/超时退出）、卡片窗口跟随桌宠（16ms 轮询把 Wails 窗口置于桌宠身体正上方并保持置顶，桌宠缩在边缘时把卡片窗口移出屏幕）、
  桌宠窗口右键/左键/拖动回调（复用 `platform` 的轮询与停靠逻辑）、`SetPetState / ShowPetCard / HidePetCard / ChatSend` 绑定。
- **菜单**：右键桌宠与托盘菜单新增“对话”；点击后由 Go 发 `chat:open` 事件，卡片窗口显示对话面板；答题/快速添加进行中时拒绝打开对话。
- **前端**：`frontend/src/pet/App.vue` 改为纯卡片/对话覆盖层（320×440 透明窗口），新增对话面板（欢迎语、快捷标签、消息列表、输入框）；
  答题卡、快速添加卡、气泡、表情逻辑保留并迁移到新窗口模型。
- **清理**：按用户决定删除原小黑猫/大笑奶龙精灵图宠物、`pets.go`/`petConfig.js`/`sprite.js` 与“更换宠物”子菜单；
  设置页桌宠名改为“团子”。
- **测试**：Go 全部测试通过（含 `internal/actions` 与 `pet_manager_test.go`）；Godot 无头动作测试 28 项通过；
  前端卡片/对话 UI 无头浏览器验证 25 项通过；真实启动验证：Godot 子进程连接、窗口句柄自动跟随重建、停靠右边缘、
  触发“开始复习”后桌宠滑入测验位置、卡片窗口定位到桌宠身体正上方（屏幕物理像素对齐）。

**体验修复（2026-12-27 第二轮，含第三轮修正）**

- **卡片/对话窗口透明且可交互**：Wails 的 `WebviewIsTransparent` 只让 WebView2 背景透明，露出的仍是黑色宿主背景画刷。
  曾尝试颜色键分层窗口（`WS_EX_LAYERED` + `SetLayeredWindowAttributes` 纯黑键），但实测带 WebView2 的分层窗口会被系统整体跳过命中，
  卡片输入框也无法点击，已弃用。最终方案：
  - 卡片窗口以 `WindowIsTranslucent: true` + `BackdropType: None` 创建（带 `WS_EX_NOREDIRECTIONBITMAP`，正常参与命中测试），
    并在启动时调用 `SetWindowCompositionAttribute(WCA_ACCENT_POLICY, ACCENT_DISABLED)` 清除 Windows 10 附带的模糊背景；透明像素直接露出桌面。
  - 没有卡片/对话时用 `WS_EX_LAYERED | WS_EX_TRANSPARENT` + `SetLayeredWindowAttributes(LWA_ALPHA)` 让整窗鼠标穿透；
    卡片/对话显示时移除分层与穿透，恢复输入框、按钮与文字选择的正常交互。
  - 实测：输入框可聚焦并键入文字、按钮可点击；无卡片时点击空白区域会落到下层窗口；气泡/表情在穿透态仍正常渲染。
- **贴边露出手臂 / 展开时右手被裁**：待机手臂收拢到身体轮廓内（-30°/+30°），身体矩形从 142×164 扩为 168×176（含尾巴与整只右臂）；
  贴边隐藏时只露出身体左侧一小条，不再是一条孤立手臂；展开时窗口按新矩形定位，右手与尾巴完整显示在屏幕内。
- **鼠标悬停不再自动弹出**：`updateSnapHover` 改为 `updateSnapAutoHide`，只负责鼠标离开约 0.3 秒后缩回；
  缩在边缘时必须左键点击露出的身体才会调用 `revealSnapEdge` 滑出（点击只负责展开，不额外触发表情；完整显示后的点击才触发摸头反馈）。
  勿扰模式开启后桌宠完全隐藏，关闭勿扰后再恢复到隐藏前的位置。
- **手型光标**：Godot 桌宠窗口的默认光标设为手型；桌宠窗口的命中状态变化时，Go 侧把光标重新定位到当前位置，
  促使系统按新的命中窗口刷新光标——进入桌宠身体即显示手型，移出后恢复下层窗口的指针，透明区域不受影响。
- **右键菜单不自动关闭**：右键桌宠时前台窗口属于 wordling-pet 子进程，原先对卡片窗口直接 `SetForegroundWindow` 会失败，导致 `TrackPopupMenu` 的宿主不是前台窗口；
  现改为 `forceForegroundWindow`（`AttachThreadInput` + `SetForegroundWindow`），实测菜单弹出后卡片窗口即前台窗口，点击菜单外或 `WM_CANCELMODE` 可正常关闭。
- **清理残留的 Wails 命中测试**：`petWndProc` 不再对卡片窗口处理 `WM_NCHITTEST`（那会使卡片区域被误判为穿透、无法点击输入框）；
  同时删除未再使用的 `EnableHitTest/DisableHitTest/SetWindowClickThrough` 等死代码，Go 侧桌宠代码拆分为 `pet_manager.go`（进程/窗口）、`pet_ipc.go`（WebSocket/状态/动作）、`pet_bridge.go`（卡片跟随/App 绑定）。
- **内置动作被二次校验拒绝**：`play_builtin` 曾把加载时已验证的动作再交给 `validate_action`，已验证的 `position` 已变成 `Vector2`，
  会被再次校验判为非法，导致打招呼/庆祝等内置动作不播放。现拆出 `_play_validated` 供 `play_action` 与 `play_builtin` 共用，
  并新增 4 项内置动作播放测试（Godot 无头测试共 28 项通过）。
- **答对后的正反馈被过早缩回打断**：答对时前端原先立即隐藏题目卡并调用 `HidePetCard`，Go 侧随即缩回桌宠；
  现改为先隐藏题目卡，但保留后端的卡片可见状态，让桌宠留在外面展示点赞、夸奖气泡和庆祝动作，
  待切出下一题或整组结束后（普通约 1 秒，近似正确约 1.9 秒）再同步卡片状态并收起桌宠。
  已在真实应用中用单词复习组验证：从判分到桌宠缩回约 1 秒，期间点赞表情、夸奖气泡和庆祝动作正常显示。

暂缓/未做的部分（按用户决定）：

- **主动聊天**：不做（只保留用户通过右键/托盘“对话”主动发起）。
- **Serverless + LLM**：本期不接；本地生成器 + 相同返回结构已经跑通，后续只需替换 `chatSend` 的生成实现并加校验/降级。
- **正式美术**：形象先用程序绘制简笔“团子”，够用即可；后续替换 `pet_view.gd` 或接入分层素材不影响动作协议与窗口模型。
- **旧精灵图宠物迁移**：不做（已删除）；将来若需要，可把精灵图渲染作为 Godot 的另一种宠物类型或直接沿用 Wails 回退方案。
- **开放工坊、Lua 高级动作**：仍在后续范围，未启动。
- **独立导出的 `wordling-pet.exe`**：已安装 Godot 4.4.1 导出模板，并执行
  `godot --headless --path godot-pet --export-release "Windows Desktop" ../build/bin/pet/wordling-pet.exe` 导出成功
  （单文件、内嵌 PCK，约 93 MB，位于 `build\bin\pet\wordling-pet.exe`，`build/bin` 已被 git 忽略）。
  已用该导出 exe 实机验证：`wordling.exe` 优先启动 `pet\wordling-pet.exe`（不再调用 Godot 编辑器）、WS 握手成功、
  `res://actions/builtin` 的 4 个 JSON 动作从内嵌 PCK 正确加载、窗口停靠右边缘、触发复习后桌宠滑入测验位置且卡片窗口定位正确。
  NSIS 安装包由 `build/windows/installer/project.nsi` 在 amd64 安装时把同一份桌宠安装到
  `$INSTDIR\pet\wordling-pet.exe`，卸载时随安装目录一起删除；打包前需先导出该文件，缺少时安装包构建会直接报错。

与本文档原计划的差异：卡片窗口改为固定 320×440 的“覆盖层窗口”，卡片与气泡在窗口底部向上堆叠（不再需要前端上报卡片尺寸）；
卡片窗口的置顶通过 Go 每 16ms 重新 `SetWindowPos(HWND_TOPMOST)` 保证在桌宠之上；动作 DSL 中使用 `scale` 的数值会被归一化为 `[x,y]`。

---

## 1. 目的

### 1.1 背景与现状

wordling 目前是 **Wails v2（Go） + Vue 3 + Vite** 的桌宠单词抽查软件，已上线/可用能力包括：

- 艾宾浩斯复习计划、到期分组答题、判分、单词库管理、快速添加、全局快捷键、勿扰模式/游戏检测、托盘、自动更新、设置窗口；
- 桌宠窗口（升级前的旧实现）：一扇 320×480 的透明、无边框、置顶 Wails 窗口，**宠物画布、答题卡、快速添加卡都在同一扇窗口里**；Go 侧约 1600 行 Win32 代码负责贴边隐藏/滑出/缩回、拖动、命中测试与点击穿透、托盘与原生菜单（见 [`internal/platform`](../internal/platform)）；升级后的 Godot 子进程 + 卡片窗口双窗口模型见上文“实施进展”。
- 桌宠形象：此前使用 Codex Pet 网格精灵图（“小黑猫”和“大笑奶龙”），现已按用户决定删除，改用 Godot 4 程序绘制的 2D 桌宠“团子”。

现有问题：

- 精灵图是逐帧贴图，**表现力有限**：动作帧数固定、过渡生硬，无法根据业务/对话做连续、参数化的动作；
- 桌宠只是“播放预置帧”，**不能被代码/AI 实时驱动**；
- 原两只精灵图桌宠素材许可受限（小黑猫为 CC BY-NC 4.0、大笑奶龙无明确许可），已删除；当前“团子”为程序绘制的原创形象，不依赖第三方美术素材。

### 1.2 本次升级要解决的问题

1. 把桌宠升级为 **Godot 4 渲染的 2D 可编程角色**（分层木偶 + 骨骼/Tween/状态机），动作由数据描述、可被代码实时控制；
2. 把桌宠窗口从 Wails 中拆出，形成 **“桌宠窗口为主窗口、Wails 卡片窗口为跟随窗口”** 的窗口模型；
3. 支持 **主动聊天 + 自定义动作**：AI（Serverless + LLM）根据对话/业务事件生成回复与动作数据，宠物即时演出；
4. 为后续 **“开放工坊”（用户创造自己的桌宠/动作并分享）** 预留格式与架构，不在本期实现。

### 1.3 总目标

> 做出一个 **2D、精致、可被代码与 AI 驱动的桌宠**：基础动作靠手调/程序化保证质量，AI 只负责按语义组合动作；断网或 AI 不可用时退化为预置动作，桌宠和复习功能不退化。

### 1.4 本期范围（In Scope）

- Godot 4（2D）桌宠子进程：透明置顶窗口、分层木偶/骨骼、状态机、动作播放器；
- Go 作为唯一的“窗口管理员”：管理桌宠窗口与 Wails 卡片窗口（跟随、层级、拖动、停靠、滑出、穿透、多屏/DPI）；
- 本地 WebSocket IPC（随机端口 + token + 心跳 + 重连 + 退出级联）；
- 声明式动作 DSL v1（JSON）及其校验器、Godot 执行器；
- 聊天：卡片层聊天输入 + 气泡 + 宠物“倾听/思考/说话”状态，Serverless LLM 代理，主动聊天触发与频率控制，离线/异常降级；
- AI 生成动作数据（JSON）并校验后播放、可收藏为本地动作包；
- 现有两只精灵图桌宠迁移为 Godot 的 `sprite` 类型（保持换宠功能），并新增一只 `rig` 类型的 2D 骨骼桌宠作为新默认形象；
- 构建、打包（NSIS）、更新器适配多 exe、代码签名预留、测试与文档。

### 1.5 非目标（Out of Scope，本期不做）

- 3D 桌宠；
- 在用户机器上执行 LLM 生成的 Lua/任意代码（Lua 仅作为后期可选的高级动作包格式，见 §8）；
- 把答题卡/聊天 UI 搬进 Godot（继续由 Vue 实现）；
- 公开的桌宠/动作商店、上传下载、社区审核（工坊，见 §8）；
- 移动端、macOS/Linux（现有版本仅 Windows）；
- 多语言、账号体系（设备级匿名标识即可满足 MVP）。

### 1.6 成功标准（MVP 验收）

| 编号 | 标准 |
|---|---|
| S1 | 新 2D 骨骼桌宠在桌面常驻，待机有呼吸、眨眼、尾巴延迟摆动、鼠标轻微注视；视觉明显优于现有精灵图逐帧动画 |
| S2 | 桌宠窗口可拖动、贴边隐藏、左键点击滑出、缩回；答题卡窗口始终位于桌宠上方并跟随移动，**不能单独拖动**；拖动、滑出过程无错位/抖动 |
| S3 | 现有全部复习/快速添加/设置/热键/托盘/换宠/更新功能无回归（自动化测试 + 手工矩阵通过） |
| S4 | 对宠物说一句话，宠物在约定时间内（思考动画立即出现，回复通常 ≤4 秒，8 秒超时降级）给出回复并播放由 LLM 生成、且经过校验的自定义动作 |
| S5 | 主动聊天按设定触发，遵守勿扰模式/游戏检测/频率上限，可关闭；断网、Serverless 报错、模型输出不合法时自动回退到本地预置回复/动作 |
| S6 | 安装包包含 `wordling.exe` + `pet.exe`（内嵌 PCK），安装/卸载/更新正常；两个 exe 与安装包可签名 |
| S7 | 常驻资源占用在预算内（见 §6.5）；Godot 崩溃后自动恢复；日志可定位问题 |

---

## 2. 约束、现状与前置事实

### 2.1 已核实的环境与事实

| 项目 | 事实 |
|---|---|
| 系统 | Windows（仅 Windows 目标；本机开发） |
| 构建链 | Go 1.26.0；Wails CLI v2.17.3 / `go.mod` v2.17.2；Node v24.9.0；Vite 7；NSIS（已安装，`wails build -nsis` 可用） |
| Godot | 本机已装 **Godot 4.4.1**：`C:\Users\liu\Soft\Godot\Godot_v4.4.1-stable_win64.exe`；**导出模板未安装**（`%APPDATA%\Godot\export_templates` 为空） |
| 旧 Godot 痕迹 | 旧项目路径 `...\pet-vocab\godot-pet` 现在只剩 `.godot` 缓存；旧日志反复出现 `Embedded window can't become on top / can't be moved`，这是 **Godot 编辑器 Game Embedding 模式**的限制（该模式不支持置顶/移动覆盖层），不是不能用 Godot 做置顶透明窗口；调试时需关闭 “Embed Game on Next Play” 或运行导出的 exe |
| 现有宠物 | 原精灵图宠物已删除；当前唯一桌宠为 Godot 工程内程序绘制的“团子” |
| 现有数据目录 | `%APPDATA%\wordling\wordling.db`（`paths.go`：`appDataFolderName = "wordling"`）；SQLite 由 Go 侧唯一访问 |
| 现有依赖 | `go.sum` 已包含 `github.com/gorilla/websocket v1.5.3`（Wails 间接依赖），可直接复用，不新增依赖 |
| 许可 | Godot 为 MIT（可商用）；当前两只精灵图桌宠不可商用（见 §1.1） |

### 2.2 外部技术核实要点（2026-12 调研）

- Godot 官方文档明确支持 **overlay 覆盖层窗口**：`borderless` + `per_pixel_transparency/allowed` + `transparent` + `transparent_background` + `always_on_top` + `no_focus`；鼠标穿透为整窗 `mouse_passthrough` 或多边形 `mouse_passthrough_polygon`，**没有逐像素 alpha 命中**。已知问题：混合显卡（如 NVIDIA Optimus）透明窗口显示异常；覆盖层无法盖住独占全屏程序；编辑器 Game Embedding 模式不支持覆盖层。（[Creating applications](https://docs.godotengine.org/en/stable/tutorials/ui/creating_applications.html)）
- Godot `WebSocketPeer` 内置，支持客户端/服务端（[WebSocketPeer](https://docs.godotengine.org/zh-cn/4.4/classes/class_websocketpeer.html)）。
- Lua 不是 Godot 内置：主流 `gilzoide/lua-gdextension`（MIT，0.8.2）**要求 Godot 4.5+**，支持为每个 LuaState 选择开放库/API 做沙箱，但默认也会暴露 `Node/OS/Engine/ClassDB` 等，需自行封禁（[lua-gdextension](https://github.com/gilzoide/lua-gdextension)）。**本期不引入 Lua**。
- Godot 默认 Windows 导出模板常见约 80–95 MB（自编译精简可到 6 MB 级，但需维护自定义模板）；官方导出项目最低存储要求 150 MB（[系统需求](https://docs.godotengine.org/zh-cn/4.x/about/system_requirements.html)）。
- 代码签名：微软给出 OV 证书约 $150–300/年，SmartScreen 信誉需积累（[Microsoft Learn](https://learn.microsoft.com/zh-cn/windows/apps/package-and-deploy/code-signing-options)）。
- LLM 输出进入解释器执行属于 OWASP LLM05 风险（[Microsoft Learn](https://learn.microsoft.com/zh-cn/security/zero-trust/catalog-ai-attack-techniques/insecure-output-handling)）；因此 AI 只输出经 Schema 校验的**数据**，不下发代码。

---

## 3. 技术选型（最终）

| 层 | 选型 | 版本/说明 | 理由 |
|---|---|---|---|
| 主程序 | **Wails v2 + Go** | 保持 Wails 2.17.x、Go 1.26；不升级大版本 | 业务/存储/托盘/热键/更新都在 Go；升级收益小、风险大 |
| 管理界面 | **Vue 3 + Vite** | 保持现状 | 设置页、答题卡、快速添加卡、聊天面板复用现有组件与测试 |
| 卡片窗口 | Wails 透明置顶窗口（**跟随窗口**） | 由 Go 定位/移动；显示时按内容自适应尺寸 | 中文输入法、TTS（`speechSynthesis`）、Vue 生态都在 WebView2 里现成 |
| 桌宠引擎 | **Godot 4**（2D） | 锁定 4.5+ 稳定版（Phase 0 确定具体版本；本机 4.4.1 可先做验证） | 2D 骨骼/动画状态机/Tween/粒子成熟；MIT 可商用；Compatibility 渲染器轻量 |
| 渲染器/性能 | Compatibility (GLES3) + `low_processor_mode` + Dummy 音频/物理 | 见 §6.5 性能预算 | 降低常驻 CPU/GPU/功耗，避免 3D 级显存占用 |
| 2D 形象 | **分层 PNG 木偶**：Node2D 部件层级 + 可选 `Skeleton2D`/`Polygon2D` 蒙皮 | 不用 Spine/DragonBones/Live2D 运行时（额外授权/依赖） | 美术/骨骼完全自主可控，动作由代码/数据驱动 |
| 进程通信 | **本地 WebSocket**：Godot `WebSocketPeer` ↔ Go `gorilla/websocket` | 绑定 `127.0.0.1` 随机端口；首帧 token 握手；心跳/重连 | Go 依赖已有该库；Godot 原生支持；比命名管道跨语言简单 |
| 动作格式 | **声明式 JSON 动作 DSL v1**（`ActionPlayer` 在 Godot 内执行） | 见附录 A | 无代码执行风险、可校验、可缓存、可回放、可离线 |
| AI 能力 | **Serverless 函数 + LLM**（平台/模型供应商在 Phase 0 末确定，优先国内可访问方案） | Key 只在服务端；设备级鉴权 + 限流 | 延迟/成本/合规可控，客户端不存 Key |
| 数据存储 | **SQLite 仅 Go 写**；Godot `user://` 只放动作缓存/自身设置/日志 | Godot 配置 `application/config/use_custom_user_dir=true`、`custom_user_dir_name="wordling"` | 避免双进程写库；统一 `%APPDATA%\wordling` 目录 |
| 打包/更新 | NSIS 安装包（Wails 现有流程扩展）；`wordling.exe` + `pet.exe`（Embed PCK 优先） | 更新器同时替换两 exe；版本/协议兼容校验 | 复用现有 Wails/NSIS/更新链路 |
| 代码签名 | OV/EV 证书（预算确定后购买） | 签 `wordling.exe`、`pet.exe`、安装包 | 减少 SmartScreen 拦截 |
| 备选（不做/后置） | Lua GDExtension、3D、WebView 内 3D、Godot 嵌入 Wails、Live2D/Spine | — | 见 §8 与风险表 |

### 3.1 关键设计原则

1. **桌宠窗口是主窗口**：只有它被拖动/停靠；卡片窗口是跟随者，不能独立拖动。
2. **只有一个窗口移动者（Go）**：Godot 只管渲染，不调用 `DisplayServer.window_set_position`；卡片的移动也由 Go 在同一 tick 内完成，避免两窗口不同步或打架。
3. **动作是数据，不是代码**：AI/用户/内置动作统一为 JSON DSL；Godot 端执行器只认识白名单动作原语。
4. **单一数据写者**：业务 SQLite 只归 Go；Godot 不连数据库。
5. **AI 不可用时功能不退化**：本地预置回复 + 预置动作永远可用。
6. **过渡期保留旧精灵图渲染路径**：Godot 版本稳定前，用配置开关可回退（Phase 4 后再决定是否移除）。

---

## 4. 目标架构

### 4.1 进程与窗口拓扑

```
┌──────────────────────────────────────────────────────────────────────┐
│ Go 主进程（wordling.exe，Wails）                                       │
│  · 窗口管理员：move/size/z-order/click-through（操作两个 HWND）          │
│  · 业务：词库/复习/判分/调度/勿扰/热键/托盘/设置/更新                    │
│  · SQLite 唯一写者（%APPDATA%\wordling\wordling.db）                   │
│  · 本地 WS Server（127.0.0.1:随机端口 + token）                         │
│  · 聊天编排：触发/频率/超时/降级/缓存；调用 Serverless                   │
│  · 内置动作库 + 动作 DSL 校验器（Go 侧权威校验）                         │
└───────┬───────────────────────────────────────┬──────────────────────┘
        │ Wails 事件 / 绑定调用                   │ 本地 WebSocket（JSON 文本帧）
┌───────▼───────────────────────────┐   ┌───────▼──────────────────────────────┐
│ Wails 卡片窗口（跟随窗口，置于上层）   │   │ Godot 桌宠子进程（pet.exe，底层）       │
│  · Vue：答题卡 / 快速添加卡 / 聊天输入 │   │  · 透明无边框置顶 2D 窗口               │
│    与气泡 / 对话历史                  │   │  · 2D 木偶/骨骼 + 状态机 + ActionPlayer │
│  · 不自己移动；由 Go 按桌宠窗口定位     │   │  · WebSocketPeer 客户端；不碰数据库      │
│  · 隐藏时不占交互；显示时整窗可交互      │   │  · user:// 仅存动作缓存/自身设置/日志    │
└───────────────────────────────────┘   └──────────────────────────────────────┘
                                                    ▲
                                                    │ HTTPS（不实时参与动作执行）
                                      ┌─────────────┴──────────────┐
                                      │ Serverless（LLM 代理 + 鉴权） │
                                      │  · 自然语言 → {reply, actions} │
                                      │  · Schema 校验/审核/限流/缓存  │
                                      └────────────────────────────┘
```

**进程数**：常驻 = Go 主进程 + Godot 子进程（2 个）；打开设置时再加设置子进程（3 个，现有模式不变）。设置窗口保持现有 `WORDLING_MODE=settings` 子进程方式，不参与窗口跟随。

### 4.2 窗口模型（本项目最关键的设计）

#### 4.2.1 角色

| | 桌宠窗口（Godot，`pet.exe`） | 卡片窗口（Wails，`wordling.exe` 主窗口） |
|---|---|---|
| 角色 | **主窗口 / 定位锚点** | **跟随窗口**（owned window） |
| 内容 | 2D 木偶/骨骼/粒子/音效（音效可选） | 答题卡、快速添加卡、聊天输入框/气泡/历史 |
| 位置 | 由 Go 唯一决定：拖动、停靠、滑出、缩回 | 由 Go 按桌宠窗口屏幕矩形计算；**不可独立拖动** |
| 层级 | 置顶（always-on-top），在下层 | 永远压在桌宠之上（owner = 桌宠窗口，或 Go 显式排序） |
| 命中 | 仅身体区域可点/可拖；透明区穿透 | 显示时整窗可交互；隐藏时不响应 |
| 生命周期 | 常驻；崩溃由 Go 重启 | 按需显示（`WindowHide/WindowShow` 或移出屏幕）；随桌宠进程存亡 |

#### 4.2.2 坐标与定位公式（Go 侧统一计算，屏幕物理像素）

```
anchor = 桌宠窗口屏幕矩形 petRect（含主窗口窗口尺寸与身体矩形）
gap    = 8 * dpiScale

卡片显示时：
  x = clamp(petRect.centerX - cardW / 2, work.Left + m, work.Right - m - cardW)
  y = petRect.Top - gap - cardH          // 默认放在桌宠上方（宠物头顶）
  若 y < work.Top + m：改为 petRect.Bottom + gap 或夹取到工作区顶部（避免超出屏幕）
  Go 调用 SetWindowPos(cardHwnd, x, y, cardW, cardH, ...)
```

- 卡片窗口按内容自适应：Vue 端用 `ResizeObserver` 测出卡片元素尺寸，经新的绑定方法 `SetCardSize(w,h)` 通知 Go，Go 设置 Wails 窗口尺寸并重新定位（DIP → 物理像素换算与现有 `UpdatePetRect` 一致）。
- 布局常量沿用现有观感：答题卡宽 260 DIP、快速添加卡宽 280 DIP；聊天面板可复用 280 DIP 宽的卡片风格，叠在卡片区（同一窗口内切换/堆叠）。

#### 4.2.3 各状态下的行为

| 状态 | 桌宠窗口 | 卡片窗口 | 说明 |
|---|---|---|---|
| 贴边隐藏 | 仅露出身体左侧约 28 DIP，其余移出工作区 | 隐藏 | 复用现有 `dock_windows.go` 位置计算，目标换成 Godot HWND |
| 待机可见 | 完整显示在拖放/停靠位置 | 隐藏 | 鼠标悬停身体时 Godot 可做注视/轻交互 |
| 显示答题卡/快速添加卡 | 滑到工作区内完整显示（现有 `ShowPetForQuiz`） | 显示，贴在桌宠上方 | 卡片显示期间卡片整窗可交互；桌宠仍可点（或按产品决定答题时禁用摸头） |
| 拖动桌宠 | Go 轮询左键位移并 `MoveWindow` 桌宠窗口 | 若显示则同 tick 同步移动；否则保持隐藏 | 只有桌宠窗口能被拖动；点击卡片不会触发拖动 |
| 勿扰/游戏检测 | 按现有逻辑隐藏/不接受弹出 | 取消并隐藏 | 沿用 `do_not_disturb.go` / `game_windows.go` 机制 |
| 托盘“更换宠物” | 已取消（当前只有“团子”）；将来可恢复为 Godot 加载新宠物包并重新上报身体矩形 | 无需变化 | 预留宠物包目录与 `pet.load` 协议 |

#### 4.2.4 层级、穿透与菜单

- **层级**：`cardHwnd` 的 owner 设为 `petHwnd`（`SetWindowLongPtr(GWLP_HWNDPARENT)`）；owned window 始终位于 owner 之上，并随 owner 隐藏/最小化。注意：owned window **不会自动跟随 owner 移动**，位移仍由 Go 同步。Phase 0 验证跨进程 owner 在 Win10/11 的稳定性；若不可靠，退化为 Go 在每次显示/置顶时按顺序 `SetWindowPos(HWND_TOPMOST)` 排列。
- **穿透**：继续用现有轮询思路（`clickthrough_windows.go` 的 `tickInteract`）：
  - 桌宠窗口：光标在身体矩形内（含 6px 容差）→ 去掉 `WS_EX_TRANSPARENT`；否则加上；卡片显示时桌宠窗口也可保持该规则（卡片窗口在更上层，输入不会落到桌宠）。
  - 卡片窗口：显示时去掉穿透；隐藏时 `ShowWindow(SW_HIDE)`，不参与命中与合成。
  - 身体矩形来源：Godot 启动/换宠后上报 `bodyRect`（相对桌宠窗口客户区，逻辑像素），Go 乘 DPI 后作为热区。
- **拖动/点击/右键**：沿用 Go 全局轮询（`GetCursorPos` + `GetAsyncKeyState`）：左键按下在桌宠身体内 → 拖动/点击（区分阈值 `tapMoveSlop`）；右键在身体内 → 在光标处弹出原生菜单（`TrackPopupMenu` 由 Go 实现，弹出前把卡片窗口切到前台，点击菜单外部即可正常关闭）。Godot 只负责用鼠标位置做“注视/表情”。
- **窗口句柄获取**：Go `exec.Command` 启动 `pet.exe` 后，按 PID 枚举顶层窗口（`EnumWindows` + `GetWindowThreadProcessId`）并校验标题/类名，得到 `petHwnd`；Godot 不自己移动窗口。

#### 4.2.5 生命周期与崩溃恢复

- 启动：Go 先监听 WS（`127.0.0.1:0` 取随机端口）→ 生成一次性 token → 启动 `pet.exe --ws-url=ws://127.0.0.1:PORT --token=... --pet-id=... --data-dir=...` → Godot 连接并 `hello` → Go 校验 token/协议版本 → `welcome` → Godot 回 `ready{petId, bodyRect, viewport}` → Go 应用窗口尺寸/热区/置顶。
- 心跳：Go 每 3 秒 `ping`，连续 2 次无 `pong` 判定失联 → 结束并重启 Godot（最多 3 次/5 分钟）。
- 崩溃：重启次数超限 → 保持 Go 主进程与设置可用，显示气泡提示；若保留旧精灵图路径则临时回退到 Wails 精灵图渲染（Phase 4 前保留）。
- 退出：Go 关闭时先发 `shutdown`（可选）再 `Kill` 子进程；Godot 自身也监听父进程退出（类似现有设置子进程 `WORDLING_PARENT_PID` + `WaitForProcessExit`）作为兜底，避免孤儿进程。
- owner 关系在 Godot 重启后需重新设置到新的 `petHwnd`。

#### 4.2.6 DPI 与多屏

- Go 以屏幕物理像素为权威坐标系；继续使用现有 `platform.GetDPIScale(hwnd)` 与工作区计算（`monitorWorkArea`）。
- Godot 窗口尺寸按 `窗口逻辑尺寸 × DPI` 设定（或由 Go 设置窗口尺寸，Godot 用 `content_scale_factor`/`stretch` 对应缩放）；`ready.bodyRect` 按约定单位上报，Go 统一换算。Phase 0 需在 100%/125%/150%/200% 与双屏不同 DPI 下实测。
- 卡片位置基于 `petRect` 与目标显示器 work area 夹取，跨屏拖动时每 tick 重新计算。

### 4.3 本地 IPC 协议（v1）

#### 4.3.1 信封

所有消息为 WebSocket 文本帧，UTF-8 JSON：

```json
{ "v": 1, "type": "action.play", "id": "c-42", "ts": 1790000000000, "payload": { } }
```

- `v`：协议版本整数；不匹配时拒绝并记录日志。
- `type`：消息类型（点分命名）。
- `id`：请求/关联 id（可选）；响应携带相同 `id`。
- 首帧必须为 `hello`（带 token），否则 Go 关闭连接。

#### 4.3.2 消息清单

| 方向 | type | payload 摘要 |
|---|---|---|
| Godot→Go | `hello` | `{token, protocolVersion, petId, engineVersion}` |
| Go→Godot | `welcome` | `{protocolVersion, petId, manifest}` |
| Godot→Go | `ready` | `{petId, viewport:[w,h], bodyRect:[x,y,w,h], animations:[...]}` |
| Go→Godot | `state.base` | `{state: "idle"\|"listen"\|"think"\|"speak"\|"happy"\|"sad"\|"sleep"\|"drag"}` |
| Go→Godot | `action.play` | `{action: DSL, mode: "override"\|"overlay", interrupt?: bool}` |
| Go→Godot | `action.cancel` / `action.cancelAll` | `{actionId?}` |
| Go→Godot | `config.apply` | `{reducedMotion, lookAt, scale, locale?}` |
| Go→Godot | `pet.load` | `{petId}`（换宠；Godot 从内置 `res://pets/` 或用户包加载并重新 `ready`） |
| Go→Godot | `ping` | `{seq}` |
| Godot→Go | `pong` | `{seq}` |
| Godot→Go | `ack` | `{ok, error?}`（对应 action.play 等） |
| Godot→Go | `event.actionDone` | `{actionId, cancelled?}` |
| Godot→Go | `event.tapped` | `{}`（左键点击身体；Go 继续走现有 `pet:tapped` 事件给前端） |
| Godot→Go | `log` | `{level, message}` |
| Go→Godot | `shutdown` | `{}` |

- 握手/心跳/重连细节见 §4.2.5；Godot 侧连接失败时指数退避重连（200ms 起，上限 5s）；Go 重启后端口/token 变化，Godot 以新参数重新启动即可。
- 本地端口只绑 `127.0.0.1`，token 放命令行参数（同用户可读，足以防其他本机网页/程序随意连接；后续如需更强可换命名管道）。

### 4.4 数据与文件布局

```
安装目录（Program Files\wordling）：
  wordling.exe              # Wails 主进程（卡片窗口 + 设置子进程）
  pet\pet.exe               # Godot 导出的桌宠（优先 Embed PCK 单文件；否则附带 pet.pck）
  （可选）pet\LICENSE-Godot.txt 等第三方许可

用户数据目录（%APPDATA%\wordling）：
  wordling.db               # 仅 Go 读写：单词/记忆卡/设置/聊天记录/收藏动作等
  actions\generated\*.json  # AI 生成并通过校验的动作（按 hash 命名，可缓存/收藏）
  actions\user\*.json       # 用户保存的自定义动作（后续工坊）
  pets\user\<pet-id>\...    # 后续工坊：用户安装的桌宠包
  logs\                     # 主程序日志；Godot 日志可写 user:// 或由 Go 转发
```

- Godot `user://` 通过 `custom_user_dir_name = "wordling"` 指向同一根目录下的子目录（建议 `user://godot/` 由 Godot 自行管理），**Godot 不打开 `wordling.db`**；需要单词/复习数据时由 Go 通过 IPC 提供。
- 现有 `pets.go` 中桌宠目录扩展为 `renderer: "sprite" | "rig"`；内置精灵图宠物迁移到 Godot 的 `sprite` 类型（`AtlasTexture`/`Sprite2D` + 同样的行/帧时长表），新 2D 骨骼宠物为 `rig` 类型。

### 4.5 桌宠动作系统分层

```
Godot 内：
  ① 基础状态机（常驻循环/程序化）
     idle（呼吸、眨眼、尾巴延迟摆动、鼠标注视）、listen、think、speak、happy、sad、sleep、drag
     → 由 Go 的 state.base 驱动；全部用 AnimationPlayer/Tween/参数实现
  ② 动作 DSL 单次动作（overlay，可打断/不可打断，播完回到当前基础状态）
     wave / jump / spin / nod / shake / celebrate / fail / lookup / custom...
     → 由 Go 的 action.play 驱动；内置动作文件 + AI 生成动作同一格式
  ③ 表情/部件参数
     expression（idle/happy/sad/surprised/angry/...）、视线、透明度、颜色
  ④ 特效
     粒子预设（hearts、stars、zzz、sweat…）、音效（可选）
```

- 动作优先级：`action.play` 默认 `overlay`（叠加在基础状态上，仅当动作同时驱动根节点位移/旋转时临时接管对应轨道）；`override` 可完全替换基础状态并在结束后恢复。实现上 ActionPlayer 对每个目标属性计算“基础层 + 动作轨道”的合成值（动作轨道覆盖同属性）；Phase 2 先实现简单覆盖规则，复杂混合后续再调。
- 动作执行器（`ActionPlayer.gd`）：
  - 读取宠物 `rig.json` 的目标表（骨骼/部件名、允许属性、范围）；
  - 校验 DSL（与 Go 侧同一份规则，Godot 做防御性校验）；
  - 用 `Tween`/自定义插值按轨道的 keyframes + easing 推进，支持 `delay`、并行轨道、`atMs` 事件；
  - 结束时发 `event.actionDone`；`action.cancel` 立即停止并回到基础状态；
  - 低动态模式（`config.apply.reducedMotion`）只播淡入淡出/静态姿势。

### 4.6 聊天与 AI 链路

#### 4.6.1 交互形态

- **用户主动聊天**：点击桌宠（非答题状态）→ 卡片窗口显示聊天面板（输入框 + 最近几条消息）→ 发送 → 宠物切 `think` → 收到回复后 Wails 显示气泡并调用现有 `speak()`（WebView2 `speechSynthesis`）朗读 → 同时把 `reply` 对应 `actions` 交给 Godot 播放 → 结束回到 `idle`。聊天面板复用卡片窗口（跟随、置顶、不独立拖动）；不再新增第三扇窗口。
- **宠物主动聊天**：Go 调度器在满足条件时主动弹出一句话（走同一链路）：
  - 触发：长时间空闲（可配置，默认 ≥45 分钟无交互一次）、复习组结束后的鼓励/关心、连续答错后的安慰、首次启动问候（可配置）；
  - 约束：勿扰模式开启、检测到游戏、答题卡/快速添加卡显示中、距上次主动聊天不足频率上限（默认 ≥30 分钟）时**不触发**；
  - 设置页提供“主动聊天”开关与频率选项；首次使用给出说明（会联网调用 AI）。
- **隐私**：只发送必要文本（用户消息、触发原因、少量上下文如正确/错误数量），不发送单词库全量内容；设置页与 README 说明数据会发送到云端的范围。

#### 4.6.2 Serverless 接口契约（草案）

```
POST https://<serverless-host>/v1/chat
Authorization: Bearer <device-token>
Content-Type: application/json

{
  "protocol": 1,
  "trigger": "user" | "idle" | "quiz_end" | "quiz_streak" | "greeting",
  "message": "今天好累啊",
  "context": {
    "petId": "wordling-mascot-01",
    "rig": { "targets": ["bone/root","bone/tail","bone/ear_l","bone/ear_r","face","fx/hearts"], "expressions": ["idle","happy","sad","surprised","angry","sleepy"], "particles": ["hearts","stars","zzz","sweat"] },
    "limits": { "maxActions": 2, "maxDurationMs": 6000, "maxTracks": 24 }
  }
}

200 OK
{
  "reply": "辛苦啦，要不要先休息一下？我给你揉揉肩~",
  "mood": "sad",
  "actions": [ { "v": 1, "durationMs": 1800, "tracks": [ ... ] } ]
}
```

- 服务端职责：设备鉴权（匿名设备令牌即可起步）、按设备/IP 限流与配额、系统提示词 + 能力清单组装、调用 LLM（JSON mode/工具调用）、**服务端先做 Schema 校验与数值钳制、内容审核**、缓存（同输入 hash 复用短时间内的结果）、日志脱敏。
- Go 职责：再次用同一份 Schema 校验（防服务端被篡改/中间人）、超时（默认 8s；连接超时 3s）、重试一次（仅网络错误）、失败降级到内置回复 + 预置动作、把成功动作写入 `actions/generated/<hash>.json` 并发送 `action.play`。
- 降级：断网/超时/非 200/JSON 不合法/动作校验失败 → 本地预置文案（按触发类型选）+ 预置动作（如 think → sad/idle），**不向用户报错弹窗**（仅日志）。
- 成本控制：限制 `maxActions`/时长、缓存、按设备每日次数上限、可配置模型与最大 token。
- 合规：面向公众发布前评估生成式 AI 服务相关备案、内容审核与隐私要求；本期内部使用阶段先保证不发送敏感数据、日志脱敏。

---

## 5. 工作分解结构（WBS）

> 估算单位：人日（≈6–8 小时有效工作），基于“1 名开发者 + AI 编码助手”；美术正式素材制作周期另计。  
> 负责：**AI** 可独立完成；**AI+你** 需你确认/提供账号或做产品决策；**你/外包** 指需要你本人或外部资源完成的部分。

### Phase 0 · 技术验证（目标：把最大不确定性一次试完）— 约 4–5 人日

| ID | 任务 | 交付物与验收 | 负责 | 估算 |
|---|---|---|---|---|
| P0-1 | Godot 版本与导出环境 | 安装/锁定 Godot 4.5+（或决定先用 4.4.1 并记录）；安装对应导出模板；导出最简透明置顶窗口 exe（borderless、transparent、always_on_top、no_focus、per-pixel transparency、Compatibility、low_processor_mode）；关闭编辑器 Game Embedding 运行；记录 exe 体积、内存、空闲 CPU、启动时间、混合显卡/多屏/DPI 表现 | AI+你（你只需在需要时点几下/确认） | 1 |
| P0-2 | 本地 WS 通道 | Go 监听 `127.0.0.1:0`、生成 token、启动 Godot 子进程、首帧 `hello` 鉴权、`ping/pong`、子进程退出/父子级联、断线重连；demo 往返 1000 次延迟统计 | AI | 1 |
| P0-3 | 双窗口编排原型 | Go 通过 PID 找 Godot HWND；设置 both windows 置顶/无任务栏；卡片窗 owner=宠物窗；实现：拖动宠物（卡片跟随）、贴边隐藏、左键点击滑出、卡片定位在宠物上方、点击穿透/身体热区；在 100%/125%/150% DPI 与双屏下录屏验证 | AI+你（实机确认） | 1.5 |
| P0-4 | 动作 DSL 最小闭环 | 临时 2D 分层木偶（程序生成占位素材）+ Godot `ActionPlayer` 执行一份 JSON 动作（挥手/跳）+ 基础 idle 呼吸眨眼；测事件到首帧延迟 | AI | 1 |
| P0-5 | Serverless/LLM 链路验证 | 选定云函数平台与模型供应商（或先用本地 mock）；最小函数返回 `{reply, actions}`；测 10 次真实调用的延迟/成本/结构合规率；域名/HTTPS/密钥管理方式确定 | AI+你（账号/Key/少量费用） | 0.5–1 |

**Gate 0（不通过不进入 Phase 1）**：P0-1~P0-4 全部验证成功；双窗口拖动/跟随/层级/穿透在 125% DPI 与双屏下无错位；Godot 子进程被杀后主程序不受影响且可重启；动作首帧延迟 <100ms。若 P0-1 的透明窗口在目标机器上不可用，暂停并评估回退到 WebView 渲染路线。

### Phase 1 · 基础架构与窗口编排 — 约 8–9 人日

| ID | 任务 | 交付物与验收 | 负责 | 估算 |
|---|---|---|---|---|
| P1-1 | Go 进程管理包 | `internal/petproc`：启动参数、健康检查/心跳、重启与退避、退出级联、日志转发；单测覆盖状态机 | AI | 1.5 |
| P1-2 | 窗口管理抽象 | 重构 `platform` 窗口逻辑：把“主窗口 HWND”抽象为可指定目标（桌宠窗口/卡片窗口）；新增卡片布局计算（含工作区夹取、DPI）；现有精灵图模式在过渡期仍能工作 | AI | 2 |
| P1-3 | Wails 卡片窗口改造 | 主窗口改为纯卡片窗口（透明置顶、无边框、不进任务栏、按内容自适应 `SetCardSize`）；拆出 `frontend/src/pet` 的卡片部分；保留答题/快速添加/语音/键盘逻辑；Node 环境用现有 Playwright 测试回归 | AI | 1.5 |
| P1-4 | 交互完整迁移 | 拖动、点击摸头、右键菜单、托盘菜单、勿扰/游戏检测、`ShowPetForQuiz/HidePetAfterQuiz`、换宠（先至少支持 sprite 类型迁移到 Godot）；全部在双窗口模型下验证 | AI+你（实机确认） | 1.5 |
| P1-5 | 过渡开关与保底 | 配置/环境变量选择 `petRenderer = "godot" \| "sprite"`；Godot 启动失败/超限崩溃时回退到现有 Wails 精灵图渲染；写清回退触发条件与日志 | AI | 1 |
| P1-6 | Godot 工程骨架 | `godot-pet/` 目录结构、project.godot、导出预设、许可证文件、GDScript 代码规范、启动/退出脚本、`--headless` 冒烟测试；接入构建脚本 | AI | 1 |

### Phase 2 · 2D 桌宠与动作系统 — 约 10–12 人日（不含正式美术外包周期）

| ID | 任务 | 交付物与验收 | 负责 | 估算 |
|---|---|---|---|---|
| P2-1 | 动作 DSL v1 与校验 | Go `internal/actions`：类型、JSON Schema、校验/钳制/白名单、单测；输出给前端/Godot 的 DSL 版本号；文档附录 A 与代码一致 | AI | 1.5 |
| P2-2 | Godot ActionPlayer + 状态机 | `ActionPlayer.gd` 执行 DSL（轨道插值、easing、叠加/覆盖、取消、完成事件）；基础状态机（idle/listen/think/speak/happy/sad/sleep/drag）；低动态模式；`--headless` 单测 | AI | 2.5 |
| P2-3 | 2D 形象工坊（骨架） | 分层素材规范（命名、尺寸、锚点、层级、导出格式）；程序生成一个可用占位角色（原创、可商用）；Godot 木偶装配（部件节点/骨骼、参数表 `rig.json`、表情切换）；可替换新素材 | AI（正式美术素材见 §8） | 2.5 |
| P2-4 | 内置动作集 | 用 DSL/程序化实现：idle 呼吸+眨眼、注视、挥手、跳跃、转圈、点头、摇头、思考、倾听、说话口型/晃动、庆祝、失败、睡觉、拖拽晃动等；每个动作经过视觉手感调校 | AI+你（观感确认） | 2 |
| P2-5 | 现有宠物迁移 | 已取消：原精灵图宠物按用户决定删除，不再迁移 | — | — |
| P2-6 | 业务事件映射 | 用 Go 事件驱动 Godot：quiz:show→look/listen、correct→happy+跳跃、wrong→sad、quickadd→excited、tapped→happy+挥手、拖拽→drag、聊天→think/speak；替换原精灵图状态映射；前端 emote/speech 气泡保留 | AI | 1 |
| P2-7 | 动作包目录 | 定义 `res://actions/builtin/*.json` 与 `%APPDATA%\wordling\actions\user|generated\*.json` 的加载、优先级、收藏与删除（Go 数据库表 `favorite_actions` 可选） | AI | 1 |
| P2-8 | 自动化测试 | Godot headless 测试（执行器/校验/状态机）、Go 单测（校验器/布局/动作包）；手工视觉验收清单 | AI | 1 |

### Phase 3 · 聊天 + Serverless + AI 动作 — 约 7–8 人日

| ID | 任务 | 交付物与验收 | 负责 | 估算 |
|---|---|---|---|---|
| P3-1 | Serverless 服务 | 云函数：`/v1/chat` 设备鉴权、限流、配额、LLM 调用（JSON schema/工具调用）、服务端校验与钳制、内容审核、缓存、脱敏日志；本地可运行的 mock/emulator；部署说明 | AI+你（云账号/域名/Key） | 2 |
| P3-2 | Go 聊天编排 | `internal/chat`：LLM 客户端（超时/重试/降级）、提示词上下文（rig 能力 + 动作 DSL 说明）、主动聊天调度与频率/勿扰/游戏过滤、hash 缓存、失败兜底；DB 存聊天记录/收藏；单测（断网、超时、非法 JSON、越界值、提示词注入样本） | AI | 2 |
| P3-3 | Wails 聊天 UI | 卡片窗口内的聊天面板（输入、发送、气泡、简短历史、关闭；输入法回车处理）；`think/speak` 状态联动；沿用 `speak()` 朗读；无后端时浏览器 mock 可预览 | AI | 1.5 |
| P3-4 | AI 动作生成联调 | 系统提示词模板（能力清单、示例、约束）、输出校验、重试一次、成功动作缓存/可选收藏；端到端：一句话→回复+动作；延迟/成本记录 | AI+你（体验验收） | 1.5 |
| P3-5 | 设置与合规文案 | 设置页新增：主动聊天开关/频率、AI 使用说明与隐私提示（哪些数据会发送）、可选清空聊天记录；README 更新 | AI+你（确认文案） | 1 |

### Phase 4 · 打包、更新、签名与回归 — 约 4–5 人日

| ID | 任务 | 交付物与验收 | 负责 | 估算 |
|---|---|---|---|---|
| P4-1 | 构建脚本 | 一条命令完成 `npm build` → `wails build` → `godot --headless --export-release` → NSIS 安装包；版本号统一（wails.json/包版本/pet 版本）；产物目录规范 | AI | 1.5 |
| P4-2 | 更新器适配 | 安装包包含两 exe；安装前结束 Godot/主/设置进程（复用现有 `runInstaller` 环境变量传 PID 的方式扩展）；安装/覆盖/回滚验证；协议版本不匹配时启动自检提示 | AI | 1.5 |
| P4-3 | 签名方案 | 购买/使用 OV 或 EV 证书；签 `wordling.exe`、`pet.exe`、安装包；写出签名步骤与 CI 变量；SmartScreen 观察记录 | 你+AI（文档/脚本） | 0.5 |
| P4-4 | 回归与性能验收 | 现有 Go 测试/前端 e2e 全绿；手工矩阵（§6.4）；性能预算（§6.5）实测记录；修复问题；更新 README/本文件状态 | AI+你 | 1–1.5 |
| P4-5 | 发布准备 | 许可清单（Godot MIT 等第三方声明随安装包/关于页提供）、隐私说明、卸载清理（脚本仅在确认为空时清理用户动作/聊天数据）、版本发布说明 | AI+你 | 0.5 |

### Phase 5 · 后续（本期不做，仅预留）

- 开放工坊：宠物包格式、本地导入、分享/上传、审核、在线画廊、版本/许可字段；
- 高级动作：受限 Lua（Godot 4.5+ + lua-gdextension）或扩展 DSL 控制流，面向高级用户/工坊作者；
- 动作编辑器（时间线/关键帧 UI）、自定义形象生成；
- 自编译精简 Godot 导出模板减小体积；
- 移除过渡期精灵图回退路径。

---

## 6. 执行计划

### 6.1 时间线（假设：1 名开发者 + AI 助手，每天有效投入约 4–6 小时；全职可压缩）

| 周次（相对） | 主要工作 | 里程碑 |
|---|---|---|
| 第 1 周 | Phase 0 全部验证（P0-1~P0-5）；同时确定云函数/模型供应商与美术参考方向 | **M0：Gate 0 通过**；Go/No-Go 决策 |
| 第 2–3 周 | Phase 1：进程管理、窗口管理抽象、卡片窗口改造、交互迁移、过渡开关、Godot 工程骨架 | **M1：双窗口模型跑通现有全部业务**（桌宠暂用占位 2D 形象） |
| 第 4–5 周 | Phase 2：动作 DSL + ActionPlayer + 状态机 + 占位/正式形象木偶 + 内置动作 + 现有宠物迁移 + 业务映射 | **M2：新 2D 桌宠上线可演示**（基础动作 + 答题反馈齐全） |
| 第 6 周 | Phase 3：Serverless + Go 聊天编排 + 聊天 UI + AI 动作端到端 + 降级/安全测试 | **M3：聊天 + AI 动态动作跑通** |
| 第 7 周 | Phase 4：构建脚本、更新器、签名、回归、性能、文档 | **M4：可发布 MVP**（安装包/更新/签名完成） |
| 第 8 周起 | 缓冲/修复；正式美术素材替换（与开发并行，若外包需提前预定）；Phase 5 规划 | 发布/进入下一迭代 |

> 估算合计约 **33–39 人日**；每天 3 小时约需 3 个月；正式美术素材（分层立绘/骨骼拆分/精修）周期取决于采用哪种方式（见 §8），可与第 1–5 周并行。

### 6.2 关键路径与并行项

- 关键路径：P0-1/P0-3（窗口验证）→ P1-2/P1-3（窗口编排/卡片窗口）→ P2-2/P2-3（ActionPlayer/木偶）→ P3-2/P3-4（聊天/AI 动作）→ P4-1/P4-2（打包/更新）。
- 可并行：
  - 美术参考收集、正式形象风格确认（第 1 周开始，不阻塞代码）；
  - 云服务账号/域名/LLM API 申请、NSIS/证书采购（第 1–2 周）；
  - Serverless 函数（P3-1）可与 Phase 2 并行；
  - 动作 DSL Schema（P2-1）与 Godot 工程骨架（P1-6）可提前互相对齐。

### 6.3 阶段门（Gate）验收

- **Gate 0**：见 §5 Phase 0 末尾；另需记录：Godot 版本、导出模板版本、exe 体积/内存/CPU 基线、双窗口行为结论、LLM 延迟/成本基线。
- **Gate 1**：现有全部复习/快速添加/托盘/换宠/设置流程在双窗口模型下通过回归；拖动/停靠/滑出/卡片跟随/层级/穿透在 100%/125%/150% DPI 单屏与双屏下正常；Godot 崩溃自动恢复；回退开关有效。
- **Gate 2**：动作 DSL 校验/执行/取消/叠加正常；新木偶 idle 自然（呼吸/眨眼/注视/尾巴）；全部内置动作完成；现有两只精灵图宠物迁移并可切换；答题/答对/答错/快速添加均有对应动作；低动态模式有效。
- **Gate 3**：聊天端到端可用；主动聊天按配置触发/抑制；断网/超时/非法输出/服务端 5xx 全部降级不崩；动作缓存/收藏可用；设置页开关与隐私说明完成。
- **Gate 4**：一键构建；安装包在干净 Windows 环境安装/卸载/覆盖升级正常；更新器同时更新两个 exe 并结束旧进程；签名完成；测试矩阵与性能预算达标；文档与许可清单完成。

### 6.4 测试计划

| 类型 | 覆盖 | 工具/方式 |
|---|---|---|
| Go 单测 | DSL 校验/钳制、动作包加载、窗口布局公式、IPC 消息编解码、聊天编排（超时/重试/降级）、调度器频率限制 | `go test ./...`（扩展现有测试） |
| 前端单测/预览 | 卡片窗口自适应尺寸、聊天面板交互、设置项、无后端 mock | 现有 Playwright/无头 Chrome 验证脚本扩展 |
| Godot 测试 | ActionPlayer 轨道/easing/取消/叠加、状态机切换、DSL 防御校验、木偶 rig 加载 | `godot --headless --path godot-pet --script res://tests/run_tests.gd` |
| 手工矩阵 | Windows 10/11；DPI 100/125/150/200%；单屏/双屏不同 DPI；NVIDIA/AMD/Intel 与混合显卡；独占全屏游戏（覆盖层被盖住时不出错）；RDP/锁屏唤醒 | 验收清单逐项记录 |
| 故障注入 | 杀 Godot 进程、断网、Serverless 返回 500/超时/非法 JSON/超范围参数/提示词注入样本、磁盘只读、升级过程断电模拟 | 手动/脚本 |
| 回归 | 现有 `go test ./...`、前端 e2e、原有 README 功能清单逐项冒烟 | 自动化 + 人工 |

### 6.5 性能与资源预算（初始目标，Phase 0 实测后校准）

| 指标 | 目标 |
|---|---|
| Godot 桌宠进程空闲 CPU（Idle 动画时） | ≤ 2% 单核平均（开发机）；`low_processor_mode` + 限制帧率 |
| Godot 桌宠进程内存 | ≤ 120 MB（2D Compatibility；实测后校准） |
| 整机常驻（主进程 + 桌宠）额外 CPU | ≤ 3–5% 单核平均；笔记本插电/电池各测一次 |
| 事件→首帧延迟 | ≤ 80 ms（本地 IPC + ActionPlayer） |
| IPC 往返延迟 | ≤ 20 ms（环回） |
| AI 聊天：思考动画出现 | 用户发送后 ≤ 50 ms（本地立即） |
| AI 聊天：回复/动作到达 | 典型 ≤ 4 s；超时 8 s 降级 |
| 启动到桌宠可见 | ≤ 2 s（冷启动，SSD） |
| 安装包/安装后占用 | 初始预算：安装包 ≤ 130 MB、安装后 ≤ 200 MB；若超预算，Phase 4 评估自编译精简模板 |
| 崩溃恢复 | Godot 被杀后 ≤ 2 s 内重启；5 分钟内最多 3 次，之后回退并提示 |

---

## 7. 风险与应对

| 风险 | 概率 | 影响 | 缓解 / 预案 |
|---|---|---|---|
| Godot 透明置顶窗口在部分显卡/混合显卡/多屏下显示异常 | 中 | 高 | Phase 0 在目标机型实测；Compatibility 渲染器；必要时改用「无逐像素透明 + 形状遮罩」或调整渲染器；最坏回退现有 Wails 精灵图方案 |
| 两扇窗口同步移动出现错位/抖动/z-order 错乱 | 中 | 高 | Go 单一移动者、同一 tick 内移动两窗；卡片 owner=宠物窗口；Phase 0 原型先验证；隐藏卡片用 ShowWindow 而非移出屏幕 |
| 2D 美术素材质量/产能不足（你零绘画基础） | 高 | 高 | 先程序生成占位角色跑通全链路；正式形象采用图像生成 + 迭代或外包分层素材；提前收集风格参考；素材与代码解耦，随时换皮 |
| LLM 输出非法 JSON、超范围动作、提示词注入 | 中 | 中 | 数据型 DSL + 双层 Schema 校验 + 白名单/钳制；服务端审核；失败降级预置动作；测试用恶意样本 |
| 云端延迟/成本超预期、被刷 | 中 | 中 | 本地预置兜底；缓存；限流/配额；控制 maxActions/时长；模型可替换 |
| 合规（生成式 AI 备案/内容审核/隐私） | 中 | 高 | 公开发布前评估国内合规要求；最小化发送数据；隐私说明；必要时先内测 |
| 包体增大、安装/更新变复杂、SmartScreen 拦截 | 中 | 中 | 锁版本；Embed PCK；更新器双 exe 兼容校验；OV/EV 签名；Phase 0 先测模板体积 |
| 旧功能回归（停靠/穿透/拖拽/热键/托盘/换宠） | 中 | 高 | 双窗口模型下逐项迁移 + 自动化回归；过渡期保留精灵图回退开关；Gate 1 严格验收 |
| 双进程写 SQLite / 数据损坏 | 低 | 高 | 仅 Go 写库；Godot 只走 IPC；user:// 只放缓存；备份已有数据库 |
| Lua GDExtension 版本/安全（若后期采用） | 低 | 中 | 本期不用；后期若用需 Godot 4.5+、受限 LuaState、白名单、资源预算、签名/审核动作包 |
| 开发学习曲线（Godot 2D / GDScript） | 中 | 中 | AI 负责全部 GDScript 与配置并写文档；先用最小原型学习；不引入 C#/GDExtension 等复杂依赖 |
| 时间估算偏乐观 | 中 | 中 | 8 周计划含 1 周缓冲；Phase 0 先行尽早暴露问题；需求按 Gate 分批验收，可先交付 M1/M2 内部版本 |

---

## 8. 分工：我可以做到哪一步，需要你做什么

### 8.1 我可以承担的部分

- **全部软件工程**：Go（进程管理、窗口管理、IPC、SQLite、动作校验器、聊天编排、Serverless、更新器、测试）、Vue（卡片窗口、聊天面板、设置项）、Godot 工程（project.godot、GDScript、ActionPlayer、状态机、木偶装配、导出配置）、构建/打包脚本、CI、测试脚本、文档；
- **Godot 2D 方面你不需要先学**：我会把项目结构、注释、README 写清楚；你只需要在需要时打开编辑器看效果或按我的指引点几下；日常迭代由我完成；
- **美术方面我能做的**：
  1. 用**程序生成/矢量（SVG/Pillow）**方式做一个风格干净、可用的**原创占位桌宠**（比如圆润的白团子/小猫），带分层部件、表情和基础动作——先让整条管线（木偶、动作、聊天、AI 动作、打包）完整跑通；
  2. 编写详细的**分层素材规范**（画布尺寸、部件命名、锚点/枢轴、层级、导出格式、表情/部件清单）和**给画师的外包需求 Brief**；
  3. 如果你有可用的图像生成工具/额度，我可以负责写提示词、拆分/去背景/对齐脚本、把生成结果接入木偶工程；若没有，就由你决定购买/委托正式素材；
  4. 骨骼绑定、动作调校、表情与粒子特效实现。
- **诚实说明**：真正决定“精美上限”的角色造型与插画质量，我无法凭空手绘到商业插画水准；我的强项是工程、动作系统、管线与占位美术。**“零绘画基础”不影响项目推进**——先用占位角色把 M1–M3 做完，正式形象可以后换（代码不用改），这也是本方案把“形象”和“动作/协议”解耦的原因。

### 8.2 需要你提供的

| 事项 | 说明 | 时点 |
|---|---|---|
| 产品决策 | 聊天面板形态（贴着宠物的卡片窗内，我建议）；主动聊天默认频率/开关；是否保留现有两只精灵图宠物 | Phase 0 前 |
| 云服务与 LLM | 选定 Serverless 平台 + LLM 供应商；开通账号、配好 API Key/环境变量（**不要发在聊天里**）；API 预算上限；是否已有域名/备案 | Phase 0–3 |
| 美术输入 | 喜欢的角色风格参考图/描述（3–5 张即可）；正式形象打算用“我的程序占位 + 后续 AI 生成/外包”哪种路径；是否能接收用 AI 生成素材的流程 | 第 1 周内 |
| 实机反馈 | 在你自己电脑/其他 Windows 机器上跑 Phase 0/1/4 验收清单并反馈问题（截图/录屏/日志） | 各 Gate |
| 签名与发布 | 是否购买代码签名证书（OV 约 $150–300/年）；发布渠道（GitHub Releases / 自己的更新源） | Phase 4 前 |
| 测试账号/额度 | 给 AI 助手用于真实联调的最少量额度/测试 Key（只放环境变量） | Phase 3 前 |

### 8.3 协作节奏（建议）

1. 每个 Phase 先产出可运行 Demo + 验收记录，再进入下一个 Phase；Gate 不过就调整方案而不是硬推。
2. 我负责维护：本实施文档的“实际进度/风险/决策记录”更新；代码改动遵循现有仓库风格（Go 测试、前端 e2e、中文注释）。
3. 所有未决事项在 Phase 0 结束前决出结论并写回本文档（版本号、云平台、模型、正式形象路线）。

---

## 9. 立即行动清单（本周）

1. 你确认本文档范围与 §8.2 的产品决策（聊天面板放在卡片窗口内、保留现有两只精灵图宠物、主动聊天默认开关与频率）；
2. 安装/确认 Godot 4.5+ 及对应导出模板（我可以给出步骤并在本机执行；Godot 4.4.1 可先用于 P0）；
3. 我启动 Phase 0：P0-1 透明置顶 2D 窗口导出 → P0-2 IPC → P0-3 双窗口原型 → P0-4 占位木偶 + DSL → P0-5 LLM 链路（可用 mock 先行）；
4. 你准备风格参考图与云服务账号/Key（放环境变量或本地文件，不入库）；确认是否购买签名证书；
5. Gate 0 评审会议（以验收记录为准）→ 决定是否进入 Phase 1 并锁定本计划。

---

## 附录 A · 动作 DSL v1 草案

```json
{
  "v": 1,
  "id": "builtin-wave",
  "name": "挥手",
  "durationMs": 900,
  "tracks": [
    {
      "target": "bone/arm_r",
      "property": "rotation",
      "keys": [
        { "t": 0, "value": 0, "easing": "easeOutCubic" },
        { "t": 180, "value": -55 },
        { "t": 360, "value": -35 },
        { "t": 540, "value": -55 },
        { "t": 720, "value": -35 },
        { "t": 900, "value": 0, "easing": "easeInOutCubic" }
      ]
    },
    {
      "target": "face",
      "property": "expression",
      "keys": [
        { "t": 0, "value": "happy" },
        { "t": 800, "value": "idle" }
      ]
    },
    { "target": "fx/hearts", "property": "emit", "atMs": 180, "preset": "hearts" }
  ],
  "sfx": [{ "atMs": 0, "name": "giggle" }]
}
```

| 字段 | 说明 |
|---|---|
| `v` | DSL 版本（整数，当前 1）；不匹配拒绝 |
| `durationMs` | 动作总时长；上限 8000（聊天动作）/ 12000（内置，配置可调） |
| `tracks[].target` | `bone/<name>`、`part/<name>`、`face`、`fx/<name>`、`root`；必须在宠物 `rig.json` 的白名单里 |
| `tracks[].property` | `position`（x,y，像素）、`rotation`（度）、`scale`（数字或 x,y）、`opacity`（0..1）、`expression`（枚举）、`visible`（bool，keyframe 仅 0/1）、`emit`（粒子触发，无 keys，只用 `atMs`+`preset`） |
| `keys[].t` | 毫秒，0 ≤ t ≤ durationMs，必须递增 |
| `keys[].value` | 按 property 类型校验；越界钳制或拒绝（默认拒绝，记录日志） |
| `keys[].easing` | 白名单：`linear`、`easeIn/Out/InOut` 的 `Quad/Cubic/Quart/Back`、`smooth`（默认 `easeInOutCubic`）；首帧 easing 即前一段过渡曲线 |
| `sfx` | 可选；音效预设名白名单；本期可只留字段不实现 |
| 限制 | 单动作 tracks ≤ 24；每轨 keys ≤ 24；同一动作内 target+property 不重复；`id` 可省略（服务端随机生成） |

校验位置：Go 侧权威校验（发送前 + 接收后），Godot 侧再做防御性校验与钳制；任何失败都不影响基础状态机继续运行。

## 附录 B · 宠物包目录（`renderer: "rig"` 示例，为工坊预留）

```
pets/<pet-id>/
├── pet.json            # id、name、version、renderer: "rig"|"sprite"、viewport:[w,h]、bodyRect:[x,y,w,h]（逻辑像素）、license、author
├── rig/rig.json        # 目标白名单：bones/parts/expressions/particles 及取值范围
├── rig/rig.tscn        # Godot 场景：部件节点/骨骼层级/材质/粒子挂点
├── parts/*.png         # 分层素材（透明 PNG，@1x 基准，可选 @2x）
├── actions/builtin/*.json   # 该宠物自带动作（DSL）
├── spritesheet.webp    # 仅 renderer=sprite：图集（现有 Codex Pet 格式）
└── README.md / LICENSE # 来源与许可
```

- 内置宠物放 `godot-pet/pets/`（随 pck 打包，只读）；用户宠物将来放 `%APPDATA%\wordling\pets\user\<id>\`。
- 换宠时 Go 发 `pet.load {petId}`；Godot 加载并回 `ready{petId, viewport, bodyRect, ...}`；Go 重新设置窗口尺寸/热区/卡片位置。

## 附录 C · 现有代码改动影响面（预估）

| 现有位置 | 变更 |
|---|---|
| [`main.go`](../main.go) `runPetWindow` | Wails 主窗口改为卡片窗口（尺寸/定位由 Go 控制）；不再承载宠物画布；仍为透明置顶无边框 |
| [`frontend/src/pet/App.vue`](../frontend/src/pet/App.vue) | 拆为卡片层（答题/快速添加/聊天）+ 新 `chat` 面板；移除宠物画布/精灵图逻辑与摸头 canvas；保留业务事件处理 |
| `frontend/src/pet/App.vue`、`frontend/src/pet/components/ChatPanel.vue` | 卡片窗口只保留卡片/对话/气泡 UI；对话面板拆成独立组件 |
| [`internal/platform/dock_windows.go`](../internal/platform/dock_windows.go)、[`dock_geometry_windows.go`](../internal/platform/dock_geometry_windows.go) | 操作目标从主窗口 HWND 抽象为可传入目标窗口；增加卡片定位计算 |
| [`internal/platform/clickthrough_windows.go`](../internal/platform/clickthrough_windows.go) | 轮询/穿透目标拆为桌宠窗口（身体热区）与卡片窗口（显示/隐藏）；右键菜单改为对桌宠窗口生效 |
| [`internal/platform/tray_windows.go`](../internal/platform/tray_windows.go)、[`menu_windows.go`](../internal/platform/menu_windows.go) | 菜单宿主窗口改为卡片窗口/桌宠窗口；命令处理不变；单实例与退出清理扩展子进程 |
| [`settings_window.go`](../settings_window.go)、[`pets.go`](../pets.go) | 换宠事件从“前端 `pet:changed`”扩展为“Go→Godot `pet.load`”；宠物目录加 `renderer` |
| [`internal/storage`](../internal/storage) | 新增聊天记录、收藏动作、AI 设置等表/设置项（仅 Go 访问） |
| 新增 | `internal/petproc`、`internal/petproto`、`internal/actions`、`internal/chat`；`godot-pet/` 工程；`docs/` 本文档 |

## 附录 D · 参考链接

- Godot 覆盖层/透明窗口指南：<https://docs.godotengine.org/en/stable/tutorials/ui/creating_applications.html>
- Godot `WebSocketPeer`：<https://docs.godotengine.org/zh-cn/4.4/classes/class_websocketpeer.html>
- Godot 系统需求：<https://docs.godotengine.org/zh-cn/4.x/about/system_requirements.html>
- Godot 透明窗口混合显卡问题：<https://github.com/godotengine/godot/issues/76167>
- Lua GDExtension：<https://github.com/gilzoide/lua-gdextension>
- Windows 鼠标穿透 GDExtension 示例：<https://github.com/hubacekjakub/Godot-WinMousePassthrough>
- Windows 代码签名选项：<https://learn.microsoft.com/zh-cn/windows/apps/package-and-deploy/code-signing-options>
- OWASP LLM05 / 不安全输出处理（微软安全目录）：<https://learn.microsoft.com/zh-cn/security/zero-trust/catalog-ai-attack-techniques/insecure-output-handling>
- 桌宠工程说明：[`godot-pet/README.md`](../godot-pet/README.md)
