package actions

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// PromptResult 是一次“提示词 → 动作”的结果。
// 结构上与未来 Serverless LLM 返回的 {reply, mood, actions} 保持一致，
// 以后换成云端生成时前端/Godot 侧无需改动。
type PromptResult struct {
	Reply   string    `json:"reply"`
	Mood    string    `json:"mood"`
	Actions []*Action `json:"actions"`
	// IntentNames 便于日志/测试观察命中的意图。
	IntentNames []string `json:"intentNames,omitempty"`
}

func kf(t float64, value any, easing ...string) Keyframe {
	raw, _ := json.Marshal(value)
	e := ""
	if len(easing) > 0 {
		e = easing[0]
	}
	return Keyframe{T: t, Value: raw, Easing: e}
}

func trRotation(target string, keys ...Keyframe) *Track {
	return &Track{Target: target, Property: "rotation", Keys: keys}
}

func trPosition(target string, keys ...Keyframe) *Track {
	return &Track{Target: target, Property: "position", Keys: keys}
}

func trScale(target string, keys ...Keyframe) *Track {
	return &Track{Target: target, Property: "scale", Keys: keys}
}

func trExpr(keys ...Keyframe) *Track {
	return &Track{Target: "face", Property: "expression", Keys: keys}
}

func trFx(atMs float64, preset string) *Track {
	return &Track{Target: "fx", Property: "emit", AtMs: atMs, Preset: preset}
}

func pos(x, y float64) []float64 { return []float64{x, y} }

// ------------------------------------------------------------------ 动作构建

func actGreet(id string) *Action {
	return &Action{V: 1, ID: id, Name: "打招呼", DurationMs: 1000, Tracks: []*Track{
		trRotation("bone/arm_r",
			kf(0, -10), kf(150, -105, "easeOutBack"), kf(300, -80), kf(450, -105),
			kf(600, -80), kf(750, -105), kf(900, -10, "easeInOutCubic")),
		trExpr(kf(0, "happy"), kf(850, "idle")),
		trPosition("root",
			kf(0, pos(0, 0)), kf(110, pos(0, -10), "easeOutQuad"), kf(220, pos(0, 0), "easeInQuad"),
			kf(330, pos(0, -8), "easeOutQuad"), kf(440, pos(0, 0))),
		trRotation("bone/tail", kf(0, 0), kf(250, 14), kf(500, -12), kf(750, 10), kf(1000, 0)),
		trFx(200, "sparkles"),
	}}
}

func actJump(id string) *Action {
	return &Action{V: 1, ID: id, Name: "跳跃", DurationMs: 620, Tracks: []*Track{
		trPosition("root",
			kf(0, pos(0, 0)), kf(130, pos(0, -44), "easeOutQuad"), kf(300, pos(0, 0), "easeInQuad"), kf(380, pos(0, 0))),
		trScale("root",
			kf(0, pos(1, 1)), kf(80, pos(1.07, 0.9), "easeOutQuad"), kf(150, pos(0.96, 1.06)),
			kf(300, pos(1, 1)), kf(430, pos(1.04, 0.95)), kf(620, pos(1, 1))),
		trExpr(kf(0, "happy"), kf(520, "idle")),
		trFx(120, "stars"),
	}}
}

func actSpin(id string) *Action {
	return &Action{V: 1, ID: id, Name: "转圈", DurationMs: 900, Tracks: []*Track{
		trRotation("root", kf(0, 0), kf(900, 360, "easeInOutCubic")),
		trPosition("root",
			kf(0, pos(0, 0)), kf(220, pos(0, -16), "easeOutQuad"), kf(450, pos(0, 0)),
			kf(680, pos(0, -16)), kf(900, pos(0, 0))),
		trRotation("bone/tail", kf(0, 0), kf(450, 20), kf(900, 0)),
		trExpr(kf(0, "happy"), kf(800, "idle")),
		trFx(300, "sparkles"),
	}}
}

