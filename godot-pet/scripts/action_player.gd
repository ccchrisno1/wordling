extends Node
## ActionPlayer：执行声明式 JSON 动作 DSL v1。
## 动作是数据（轨道 + 关键帧 + 缓动 + 粒子触发），不是代码。
## 校验规则与 Go 侧 internal/actions 保持一致；这里再做一次防御性校验。

signal action_finished(action_id: String)

const TARGET_PROPS := {
	"root": ["position", "rotation", "scale"],
	"bone/arm_l": ["rotation"],
	"bone/arm_r": ["rotation"],
	"bone/tail": ["rotation"],
	"bone/ear_l": ["rotation"],
	"bone/ear_r": ["rotation"],
	"face": ["expression"],
	"face/eyes": ["position"],
	"fx": ["emit"],
}
const EXPRESSIONS := ["idle", "happy", "sad", "angry", "surprised", "sleepy", "think", "listen", "excited", "shy"]
const PRESETS := ["hearts", "stars", "notes", "sweat", "zzz", "sparkles", "tears", "question"]
const EASINGS := ["linear", "easeInQuad", "easeOutQuad", "easeInOutQuad", "easeInCubic", "easeOutCubic", "easeInOutCubic", "easeOutBack", "easeInBack", "easeInOutBack"]
const MAX_DURATION_MS := 12000.0
const MAX_TRACKS := 24
const MAX_KEYS := 32

var pet_view = null
var builtins: Dictionary = {}
var queue: Array = []
var current: Dictionary = {}
var elapsed_ms := 0.0
var overrides: Dictionary = {}
var _emit_done: Dictionary = {}
var _running := false

func setup(pv) -> void:
	pet_view = pv

func load_builtins(dir_path: String) -> void:
	var dir := DirAccess.open(dir_path)
	if dir == null:
		push_warning("[pet] cannot open builtin actions: " + dir_path)
		return
	for file_name in dir.get_files():
		if not file_name.ends_with(".json"):
			continue
		var text := FileAccess.get_file_as_string(dir_path + "/" + file_name)
		var parsed = JSON.parse_string(text)
		if typeof(parsed) != TYPE_DICTIONARY:
			push_warning("[pet] invalid builtin json: " + file_name)
			continue
		var act := validate_action(parsed)
		if act.is_empty():
			push_warning("[pet] invalid builtin action: " + file_name)
			continue
		builtins[file_name.get_basename()] = act
		if not builtins.has(str(act.get("id", ""))):
			builtins[str(act.get("id", ""))] = act

func play_builtin(name: String, interrupt: bool = false) -> bool:
	if not builtins.has(name):
		push_warning("[pet] unknown builtin action: " + name)
		return false
	# 内置动作在加载时已经验证过（position 已转成 Vector2），不能再次走 validate_action，
	# 否则会把已验证的动作误判为非法而拒绝播放。
	_play_validated(builtins[name], interrupt)
	return true

func play_action(dsl: Dictionary, interrupt: bool = false) -> bool:
	var act := validate_action(dsl)
	if act.is_empty():
		push_warning("[pet] rejected action: " + JSON.stringify(dsl).substr(0, 200))
		return false
	_play_validated(act, interrupt)
	return true

func _play_validated(act: Dictionary, interrupt: bool) -> void:
	if interrupt:
		queue.clear()
		current = {}
		overrides = {}
		_emit_done = {}
		_running = false
	if not _running:
		_start(act)
	else:
		queue.append(act)

func cancel_all() -> void:
	queue.clear()
	current = {}
	overrides = {}
	_emit_done = {}
	_running = false

func is_playing() -> bool:
	return _running

func _start(act: Dictionary) -> void:
	current = act
	elapsed_ms = 0.0
	overrides = {}
	_emit_done = {}
	_running = true

func update(delta: float) -> void:
	if not _running:
		if overrides.size() > 0:
			overrides = {}
		return
	var dur: float = float(current.get("durationMs", 0.0))
	elapsed_ms = minf(elapsed_ms + delta * 1000.0, dur)
	var tracks: Array = current.get("tracks", [])
	var new_overrides: Dictionary = {}
	for idx in range(tracks.size()):
		var tr: Dictionary = tracks[idx]
		var target: String = str(tr.get("target", ""))
		var prop: String = str(tr.get("property", ""))
		if prop == "emit":
			var at_ms: float = float(tr.get("atMs", 0.0))
			var key := "%d#%d" % [int(current.get("serial", 0)), idx]
			if not _emit_done.has(key) and elapsed_ms >= at_ms:
				_emit_done[key] = true
				if pet_view != null:
					pet_view.emit_particle(str(tr.get("preset", "stars")))
			continue
		var keys: Array = tr.get("keys", [])
		if keys.is_empty():
			continue
		new_overrides[target + "/" + prop] = _eval_track(keys, elapsed_ms, prop)
	overrides = new_overrides
	if elapsed_ms >= dur:
		var finished_id := str(current.get("id", ""))
		_running = false
		current = {}
		overrides = {}
		action_finished.emit(finished_id)
		if not queue.is_empty():
			_start(queue.pop_front())

