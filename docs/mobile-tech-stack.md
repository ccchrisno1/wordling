# 移动端技术栈调研：软件本体与桌宠绘制

> 调研时间：2027-01。价格、许可与平台限制均以对应官方页面当时的内容为准，采购或立项前请再核对一次。

## 一、结论

如果现在要把 wordling 做成移动端软件，建议走这条主线：

- **应用本体：Flutter（Dart 3）**，一套代码交付 iOS + Android。
- **桌宠绘制：Rive**，用状态机 + 数据绑定驱动“团子”，桌面端继续保留现有 Godot 实现。
- **客户端配套：Riverpod + go_router + Drift（SQLite）+ Dio + flutter_secure_storage**。
- **后端：复用现有 Go 业务核心（艾宾浩斯、判分、调度等）**，抽成 REST API 服务，数据库用 PostgreSQL；鉴权、离线优先同步、FCM/APNs 推送。
- **Android 悬浮桌宠是第二阶段的可选增强**：Kotlin 原生前台服务 + `TYPE_APPLICATION_OVERLAY` + Rive Android runtime，复合同一份 `.riv` 资产。
- **iOS 不要承诺“浮在其他 App 上方”**：只做应用内桌宠 + 小组件（WidgetKit）+ 实时活动（Live Activities），这是平台能力边界，不是实现难度问题。

备选方案：如果团队坚持只写 TypeScript，选 **Expo React Native（Development Build，不是 Expo Go）+ Rive React Native + Supabase/Go API**。Rive 官方有 React Native runtime，但 Expo 需要 development build；Android 悬浮窗仍然要写 Kotlin 原生模块。长期看，桌宠的绘制质量与一致性是核心卖点，Flutter + Rive 的组合更省心。

## 二、推荐技术栈明细

| 层 | 选型 | 说明 |
| --- | --- | --- |
| 客户端框架 | Flutter 最新 stable（Dart 3） | 单代码库 iOS/Android；UI 与自绘一致；有官方 Rive runtime |
| 状态管理 | Riverpod | 编译期安全、易测试；异步任务（词典查询、同步）用 AsyncNotifier/Provider |
| 路由/深链 | go_router | 通知点击、Widget 点击、`wordling://` 深链统一走路由 |
| 本地存储 | Drift（SQLite） | 类型安全 ORM、迁移体系、事务；桌面端现有表结构可映射 |
| 模型与序列化 | freezed + json_serializable | 不可变模型、联合类型、JSON 生成；与后端 OpenAPI 对齐 |
| 网络 | Dio + web_socket_channel | MVP 仅 HTTPS REST 就够；需要桌面/手机即时同步时再加 WebSocket |
| 桌宠 | rive 官方 Flutter runtime | 状态机、数据绑定、事件；`RiveWidget`/controller 接入应用内宠物 |
| 语音 | flutter_tts | 复用系统 TTS 朗读单词 |
| 通知/推送 | flutter_local_notifications + firebase_messaging | 复习到点提醒优先本地通知；跨设备同步、服务端主动消息走 FCM/APNs |
| 安全存储 | flutter_secure_storage | 保存 JWT/refresh token；不要落普通 Preferences |
| 测试 | flutter_test + integration_test + Patrol + golden tests | 单元/组件/端到端；Rive 状态机用 golden 图锁定关键帧 |
| 后端语言 | Go | 直接复用 `internal/ebbinghaus`、`internal/scoring`、`internal/scheduler` 等纯业务包 |
| API | REST/JSON（OpenAPI 3）+ SSE 或 WebSocket（后加） | 客户端离线优先，同步用批量 push/pull + cursor；实时仅做通知触发 |
| 服务端存储 | PostgreSQL | 用户、词库、卡片、复习事件、设备、同步游标；全文检索可用 PG FTS 或独立索引 |
| 数据访问/迁移 | sqlc + goose（或手写 database/sql） | 与现有 Go 代码风格一致，避免重型 ORM |
| 鉴权 | 邮箱验证码/密码，可加 Apple/Google 登录 | 短期 access token + 轮换 refresh token；密码 argon2id；JWT 需可吊销（Redis 黑名单或版本号） |
| 部署 | Docker + 托管 PostgreSQL + Caddy/Nginx | 小团队可先单机 VPS + Docker Compose；后续再上 Fly.io/Render/Railway 或云厂商 |
| 资源分发 | 对象存储 + CDN | `.riv` 资产、未来角色包、版本更新包；离线缓存到应用目录 |
| CI/CD | GitHub Actions；iOS 打包用 macOS runner/Codemagic/本地 macOS + Fastlane | Android 走 Play Console 内部测试；iOS 走 TestFlight |
| 可观测性 | slog/OpenTelemetry + Sentry（或 Crashlytics） | 同步失败、词典查询、TTS、推送的埋点与告警 |

