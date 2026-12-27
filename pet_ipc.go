package main

import (
	"encoding/json"
	"net/http"
	"time"

	"wordling/internal/actions"
	"wordling/internal/logging"

	"github.com/gorilla/websocket"
)

// wsEnvelope 是本地 WebSocket 文本帧的统一信封（v1）。
type wsEnvelope struct {
	V       int             `json:"v"`
	Type    string          `json:"type"`
	ID      string          `json:"id,omitempty"`
	Ts      int64           `json:"ts,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
}

func (m *petManager) handleWS(w http.ResponseWriter, r *http.Request) {
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

	// 首帧必须带正确 token 的 hello，防止本机其他程序/网页随意连上来驱动桌宠。
	_ = conn.SetReadDeadline(time.Now().Add(5 * time.Second))
	var hello wsEnvelope
	if err := conn.ReadJSON(&hello); err != nil || hello.V != 1 || hello.Type != "hello" {
		return
	}
	var helloPayload map[string]any
	_ = json.Unmarshal(hello.Payload, &helloPayload)
	token, _ := helloPayload["token"].(string)
	proto, _ := helloPayload["protocolVersion"].(float64)
	if token != m.wsToken() || int(proto) != 1 {
		logging.Warnf("拒绝桌宠连接：token 或协议版本不匹配")
		return
	}
	_ = conn.SetReadDeadline(time.Time{})

	m.mu.Lock()
	if m.stopping {
		m.mu.Unlock()
		return
	}
	old := m.conn
	m.conn = conn
	m.lastPong = time.Now()
	base := m.baseState
	m.mu.Unlock()
	if old != nil && old != conn {
		_ = old.Close()
	}
	logging.Infof("桌宠已连接（pid=%d, engine=%v）", m.pid, helloPayload["engineVersion"])

	m.sendTo(conn, "welcome", map[string]any{"protocolVersion": 1, "petId": petID})
	m.sendTo(conn, "state.base", map[string]any{"state": base})
	go m.pingLoop(conn)

	for {
		_, data, err := conn.ReadMessage()
		if err != nil {
			break
		}
		var msg wsEnvelope
		if json.Unmarshal(data, &msg) != nil {
			continue
		}
		m.handleMessage(msg)
	}
	m.mu.Lock()
	if m.conn == conn {
		m.conn = nil
	}
	m.mu.Unlock()
	logging.Infof("桌宠连接已断开")
}

func (m *petManager) pingLoop(conn *websocket.Conn) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		m.mu.Lock()
		same := m.conn == conn
		if same {
			m.pingSeq++
		}
		lastPong := m.lastPong
		seq := m.pingSeq
		m.mu.Unlock()
		if !same {
			return
		}
		if time.Since(lastPong) > 9*time.Second {
			logging.Warnf("桌宠心跳超时，断开连接等待重连")
			_ = conn.Close()
			return
		}
		m.sendTo(conn, "ping", map[string]any{"seq": seq})
	}
}

func (m *petManager) send(msgType string, payload any) {
	m.mu.Lock()
	conn := m.conn
	stopping := m.stopping
	m.mu.Unlock()
	if conn == nil || stopping {
		return
	}
	m.sendTo(conn, msgType, payload)
}

func (m *petManager) sendTo(conn *websocket.Conn, msgType string, payload any) {
	data, err := json.Marshal(map[string]any{
		"v":       1,
		"type":    msgType,
		"ts":      time.Now().UnixMilli(),
		"payload": payload,
	})
	if err != nil {
		logging.Warnf("序列化桌宠消息失败: %v", err)
		return
	}
	m.writeMu.Lock()
	defer m.writeMu.Unlock()
	_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	if err := conn.WriteMessage(websocket.TextMessage, data); err != nil {
		logging.Debugf("发送桌宠消息失败（%s）: %v", msgType, err)
	}
}

func (m *petManager) handleMessage(msg wsEnvelope) {
	switch msg.Type {
	case "pong":
		m.mu.Lock()
		m.lastPong = time.Now()
		m.mu.Unlock()
	case "ready":
		var p struct {
			Viewport [2]float64 `json:"viewport"`
			BodyRect [4]float64 `json:"bodyRect"`
		}
		if json.Unmarshal(msg.Payload, &p) == nil {
			m.mu.Lock()
			if p.Viewport[0] > 0 && p.Viewport[1] > 0 {
				m.viewport = p.Viewport
			}
			if p.BodyRect[2] > 0 && p.BodyRect[3] > 0 {
				m.bodyRect = p.BodyRect
			}
			m.readyInfo = true
			m.mu.Unlock()
			m.tryActivate()
		}
	case "event.actionDone":
		var p struct {
			ActionID string `json:"actionId"`
		}
		_ = json.Unmarshal(msg.Payload, &p)
		m.onActionDone()
	case "event.tapped":
		m.app.onPetTapped()
	case "log":
		var p struct {
			Message string `json:"message"`
		}
		if json.Unmarshal(msg.Payload, &p) == nil {
			logging.Infof("[pet] %s", p.Message)
		}
	}
}

// onActionDone 处理一个动作播放完成：对话动作全部播完后，根据对话面板是否还开着切回 listen 或 idle。
func (m *petManager) onActionDone() {
	m.mu.Lock()
	if m.chatPending > 0 {
		m.chatPending--
		if m.chatPending == 0 {
			next := "idle"
			if m.cardKind == "chat" {
				next = "listen"
			}
			m.mu.Unlock()
			m.setBase(next)
			return
		}
	}
	m.mu.Unlock()
}

// setBase 把前端业务状态映射为 Godot 基础状态并下发；
// Godot 进入 happy/excited/sad/drag 时会自动播放对应的内置动作。
func (m *petManager) setBase(state string) {
	mapped := "idle"
	switch state {
	case "idle", "listen", "speak", "sleep", "excited", "happy", "sad", "drag":
		mapped = state
	case "review", "thinking":
		mapped = "think"
	case "speaking":
		mapped = "speak"
	default:
		mapped = "idle"
	}
	m.mu.Lock()
	m.baseState = mapped
	conn := m.conn
	m.mu.Unlock()
	if conn != nil {
		m.sendTo(conn, "state.base", map[string]any{"state": mapped})
	}
}

func (m *petManager) playAction(act *actions.Action, interrupt bool) {
	if act == nil {
		return
	}
	m.send("action.play", map[string]any{"action": act, "interrupt": interrupt, "id": act.ID})
}

// chatSend 是本地“提示词 → 动作”的实现：生成回复与若干 DSL 动作并立即下发。
// 以后接入云端 LLM 时只需替换这里（保持 {reply, mood, actions} 结构并先做校验/降级）。
func (m *petManager) chatSend(text string) PetChatReply {
	res := actions.FromPrompt(text)
	m.mu.Lock()
	m.chatPending = len(res.Actions)
	m.mu.Unlock()
	m.setBase("speak")
	for i, act := range res.Actions {
		m.playAction(act, i == 0)
	}
	logging.Infof("对话动作: %q -> intents=%v actions=%d", text, res.IntentNames, len(res.Actions))
	return PetChatReply{Reply: res.Reply, Mood: res.Mood, IntentNames: res.IntentNames, ActionCount: len(res.Actions)}
}
