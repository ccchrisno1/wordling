package actions

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestFromPromptRecognizesAndValidates(t *testing.T) {
	cases := []struct {
		prompt string
		want   []string
	}{
		{"转个圈", []string{"spin"}},
		{"跳一下", []string{"jump"}},
		{"挥挥手", []string{"wave"}},
		{"你好呀", []string{"greet"}},
		{"开心地转个圈再挥挥手", []string{"happy", "spin", "wave"}},
		{"跳起来然后转个圈", []string{"jump", "spin"}},
		{"开心", []string{"happy"}},
		{"我今天好难过", []string{"sad"}},
		{"生气", []string{"angry"}},
		{"害羞", []string{"shy"}},
		{"好惊讶", []string{"surprised"}},
		{"比心", []string{"love"}},
		{"困了想睡觉", []string{"sleepy"}},
		{"跳个舞吧", []string{"dance"}},
		{"亮晶晶", []string{"sparkle"}},
		{"晚安", []string{"sleepy"}},
		{"不开心", []string{"sad"}},
		{"放个烟花", []string{"question"}},
		{"", []string{"question"}},
	}
	for _, c := range cases {
		res := FromPrompt(c.prompt)
		if strings.Join(res.IntentNames, ",") != strings.Join(c.want, ",") {
			t.Errorf("prompt %q: intents = %v, want %v", c.prompt, res.IntentNames, c.want)
		}
		if len(res.Actions) != len(c.want) {
			t.Errorf("prompt %q: %d actions, want %d", c.prompt, len(res.Actions), len(c.want))
		}
		if strings.TrimSpace(res.Reply) == "" {
			t.Errorf("prompt %q: empty reply", c.prompt)
		}
		for i, act := range res.Actions {
			raw, err := json.Marshal(act)
			if err != nil {
				t.Fatalf("prompt %q: marshal action %d: %v", c.prompt, i, err)
			}
			if _, err := Parse(raw); err != nil {
				t.Errorf("prompt %q: action %d failed Parse after marshal: %v (%s)", c.prompt, i, err, string(raw))
			}
		}
	}
}

func TestValidateRejectsBadActions(t *testing.T) {
	bad := []string{
		`{"v":2,"durationMs":300,"tracks":[{"target":"root","property":"rotation","keys":[{"t":0,"value":0}]}]}`,
		`{"v":1,"durationMs":0,"tracks":[{"target":"root","property":"rotation","keys":[{"t":0,"value":0}]}]}`,
		`{"v":1,"durationMs":999999,"tracks":[{"target":"root","property":"rotation","keys":[{"t":0,"value":0}]}]}`,
		`{"v":1,"durationMs":300,"tracks":[]}`,
		`{"v":1,"durationMs":300,"tracks":[{"target":"bone/nope","property":"rotation","keys":[{"t":0,"value":0}]}]}`,
		`{"v":1,"durationMs":300,"tracks":[{"target":"root","property":"position","keys":[{"t":0,"value":0}]}]}`,
		`{"v":1,"durationMs":300,"tracks":[{"target":"bone/tail","property":"rotation","keys":[{"t":0,"value":"abc"}]}]}`,
		`{"v":1,"durationMs":300,"tracks":[{"target":"face","property":"expression","keys":[{"t":0,"value":"dance"}]}]}`,
		`{"v":1,"durationMs":300,"tracks":[{"target":"root","property":"rotation","keys":[{"t":100,"value":0},{"t":50,"value":5}]}]}`,
		`{"v":1,"durationMs":300,"tracks":[{"target":"root","property":"rotation","keys":[{"t":0,"value":0,"easing":"wobble"}]}]}`,
		`{"v":1,"durationMs":300,"tracks":[{"target":"root","property":"rotation","keys":[{"t":0,"value":0}]},{"target":"root","property":"rotation","keys":[{"t":0,"value":5}]}]}`,
		`{"v":1,"durationMs":300,"tracks":[{"target":"fx","property":"emit","atMs":10,"preset":"nope"}]}`,
		`{"v":1,"durationMs":300,"tracks":[{"target":"root","property":"rotation","keys":[{"t":0,"value":0}],"extra":1}]}`,
	}
	for _, raw := range bad {
		if _, err := Parse([]byte(raw)); err == nil {
			t.Errorf("expected rejection for %s", raw)
		}
	}
	// 合法：数值会被钳制、scale 数字归一化为数组
	act, err := Parse([]byte(`{"v":1,"durationMs":300,"tracks":[{"target":"root","property":"scale","keys":[{"t":0,"value":9}]},{"target":"fx","property":"emit","atMs":100,"preset":"hearts"},{"target":"fx","property":"emit","atMs":200,"preset":"stars"}]}`))
	if err != nil {
		t.Fatalf("valid action rejected: %v", err)
	}
	if string(act.Tracks[0].Keys[0].Value) != "[4,4]" {
		t.Errorf("scale clamp = %s, want [4,4]", string(act.Tracks[0].Keys[0].Value))
	}
	if len(act.Tracks) != 3 {
		t.Errorf("tracks = %d, want 3", len(act.Tracks))
	}
}
