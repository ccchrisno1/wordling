extends Node2D
## PetView：用代码绘制“团子”桌宠（原创简笔 2D 形象）。
## 只负责把 pose 字典画出来 + 粒子特效；不处理网络与动作时间线。
## 坐标系：视口 280×300，角色中心约在 (140, 186)。

const VIEW_W := 280.0
const VIEW_H := 300.0
const CENTER := Vector2(140.0, 186.0)

const COL_BODY := Color("fff6e6")
const COL_BELLY := Color("fbe9cd")
const COL_OUTLINE := Color("6b4f3a")
const COL_INNER_EAR := Color("f7a8b8")
const COL_EYE := Color("3a2a20")
const COL_BLUSH := Color("ffb3b8")
const COL_MOUTH := Color("6b4f3a")
const COL_TONGUE := Color("ff8fa3")
const COL_SPROUT := Color("7ccf8a")
const COL_WHITE := Color(1, 1, 1, 0.95)

var time := 0.0
var pose: Dictionary = {}
var particles: Array = []
var _root_xf := Transform2D.IDENTITY
var _rng := RandomNumberGenerator.new()

func _ready() -> void:
	_rng.randomize()

func _process(delta: float) -> void:
	time += delta

func render_visual(new_pose: Dictionary, delta: float) -> void:
	pose = new_pose
	_update_particles(delta)
	queue_redraw()

# ---------------------------------------------------------------- 粒子

func emit_particle(preset: String) -> void:
	match preset:
		"hearts":
			for i in range(6):
				_spawn("heart", Vector2(140 + _rng.randf_range(-34, 34), 140 + _rng.randf_range(-16, 12)), Vector2(_rng.randf_range(-18, 18), _rng.randf_range(-60, -34)), _rng.randf_range(1.0, 1.5), _rng.randf_range(8, 12))
		"stars":
			for i in range(7):
				_spawn("star", Vector2(140 + _rng.randf_range(-46, 46), 140 + _rng.randf_range(-30, 20)), Vector2(_rng.randf_range(-20, 20), _rng.randf_range(-56, -26)), _rng.randf_range(0.8, 1.3), _rng.randf_range(7, 11))
		"sparkles":
			for i in range(8):
				_spawn("star", Vector2(140 + _rng.randf_range(-58, 58), 150 + _rng.randf_range(-40, 30)), Vector2(_rng.randf_range(-8, 8), _rng.randf_range(-24, -8)), _rng.randf_range(0.7, 1.2), _rng.randf_range(5, 9))
		"notes":
			for i in range(3):
				_spawn("note", Vector2(150 + _rng.randf_range(-20, 30), 140 + _rng.randf_range(-10, 10)), Vector2(_rng.randf_range(8, 26), -40), 1.4, 11)
		"sweat":
			_spawn("sweat", Vector2(178, 128), Vector2(6, 16), 0.9, 8)
		"tears":
			for i in range(2):
				_spawn("tears", Vector2(122 + i * 36, 148), Vector2(0, 26), 1.1, 6)
		"zzz":
			_spawn("zzz", Vector2(176, 130), Vector2(10, -16), 2.0, 12)
		"question":
			_spawn("question", Vector2(186, 118), Vector2(4, -10), 1.3, 14)
		_:
			for i in range(4):
				_spawn("star", Vector2(140 + _rng.randf_range(-30, 30), 140), Vector2(_rng.randf_range(-14, 14), -36), 1.0, 8)

func _spawn(kind: String, pos: Vector2, vel: Vector2, life: float, size: float) -> void:
	particles.append({"kind": kind, "pos": pos, "vel": vel, "life": life, "max_life": life, "size": size, "rot": _rng.randf_range(-0.3, 0.3)})

func _update_particles(delta: float) -> void:
	var kept: Array = []
	for p in particles:
		p["life"] = float(p["life"]) - delta
		if p["life"] <= 0.0:
			continue
		p["pos"] = Vector2(p["pos"]) + Vector2(p["vel"]) * delta
		kept.append(p)
	particles = kept