func actNod(id string) *Action {
	return &Action{V: 1, ID: id, Name: "点头", DurationMs: 520, Tracks: []*Track{
		trPosition("root",
			kf(0, pos(0, 0)), kf(150, pos(0, 8), "easeOutQuad"), kf(300, pos(0, 0), "easeInOutQuad"),
			kf(400, pos(0, 5), "easeOutQuad"), kf(520, pos(0, 0))),
		trExpr(kf(0, "listen"), kf(480, "idle")),
	}}
}

func actShake(id string) *Action {
	return &Action{V: 1, ID: id, Name: "摇头", DurationMs: 760, Tracks: []*Track{
		trRotation("root",
			kf(0, 0), kf(110, -10, "easeOutQuad"), kf(250, 10), kf(390, -8), kf(530, 8), kf(650, -4), kf(760, 0)),
		trRotation("bone/ear_l", kf(0, 0), kf(150, 14), kf(400, -6), kf(760, 0)),
		trRotation("bone/ear_r", kf(0, 0), kf(150, -14), kf(400, 6), kf(760, 0)),
	}}
}

func actDance(id string) *Action {
	return &Action{V: 1, ID: id, Name: "跳舞", DurationMs: 1900, Tracks: []*Track{
		trRotation("root",
			kf(0, 0), kf(220, 9), kf(440, -9), kf(660, 9), kf(880, -9), kf(1100, 9), kf(1320, -9), kf(1540, 0), kf(1900, 0)),
		trPosition("root",
			kf(0, pos(0, 0)), kf(220, pos(12, -6)), kf(440, pos(-12, -6)), kf(660, pos(12, -6)),
			kf(880, pos(-12, -6)), kf(1100, pos(12, -6)), kf(1320, pos(-12, -6)), kf(1540, pos(0, 0)), kf(1900, pos(0, 0))),
		trRotation("bone/arm_l",
			kf(0, 8), kf(220, 70), kf(440, 8), kf(660, 70), kf(880, 8), kf(1100, 70), kf(1320, 8), kf(1700, 8)),
		trRotation("bone/arm_r",
			kf(0, -8), kf(220, -70), kf(440, -8), kf(660, -70), kf(880, -8), kf(1100, -70), kf(1320, -8), kf(1700, -8)),
		trRotation("bone/tail",
			kf(0, 0), kf(250, 18), kf(500, -16), kf(750, 18), kf(1000, -16), kf(1250, 18), kf(1500, -12), kf(1900, 0)),
		trExpr(kf(0, "happy"), kf(1800, "idle")),
		trFx(400, "notes"),
		trFx(1000, "notes"),
	}}
}

func actHappy(id string) *Action {
	return &Action{V: 1, ID: id, Name: "开心", DurationMs: 1300, Tracks: []*Track{
		trRotation("root", kf(0, 0), kf(260, 8), kf(520, -8), kf(780, 8), kf(1040, 0)),
		trPosition("root",
			kf(0, pos(0, 0)), kf(200, pos(0, -14), "easeOutQuad"), kf(400, pos(0, 0), "easeInQuad"),
			kf(600, pos(0, -14), "easeOutQuad"), kf(800, pos(0, 0)), kf(1300, pos(0, 0))),
		trRotation("bone/arm_l", kf(0, 8), kf(300, 60), kf(600, 8), kf(900, 60), kf(1200, 8)),
		trRotation("bone/arm_r", kf(0, -8), kf(300, -60), kf(600, -8), kf(900, -60), kf(1200, -8)),
		trRotation("bone/tail",
			kf(0, 0), kf(220, 18), kf(440, -16), kf(660, 18), kf(880, -16), kf(1100, 12), kf(1300, 0)),
		trExpr(kf(0, "happy"), kf(1200, "idle")),
		trFx(220, "hearts"),
		trFx(700, "sparkles"),
	}}
}

