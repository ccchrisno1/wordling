extends Node2D
## 桌宠主脚本：WebSocket 客户端 + 基础状态（程序化姿势）+ 动作覆盖 + 注视/眨眼。
## 与 Go 主程序的协议见 docs/godot-pet-implementation.md 附录；这里只处理 JSON 文本帧。

const PetViewScript = preload("res://scripts/pet_view.gd")
const ActionPlayerScript = preload("res://scripts/action_player.gd")

const VIEW_W := 280.0
const VIEW_H := 300.0
## 身体矩形 = 待机时含尾巴在内的完整可见范围（贴边露出的 28px 因此是身体边缘而不是伸出的手臂，
## 点击展开时右侧手臂/尾巴也能完整显示在屏幕内）。与 Go 侧 pet_manager.go 的常量保持一致。
const BODY_RECT := [72.0, 92.0, 168.0, 176.0]
const PET_ID := "tuanzi"

var ws := WebSocketPeer.new()
var ws_url := ""
var token := ""
var handshaken := false
var ever_connected := false
var reconnect_at := 0.0
var reconnect_delay := 0.2
var disconnected_at := -1.0
var started_at := 0.0

var state_name := "idle"
var anim_time := 0.0
var blink_timer := 2.0
var blink_left := 0.0
var gaze_offset := Vector2.ZERO
var rng := RandomNumberGenerator.new()

var pet_view: Node2D
var action_player: Node

func _ready() -> void:
	rng.randomize()
	started_at = _now()
	_parse_args()
	pet_view = PetViewScript.new()
	add_child(pet_view)
	action_player = ActionPlayerScript.new()
	add_child(action_player)
	action_player.setup(pet_view)
	action_player.load_builtins("res://actions/builtin")
	action_player.action_finished.connect(_on_action_finished)
	Input.set_default_cursor_shape(Input.CURSOR_POINTING_HAND)
	print("[pet] ready, builtins=", action_player.builtins.keys(), " ws=", ws_url)
	# 先把窗口放到屏幕外，等 Go 找到 HWND 并停靠后再显示到桌面上，避免启动闪一下。
	if DisplayServer.get_name() != "headless":
		get_window().position = Vector2i(-12000, -12000)
	if ws_url != "":
		_connect_ws()

func _now() -> float:
	return Time.get_ticks_msec() / 1000.0

func _parse_args() -> void:
	for arg in OS.get_cmdline_user_args():
		if arg.begins_with("--ws-url="):
			ws_url = arg.substr("--ws-url=".length())
		elif arg.begins_with("--token="):
			token = arg.substr("--token=".length())
	if ws_url == "":
		ws_url = OS.get_environment("WORDLING_PET_WS")
	if token == "":
		token = OS.get_environment("WORDLING_PET_TOKEN")

func _connect_ws() -> void:
	ws = WebSocketPeer.new()
	var err := ws.connect_to_url(ws_url)
	if err != OK:
		reconnect_at = _now() + reconnect_delay
		reconnect_delay = minf(5.0, reconnect_delay * 1.6)

func _send(payload: Dictionary) -> void:
	if ws.get_ready_state() != WebSocketPeer.STATE_OPEN:
		return
	ws.send_text(JSON.stringify(payload))

func _send_ready() -> void:
	_send({
		"v": 1,
		"type": "ready",
		"payload": {
			"petId": PET_ID,
			"viewport": [VIEW_W, VIEW_H],
			"bodyRect": BODY_RECT,
			"animations": ["idle", "excited", "listen", "think", "speak", "happy", "sad", "sleep", "drag"],
		},
	})

func _process(delta: float) -> void:
	anim_time += delta
	_poll_ws()
	_update_blink(delta)
	action_player.update(delta)
	_update_gaze(delta)
	var pose := _compute_base_pose(state_name)
	pose = _apply_overrides(pose, action_player.overrides)
	pet_view.render_visual(pose, delta)

# ---------------------------------------------------------------- WebSocket

func _poll_ws() -> void:
	if ws_url == "":
		return
	var st := ws.get_ready_state()
	if st == WebSocketPeer.STATE_CLOSED:
		if ever_connected:
			print("[pet] ws disconnected")
			ever_connected = false
			handshaken = false
			disconnected_at = _now()
			state_name = "idle"
		if _now() >= reconnect_at:
			reconnect_at = _now() + reconnect_delay
			reconnect_delay = minf(5.0, reconnect_delay * 1.6)
			_connect_ws()
		# 与主程序失联太久就退出，避免残留孤儿进程
		if disconnected_at >= 0.0 and _now() - disconnected_at > 15.0:
			get_tree().quit()
		return
	ws.poll()
	st = ws.get_ready_state()
	if st == WebSocketPeer.STATE_OPEN and not handshaken:
		handshaken = true
		ever_connected = true
		reconnect_delay = 0.2
		disconnected_at = -1.0
		_send({
			"v": 1,
			"type": "hello",
			"payload": {
				"token": token,
				"protocolVersion": 1,
				"petId": PET_ID,
				"engineVersion": str(Engine.get_version_info().get("string", "")),
			},
		})
		_send_ready()
	if st == WebSocketPeer.STATE_OPEN:
		while ws.get_available_packet_count() > 0:
			var pkt := ws.get_packet()
			var parsed = JSON.parse_string(pkt.get_string_from_utf8())
			if typeof(parsed) == TYPE_DICTIONARY:
				_handle_message(parsed)

