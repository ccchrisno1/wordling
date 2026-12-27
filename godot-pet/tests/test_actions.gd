extends SceneTree
## 无头测试：godot --headless --path godot-pet --script res://tests/test_actions.gd

class DummyView extends Node2D:
	var emitted: Array = []
	func emit_particle(preset: String) -> void:
		emitted.append(preset)

var failures := 0

func check(name: String, cond: bool) -> void:
	if cond:
		print("PASS  ", name)
	else:
		failures += 1
		print("FAIL  ", name)

func _initialize() -> void:
	var player = preload("res://scripts/action_player.gd").new()
	var view := DummyView.new()
	root.add_child(player)
	root.add_child(view)
	player.setup(view)
	player.load_builtins("res://actions/builtin")

	var finished: Array = []
	player.action_finished.connect(func(id: String): finished.append(id))

	check("loads 4 builtin actions", player.builtins.has("greet") and player.builtins.has("celebrate") and player.builtins.has("oops") and player.builtins.has("grabbed"))

	# 非法动作被拒绝
	check("reject unknown target", player.play_action({"v": 1, "durationMs": 300, "tracks": [{"target": "bone/nope", "property": "rotation", "keys": [{"t": 0, "value": 10}]}]}) == false)
	check("reject string rotation", player.play_action({"v": 1, "durationMs": 300, "tracks": [{"target": "bone/tail", "property": "rotation", "keys": [{"t": 0, "value": "abc"}]}]}) == false)
	check("reject zero duration", player.play_action({"v": 1, "durationMs": 0, "tracks": [{"target": "root", "property": "rotation", "keys": [{"t": 0, "value": 0}]}]}) == false)
	check("reject unknown expression", player.play_action({"v": 1, "durationMs": 300, "tracks": [{"target": "face", "property": "expression", "keys": [{"t": 0, "value": "dance"}]}]}) == false)
	check("reject duplicate target/property", player.play_action({"v": 1, "durationMs": 300, "tracks": [{"target": "root", "property": "rotation", "keys": [{"t": 0, "value": 0}]}, {"target": "root", "property": "rotation", "keys": [{"t": 0, "value": 5}]}]}) == false)
	check("reject decreasing key time", player.play_action({"v": 1, "durationMs": 300, "tracks": [{"target": "root", "property": "rotation", "keys": [{"t": 100, "value": 0}, {"t": 50, "value": 5}]}]}) == false)
	check("reject unknown easing", player.play_action({"v": 1, "durationMs": 300, "tracks": [{"target": "root", "property": "rotation", "keys": [{"t": 0, "value": 0}, {"t": 100, "value": 5, "easing": "wobble"}]}]}) == false)

	var act := {
		"v": 1, "id": "unit-test", "name": "test", "durationMs": 400,
		"tracks": [
			{"target": "root", "property": "position", "keys": [
				{"t": 0, "value": [0, 0]},
				{"t": 200, "value": [0, -40], "easing": "linear"},
				{"t": 400, "value": [0, 0], "easing": "linear"},
			]},
			{"target": "face", "property": "expression", "keys": [
				{"t": 0, "value": "happy"},
				{"t": 300, "value": "idle"},
			]},
			{"target": "fx", "property": "emit", "atMs": 100, "preset": "hearts"},
		],
	}
	check("valid action accepted", player.play_action(act, true))
	player.update(0.1)
	check("override position at 100ms", player.overrides.has("root/position") and player.overrides["root/position"].is_equal_approx(Vector2(0, -20)))
	check("emit fired at 100ms", view.emitted.has("hearts") and view.emitted.size() == 1)
	check("expression override at 100ms", player.overrides.get("face/expression", "") == "happy")
	player.update(0.15)
	check("override position at 250ms", player.overrides.get("root/position", Vector2.ZERO).is_equal_approx(Vector2(0, -30)))
	check("expression still happy at 250ms", player.overrides.get("face/expression", "") == "happy")
	player.update(0.1)
	check("expression idle at 350ms", player.overrides.get("face/expression", "") == "idle")
	check("not finished before duration", finished.is_empty())
	player.update(0.1)
	check("finished at duration", finished == ["unit-test"])
	check("overrides cleared after finish", player.overrides.is_empty())
	check("emit not fired twice", view.emitted.size() == 1)

	# 队列：不打断时依次执行
	var a1 := {"v": 1, "id": "a1", "durationMs": 200, "tracks": [{"target": "root", "property": "rotation", "keys": [{"t": 0, "value": 0}, {"t": 200, "value": 10, "easing": "linear"}]}]}
	var a2 := {"v": 1, "id": "a2", "durationMs": 200, "tracks": [{"target": "root", "property": "rotation", "keys": [{"t": 0, "value": 0}, {"t": 200, "value": 20, "easing": "linear"}]}]}
	player.play_action(a1, true)
	player.play_action(a2, false)
	player.update(0.2)
	check("first queued action finished", finished.has("a1"))
	player.update(0.1)
	check("second queued action running with its overrides", is_equal_approx(float(player.overrides.get("root/rotation", 0.0)), 10.0))
	player.update(0.1)
	check("second queued action finished", finished.has("a2"))

	# 打断：新动作替换当前与队列
	var a4 := {"v": 1, "id": "a4", "durationMs": 200, "tracks": [{"target": "root", "property": "rotation", "keys": [{"t": 0, "value": 0}, {"t": 200, "value": 10, "easing": "linear"}]}]}
	var a5 := {"v": 1, "id": "a5", "durationMs": 200, "tracks": [{"target": "root", "property": "rotation", "keys": [{"t": 0, "value": 0}, {"t": 200, "value": 20, "easing": "linear"}]}]}
	var a6 := {"v": 1, "id": "a6", "durationMs": 100, "tracks": [{"target": "bone/tail", "property": "rotation", "keys": [{"t": 0, "value": 5}, {"t": 100, "value": 15, "easing": "linear"}]}]}
	player.play_action(a4, true)
	player.play_action(a5, false)
	player.play_action(a6, true)
	check("interrupt replaces current action", player.is_playing() and str(player.current.get("id", "")) == "a6")
	player.update(0.1)
	check("interrupted queue does not run", finished.has("a6") and not finished.has("a4") and not finished.has("a5"))

	# 内置动作在加载时已验证，play_builtin 不应再验证一次（否则带 position 的动作会被拒绝）
	for builtin_name in ["greet", "celebrate", "oops", "grabbed"]:
		var played: bool = player.play_builtin(builtin_name, true)
		check("builtin plays: " + builtin_name, played and player.is_playing() and str(player.current.get("id", "")) == builtin_name)

	print("RESULT failures=", failures)
	quit(1 if failures > 0 else 0)