func actCelebrate(id string) *Action {
	return &Action{V: 1, ID: id, Name: "庆祝", DurationMs: 1600, Tracks: []*Track{
		trPosition("root",
			kf(0, pos(0, 0)), kf(150, pos(0, -40), "easeOutQuad"), kf(320, pos(0, 0), "easeInQuad"),
			kf(470, pos(0, -26), "easeOutQuad"), kf(620, pos(0, 0), "easeInQuad"),
			kf(760, pos(0, -14), "easeOutQuad"), kf(900, pos(0, 0)), kf(1600, pos(0, 0))),
		trRotation("root", kf(0, 0), kf(900, 0), kf(1250, 360, "easeInOutCubic"), kf(1600, 360)),
		trScale("root",
			kf(0, pos(1, 1)), kf(90, pos(1.07, 0.9), "easeOutQuad"), kf(170, pos(0.97, 1.05)),
			kf(260, pos(1, 1)), kf(1600, pos(1, 1))),
		trRotation("bone/arm_r", kf(0, -8), kf(200, -88, "easeOutBack"), kf(520, -25), kf(800, -80), kf(1120, -8)),
		trRotation("bone/arm_l", kf(0, 8), kf(200, 80, "easeOutBack"), kf(520, 25), kf(800, 70), kf(1120, 8)),
		trRotation("bone/tail",
			kf(0, 0), kf(250, 18), kf(500, -16), kf(750, 16), kf(1000, -14), kf(1250, 12), kf(1600, 0)),
		trExpr(kf(0, "happy"), kf(1450, "idle")),
		trFx(180, "hearts"),
		trFx(900, "stars"),
	}}
}

func actSad(id string) *Action {
	return &Action{V: 1, ID: id, Name: "难过", DurationMs: 1700, Tracks: []*Track{
		trExpr(kf(0, "sad"), kf(1550, "idle")),
		trPosition("root", kf(0, pos(0, 0)), kf(250, pos(0, 5), "easeOutQuad"), kf(1450, pos(0, 5)), kf(1700, pos(0, 0))),
		trRotation("root", kf(0, 0), kf(300, 4), kf(1400, 4), kf(1700, 0)),
		trRotation("bone/ear_l", kf(0, 0), kf(220, 34, "easeOutQuad"), kf(1450, 34), kf(1700, 0)),
		trRotation("bone/ear_r", kf(0, 0), kf(220, -34, "easeOutQuad"), kf(1450, -34), kf(1700, 0)),
		trFx(450, "tears"),
		trFx(950, "tears"),
	}}
}

func actAngry(id string) *Action {
	return &Action{V: 1, ID: id, Name: "生气", DurationMs: 1250, Tracks: []*Track{
		trExpr(kf(0, "angry"), kf(1150, "idle")),
		trRotation("root",
			kf(0, 0), kf(140, -5), kf(300, 5), kf(460, -4), kf(620, 4), kf(800, 0), kf(1250, 0)),
		trScale("root",
			kf(0, pos(1, 1)), kf(160, pos(1.05, 1.02), "easeOutBack"), kf(360, pos(1, 1)), kf(1250, pos(1, 1))),
		trRotation("bone/ear_l", kf(0, 0), kf(160, -16), kf(1140, -16), kf(1250, 0)),
		trRotation("bone/ear_r", kf(0, 0), kf(160, 16), kf(1140, 16), kf(1250, 0)),
		trFx(260, "sweat"),
	}}
}

