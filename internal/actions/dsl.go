// Package actions 定义桌宠动作 DSL v1：校验、生成（本地 Prompt → 动作）与序列化。
// 动作是声明式的数据（轨道 + 关键帧 + 缓动 + 粒子触发），不是可执行代码；
// Godot 端的 ActionPlayer 负责按这份数据播放。规则与 godot-pet/scripts/action_player.gd 保持一致。
package actions

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
)

const (
	MaxDurationMs = 12000.0
	MaxTracks     = 24
	MaxKeys       = 32
)

// Keyframe 是一条轨道上的一个关键帧；Value 按属性类型序列化（[x,y] / 数字 / 字符串）。
type Keyframe struct {
	T      float64         `json:"t"`
	Value  json.RawMessage `json:"value"`
	Easing string          `json:"easing,omitempty"`
}

// Track 描述一个目标属性的关键帧序列；粒子触发轨道（property=emit）不需要 keys。
type Track struct {
	Target   string     `json:"target"`
	Property string     `json:"property"`
	Keys     []Keyframe `json:"keys,omitempty"`
	AtMs     float64    `json:"atMs,omitempty"`
	Preset   string     `json:"preset,omitempty"`
}

// Action 是一个完整的动作（DSL v1）。
type Action struct {
	V          int      `json:"v"`
	ID         string   `json:"id,omitempty"`
	Name       string   `json:"name,omitempty"`
	DurationMs float64  `json:"durationMs"`
	Tracks     []*Track `json:"tracks"`
}

var allowedTargets = map[string]map[string]bool{
	"root":       {"position": true, "rotation": true, "scale": true},
	"bone/arm_l": {"rotation": true},
	"bone/arm_r": {"rotation": true},
	"bone/tail":  {"rotation": true},
	"bone/ear_l": {"rotation": true},
	"bone/ear_r": {"rotation": true},
	"face":       {"expression": true},
	"face/eyes":  {"position": true},
	"fx":         {"emit": true},
}

// AllowedExpressions 与 Godot 绘制端支持的表情集合一致。
var AllowedExpressions = []string{"idle", "happy", "sad", "angry", "surprised", "sleepy", "think", "listen", "excited", "shy"}

// AllowedPresets 是粒子/提示特效预设。
var AllowedPresets = []string{"hearts", "stars", "notes", "sweat", "zzz", "sparkles", "tears", "question"}

// AllowedEasings 与 GDScript 的 _ease 实现一致。
var AllowedEasings = []string{"linear", "easeInQuad", "easeOutQuad", "easeInOutQuad", "easeInCubic", "easeOutCubic", "easeInOutCubic", "easeOutBack", "easeInBack", "easeInOutBack"}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

// Parse 解码并严格校验一个动作；返回规范化后的动作（数值已钳制）。
func Parse(raw []byte) (*Action, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var act Action
	if err := dec.Decode(&act); err != nil {
		return nil, fmt.Errorf("动作 JSON 解析失败: %w", err)
	}
	if err := Validate(&act); err != nil {
		return nil, err
	}
	return &act, nil
}

