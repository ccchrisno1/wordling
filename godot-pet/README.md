# godot-pet · wordling 的 Godot 4 桌宠

透明的 2D 覆盖层小窗（280×300，无边框 / 置顶 / 不抢焦点），渲染原创简笔桌宠“团子”，
由 wordling 主程序（Go）通过本地 WebSocket 驱动。窗口位置、停靠、点击穿透、右键菜单都由 Go 侧统一管理，
本工程只负责**绘制 + 动作执行**。

## 目录

```
project.godot              # 窗口/渲染/性能设置（Compatibility、low_processor_mode、Dummy 音频/物理）
scenes/main.tscn           # 主场景，根节点挂 scripts/pet_main.gd
scripts/
  pet_main.gd              # WebSocket 客户端（WebSocketPeer）、基础状态、注视/眨眼、动作覆盖
  pet_view.gd              # 纯代码绘制“团子”（身体/耳朵/手臂/尾巴/表情/粒子）
  action_player.gd         # 动作 DSL v1 的执行器（轨道插值、缓动、队列、打断、粒子触发）
actions/builtin/*.json     # 内置动作：greet / celebrate / oops / grabbed（与提示词生成的动作同一格式）
tests/test_actions.gd      # 无头测试：动作校验/执行/队列/打断
tests/snapshot.gd          # 开发辅助：渲染各表情 PNG 到 %TEMP%/petlab/snaps
export_presets.cfg         # Windows 导出预设（内嵌 PCK，输出 ../build/bin/pet/wordling-pet.exe）
```

## 运行与调试

```powershell
# 用本机 Godot 4.4+ 编辑器直接运行（Go 主程序也会在找不到导出 exe 时自动这样做）
& 'C:\Users\liu\Soft\Godot\Godot_v4.4.1-stable_win64_console.exe' --path godot-pet -- `
    --ws-url=ws://127.0.0.1:8765/ws --token=dev
```

- 需要从编辑器的 Game 菜单里**关闭 "Embed Game on Next Play"**（编辑器嵌入模式不支持置顶/移动覆盖层）。
- 不传 `--ws-url` 时会尝试环境变量 `WORDLING_PET_WS` / `WORDLING_PET_TOKEN`；都没有则只渲染不联网。
- 连接参数：用户参数（`--` 之后）`--ws-url=...`、`--token=...`。连接成功后发送 `hello`（含 token、协议版本），
  并上报 `ready{viewport, bodyRect}`；之后处理 `state.base`、`action.play`、`action.builtin`、`action.cancel`、`ping`、`shutdown`。
- 与主程序失联超过 15 秒会自动退出，避免残留进程。

## 测试

```powershell
# 动作执行器无头测试（24 项）
& 'C:\Users\liu\Soft\Godot\Godot_v4.4.1-stable_win64_console.exe' --headless --path godot-pet --script res://tests/test_actions.gd
```

## 动作 DSL v1 速查

```json
{
  "v": 1, "id": "my-action", "name": "示例", "durationMs": 900,
  "tracks": [
    { "target": "root", "property": "position", "keys": [
      { "t": 0, "value": [0, 0] },
      { "t": 150, "value": [0, -30], "easing": "easeOutQuad" },
      { "t": 300, "value": [0, 0], "easing": "easeInQuad" }
    ]},
    { "target": "bone/arm_r", "property": "rotation", "keys": [
      { "t": 0, "value": -10 }, { "t": 150, "value": -100, "easing": "easeOutBack" }, { "t": 900, "value": -10 }
    ]},
    { "target": "face", "property": "expression", "keys": [{ "t": 0, "value": "happy" }, { "t": 800, "value": "idle" }] },
    { "target": "fx", "property": "emit", "atMs": 150, "preset": "stars" }
  ]
}
```

| 目标 | 支持的属性 | value 形式 |
|---|---|---|
| `root` | `position` / `rotation` / `scale` | `[x,y]` 像素 / 角度（度） / 数字或 `[x,y]` |
| `bone/arm_l`、`bone/arm_r`、`bone/tail`、`bone/ear_l`、`bone/ear_r` | `rotation` | 角度（度），叠加在基础姿势上 |
| `face` | `expression` | `idle` `happy` `sad` `angry` `surprised` `sleepy` `think` `listen` `excited` `shy` |
| `face/eyes` | `position` | `[x,y]` 像素偏移 |
| `fx` | `emit` | 不用 keys：`atMs` + `preset`（`hearts` `stars` `notes` `sweat` `zzz` `sparkles` `tears` `question`） |

- 时长 1–12000ms；轨道 1–24 条；每轨关键帧 1–32 个且 `t` 递增；缓动白名单：`linear`、`easeIn/Out/InOut` × `Quad/Cubic`、`easeIn/Out/InOutBack`。
- 同一 `target+property` 只能出现一次（`fx/emit` 可多条）；数值越界会被钳制；未知目标/属性/缓动/表情直接拒绝。
- 基础状态自动触发的动作：`happy → celebrate`、`excited → greet`、`sad → oops`、`drag → grabbed`；另外可用 `action.builtin` 直接播内置动作。

## 导出（需要先安装 Godot 4.4.1 导出模板）

```powershell
& 'C:\Users\liu\Soft\Godot\Godot_v4.4.1-stable_win64_console.exe' --headless --path godot-pet `
    --export-release "Windows Desktop" ../build/bin/pet/wordling-pet.exe
```

预设已配置：内嵌 PCK、包含 `*.json` 动作文件、排除 `tests/*`。导出后 `build/bin/pet/wordling-pet.exe`
会被 `pet_manager.go` 优先使用；找不到时回退到本机 Godot 编辑器运行工程。