func _draw_particles() -> void:
	for p in particles:
		var alpha: float = clampf(float(p["life"]) / float(p["max_life"]) * 1.6, 0.0, 1.0)
		var pos: Vector2 = p["pos"]
		var s: float = p["size"]
		match p["kind"]:
			"heart":
				_draw_heart(pos, s, Color(1.0, 0.42, 0.52, alpha))
			"star":
				_draw_star(pos, s, float(p["rot"]) + time * 1.2, Color(1.0, 0.82, 0.25, alpha))
			"note":
				_draw_note(pos, s, Color(0.35, 0.45, 0.85, alpha))
			"sweat":
				_draw_sweat(pos, s, Color(0.55, 0.8, 1.0, alpha))
			"tears":
				_draw_sweat(pos, s, Color(0.55, 0.8, 1.0, alpha * 0.9))
			"zzz":
				_draw_zzz(pos, s, Color(0.45, 0.55, 0.75, alpha))
			"question":
				_draw_question(pos, s, Color(0.95, 0.55, 0.25, alpha))
			_:
				_draw_star(pos, s, 0.0, Color(1, 1, 1, alpha))

func _draw_heart(pos: Vector2, s: float, color: Color) -> void:
	draw_circle(pos + Vector2(-s * 0.32, -s * 0.18), s * 0.36, color, true, -1.0, true)
	draw_circle(pos + Vector2(s * 0.32, -s * 0.18), s * 0.36, color, true, -1.0, true)
	draw_colored_polygon(PackedVector2Array([pos + Vector2(-s * 0.62, 0.0), pos + Vector2(s * 0.62, 0.0), pos + Vector2(0, s * 0.8)]), color)

func _draw_star(pos: Vector2, s: float, rot: float, color: Color) -> void:
	var pts := PackedVector2Array()
	for i in range(8):
		var ang := rot + float(i) * PI / 4.0
		var r := s if i % 2 == 0 else s * 0.38
		pts.append(pos + Vector2(cos(ang), sin(ang)) * r)
	draw_colored_polygon(pts, color)

func _draw_note(pos: Vector2, s: float, color: Color) -> void:
	draw_circle(pos + Vector2(-s * 0.25, s * 0.55), s * 0.42, color, true, -1.0, true)
	draw_line(pos + Vector2(s * 0.12, s * 0.55), pos + Vector2(s * 0.12, -s * 0.7), color, 2.5, true)
	draw_line(pos + Vector2(s * 0.12, -s * 0.7), pos + Vector2(s * 0.7, -s * 0.4), color, 2.5, true)

func _draw_sweat(pos: Vector2, s: float, color: Color) -> void:
	draw_circle(pos + Vector2(0, s * 0.2), s * 0.55, color, true, -1.0, true)
	draw_colored_polygon(PackedVector2Array([pos + Vector2(-s * 0.5, 0.05 * s), pos + Vector2(s * 0.5, 0.05 * s), pos + Vector2(0, -s * 0.9)]), color)

func _draw_zzz(pos: Vector2, s: float, color: Color) -> void:
	var w := s
	var h := s
	draw_polyline(PackedVector2Array([pos + Vector2(-w * 0.5, -h * 0.5), pos + Vector2(w * 0.5, -h * 0.5), pos + Vector2(-w * 0.5, h * 0.5), pos + Vector2(w * 0.5, h * 0.5)]), color, 2.6, true)

func _draw_question(pos: Vector2, s: float, color: Color) -> void:
	draw_arc(pos + Vector2(0, -s * 0.25), s * 0.45, PI, TAU + PI * 0.35, 16, color, 3.0, true)
	draw_line(pos + Vector2(s * 0.32, s * 0.1), pos + Vector2(0, s * 0.45), color, 3.0, true)
	draw_circle(pos + Vector2(0, s * 0.78), 2.2, color, true, -1.0, true)

# ---------------------------------------------------------------- 主绘制

func _draw() -> void:
	if pose.is_empty():
		return
	var root_pos: Vector2 = pose.get("root_position", Vector2.ZERO)
	var root_rot: float = pose.get("root_rotation", 0.0)
	var root_scale: Vector2 = pose.get("root_scale", Vector2.ONE)
	var breathe := 1.0 + sin(time * 2.1) * 0.012
	var bob := Vector2(0, sin(time * 2.1) * 1.2)

	# 地面阴影（不随跳跃整体上移，只随高度缩小；半径控制在窗口内，避免被底边裁掉）
	var shadow_scale := clampf(1.0 + root_pos.y / 240.0, 0.55, 1.05)
	draw_set_transform_matrix(Transform2D(0.0, Vector2(shadow_scale, 1.0), 0.0, CENTER + Vector2(0, 62)))
	draw_circle(Vector2.ZERO, 40.0, Color(0, 0, 0, 0.16), true, -1.0, true)

	# 角色根变换（呼吸缩放 + 动作覆盖）
	var xf := Transform2D(root_rot, Vector2(root_scale.x * breathe, root_scale.y * (2.0 - breathe)), 0.0, CENTER + root_pos + bob)
	_draw_character(xf)

	# 粒子（视口坐标）
	draw_set_transform_matrix(Transform2D.IDENTITY)
	_draw_particles()