func _handle_message(msg: Dictionary) -> void:
	var typ := str(msg.get("type", ""))
	var payload = msg.get("payload", {})
	if typeof(payload) != TYPE_DICTIONARY:
		payload = {}
	match typ:
		"welcome":
			var pet_id := str(payload.get("petId", ""))
			print("[pet] welcome petId=", pet_id, " protocol=", payload.get("protocolVersion", 0))
		"state.base":
			_set_state(str(payload.get("state", "idle")))
		"action.play":
			var act = payload.get("action", null)
			if typeof(act) == TYPE_DICTIONARY:
				action_player.play_action(act, bool(payload.get("interrupt", false)))
		"action.builtin":
			action_player.play_builtin(str(payload.get("name", "")), bool(payload.get("interrupt", false)))
		"action.cancel":
			action_player.cancel_all()
		"ping":
			_send({"v": 1, "type": "pong", "payload": {"seq": payload.get("seq", 0)}})
		"shutdown":
			get_tree().quit()

func _set_state(next_state: String) -> void:
	if next_state == state_name:
		return
	state_name = next_state
	match next_state:
		"happy":
			action_player.play_builtin("celebrate", true)
		"excited":
			action_player.play_builtin("greet", true)
		"sad":
			action_player.play_builtin("oops", true)
		"drag":
			action_player.play_builtin("grabbed", true)

func _on_action_finished(action_id: String) -> void:
	_send({"v": 1, "type": "event.actionDone", "payload": {"actionId": action_id}})

# ---------------------------------------------------------------- 动作基础状态

func _update_blink(delta: float) -> void:
	if blink_left > 0.0:
		blink_left -= delta
	else:
		blink_timer -= delta
		if blink_timer <= 0.0:
			blink_timer = rng.randf_range(2.2, 5.2)
			blink_left = 0.14

func _blink_value() -> float:
	if blink_left <= 0.0:
		return 1.0
	return 0.1 + 0.9 * clampf(absf(blink_left - 0.07) / 0.07, 0.0, 1.0)

func _update_gaze(delta: float) -> void:
	var target := Vector2.ZERO
	if DisplayServer.get_name() != "headless":
		var win_pos := get_window().position
		var win_size := Vector2(get_window().size)
		if win_size.x > 0.0 and win_size.y > 0.0:
			var local := (Vector2(DisplayServer.mouse_get_position()) - Vector2(win_pos)) * (Vector2(VIEW_W, VIEW_H) / win_size)
			if local.x >= 0.0 and local.x <= VIEW_W and local.y >= 0.0 and local.y <= VIEW_H:
				var d := local - Vector2(140.0, 168.0)
				target = Vector2(clampf(d.x / 72.0, -1.0, 1.0) * 4.0, clampf(d.y / 72.0, -1.0, 1.0) * 3.0)
	gaze_offset = gaze_offset.lerp(target, clampf(delta * 10.0, 0.0, 1.0))

