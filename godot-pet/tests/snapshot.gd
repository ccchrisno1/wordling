extends SceneTree
## 开发辅助：把几种基础姿势渲染成 PNG，便于检查绘制效果。
## godot --path godot-pet --script res://tests/snapshot.gd

var PetViewScript = preload("res://scripts/pet_view.gd")
var pet_view
var shots: Array = []
var shot_index := -1
var wait_frames := 0
var out_dir := ""

func _initialize() -> void:
	out_dir = OS.get_environment("WORDLING_SNAP_DIR")
	if out_dir == "":
		out_dir = OS.get_environment("TEMP") + "/petlab/snaps"
	DirAccess.make_dir_recursive_absolute(out_dir)
	pet_view = PetViewScript.new()
	root.add_child(pet_view)
	shots = [
		{"name": "00_idle", "pose": _pose("idle")},
		{"name": "01_happy", "pose": _pose("happy")},
		{"name": "02_sad", "pose": _pose("sad")},
		{"name": "03_angry", "pose": _pose("angry")},
		{"name": "04_surprised", "pose": _pose("surprised")},
		{"name": "05_sleepy", "pose": _pose("sleepy")},
		{"name": "06_think", "pose": _pose("think")},
		{"name": "07_shy", "pose": _pose("shy")},
		{"name": "08_wave", "pose": _wave_pose()},
		{"name": "09_spin", "pose": _spin_pose()},
	]
	_next_shot()

func _pose(expr: String) -> Dictionary:
	return {
		"root_position": Vector2.ZERO, "root_rotation": 0.0, "root_scale": Vector2.ONE,
		"tail_rotation": 0.15, "ear_l_rotation": 0.0, "ear_r_rotation": 0.0,
		"arm_l_rotation": deg_to_rad(-30.0), "arm_r_rotation": deg_to_rad(30.0),
		"eye_look": Vector2(1.0, 0.5), "eye_open": 1.0, "expression": expr, "mouth_open": 0.0,
	}

func _wave_pose() -> Dictionary:
	var p := _pose("happy")
	p["arm_r_rotation"] = deg_to_rad(-113.0)
	p["root_position"] = Vector2(0, -6)
	return p

func _spin_pose() -> Dictionary:
	var p := _pose("happy")
	p["root_rotation"] = deg_to_rad(35.0)
	p["root_position"] = Vector2(0, -12)
	return p

func _next_shot() -> void:
	shot_index += 1
	if shot_index >= shots.size():
		print("snapshots done: ", out_dir)
		quit(0)
		return
	wait_frames = 4

func _process(delta: float) -> bool:
	if shot_index < 0 or shot_index >= shots.size():
		return false
	pet_view.render_visual(shots[shot_index]["pose"], delta)
	wait_frames -= 1
	if wait_frames <= 0:
		var img := root.get_texture().get_image()
		var path: String = out_dir + "/" + shots[shot_index]["name"] + ".png"
		var err := img.save_png(path)
		print("saved ", path, " err=", err, " size=", img.get_size())
		_next_shot()
	return false