func actShy(id string) *Action {
	return &Action{V: 1, ID: id, Name: "害羞", DurationMs: 1450, Tracks: []*Track{
		trExpr(kf(0, "shy"), kf(1350, "idle")),
		trRotation("root", kf(0, 0), kf(320, 6, "easeOutQuad"), kf(1080, 6), kf(1450, 0)),
		trPosition("root", kf(0, pos(0, 0)), kf(320, pos(-4, 2)), kf(1080, pos(-4, 2)), kf(1450, pos(0, 0))),
		trRotation("bone/arm_l", kf(0, 8), kf(300, 40), kf(1100, 40), kf(1400, 8)),
		trRotation("bone/arm_r", kf(0, -8), kf(300, -40), kf(1100, -40), kf(1400, -8)),
		trFx(450, "hearts"),
	}}
}

func actSurprised(id string) *Action {
	return &Action{V: 1, ID: id, Name: "惊讶", DurationMs: 820, Tracks: []*Track{
		trExpr(kf(0, "surprised"), kf(720, "idle")),
		trPosition("root",
			kf(0, pos(0, 0)), kf(90, pos(0, -20), "easeOutQuad"), kf(300, pos(0, 0), "easeOutQuad"), kf(820, pos(0, 0))),
		trScale("root",
			kf(0, pos(1, 1)), kf(90, pos(0.93, 1.09), "easeOutBack"), kf(280, pos(1, 1)), kf(820, pos(1, 1))),
		trRotation("bone/ear_l", kf(0, 0), kf(100, -18), kf(700, -18), kf(820, 0)),
		trRotation("bone/ear_r", kf(0, 0), kf(100, 18), kf(700, 18), kf(820, 0)),
		trFx(180, "question"),
	}}
}

func actLove(id string) *Action {
	return &Action{V: 1, ID: id, Name: "比心", DurationMs: 1350, Tracks: []*Track{
		trExpr(kf(0, "happy"), kf(1250, "idle")),
		trRotation("bone/arm_l", kf(0, 8), kf(220, -70, "easeOutBack"), kf(820, -70), kf(1150, 8)),
		trRotation("bone/arm_r", kf(0, -8), kf(220, 70, "easeOutBack"), kf(820, 70), kf(1150, -8)),
		trPosition("root",
			kf(0, pos(0, 0)), kf(220, pos(0, -9), "easeOutQuad"), kf(440, pos(0, 0)),
			kf(660, pos(0, -9), "easeOutQuad"), kf(880, pos(0, 0)), kf(1350, pos(0, 0))),
		trFx(160, "hearts"),
		trFx(720, "hearts"),
	}}
}

func actSleepy(id string) *Action {
	return &Action{V: 1, ID: id, Name: "困了", DurationMs: 2200, Tracks: []*Track{
		trExpr(kf(0, "sleepy"), kf(2100, "idle")),
		trPosition("root", kf(0, pos(0, 0)), kf(300, pos(0, 3)), kf(1900, pos(0, 3)), kf(2200, pos(0, 0))),
		trRotation("bone/ear_l", kf(0, 0), kf(300, 12), kf(2000, 12), kf(2200, 0)),
		trRotation("bone/ear_r", kf(0, 0), kf(300, -12), kf(2000, -12), kf(2200, 0)),
		trFx(200, "zzz"),
		trFx(900, "zzz"),
		trFx(1600, "zzz"),
	}}
}

func actSparkle(id string) *Action {
	return &Action{V: 1, ID: id, Name: "闪亮", DurationMs: 1050, Tracks: []*Track{
		trExpr(kf(0, "excited"), kf(950, "idle")),
		trRotation("root", kf(0, 0), kf(260, 8), kf(600, -8), kf(1050, 0)),
		trFx(100, "sparkles"),
		trFx(550, "sparkles"),
	}}
}

func actQuestion(id string) *Action {
	return &Action{V: 1, ID: id, Name: "疑惑", DurationMs: 1100, Tracks: []*Track{
		trExpr(kf(0, "think"), kf(1000, "idle")),
		trRotation("root", kf(0, 0), kf(220, 8, "easeOutQuad"), kf(850, 8), kf(1100, 0)),
		trRotation("bone/ear_l", kf(0, 0), kf(220, 10), kf(950, 10), kf(1100, 0)),
		trFx(180, "question"),
	}}
}

