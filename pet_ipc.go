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

// handleWS 处理桌宠的本地 WebSocket 连接：完成 hello 鉴权、交换状态并循环接收消息。
// 参数 w 为 HTTP 响应写入器，r 为 WebSocket 升级请求。
// 返回：无；鉴权失败或连接断开时返回。
func (m *petManager) handleWS(w http.ResponseWriter, r *http.Request) {
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer conn.Close()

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

// pingLoop 每 3 秒向桌宠发送一次 ping，超过 9 秒没有 pong 就断开连接。
// 参数 conn 为需要心跳的连接。
// 返回：无；连接被替换或断开后退出。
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

// send 向当前桌宠连接发送一条消息；没有连接或正在停止时忽略。
// 参数 msgType 为消息类型，payload 为消息负载。
// 返回：无。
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

// sendTo 把消息序列化后发送到指定连接。
// 参数 conn 为目标连接，msgType 为消息类型，payload 为消息负载。
// 返回：无；序列化或写入失败时记录日志。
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

// handleMessage 处理桌宠上报的 pong、ready、动作完成、点击和日志消息。
// 参数 msg 为已解析的 WebSocket 信封。
// 返回：无；未知消息类型会被忽略。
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

// onActionDone 记录一次动作完成；对话动作全部完成后根据对话面板是否打开切回 listen 或 idle。
// 参数：无。
// 返回：无。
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

// setBase 把前端业务状态映射为 Godot 基础状态并下发给当前连接。
// 参数 state 为业务状态（idle/listen/review/speak/excited/happy/sad/drag 等）。
// 返回：无；未知状态按 idle 处理。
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

// playAction 向桌宠下发一个动作，由桌宠立即播放或排入队列。
// 参数 act 为待播放动作，interrupt 为 true 时打断当前动作。
// 返回：无；act 为空或当前未连接时忽略。
func (m *petManager) playAction(act *actions.Action, interrupt bool) {
	if act == nil {
		return
	}
	m.send("action.play", map[string]any{"action": act, "interrupt": interrupt, "id": act.ID})
}

// chatSend 是本地“提示词 → 动作”实现：生成回复与若干 DSL 动作并立即下发。
// 参数 text 为用户输入的对话文本。
// 返回：包含回复、心情、命中意图和动作数的对话结果。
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
