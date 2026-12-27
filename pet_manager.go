package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"wordling/internal/logging"
	"wordling/internal/platform"

	"github.com/gorilla/websocket"
)

const (
	// petDisplayName 是设置页和提示文案里展示的桌宠名字。
	petDisplayName = "团子"
	petID          = "tuanzi"
	// 桌宠视口逻辑尺寸与身体矩形（Godot 视口坐标），Godot 的 ready 消息会带上同样的值。
	// 身体矩形 = 待机时含手臂/尾巴的完整可见范围：用于点击热区、贴边停靠与展开定位。
	petViewWidth  = 280.0
	petViewHeight = 300.0
	petBodyLeft   = 72.0
	petBodyTop    = 92.0
	petBodyWidth  = 168.0
	petBodyHeight = 176.0
)

// PetChatReply 是 ChatSend 的返回值，前端只需要 reply 文本。
type PetChatReply struct {
	Reply       string   `json:"reply"`
	Mood        string   `json:"mood"`
	IntentNames []string `json:"intentNames,omitempty"`
	ActionCount int      `json:"actionCount"`
}

// petManager 管理 Godot 桌宠子进程、本地 WebSocket、窗口编排与动作下发。
type petManager struct {
	app *App

	mu          sync.Mutex
	token       string
	ln          net.Listener
	srv         *http.Server
	conn        *websocket.Conn
	cmd         *exec.Cmd
	pid         int
	hwnd        uintptr
	logFile     *os.File
	started     bool
	stopping    bool
	activated   bool
	readyInfo   bool
	viewport    [2]float64
	bodyRect    [4]float64
	baseState   string
	cardKind    string
	cardVisible bool
	dragPrev    string
	chatPending int
	lastPong    time.Time
	pingSeq     int64

	writeMu     sync.Mutex
	overlayStop chan struct{}
	overlayDone chan struct{}
}

// newPetManager 创建桌宠管理器并填入默认视口、身体矩形和基础状态。
// 参数 app 为管理器所属的 App。
// 返回：尚未启动的 petManager。
func newPetManager(app *App) *petManager {
	return &petManager{
		app:         app,
		viewport:    [2]float64{petViewWidth, petViewHeight},
		bodyRect:    [4]float64{petBodyLeft, petBodyTop, petBodyWidth, petBodyHeight},
		baseState:   "idle",
		overlayStop: make(chan struct{}),
		overlayDone: make(chan struct{}),
	}
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func randomToken() (string, error) {
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// ---------------------------------------------------------------- 生命周期

// start 启动本地 IPC 服务、卡片跟随循环和桌宠子进程。
// 参数：无。
// 返回：无；已在运行或启动失败时直接返回，失败会记录日志。
func (m *petManager) start() {
	m.mu.Lock()
	if m.started {
		m.mu.Unlock()
		return
	}
	m.started = true
	m.mu.Unlock()

	if err := m.startWSServer(); err != nil {
		logging.Errorf("启动桌宠 IPC 服务失败: %v", err)
		return
	}
	go m.runOverlayLoop()
	if err := m.spawn(); err != nil {
		logging.Errorf("启动桌宠进程失败: %v", err)
	}
}

// stop 停止卡片跟随、关闭连接与子进程、关闭 IPC 服务并清理交互回调。
// 参数：无。
// 返回：无；重复调用安全。
func (m *petManager) stop() {
	m.mu.Lock()
	if m.stopping {
		m.mu.Unlock()
		return
	}
	m.stopping = true
	conn := m.conn
	cmd := m.cmd
	srv := m.srv
	close(m.overlayStop)
	m.mu.Unlock()

	if conn != nil {
		_ = conn.Close()
	}
	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
	if srv != nil {
		_ = srv.Close()
	}
	platform.DisablePetWindowWatcher()
	select {
	case <-m.overlayDone:
	case <-time.After(500 * time.Millisecond):
	}
	m.mu.Lock()
	if m.logFile != nil {
		_ = m.logFile.Close()
		m.logFile = nil
	}
	m.mu.Unlock()
}

// startWSServer 在 127.0.0.1 的随机端口上启动本地 WebSocket 服务并生成鉴权 token。
// 参数：无。
// 返回：生成 token 或监听端口失败时返回错误，否则返回 nil。
func (m *petManager) startWSServer() error {
	token, err := randomToken()
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: http.HandlerFunc(m.handleWS)}
	m.mu.Lock()
	m.token = token
	m.ln = ln
	m.srv = srv
	m.mu.Unlock()
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logging.Warnf("桌宠 IPC 服务退出: %v", err)
		}
	}()
	logging.Infof("桌宠 IPC 已监听 %s", ln.Addr().String())
	return nil
}