func validate_action(dsl) -> Dictionary:
	if typeof(dsl) != TYPE_DICTIONARY:
		return {}
	if int(dsl.get("v", 0)) != 1:
		return {}
	var dur := float(dsl.get("durationMs", 0.0))
	if dur <= 0.0 or dur > MAX_DURATION_MS:
		return {}
	var tracks_in = dsl.get("tracks", [])
	if typeof(tracks_in) != TYPE_ARRAY or tracks_in.size() == 0 or tracks_in.size() > MAX_TRACKS:
		return {}
	var out_tracks: Array = []
	var seen: Dictionary = {}
	for tr in tracks_in:
		if typeof(tr) != TYPE_DICTIONARY:
			return {}
		var target := str(tr.get("target", ""))
		var prop := str(tr.get("property", ""))
		if not TARGET_PROPS.has(target) or not (prop in TARGET_PROPS[target]):
			return {}
		var tk := target + "/" + prop
		if prop != "emit":
			if seen.has(tk):
				return {}
			seen[tk] = true
		var out_tr: Dictionary = {"target": target, "property": prop}
		if prop == "emit":
			var preset := str(tr.get("preset", ""))
			if not (preset in PRESETS):
				return {}
			out_tr["preset"] = preset
			out_tr["atMs"] = clampf(float(tr.get("atMs", 0.0)), 0.0, dur)
			out_tracks.append(out_tr)
			continue
		var keys_in = tr.get("keys", [])
		if typeof(keys_in) != TYPE_ARRAY or keys_in.size() < 1 or keys_in.size() > MAX_KEYS:
			return {}
		var out_keys: Array = []
		var last_t := -1.0
		for k in keys_in:
			if typeof(k) != TYPE_DICTIONARY:
				return {}
			var t := float(k.get("t", -1.0))
			if t < 0.0 or t > dur or t < last_t:
				return {}
			last_t = t
			var easing := str(k.get("easing", "easeInOutCubic"))
			if not (easing in EASINGS):
				return {}
			var val = _validate_value(prop, k.get("value"))
			if val == null:
				return {}
			out_keys.append({"t": t, "value": val, "easing": easing})
		out_tr["keys"] = out_keys
		out_tracks.append(out_tr)
	return {
		"v": 1,
		"id": str(dsl.get("id", "action")),
		"name": str(dsl.get("name", "")),
		"durationMs": dur,
		"tracks": out_tracks,
		"serial": randi(),
	}

func _validate_value(prop: String, raw):
	match prop:
		"position":
			if typeof(raw) == TYPE_ARRAY and raw.size() == 2:
				return Vector2(clampf(float(raw[0]), -400.0, 400.0), clampf(float(raw[1]), -400.0, 400.0))
			return null
		"rotation":
			if typeof(raw) == TYPE_INT or typeof(raw) == TYPE_FLOAT:
				return clampf(float(raw), -1440.0, 1440.0)
			return null
		"scale":
			if typeof(raw) == TYPE_INT or typeof(raw) == TYPE_FLOAT:
				var s := clampf(float(raw), 0.1, 4.0)
				return Vector2(s, s)
			if typeof(raw) == TYPE_ARRAY and raw.size() == 2:
				return Vector2(clampf(float(raw[0]), 0.1, 4.0), clampf(float(raw[1]), 0.1, 4.0))
			return null
		"expression":
			if typeof(raw) == TYPE_STRING and (str(raw) in EXPRESSIONS):
				return str(raw)
			return null
	return null

func _eval_track(keys: Array, t: float, prop: String):
	var first: Dictionary = keys[0]
	if t <= float(first["t"]):
		return first["value"]
	var last: Dictionary = keys[keys.size() - 1]
	if t >= float(last["t"]):
		return last["value"]
	for i in range(keys.size() - 1):
		var k0: Dictionary = keys[i]
		var k1: Dictionary = keys[i + 1]
		var t0 := float(k0["t"])
		var t1 := float(k1["t"])
		if t >= t0 and t <= t1:
			if prop == "expression":
				return k0["value"]
			var span := t1 - t0
			if span <= 0.0:
				return k1["value"]
			var u := _ease(str(k1.get("easing", "easeInOutCubic")), (t - t0) / span)
			var v0 = k0["value"]
			var v1 = k1["value"]
			if v0 is Vector2 and v1 is Vector2:
				return v0.lerp(v1, u)
			return lerpf(float(v0), float(v1), u)
	return last["value"]

func _ease(name: String, x: float) -> float:
	var t := clampf(x, 0.0, 1.0)
	match name:
		"linear":
			return t
		"easeInQuad":
			return t * t
		"easeOutQuad":
			return 1.0 - (1.0 - t) * (1.0 - t)
		"easeInOutQuad":
			return 2.0 * t * t if t < 0.5 else 1.0 - pow(-2.0 * t + 2.0, 2.0) / 2.0
		"easeInCubic":
			return t * t * t
		"easeOutCubic":
			return 1.0 - pow(1.0 - t, 3.0)
		"easeInOutCubic":
			return 4.0 * t * t * t if t < 0.5 else 1.0 - pow(-2.0 * t + 2.0, 3.0) / 2.0
		"easeInBack":
			var c1 := 1.70158
			return c1 * t * t * t - c1 * t * t
		"easeOutBack":
			var c1b := 1.70158
			return 1.0 + (c1b + 1.0) * pow(t - 1.0, 3.0) + c1b * pow(t - 1.0, 2.0)
		"easeInOutBack":
			var c2 := 1.70158 * 1.525
			if t < 0.5:
				return (pow(2.0 * t, 2.0) * ((c2 + 1.0) * 2.0 * t - c2)) / 2.0
			return (pow(2.0 * t - 2.0, 2.0) * ((c2 + 1.0) * (t * 2.0 - 2.0) + c2) + 2.0) / 2.0
	return t