func _draw_character(xf: Transform2D) -> void:
	_root_xf = xf
	var tail_rot: float = pose.get("tail_rotation", 0.0)
	var ear_l: float = pose.get("ear_l_rotation", 0.0)
	var ear_r: float = pose.get("ear_r_rotation", 0.0)
	var arm_l: float = pose.get("arm_l_rotation", 0.0)
	var arm_r: float = pose.get("arm_r_rotation", 0.0)
	var expr: String = str(pose.get("expression", "idle"))
	var look: Vector2 = pose.get("eye_look", Vector2.ZERO)
	var eye_open: float = pose.get("eye_open", 1.0)
	var mouth_open: float = pose.get("mouth_open", 0.0)

	# 尾巴（在身体后面）
	var tail_xf := xf * Transform2D(tail_rot, Vector2.ONE, 0.0, Vector2(38, 42))
	draw_set_transform_matrix(tail_xf)
	var tail_pts := _quad(Vector2(0, 4), Vector2(46, 20), Vector2(44, -38), 14)
	draw_polyline(tail_pts, COL_OUTLINE, 17.0, true)
	draw_circle(Vector2(44, -38), 8.5, COL_OUTLINE, true, -1.0, true)
	draw_polyline(tail_pts, COL_BODY, 11.0, true)
	draw_circle(Vector2(44, -38), 5.5, COL_BODY, true, -1.0, true)

	# 脚
	draw_set_transform_matrix(xf * Transform2D(0.0, Vector2(1.0, 0.52), 0.0, Vector2(-26, 66)))
	draw_circle(Vector2.ZERO, 19.0, COL_OUTLINE, true, -1.0, true)
	draw_set_transform_matrix(xf * Transform2D(0.0, Vector2(1.0, 0.52), 0.0, Vector2(-26, 66)))
	draw_circle(Vector2.ZERO, 16.0, COL_BODY, true, -1.0, true)
	draw_set_transform_matrix(xf * Transform2D(0.0, Vector2(1.0, 0.52), 0.0, Vector2(26, 66)))
	draw_circle(Vector2.ZERO, 19.0, COL_OUTLINE, true, -1.0, true)
	draw_set_transform_matrix(xf * Transform2D(0.0, Vector2(1.0, 0.52), 0.0, Vector2(26, 66)))
	draw_circle(Vector2.ZERO, 16.0, COL_BODY, true, -1.0, true)

	# 耳朵（在身体后面/上方）
	_draw_ear(xf, -1.0, ear_l)
	_draw_ear(xf, 1.0, ear_r)

	# 身体
	draw_set_transform_matrix(xf * Transform2D(0.0, Vector2(1.0, 1.05), 0.0, Vector2(0, 2)))
	draw_circle(Vector2.ZERO, 61.0, COL_OUTLINE, true, -1.0, true)
	draw_set_transform_matrix(xf * Transform2D(0.0, Vector2(1.0, 1.05), 0.0, Vector2(0, 2)))
	draw_circle(Vector2.ZERO, 57.5, COL_BODY, true, -1.0, true)
	# 肚皮浅色
	draw_set_transform_matrix(xf * Transform2D(0.0, Vector2(1.0, 0.82), 0.0, Vector2(0, 28)))
	draw_circle(Vector2.ZERO, 34.0, COL_BELLY, true, -1.0, true)

	# 手臂
	_draw_arm(xf, -1.0, arm_l)
	_draw_arm(xf, 1.0, arm_r)

	# 头顶小芽
	_draw_sprout(xf)

	# 脸
	draw_set_transform_matrix(xf)
	_draw_face(expr, look, eye_open, mouth_open)

	draw_set_transform_matrix(Transform2D.IDENTITY)