// wsURL 返回桌宠应连接的本地 WebSocket 地址。
// 参数：无。
// 返回：完整地址；IPC 服务尚未启动时返回空字符串。
func (m *petManager) wsURL() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.ln == nil {
		return ""
	}
	return "ws://" + m.ln.Addr().String() + "/ws"
}

// wsToken 返回当前 IPC 连接的鉴权 token。
// 参数：无。
// 返回：token 文本；尚未启动时返回空字符串。
func (m *petManager) wsToken() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.token
}

// findGodotEditor 在未导出 pet.exe 时寻找本机 Godot 编辑器，用于开发期直接运行 godot-pet 工程。
func findGodotEditor() string {
	if p := strings.TrimSpace(os.Getenv("WORDLING_GODOT_EXE")); p != "" && fileExists(p) {
		return p
	}
	for _, name := range []string{"godot", "godot4", "Godot"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	var dirs []string
	if home, err := os.UserHomeDir(); err == nil {
		dirs = append(dirs, filepath.Join(home, "Soft", "Godot"), filepath.Join(home, "Downloads"), filepath.Join(home, "Desktop"))
	}
	for _, dir := range dirs {
		matches, _ := filepath.Glob(filepath.Join(dir, "Godot_v*stable_win64.exe"))
		for _, match := range matches {
			if !strings.Contains(match, "console") && fileExists(match) {
				return match
			}
		}
	}
	for _, p := range []string{`C:\Program Files\Godot\Godot.exe`, `C:\Program Files (x86)\Godot\Godot.exe`} {
		if fileExists(p) {
			return p
		}
	}
	return ""
}

// resolvePetCommand 决定启动哪个桌宠程序及参数：优先 WORDLING_PET_EXE，其次同目录的 pet\ 导出程序，最后回退到 Godot 编辑器运行 godot-pet 工程。
// 参数：无。
// 返回：可执行文件路径和参数列表；找不到程序、工程或 Godot 编辑器时返回错误。
func (m *petManager) resolvePetCommand() (string, []string, error) {
	userArgs := []string{"--", "--ws-url=" + m.wsURL(), "--token=" + m.wsToken()}
	if p := strings.TrimSpace(os.Getenv("WORDLING_PET_EXE")); p != "" {
		if !fileExists(p) {
			return "", nil, fmt.Errorf("WORDLING_PET_EXE 指向的文件不存在: %s", p)
		}
		return p, userArgs, nil
	}
	var candidates []string
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		for _, name := range []string{"wordling-pet.exe", "pet.exe"} {
			candidates = append(candidates, filepath.Join(dir, "pet", name))
		}
	}
	for _, c := range candidates {
		if fileExists(c) {
			return c, userArgs, nil
		}
	}
	var projectRoots []string
	if wd, err := os.Getwd(); err == nil {
		projectRoots = append(projectRoots, wd)
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		for i := 0; i < 4; i++ {
			projectRoots = append(projectRoots, dir)
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	for _, root := range projectRoots {
		proj := filepath.Join(root, "godot-pet")
		if fileExists(filepath.Join(proj, "project.godot")) {
			godot := findGodotEditor()
			if godot == "" {
				return "", nil, fmt.Errorf("找到 Godot 工程 %s，但没有找到 Godot 编辑器；请设置 WORDLING_GODOT_EXE 或导出 pet.exe", proj)
			}
			args := append([]string{"--path", proj}, userArgs...)
			return godot, args, nil
		}
	}
	return "", nil, errors.New("找不到桌宠程序：请把导出的 wordling-pet.exe 放到 wordling.exe 同目录的 pet\\ 下，或安装 Godot 4 编辑器")
}

// spawn 启动桌宠子进程，把输出写入临时日志，并开始监视进程和查找窗口。
// 参数：无。
// 返回：解析程序路径或启动进程失败时返回错误，否则返回 nil；停止过程中直接返回 nil。
func (m *petManager) spawn() error {
	m.mu.Lock()
	if m.stopping {
		m.mu.Unlock()
		return nil
	}
	m.mu.Unlock()

	exe, args, err := m.resolvePetCommand()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, args...)
	logPath := filepath.Join(os.TempDir(), "wordling-pet.log")
	logFile, logErr := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if logErr == nil {
		if info, statErr := logFile.Stat(); statErr == nil && info.Size() > 2*1024*1024 {
			_ = logFile.Close()
			logFile, _ = os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		}
		cmd.Stdout = logFile
		cmd.Stderr = logFile
	}
	if err := cmd.Start(); err != nil {
		if logFile != nil {
			_ = logFile.Close()
		}
		return fmt.Errorf("启动 %s 失败: %w", exe, err)
	}
	m.mu.Lock()
	m.cmd = cmd
	m.pid = cmd.Process.Pid
	m.hwnd = 0
	m.activated = false
	m.readyInfo = false
	m.conn = nil
	m.logFile = logFile
	m.viewport = [2]float64{petViewWidth, petViewHeight}
	m.bodyRect = [4]float64{petBodyLeft, petBodyTop, petBodyWidth, petBodyHeight}
	stopping := m.stopping
	m.mu.Unlock()
	if stopping {
		_ = cmd.Process.Kill()
		return nil
	}
	logging.Infof("桌宠进程已启动: %s pid=%d（日志：%s）", exe, cmd.Process.Pid, logPath)
	go m.watchProcess(cmd)
	go m.discoverWindow(cmd.Process.Pid)
	return nil
}

// watchProcess 等待桌宠进程退出；非主动停止时在 700 毫秒后自动重启。
// 参数 cmd 为要监视的子进程。
// 返回：无；进程已被替换或应用正在停止时退出。
func (m *petManager) watchProcess(cmd *exec.Cmd) {
	err := cmd.Wait()
	m.mu.Lock()
	if m.cmd != cmd {
		m.mu.Unlock()
		return
	}
	m.cmd = nil
	m.pid = 0
	m.hwnd = 0
	m.activated = false
	m.readyInfo = false
	m.conn = nil
	m.chatPending = 0
	stopping := m.stopping
	m.mu.Unlock()
	platform.DisablePetWindowWatcher()
	if stopping {
		return
	}
	logging.Warnf("桌宠进程已退出（%v），700ms 后重启", err)
	time.Sleep(700 * time.Millisecond)
	m.mu.Lock()
	stopping = m.stopping
	m.mu.Unlock()
	if stopping {
		return
	}
	if err := m.spawn(); err != nil {
		logging.Errorf("重启桌宠失败: %v", err)
	}
}

// discoverWindow 在启动后最多等待 25 秒，按进程 ID 查找桌宠窗口并触发激活。
// 参数 pid 为桌宠进程 ID。
// 返回：无；找到窗口、进程失效或超时后返回。
func (m *petManager) discoverWindow(pid int) {
	deadline := time.Now().Add(25 * time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		stopping := m.stopping
		sameProcess := m.pid == pid
		haveHWND := m.hwnd != 0
		m.mu.Unlock()
		if stopping || !sameProcess || haveHWND {
			return
		}
		if hwnd := platform.FindWindowByPID(uint32(pid)); hwnd != 0 {
			m.mu.Lock()
			if m.pid != pid || m.stopping {
				m.mu.Unlock()
				return
			}
			m.hwnd = hwnd
			m.mu.Unlock()
			logging.Infof("找到桌宠窗口 hwnd=0x%X", hwnd)
			m.tryActivate()
			return
		}
		time.Sleep(80 * time.Millisecond)
	}
	logging.Warnf("等待桌宠窗口超时（pid=%d），请查看 %s", pid, filepath.Join(os.TempDir(), "wordling-pet.log"))
}

// tryActivate 在窗口句柄和 Godot 视口信息就绪后完成窗口注册、停靠、交互回调绑定和卡片位置同步。
// 参数：无。
// 返回：无；条件未满足或已经激活时直接返回。
func (m *petManager) tryActivate() {
	m.mu.Lock()
	if m.hwnd == 0 || !m.readyInfo || m.activated || m.stopping {
		m.mu.Unlock()
		return
	}
	m.activated = true
	hwnd := m.hwnd
	viewport := m.viewport
	body := m.bodyRect
	cardVisible := m.cardVisible
	m.mu.Unlock()

	platform.HideWindowFromTaskbar(hwnd)
	platform.DisablePetWindowWatcher()
	m.applyBodyRect(hwnd, viewport, body)
	platform.EnablePetWindowWatcher(hwnd, m.app.onPetTapped, m.onPetMenuRequested, m.onPetDragStart, m.onPetDragEnd)
	platform.DockPetToRightEdge(hwnd)
	if cardVisible {
		platform.ShowPetForQuiz(hwnd)
	}
	platform.SetDoNotDisturb(hwnd, m.app.isDoNotDisturbActive())
	logging.Infof("桌宠窗口已就绪并启用交互: hwnd=0x%X", hwnd)
}

// refreshWindowHandle 重新查找桌宠进程当前可见的主窗口；句柄变化时更新并重新激活。
// 参数：无。
// 返回：无。
func (m *petManager) refreshWindowHandle() {
	m.mu.Lock()
	pid := m.pid
	hwnd := m.hwnd
	stopping := m.stopping
	m.mu.Unlock()
	if stopping || pid == 0 {
		return
	}
	fresh := platform.FindWindowByPID(uint32(pid))
	if fresh == 0 || fresh == hwnd {
		return
	}
	logging.Infof("桌宠窗口句柄已更新: 0x%X -> 0x%X", hwnd, fresh)
	m.mu.Lock()
	if m.pid != pid || m.stopping {
		m.mu.Unlock()
		return
	}
	m.hwnd = fresh
	m.activated = false
	m.mu.Unlock()
	m.tryActivate()
}

// applyBodyRect 把 Godot 视口中的身体矩形换算为窗口客户区物理像素，并上报给 platform。
// 参数 hwnd 为桌宠窗口句柄，viewport 为 Godot 视口尺寸，body 为视口坐标中的身体矩形 [left, top, width, height]。
// 返回：无；窗口客户区不可用时直接返回。
func (m *petManager) applyBodyRect(hwnd uintptr, viewport [2]float64, body [4]float64) {
	cw, ch, _, _, ok := platform.GetClientMetrics(hwnd)
	if !ok || viewport[0] <= 0 || viewport[1] <= 0 {
		return
	}
	sx := float64(cw) / viewport[0]
	sy := float64(ch) / viewport[1]
	platform.UpdatePetRect(platform.Rect{
		Left:   int32(body[0] * sx),
		Top:    int32(body[1] * sy),
		Right:  int32((body[0] + body[2]) * sx),
		Bottom: int32((body[1] + body[3]) * sy),
	})
}

// currentHWND 返回当前记录的桌宠窗口句柄。
// 参数：无。
// 返回：桌宠窗口句柄；未就绪或管理器为空时返回 0。
func (m *petManager) currentHWND() uintptr {
	if m == nil {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.hwnd
}