### 为什么是 Flutter，而不是 Expo React Native

| 维度 | Flutter | React Native/Expo |
| --- | --- | --- |
| 桌宠运行时 | Rive 官方 Flutter runtime，文档覆盖状态机、数据绑定、布局、音频 | Rive 官方 React Native runtime 也存在，但 Expo 必须 development build |
| 与现有代码复用 | Vue 组件不能复用，只能复用业务规则/协议 | 可复用少量纯 TS 工具与类型定义，Vue 组件同样不能复用 |
| 自绘/动画能力 | 自带渲染层与 Impeller；CustomPainter/Flame 可兜底 | 依赖 Skia/原生视图，复杂自绘一般要写原生模块或 Skia 库 |
| 双端一致性 | 高，UI 与 Rive 绘制在两端一致 | 依赖各平台原生组件与第三方库，细节需要回归 |
| 团队上手 | Dart 语法接近 TS，Vue/TS 开发者 1–2 周可上手 | TS/React 经验直接复用，上手最快 |
| 原生悬浮窗 | 仍要写 Kotlin/PlatformView 或独立原生视图 | 同样要写 Kotlin 原生模块 |

结论：如果首要目标是“桌宠表现一致、交互丰富、双端 UI 统一”，选 Flutter；如果首要目标是“团队零学习成本、最快出 MVP，且桌宠仅做简单应用内动画”，选 Expo React Native。以 wordling 的桌宠定位看，推荐 Flutter。

### Backend 是否可以继续用 Go

可以，而且推荐。现有 Go 代码中与平台无关的业务已经在 `internal/` 下（`ebbinghaus`、`scoring`、`scheduler`、`ecdict`、`storage` 的模型层等），移动端不需要 Wails，只需要：

1. 把业务包抽成独立 Go module（或保持在同一个仓库、拆出 `cmd/server`）。
2. 加一层 HTTP API：鉴权、同步、词典查询、AI 对话/动作指令（如果后续做聊天）。
3. 把本地 SQLite 换成 PostgreSQL（或 MVP 阶段先 PocketBase/Supabase 过渡，再迁移）。

不建议把 Wails 的 `App` 结构体方法直接暴露成 HTTP API——它混合了窗口、托盘、热键等桌面逻辑。应该抽一层 service（如 `ReviewService`、`WordService`、`SyncService`），桌面端和移动端 API 都调用它。

## 三、桌宠绘制选型

### 方案对比