func buildIntentAction(key, id string) *Action {
	switch key {
	case "greet", "wave":
		return actGreet(id)
	case "jump":
		return actJump(id)
	case "spin":
		return actSpin(id)
	case "nod":
		return actNod(id)
	case "shake":
		return actShake(id)
	case "dance":
		return actDance(id)
	case "celebrate":
		return actCelebrate(id)
	case "sad":
		return actSad(id)
	case "angry":
		return actAngry(id)
	case "shy":
		return actShy(id)
	case "surprised":
		return actSurprised(id)
	case "love":
		return actLove(id)
	case "sleepy":
		return actSleepy(id)
	case "sparkle":
		return actSparkle(id)
	case "question":
		return actQuestion(id)
	default:
		return actHappy(id)
	}
}

// ------------------------------------------------------------------ 提示词识别

type intentDef struct {
	key   string
	words []string
}

// 顺序不影响匹配位置：命中位置取该意图所有关键词在提示词中最早出现的位置。
var intentDefs = []intentDef{
	{"celebrate", []string{"庆祝", "太棒", "真棒", "好棒", "真厉害", "干得漂亮", "耶", "celebrate", "yay"}},
	{"happy", []string{"开心", "高兴", "快乐", "笑眯眯", "happy", "smile"}},
	{"greet", []string{"你好", "您好", "早上好", "晚上好", "早安", "晚安", "嗨", "哈喽", "hello", "hi", "打招呼"}},
	{"wave", []string{"挥手", "挥挥", "招招手", "挥一", "wave"}},
	{"jump", []string{"跳", "jump", "蹦"}},
	{"spin", []string{"转圈", "转个圈", "转个身", "转一圈", "旋转", "spin", "turn around", "转"}},
	{"nod", []string{"点头", "点点头", "nod"}},
	{"shake", []string{"摇头", "摇摇头", "shake"}},
	{"dance", []string{"跳舞", "跳个舞", "舞蹈", "摇摆", "舞", "dance"}},
	{"sad", []string{"难过", "伤心", "哭", "委屈", "不开心", "不高兴", "sad", "cry"}},
	{"angry", []string{"生气", "愤怒", "气死", "angry"}},
	{"shy", []string{"害羞", "脸红", "不好意思", "shy"}},
	{"surprised", []string{"惊讶", "吃惊", "震惊", "吓一跳", "surprised", "wow"}},
	{"love", []string{"爱你", "比心", "么么", "喜欢", "爱心", "love"}},
	{"sleepy", []string{"睡觉", "困", "晚安", "好累", "sleepy", "sleep", "tired"}},
	{"sparkle", []string{"闪亮", "星星", "亮晶晶", "发光", "sparkle"}},
}

var intentReplies = map[string]string{
	"celebrate": "耶！太棒啦，给你比个大大的心～",
	"happy":     "嘿嘿，看到你开心，团子也开心！",
	"greet":     "你好呀！我是团子，今天也要加油背单词哦～",
	"wave":      "挥挥小手，你好呀～",
	"jump":      "好嘞，跳一个！",
	"spin":      "看我的无敌转圈圈！",
	"nod":       "嗯嗯，没问题！",
	"shake":     "不要不要～团子摇摇头。",
	"dance":     "音乐响起，团子跳舞给你看！",
	"sad":       "抱抱你，难过的时候就让团子陪着你吧。",
	"angry":     "哼！团子帮你鼓鼓气！",
	"shy":       "哎呀，被你夸得脸都红了…",
	"surprised": "哇！真的吗？",
	"love":      "也超级喜欢你！比心～",
	"sleepy":    "哈啊——困了，晚安…",
	"sparkle":   "亮晶晶的星星送给你！",
	"question":  "唔…这个动作我还没学会，先歪个头给你看～",
}