func _draw_ear(xf: Transform2D, side: float, rot: float) -> void:
	# side: -1 左耳，1 右耳；围绕耳根旋转
	var pivot := Vector2(33.0 * side, -44.0)
	draw_set_transform_matrix(xf * Transform2D(rot, Vector2.ONE, 0.0, pivot))
	var outer := PackedVector2Array([Vector2(-17.0 * side, 8.0), Vector2(0.0, -41.0), Vector2(23.0 * side, 1.0)])
	draw_colored_polygon(outer, COL_OUTLINE)
	var mid := PackedVector2Array([Vector2(-12.0 * side, 5.0), Vector2(0.0, -32.0), Vector2(17.0 * side, 1.0)])
	draw_colored_polygon(mid, COL_BODY)
	var inner := PackedVector2Array([Vector2(-5.0 * side, -2.0), Vector2(0.0, -22.0), Vector2(9.0 * side, -1.0)])
	draw_colored_polygon(inner, COL_INNER_EAR)

func _draw_arm(xf: Transform2D, side: float, rot: float) -> void:
	var pivot := Vector2(47.0 * side, 4.0)
	draw_set_transform_matrix(xf * Transform2D(rot, Vector2.ONE, 0.0, pivot) * Transform2D(0.0, Vector2(1.0, 1.85), 0.0, Vector2(9.0 * side, 16.0)))
	draw_circle(Vector2.ZERO, 13.5, COL_OUTLINE, true, -1.0, true)
	draw_set_transform_matrix(xf * Transform2D(rot, Vector2.ONE, 0.0, pivot) * Transform2D(0.0, Vector2(1.0, 1.85), 0.0, Vector2(9.0 * side, 16.0)))
	draw_circle(Vector2.ZERO, 11.0, COL_BODY, true, -1.0, true)

func _draw_sprout(xf: Transform2D) -> void:
	draw_set_transform_matrix(xf)
	draw_line(Vector2(0, -60), Vector2(2, -74), COL_OUTLINE, 3.0, true)
	draw_set_transform_matrix(xf * Transform2D(0.0, Vector2(1.0, 0.55), 0.0, Vector2(-5, -76)))
	draw_circle(Vector2.ZERO, 8.5, COL_SPROUT, true, -1.0, true)
	draw_set_transform_matrix(xf * Transform2D(0.0, Vector2(1.0, 0.55), 0.0, Vector2(9, -78)))
	draw_circle(Vector2.ZERO, 8.5, COL_SPROUT, true, -1.0, true)