| 方案 | 适合什么 | 优点 | 代价/风险 | 许可与费用（2027-01 官方页面） |
| --- | --- | --- | --- | --- |
| **Rive**（推荐） | 交互式矢量角色、状态机驱动、跨平台复用 | 状态机 + 数据绑定 + 事件；矢量缩放清晰；有 Flutter/RN/Android/iOS 等 runtime；同一份 `.riv` 可在应用内和 Android 原生悬浮窗复用 | 需要把“团子”的程序化绘制改成 Rive 美术；复杂角色需要美术/绑定投入；Flutter runtime 最新版曾以 dev release 发布，生产需锁定稳定版本并回归 | 免费版可导出但带 Rive 启动画面；Cadet **$17/席/月（年付 $108/席/年）** 去掉启动画面、文件不限量；runtime 无版税/分成（[定价](https://rive.app/docs/account-admin/pricing)、[FAQ](https://rive.app/pricing)） |
| Spine | 2D 骨骼动画、偏游戏角色 | 骨骼/网格/IK 成熟，动作表现力强 | 更偏游戏管线；Flutter 端官方 runtime 不是一等公民，需要社区插件或原生接入；美术成本高 | Professional **$379**（原价 $449）；年收入/融资 ≥ 50 万美元需 Enterprise **$2,499 + $379/用户/年**（[购买页](https://esotericsoftware.com/spine-purchase)） |
| Live2D Cubism | 二次元立绘、表情/口型 | 2D 表现力强，编辑器生态成熟 | 官方 SDK 面向 Unity/Web/Native(C++)/Java/Unreal/Cocos 等；Flutter 需要自行封装原生 SDK 或找社区方案；安装包和授权更重 | SDK 可免费下载；发布内容需 Publication License，**个人和小规模企业豁免**（“Expandable Application”除外）；编辑器有 FREE/PRO 档（[许可页](https://www.live2d.com/en/sdk/license/)） |
| Lottie | 播放型矢量动画（空状态、加载、表情） | After Effects 导出，体积小，生态成熟 | 以时间线播放为主，缺少状态机/交互建模；宠物“根据复习状态切换并响应点击”要自己在代码里拼；不适合复杂交互角色 | 免费 open-source 格式与 runtime（[lottie](https://airbnb.io/lottie/)） |
| Flutter 自绘（CustomPainter）或 Flame | 想完全复用当前 Godot 的程序化绘制思路 | 无编辑器费用、美术可完全由代码控制、包体最小 | 动画/骨骼/过渡都要手写，迭代慢；跨平台和性能要自己保证；美术难以外包 | 无额外许可费用 |
| 把 Godot 嵌进 Flutter/RN | 想直接复用 `godot-pet` | 理论上复用现有 GDScript 和 Godot 场景 | **不推荐**：Godot 官方没有提供 App 内嵌 SDK；社区插件 `flutter_godot` 仅 Android 且已标记 discontinued（[pub.dev](https://pub.dev/packages/flutter_godot)）；iOS 无法实现；包体和性能代价大 | Godot 为 MIT，但不解决嵌入问题 |

补充：

- Rive 的 Flutter 文档明确支持状态机、数据绑定、布局、音频、语义化等能力（[Flutter](https://rive.app/docs/runtimes/flutter/flutter)、[State Machine Playback](https://rive.app/docs/runtimes/flutter/state-machines)）。Rive 文档也提示最新 Flutter 版本曾以 dev release 发布，建议锁定经过验证的版本，不要追最新 dev。
- Spine 和 Live2D 的授权是按收入/使用场景分档的，若未来商业化规模扩大，需要重新核对。
- Lottie 也可以用 Rive 的“导出/导入”工具或直接迁移为 Rive 资产，但不是无损一键转换。

### 对“团子”的具体建议

1. **把现有程序化绘制转成 Rive 资产**：在 Rive 编辑器里画出团子的矢量部件（身体、耳朵、眼睛、四肢、尾巴等），用骨骼/形状路径和状态机组织起来。
2. **状态机设计**（与桌面端行为对齐）：
   - `peek`：缩在屏幕边缘只露一条（默认空闲）；
   - `hidden`：勿扰/完全隐藏；
   - `idle`：应用内或悬浮时的日常呼吸、眨眼、尾巴摆动；
   - `review`：复习卡片出现时滑入/探头；
   - `happy` / `sad` / `tap`：答对、答错、被点击、被拖动；
   - `dnd`：勿扰状态（如果悬浮窗还在，显示睡觉/勿扰姿态；否则隐藏）。
3. **用输入/数据绑定而不是硬编码跳转**：状态机接收 `mood`、`energy`、`isReviewing`、`isDnd` 等输入；Flutter 侧只需要 `stateMachine.setInput(...)` 或 data binding 更新，不要把每个交互写成动画片段调用。
4. **文字与卡片用 Flutter 原生 widget 做**：气泡文字、答题卡、按钮交给 Flutter，保证字体、国际化、可访问性；Rive 只负责角色本身。不要让 Rive 承担整张答题卡。
5. **性能与耗电**：隐藏/后台/DND 时暂停动画（`RiveWidget` 移出树或暂停 controller）；空闲帧率可以降到 30fps；只在用户交互或状态变化时提高帧率；Android 悬浮窗必须能在 Doze/OEM 省电策略下优雅降级。
6. **兜底方案**：如果短期内不想买 Rive 订阅或不想重做美术，可以先用 `CustomPainter` 把当前 `pet_view.gd` 的绘制逻辑移植成 Dart 版本做 MVP；等交互和状态机复杂后再迁移到 Rive。

## 四、移动端能实现成什么样

这是立项前最需要对齐的部分。移动端和 Windows 桌面完全不是一回事：

| 能力 | iOS | Android | 建议 |
| --- | --- | --- | --- |
| App 内桌宠（带动画、点击、拖动） | 可以 | 可以 | **MVP 主形态**，Flutter + Rive |
| 桌面小组件 Widget | WidgetKit（时间线快照，短暂过渡动画；iOS 17+ 可交互） | AppWidget / Glance（RemoteViews，同样受更新频率限制） | 显示“下次复习 / 今日进度 / 到期数量”，点击跳转 App |
| 锁屏 / 灵动岛 | WidgetKit 锁屏小组件、Live Activities（灵动岛） | 通知 / 前台服务常驻通知 | iOS 用 Live Activity 展示复习进度与倒计时；Android 用常驻通知+操作按钮 |
| 系统级悬浮宠物（浮在其他 App 上方） | **没有公开 API** | `SYSTEM_ALERT_WINDOW` + `TYPE_APPLICATION_OVERLAY` + 前台服务 | **仅 Android 做，且作为第二阶段可选功能** |
| 后台持续动画 | 不允许 | 前台服务可运行，但受 Doze/OEM 省电限制 | 不做常驻高帧率动画；以状态变化驱动，DND/锁屏时暂停 |

### iOS

- 普通 App 受沙箱限制，**不存在**“在其他 App 上方长期显示悬浮窗”的公开能力；不要照搬 Windows 桌宠悬浮逻辑。
- 小组件是时间线驱动的快照视图，适合展示下次复习时间、到期数、今日已复习数，不适合当实时宠物动画画布（[WidgetKit](https://developer.apple.com/documentation/widgetkit)）。
- Live Activities 可以在锁屏和灵动岛展示实时更新的内容，适合“复习进行中 / 下一题倒计时 / 剩余题数”，并可用 App Intents 提供轻量交互；它同样不是系统悬浮宠物（[Live Activities](https://developer.apple.com/documentation/activitykit/displaying-live-data-with-live-activities)）。
- 结论：**iOS 的“桌宠”= 应用内 Rive 宠物 + 小组件/实时活动提醒**，产品文案要如实描述。

### Android

- 悬浮窗需要 `SYSTEM_ALERT_WINDOW` 权限，并且用户必须在系统设置中手动授权（`Settings.ACTION_MANAGE_OVERLAY_PERMISSION`，用 `Settings.canDrawOverlays` 检查）；它不适合作为默认开启的能力（[权限文档](https://developer.android.com/reference/android/Manifest.permission#SYSTEM_ALERT_WINDOW)）。
- 要长期显示悬浮宠物，需要前台服务 + 常驻通知。Android 14 起必须声明前台服务类型，悬浮宠物的通用用途通常走 `specialUse`，并在 Play Console 说明用途（[Android 14 FGS types](https://developer.android.com/about/versions/14/changes/fgs-types-required)）。
- Android 15 起，持有 `SYSTEM_ALERT_WINDOW` 的 App 从后台启动前台服务时，只有当前有可见悬浮窗（或满足其他豁免）才允许（[FGS changes](https://developer.android.com/develop/background-work/services/fgs/changes)）。
- Android 12 起系统收紧 `SYSTEM_ALERT_WINDOW`，并允许敏感页面通过 `HIDE_OVERLAY_WINDOWS` 防遮挡；悬浮宠物在系统设置、支付、权限弹窗等页面可能被隐藏，必须接受这一点（[fraud prevention / overlays](https://developer.android.com/security/fraud-prevention/activities)）。
- 各 OEM（小米、华为、OPPO、vivo、三星等）对后台服务和悬浮窗有额外限制，需要引导用户关闭电池优化/允许自启动；并且在 Play 政策上不要用悬浮窗做诱导点击、遮挡系统 UI 等。
- 结论：**先做应用内宠物 + 小组件 + 本地通知；确认 Android 用户价值后再做悬浮宠物**，用 Kotlin 前台服务 + Rive Android runtime 渲染同一份 `.riv`。

### 复习提醒与通知

- 移动端优先使用**本地通知**（到点提醒、每日复习提醒），不依赖服务端推送即可工作。
- 跨设备同步、服务端主动提醒（例如另一台设备复习完成）、AI 主动聊天等再走 **FCM/APNs**。
- 勿扰模式、系统 DND、静音时段要统一过滤：DND 开启时不发提醒、不弹宠物；通知渠道允许用户单独关闭。
- Android 的精确闹钟（`SCHEDULE_EXACT_ALARM`）在较新系统上限制较多，能用 WorkManager/本地通知的近似时间就不要申请精确闹钟权限。

## 五、后端、同步与鉴权

### 数据与同步模型

桌面端当前是本地 SQLite 单机模式。移动端要支持多设备，建议采用**离线优先 + 显式同步**，而不是让客户端直接读写远端数据库：

- 移动端本地仍是 SQLite（Drift），App 所有读写先落本地，保证离线可用；同步在后台按需执行。
- **词典与卡片内容**（单词、音标、释义、词形变化、标签、掌握度、阶段、到期时间）同步。
- 冲突策略：
  - 词条内容：按字段/记录做 last-write-wins（以服务端接收时间或记录版本为准），但要保留本地未同步修改的重试队列；
  - 复习进度：推荐**追加式复习事件**（`review_events`：word、结果、时间、设备、来源），由服务端按同一套艾宾浩斯规则/判分规则重算卡片状态，避免两台设备各自改 `due_at` 互相覆盖；
  - 删除：软删除 + tombstone，否则离线设备会把已删除的词又同步回来。
- 协议：`POST /v1/sync` 一次请求里携带客户端待上传变更 + `since` 游标，服务端返回新游标和服务器变更；MVP 不需要 CRDT。
- 设备与账号：一个账号多台设备；设备列表可查看/注销；退出登录时清除本地数据或保留加密备份由用户选择。

### 推荐 API 轮廓

| 方法 | 路径 | 用途 |
| --- | --- | --- |
| POST | `/v1/auth/otp/request`、`/v1/auth/otp/verify` | 邮箱验证码登录（或密码登录） |
| POST | `/v1/auth/refresh` | 轮换 refresh token |
| POST | `/v1/sync` | 上传本地变更 + 拉取服务器变更（cursor） |
| GET | `/v1/words/lookup?word=...` | 词典查询（服务端 ECDICT 或本地缓存） |
| GET | `/v1/review/plan` | 复习计划（可作为同步数据的一部分） |
| POST | `/v1/review/events` | 追加一次作答（也可并入 `/sync`） |
| POST | `/v1/ai/chat` | 可选：未来 AI 对话/动作指令（复用现有动作 DSL 思路） |
| WS/SSE | `/v1/events` | 可选：跨设备即时通知；MVP 可用 FCM/APNs 代替 |

### 词典数据

- 当前桌面端本地 ECDICT 缓存约 **74 MB**（`ecdict-v1.db`）。不建议直接打进移动端安装包。
- 方案 A：**服务端查询**（简单、包体小，但离线不可用），请求结果缓存到本地；
- 方案 B：**首次启动/首次使用时下载**离线包，解压到应用目录后用 SQLite FTS 本地查询（离线可用，包体下载大）；
- 方案 C：把常用词库精简后内置（包体可控，但覆盖有限）。
- 推荐：MVP 用方案 A + 本地最近查询缓存；有明确离线需求后再做方案 B。

### 账号与安全

- 传输全 HTTPS/WSS；token 放 Keychain/Keystore（flutter_secure_storage）。
- 密码用 argon2id；登录/验证码接口限流；验证码有效期短且一次性。
- 敏感操作（注销账号、导出数据、删除词库）二次确认。
- 如涉及 AI 对话：不要在前端保存模型密钥，统一经服务端调用；遵守 App Store/Google Play 的隐私与数据安全要求（App Privacy、Data Safety），并在隐私政策中说明数据用途。
- 若面向中国大陆用户，还需考虑个人信息保护相关合规与推送通道（FCM 在中国大陆不可用时需评估厂商推送或自建通道）。

## 六、客户端代码组织建议

```
mobile/
  lib/
    app/            # 路由、主题、启动
    core/           # 网络、存储、同步、错误处理
    features/
      review/       # 复习卡片、判分、计划
      words/        # 词库列表与编辑（可参考桌面端表单）
      pet/          # Rive 宠物、状态机输入、应用内交互
      settings/     # DND、提醒、账号、设备
    shared/         # 模型、组件、工具
  assets/rive/      # 团子 .riv 与角色包
  test/ integration_test/
```

- 状态管理用 Riverpod；跨 feature 的业务状态（当前复习组、同步状态、宠物状态）用 `Notifier`/`AsyncNotifier` 明确生命周期。
- 宠物状态不要和 UI 页面强耦合：定义 `PetController` 接收“空闲/复习中/答对/答错/勿扰/隐藏”等事件，内部转换为 Rive 状态机输入，这样 Android 悬浮窗模块也能复用同一套状态语义。
- 平台相关的 Android 悬浮窗用 MethodChannel/EventChannel 或 FFI 与 Dart 侧通信；不要试图用 Flutter UI 直接渲染悬浮窗（PlatformView 在悬浮 Service 中限制多、复杂度高），用原生 View + Rive Android runtime 更稳。

## 七、落地顺序（粗略估计）

| 阶段 | 内容 | 粗略工作量（一名熟悉该栈的开发者） |
| --- | --- | --- |
| 0. 立项验证 | 确认 iOS/Android 平台能力预期；确认是否需要 Android 悬浮窗；确定 Rive 授权预算 | 2–3 天 |
| 1. 应用内 MVP | Flutter 工程 + 词库/复习计划/答题卡 + Drift 本地库 + 应用内 Rive 宠物（先用简化美术） | 3–5 周 |
| 2. 账号与同步 | Go API 抽取 + PostgreSQL + 登录 + 离线同步 + 复习事件 | 3–5 周 |
| 3. 通知与小组件 | 本地通知、FCM/APNs、WidgetKit/Glance 小组件、Live Activity | 1–3 周 |
| 4. Android 悬浮桌宠（可选） | Kotlin 前台服务 + 悬浮窗 + Rive Android runtime + DND/省电适配 + Play 说明 | 2–4 周 |
| 5. 上线打磨 | 真机矩阵、OEM 适配、无障碍、暗色模式、崩溃/性能监控、商店素材与隐私合规 | 2–4 周 |

注意：Rive 美术资产的重制往往比工程本身更耗时，建议在第 1 阶段就并行启动。

## 八、需要拍板的问题

1. **是否必须支持 iOS？** 如果只做 Android，可以直接把悬浮宠物作为核心卖点；如果要 iOS，就要接受“应用内宠物 + 小组件/实时活动”的产品形态。
2. **Android 悬浮宠物是核心卖点还是加分项？** 它是成本、审核、省电适配的主要来源；建议先验证留存，再决定是否投入。
3. **团队是否接受 Dart？** 现有 Vue/TS 经验可迁移，但需要 1–2 周适应；如果完全不想学新语言，就走 Expo React Native 备选。
4. **Rive 订阅预算与美术资源**：正式去水印需要 Cadet 及以上；没有美术就先把 `pet_view.gd` 的绘制方式移植到 Flutter 自绘做 MVP。
5. **AI 对话是否在移动端首发？** 它会影响后端架构与合规工作；建议一期不做或作为服务端可开关的功能。

## 九、参考资料

- Rive：[Flutter runtime](https://rive.app/docs/runtimes/flutter/flutter)、[State Machine Playback](https://rive.app/docs/runtimes/flutter/state-machines)、[React Native / Expo](https://rive.app/docs/runtimes/react-native/adding-rive-to-expo)、[Pricing](https://rive.app/docs/account-admin/pricing)、[Pricing FAQ](https://rive.app/pricing)
- Spine：[Purchase](https://esotericsoftware.com/spine-purchase)
- Live2D Cubism：[SDK Release License](https://www.live2d.com/en/sdk/license/)
- Lottie：[airbnb.io/lottie](https://airbnb.io/lottie/)
- Compose Multiplatform（备选客户端框架）：[JetBrains 五周年博客（2026-12）](https://blog.jetbrains.com/kotlin/2026/12/compose-multiplatform-turns-5-stories-from-the-team-and-the-community/)
- Godot 嵌入 Flutter 的社区插件（已停止维护，仅 Android）：[flutter_godot](https://pub.dev/packages/flutter_godot)
- Android：[SYSTEM_ALERT_WINDOW 权限](https://developer.android.com/reference/android/Manifest.permission#SYSTEM_ALERT_WINDOW)、[Android 14 前台服务类型](https://developer.android.com/about/versions/14/changes/fgs-types-required)、[前台服务变更（含 Android 15）](https://developer.android.com/develop/background-work/services/fgs/changes)、[防欺诈/敏感活动与悬浮遮挡](https://developer.android.com/security/fraud-prevention/activities)
- Apple：[WidgetKit](https://developer.apple.com/documentation/widgetkit)、[Live Activities](https://developer.apple.com/documentation/activitykit/displaying-live-data-with-live-activities)
- 客户端库：[Riverpod](https://riverpod.dev/)、[go_router](https://pub.dev/packages/go_router)、[Drift](https://drift.simonbinder.eu/)