var intentMoods = map[string]string{
	"celebrate": "happy", "happy": "happy", "greet": "happy", "wave": "happy", "jump": "happy",
	"spin": "happy", "nod": "happy", "dance": "happy", "love": "happy", "sparkle": "happy",
	"shake": "shy", "sad": "sad", "angry": "angry", "shy": "shy", "surprised": "surprised",
	"sleepy": "sleepy", "question": "think",
}

type foundIntent struct {
	key string
	pos int
}

// detectIntents 扫描提示词，返回按出现顺序排列的意图（同一意图只保留一次）。
func detectIntents(prompt string) []foundIntent {
	lower := strings.ToLower(prompt)
	var found []foundIntent
	for _, def := range intentDefs {
		best := -1
		for _, w := range def.words {
			if idx := strings.Index(lower, strings.ToLower(w)); idx >= 0 {
				if best < 0 || idx < best {
					best = idx
				}
			}
		}
		if best >= 0 {
			found = append(found, foundIntent{key: def.key, pos: best})
		}
	}
	sort.SliceStable(found, func(i, j int) bool {
		if found[i].pos != found[j].pos {
			return found[i].pos < found[j].pos
		}
		return false
	})
	// “晚安”既命中 greet 又命中 sleepy：问候场景里“晚安”应当只做睡觉动作。
	for i := range found {
		if found[i].key == "greet" && strings.Contains(lower, "晚安") {
			found[i].key = "sleepy"
		}
	}
	// “不开心/不高兴”不是开心；含“舞”的提示（跳个舞/跳舞）统一按跳舞处理，不再单独跳一下。
	hasDance := false
	for _, fi := range found {
		if fi.key == "dance" {
			hasDance = true
		}
	}
	negativeHappy := strings.Contains(lower, "不开心") || strings.Contains(lower, "不高兴") || strings.Contains(lower, "不快乐")
	filtered := found[:0]
	for _, fi := range found {
		if fi.key == "happy" && negativeHappy {
			continue
		}
		if fi.key == "jump" && hasDance {
			continue
		}
		filtered = append(filtered, fi)
	}
	found = filtered
	// 去重（变换 key 后可能出现两个 sleepy）
	seen := map[string]bool{}
	out := make([]foundIntent, 0, len(found))
	for _, fi := range found {
		if seen[fi.key] {
			continue
		}
		seen[fi.key] = true
		out = append(out, fi)
	}
	return out
}

// FromPrompt 是一个本地的“提示词 → 动作”生成器：不调用云端、不执行任何代码，
// 只按关键词把自然语言映射成若干个合法的 DSL 动作（可组合、按出现顺序播放）。
// 它同时是对接未来 Serverless LLM 时的本地兜底实现（同样的返回结构）。
func FromPrompt(prompt string) PromptResult {
	text := strings.TrimSpace(prompt)
	intents := detectIntents(text)
	if len(intents) == 0 {
		return PromptResult{
			Reply:       intentReplies["question"],
			Mood:        "think",
			Actions:     []*Action{actQuestion("prompt-question-0")},
			IntentNames: []string{"question"},
		}
	}
	if len(intents) > 4 {
		intents = intents[:4]
	}
	result := PromptResult{Mood: intentMoods[intents[0].key]}
	names := make([]string, 0, len(intents))
	for i, fi := range intents {
		act := buildIntentAction(fi.key, fmt.Sprintf("prompt-%s-%d", fi.key, i))
		if err := Validate(act); err != nil {
			continue
		}
		result.Actions = append(result.Actions, act)
		names = append(names, fi.key)
		if i == 0 {
			result.Reply = intentReplies[fi.key]
		}
	}
	if len(result.Actions) == 0 {
		result.Reply = intentReplies["question"]
		result.Mood = "think"
		result.Actions = []*Action{actQuestion("prompt-question-0")}
		names = []string{"question"}
	}
	result.IntentNames = names
	return result
}