func _draw_face(expr: String, look: Vector2, eye_open: float, mouth_open: float) -> void:
	var left_eye := Vector2(-23, -6)
	var right_eye := Vector2(23, -6)

	if expr in ["happy", "excited"]:
		# 弯弯笑眼
		draw_arc(left_eye + Vector2(0, 3), 8.5, PI, TAU, 18, COL_EYE, 4.2, true)
		draw_arc(right_eye + Vector2(0, 3), 8.5, PI, TAU, 18, COL_EYE, 4.2, true)
	elif expr == "sleepy":
		draw_arc(left_eye + Vector2(0, -1), 8.0, 0.0, PI, 18, COL_EYE, 3.8, true)
		draw_arc(right_eye + Vector2(0, -1), 8.0, 0.0, PI, 18, COL_EYE, 3.8, true)
	else:
		var big := 1.0
		if expr == "surprised":
			big = 1.22
		var openness: float = maxf(eye_open, 0.08)
		for eye in [left_eye, right_eye]:
			var epos: Vector2 = eye + look
			draw_set_transform_matrix(_root_xf * Transform2D(0.0, Vector2(1.0, 1.26 * openness), 0.0, epos))
			draw_circle(Vector2.ZERO, 8.6 * big, COL_EYE, true, -1.0, true)
		# 高光：回到角色根坐标后绘制
		draw_set_transform_matrix(_root_xf)
		if expr != "angry":
			draw_circle(left_eye + look + Vector2(-2.6, -3.4), 2.5, COL_WHITE, true, -1.0, true)
			draw_circle(right_eye + look + Vector2(-2.6, -3.4), 2.5, COL_WHITE, true, -1.0, true)
		else:
			draw_circle(left_eye + look + Vector2(-2.2, -2.8), 1.8, COL_WHITE, true, -1.0, true)
			draw_circle(right_eye + look + Vector2(-2.2, -2.8), 1.8, COL_WHITE, true, -1.0, true)

	# 眉毛（情绪）
	draw_set_transform_matrix(_root_xf)
	match expr:
		"angry":
			draw_line(left_eye + Vector2(-12, -20), left_eye + Vector2(8, -13), COL_EYE, 3.2, true)
			draw_line(right_eye + Vector2(12, -20), right_eye + Vector2(-8, -13), COL_EYE, 3.2, true)
		"sad":
			draw_line(left_eye + Vector2(-11, -19), left_eye + Vector2(7, -23), COL_EYE, 2.8, true)
			draw_line(right_eye + Vector2(11, -19), right_eye + Vector2(-7, -23), COL_EYE, 2.8, true)
		"think":
			draw_line(left_eye + Vector2(-10, -21), left_eye + Vector2(7, -18), COL_EYE, 2.8, true)
		"surprised":
			draw_arc(left_eye + Vector2(0, -16), 9.0, PI + 0.25, TAU - 0.25, 12, COL_EYE, 2.4, true)
			draw_arc(right_eye + Vector2(0, -16), 9.0, PI + 0.25, TAU - 0.25, 12, COL_EYE, 2.4, true)

	# 腮红
	var blush_alpha := 0.0
	match expr:
		"happy", "excited":
			blush_alpha = 0.5
		"shy":
			blush_alpha = 0.85
		"love":
			blush_alpha = 0.7
		"surprised":
			blush_alpha = 0.25
	if blush_alpha > 0.0:
		var bc := Color(COL_BLUSH.r, COL_BLUSH.g, COL_BLUSH.b, blush_alpha)
		draw_set_transform_matrix(_root_xf * Transform2D(0.0, Vector2(1.0, 0.62), 0.0, Vector2(-36, 13)))
		draw_circle(Vector2.ZERO, 10.0, bc, true, -1.0, true)
		draw_set_transform_matrix(_root_xf * Transform2D(0.0, Vector2(1.0, 0.62), 0.0, Vector2(36, 13)))
		draw_circle(Vector2.ZERO, 10.0, bc, true, -1.0, true)
		draw_set_transform_matrix(_root_xf)

	# 嘴巴
	draw_set_transform_matrix(_root_xf)
	match expr:
		"happy":
			draw_arc(Vector2(0, 11), 10.0, 0.12 * PI, 0.88 * PI, 18, COL_MOUTH, 3.2, true)
		"excited":
			_draw_open_mouth(Vector2(0, 15), 9.5, 7.0, COL_MOUTH)
		"surprised":
			_draw_ellipse(Vector2(0, 17), 5.5, 6.5, COL_MOUTH)
		"sad":
			draw_arc(Vector2(0, 24), 8.5, PI + 0.16 * PI, TAU - 0.16 * PI, 16, COL_MOUTH, 3.0, true)
		"angry":
			draw_arc(Vector2(0, 23), 7.0, PI + 0.2 * PI, TAU - 0.2 * PI, 14, COL_MOUTH, 3.0, true)
		"think":
			_draw_ellipse(Vector2(3, 16), 3.2, 3.2, COL_MOUTH)
		"shy":
			_draw_cat_mouth()
		"sleepy":
			draw_line(Vector2(-3, 16), Vector2(3, 16), COL_MOUTH, 2.6, true)
		"listen":
			_draw_cat_mouth()
		_:
			if mouth_open > 0.05:
				_draw_open_mouth(Vector2(0, 15), 8.5, 4.0 + 6.5 * mouth_open, COL_MOUTH)
			else:
				_draw_cat_mouth()

func _draw_open_mouth(center: Vector2, rx: float, ry: float, color: Color) -> void:
	_draw_ellipse(center, rx, ry, color)
	_draw_ellipse(center + Vector2(0, ry * 0.35), rx * 0.55, ry * 0.4, COL_TONGUE)

func _draw_ellipse(center: Vector2, rx: float, ry: float, color: Color) -> void:
	draw_set_transform_matrix(_root_xf * Transform2D(0.0, Vector2(1.0, ry / maxf(rx, 0.01)), 0.0, center))
	draw_circle(Vector2.ZERO, rx, color, true, -1.0, true)
	draw_set_transform_matrix(_root_xf)

func _draw_cat_mouth() -> void:
	draw_arc(Vector2(-4.5, 13), 4.8, 0.0, PI, 10, COL_MOUTH, 2.6, true)
	draw_arc(Vector2(4.5, 13), 4.8, 0.0, PI, 10, COL_MOUTH, 2.6, true)

func _quad(a: Vector2, b: Vector2, c: Vector2, n: int) -> PackedVector2Array:
	var out := PackedVector2Array()
	for i in range(n + 1):
		var t := float(i) / float(n)
		out.append(a.lerp(b, t).lerp(b.lerp(c, t), t))
	return out