// Validate 校验并规范化动作（原地修改 Action 中的值）。
func Validate(act *Action) error {
	if act == nil {
		return errors.New("空动作")
	}
	if act.V != 1 {
		return fmt.Errorf("不支持的动作版本: %d", act.V)
	}
	if math.IsNaN(act.DurationMs) || act.DurationMs <= 0 || act.DurationMs > MaxDurationMs {
		return fmt.Errorf("动作时长必须在 1..%d 毫秒之间，实际 %.0f", int(MaxDurationMs), act.DurationMs)
	}
	if len(act.Tracks) == 0 || len(act.Tracks) > MaxTracks {
		return fmt.Errorf("轨道数量必须在 1..%d 之间，实际 %d", MaxTracks, len(act.Tracks))
	}
	seen := map[string]bool{}
	emitCount := 0
	for ti, tr := range act.Tracks {
		if tr == nil {
			return fmt.Errorf("第 %d 条轨道为空", ti+1)
		}
		props, ok := allowedTargets[tr.Target]
		if !ok {
			return fmt.Errorf("未知动作目标 %q", tr.Target)
		}
		if !props[tr.Property] {
			return fmt.Errorf("目标 %q 不支持属性 %q", tr.Target, tr.Property)
		}
		key := tr.Target + "/" + tr.Property
		if tr.Property == "emit" {
			if !contains(AllowedPresets, tr.Preset) {
				return fmt.Errorf("未知粒子预设 %q", tr.Preset)
			}
			if tr.AtMs < 0 || tr.AtMs > act.DurationMs {
				return fmt.Errorf("粒子触发时间超出动作时长: %.0f", tr.AtMs)
			}
			if len(tr.Keys) > 0 {
				return fmt.Errorf("粒子轨道不应包含关键帧")
			}
			emitCount++
			if emitCount > 8 {
				return fmt.Errorf("粒子触发轨道过多")
			}
			continue
		}
		if seen[key] {
			return fmt.Errorf("重复的轨道 %s", key)
		}
		seen[key] = true
		if len(tr.Keys) == 0 || len(tr.Keys) > MaxKeys {
			return fmt.Errorf("轨道 %s 的关键帧数量必须在 1..%d 之间", key, MaxKeys)
		}
		lastT := -1.0
		for ki := range tr.Keys {
			k := &tr.Keys[ki]
			if math.IsNaN(k.T) || k.T < 0 || k.T > act.DurationMs {
				return fmt.Errorf("轨道 %s 的关键帧时间超出范围: %.0f", key, k.T)
			}
			if k.T < lastT {
				return fmt.Errorf("轨道 %s 的关键帧时间必须递增", key)
			}
			lastT = k.T
			if k.Easing == "" {
				k.Easing = "easeInOutCubic"
			}
			if !contains(AllowedEasings, k.Easing) {
				return fmt.Errorf("轨道 %s 使用了未知缓动 %q", key, k.Easing)
			}
			normalized, err := normalizeValue(tr.Property, k.Value)
			if err != nil {
				return fmt.Errorf("轨道 %s 第 %d 个关键帧: %w", key, ki+1, err)
			}
			k.Value = normalized
		}
	}
	return nil
}

func normalizeValue(prop string, raw json.RawMessage) (json.RawMessage, error) {
	if len(raw) == 0 {
		return nil, errors.New("缺少 value")
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, fmt.Errorf("value 不是合法 JSON: %w", err)
	}
	switch prop {
	case "position":
		arr, ok := v.([]any)
		if !ok || len(arr) != 2 {
			return nil, errors.New("position 需要 [x, y] 两个数字")
		}
		x, err1 := toFloat(arr[0])
		y, err2 := toFloat(arr[1])
		if err1 != nil || err2 != nil {
			return nil, errors.New("position 的坐标必须是数字")
		}
		return json.Marshal([]float64{clamp(x, -400, 400), clamp(y, -400, 400)})
	case "rotation":
		n, err := toFloat(v)
		if err != nil {
			return nil, errors.New("rotation 必须是数字（角度）")
		}
		return json.Marshal(clamp(n, -1440, 1440))
	case "scale":
		if n, err := toFloat(v); err == nil {
			s := clamp(n, 0.1, 4)
			return json.Marshal([]float64{s, s})
		}
		arr, ok := v.([]any)
		if !ok || len(arr) != 2 {
			return nil, errors.New("scale 需要数字或 [x, y]")
		}
		x, err1 := toFloat(arr[0])
		y, err2 := toFloat(arr[1])
		if err1 != nil || err2 != nil {
			return nil, errors.New("scale 的坐标必须是数字")
		}
		return json.Marshal([]float64{clamp(x, 0.1, 4), clamp(y, 0.1, 4)})
	case "expression":
		s, ok := v.(string)
		if !ok || !contains(AllowedExpressions, s) {
			return nil, fmt.Errorf("不支持的 expression %v", v)
		}
		return json.Marshal(strings.TrimSpace(s))
	}
	return nil, fmt.Errorf("不支持的属性 %q", prop)
}

func toFloat(v any) (float64, error) {
	switch n := v.(type) {
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, errors.New("不是有效数字")
		}
		return n, nil
	default:
		return 0, fmt.Errorf("不是数字: %T", v)
	}
}

func clamp(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