func _compute_base_pose(state: String) -> Dictionary:
	var t := anim_time
	var pose := {
		"root_position": Vector2.ZERO,
		"root_rotation": 0.0,
		"root_scale": Vector2.ONE,
		"tail_rotation": deg_to_rad(sin(t * 1.9) * 7.0),
		"ear_l_rotation": 0.0,
		"ear_r_rotation": 0.0,
		# 待机时双臂向身体内侧收拢（-30°/+30°），不突出身体轮廓；具体动作在此基础上叠加旋转。
		"arm_l_rotation": deg_to_rad(-30.0),
		"arm_r_rotation": deg_to_rad(30.0),
		"eye_look": Vector2.ZERO,
		"eye_open": 1.0,
		"expression": "idle",
		"mouth_open": 0.0,
	}
	match state:
		"happy":
			pose["expression"] = "happy"
			pose["root_position"] = Vector2(0, -absf(sin(t * 5.0)) * 9.0)
			pose["tail_rotation"] = deg_to_rad(sin(t * 11.0) * 20.0)
			pose["arm_l_rotation"] = deg_to_rad(35.0 + sin(t * 10.0) * 10.0)
			pose["arm_r_rotation"] = deg_to_rad(-35.0 - sin(t * 10.0) * 10.0)
		"excited":
			pose["expression"] = "excited"
			pose["root_position"] = Vector2(sin(t * 9.0) * 4.0, -absf(sin(t * 7.0)) * 6.0)
			pose["tail_rotation"] = deg_to_rad(sin(t * 12.0) * 18.0)
		"listen":
			pose["expression"] = "listen"
			pose["root_rotation"] = deg_to_rad(sin(t * 1.5) * 2.0)
			pose["ear_l_rotation"] = deg_to_rad(-6.0)
			pose["ear_r_rotation"] = deg_to_rad(6.0)
			pose["tail_rotation"] = deg_to_rad(sin(t * 3.0) * 10.0)
		"think":
			pose["expression"] = "think"
			pose["root_rotation"] = deg_to_rad(-4.0 + sin(t * 1.3) * 1.5)
			pose["eye_look"] = Vector2(-3.0, -3.0)
			pose["ear_l_rotation"] = deg_to_rad(6.0)
			pose["tail_rotation"] = deg_to_rad(sin(t * 1.1) * 5.0)
		"speak":
			pose["expression"] = "happy"
			pose["mouth_open"] = 0.5 + 0.5 * absf(sin(t * 9.0))
			pose["root_position"] = Vector2(0, sin(t * 6.0) * 2.0)
			pose["arm_l_rotation"] = deg_to_rad(20.0)
			pose["arm_r_rotation"] = deg_to_rad(-20.0)
			pose["tail_rotation"] = deg_to_rad(sin(t * 7.0) * 12.0)
		"sad":
			pose["expression"] = "sad"
			pose["root_position"] = Vector2(0, 4.0 + sin(t * 1.4) * 1.0)
			pose["root_rotation"] = deg_to_rad(3.0)
			pose["ear_l_rotation"] = deg_to_rad(38.0)
			pose["ear_r_rotation"] = deg_to_rad(-38.0)
			pose["arm_l_rotation"] = deg_to_rad(30.0)
			pose["arm_r_rotation"] = deg_to_rad(-30.0)
			pose["tail_rotation"] = deg_to_rad(-8.0 + sin(t * 0.8) * 2.0)
			pose["eye_look"] = Vector2(0, 2.0)
		"sleep":
			pose["expression"] = "sleepy"
			pose["root_position"] = Vector2(0, 3.0 + sin(t * 1.2) * 1.5)
			pose["tail_rotation"] = deg_to_rad(sin(t * 0.8) * 4.0)
			pose["ear_l_rotation"] = deg_to_rad(14.0)
			pose["ear_r_rotation"] = deg_to_rad(-14.0)
		"drag":
			pose["expression"] = "surprised"
			pose["ear_l_rotation"] = deg_to_rad(-18.0 + sin(t * 14.0) * 6.0)
			pose["ear_r_rotation"] = deg_to_rad(18.0 - sin(t * 14.0) * 6.0)
			pose["arm_l_rotation"] = deg_to_rad(-70.0)
			pose["arm_r_rotation"] = deg_to_rad(70.0)
			pose["root_position"] = Vector2(sin(t * 10.0) * 1.5, 0)
			pose["root_scale"] = Vector2(1.02, 0.98)
	if state in ["idle", "listen", "excited", "speak"]:
		pose["eye_look"] = Vector2(pose["eye_look"]) + gaze_offset
	if not (state in ["happy", "excited", "sleep", "drag"]):
		pose["eye_open"] = _blink_value()
	return pose

func _apply_overrides(pose: Dictionary, ov: Dictionary) -> Dictionary:
	if ov.is_empty():
		return pose
	if ov.has("root/position"):
		pose["root_position"] = Vector2(pose["root_position"]) + Vector2(ov["root/position"])
	if ov.has("root/rotation"):
		pose["root_rotation"] = float(pose["root_rotation"]) + deg_to_rad(float(ov["root/rotation"]))
	if ov.has("root/scale"):
		pose["root_scale"] = Vector2(pose["root_scale"]) * Vector2(ov["root/scale"])
	if ov.has("bone/arm_l/rotation"):
		pose["arm_l_rotation"] = float(pose["arm_l_rotation"]) + deg_to_rad(float(ov["bone/arm_l/rotation"]))
	if ov.has("bone/arm_r/rotation"):
		pose["arm_r_rotation"] = float(pose["arm_r_rotation"]) + deg_to_rad(float(ov["bone/arm_r/rotation"]))
	if ov.has("bone/tail/rotation"):
		pose["tail_rotation"] = float(pose["tail_rotation"]) + deg_to_rad(float(ov["bone/tail/rotation"]))
	if ov.has("bone/ear_l/rotation"):
		pose["ear_l_rotation"] = float(pose["ear_l_rotation"]) + deg_to_rad(float(ov["bone/ear_l/rotation"]))
	if ov.has("bone/ear_r/rotation"):
		pose["ear_r_rotation"] = float(pose["ear_r_rotation"]) + deg_to_rad(float(ov["bone/ear_r/rotation"]))
	if ov.has("face/expression"):
		pose["expression"] = str(ov["face/expression"])
	if ov.has("face/eyes/position"):
		pose["eye_look"] = Vector2(pose["eye_look"]) + Vector2(ov["face/eyes/position"])
	return pose
