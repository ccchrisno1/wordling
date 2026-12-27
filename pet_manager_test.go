package main

import "testing"

func TestPetStateMapping(t *testing.T) {
	m := newPetManager(&App{})
	cases := map[string]string{
		"idle":     "idle",
		"review":   "think",
		"thinking": "think",
		"excited":  "excited",
		"happy":    "happy",
		"sad":      "sad",
		"listen":   "listen",
		"speak":    "speak",
		"sleep":    "sleep",
		"unknown":  "idle",
	}
	for in, want := range cases {
		m.setBase(in)
		m.mu.Lock()
		got := m.baseState
		m.mu.Unlock()
		if got != want {
			t.Errorf("setBase(%q) => %q, want %q", in, got, want)
		}
	}
}

func TestPetChatSendLocalPromptAndActionDone(t *testing.T) {
	m := newPetManager(&App{})
	reply := m.chatSend("开心地转个圈再挥挥手")
	if reply.ActionCount != 3 || len(reply.IntentNames) != 3 {
		t.Fatalf("期望 3 个动作（happy/spin/wave），实际 %+v", reply)
	}
	if reply.Reply == "" {
		t.Fatal("回复文本不应为空")
	}
	m.mu.Lock()
	base := m.baseState
	pending := m.chatPending
	m.mu.Unlock()
	if base != "speak" || pending != 3 {
		t.Fatalf("对话动作播放期间应为 speak 且有 3 个待完成动作，实际 base=%q pending=%d", base, pending)
	}
	m.onActionDone()
	m.onActionDone()
	m.mu.Lock()
	base = m.baseState
	m.mu.Unlock()
	if base != "speak" {
		t.Fatalf("还有动作未完成时不应切回 idle，实际 %q", base)
	}
	m.onActionDone()
	m.mu.Lock()
	base = m.baseState
	pending = m.chatPending
	m.mu.Unlock()
	if base != "idle" || pending != 0 {
		t.Fatalf("全部动作完成后应回 idle，实际 base=%q pending=%d", base, pending)
	}

	// 对话面板仍然打开时，动作播完回到 listen，而不是 idle。
	m.mu.Lock()
	m.cardKind = "chat"
	m.cardVisible = true
	m.mu.Unlock()
	m.chatSend("跳一下")
	m.onActionDone()
	m.mu.Lock()
	base = m.baseState
	m.mu.Unlock()
	if base != "listen" {
		t.Fatalf("对话面板打开时动作结束应回到 listen，实际 %q", base)
	}
}

func TestPetPromptFallback(t *testing.T) {
	m := newPetManager(&App{})
	reply := m.chatSend("来点我完全没听过的暗号")
	if reply.ActionCount != 1 || len(reply.IntentNames) != 1 || reply.IntentNames[0] != "question" {
		t.Fatalf("无法识别的提示应回退到 question 动作，实际 %+v", reply)
	}
}

func TestPetDisplayName(t *testing.T) {
	a, _ := newTestApp(t)
	overview, err := a.GetReviewOverview()
	if err != nil {
		t.Fatal(err)
	}
	if overview.PetName != petDisplayName || petDisplayName != "团子" {
		t.Fatalf("设置页桌宠名应为 团子，实际 %q", overview.PetName)
	}
}
