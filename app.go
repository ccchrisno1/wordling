package main

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"time"

	"wordling/internal/ecdict"
	"wordling/internal/logging"
	"wordling/internal/platform"
	"wordling/internal/scheduler"
	"wordling/internal/storage"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	skipPostpone = 10 * time.Minute

	idleWindowWidth = 320
	// 主窗口现在只承载卡片/对话/气泡（跟随桌宠的覆盖层），高度按内容留 440 DIP。
	idleWindowHeight = 440

	petWindowTitle          = "Wordling Pet"
	settingsWindowTitle     = "Wordling"
	singleInstanceMutexName = "Local\\Wordling.SingleInstance"
	settingsWindowWidth     = 840
	settingsWindowHeight    = 860
	settingsWindowMinWidth  = 680
	settingsWindowMinHeight = 560
)

// App 持有后端状态，并作为 Wails 绑定对象暴露给前端。
type App struct {
	ctx            context.Context
	store          *storage.Store
	scheduler      *scheduler.Scheduler
	mu             sync.Mutex
	session        *quizSession // 当前正在复习的一组单词
	quickAddOpen   bool         // 桌宠窗口正在显示快速添加卡片
	dataDir        string
	dictMu         sync.Mutex
	dict           *ecdict.Dictionary
	hotkeySyncMu   sync.Mutex
	hotkeySnapshot string
	hotkeyRetryAt  time.Time
	doNotDisturbMu sync.Mutex
	doNotDisturb   doNotDisturbState
	themeMu        sync.Mutex
	appliedTheme   string

	settingsOnly       bool
	parentPID          int
	settingsMu         sync.Mutex
	settingsProc       *os.Process
	settingsTabMu      sync.Mutex
	pendingSettingsTab string

	pet    *petManager
	update updater
}

// NewApp 创建一个尚未初始化数据库与调度器的 App 实例。
// 参数：无。
// 返回：可交给 Wails 启动流程使用的 App 指针。
func NewApp() *App {
	return &App{}
}

// startup 初始化数据库、调度器、托盘、快捷键和桌宠；设置窗口模式下只打开数据库。
// 参数 ctx 为 Wails 提供的上下文，用于退出应用和向前端发送事件。
// 返回：无；数据库等关键资源初始化失败时会退出进程。
func (a *App) startup(ctx context.Context) {
	a.ctx = ctx

	dbFile, err := appDatabasePath()
	if err != nil {
		logging.Fatalf("准备数据库路径失败: %v", err)
	}
	st, err := storage.Open(dbFile)
	if err != nil {
		logging.Fatalf("打开数据库 %s 失败: %v", dbFile, err)
	}
	a.store = st
	a.dataDir = filepath.Dir(dbFile)
	a.initTheme()

	if a.settingsOnly {
		a.installSettingsTabHook()
		logging.Infof("wordling 设置窗口后端已启动，pid=%d，数据库=%s", os.Getpid(), dbFile)
		if a.parentPID > 0 {
			go func() {
				platform.WaitForProcessExit(a.parentPID)
				logging.Infof("主程序已退出，设置窗口自动关闭")
				runtime.Quit(ctx)
			}()
		}
		return
	}

	a.refreshDoNotDisturbState()
	go a.watchDoNotDisturb(ctx)

	a.scheduler = scheduler.New(a.triggerQuiz)
	a.scheduler.Start()
	logging.Infof("wordling 后端已启动，数据库=%s，使用内置艾宾浩斯复习计划", dbFile)

	platform.MigrateLegacyAutoStart()
	if hwnd := platform.MainWindowHandle(); hwnd != 0 {
		platform.InstallPetWindowHook(hwnd)
		platform.SetGlobalHotkeyHandler(a.handleGlobalHotkey)
		platform.HideWindowFromTaskbar(hwnd)
		platform.SetPetMenuHandler(a.handlePetMenuCommand)
		if err := platform.AddTrayIcon(hwnd); err != nil {
			logging.Warnf("添加托盘图标失败: %v", err)
		} else {
			logging.Infof("托盘图标已添加")
		}
		platform.ClearWindowBackdrop(hwnd)
		platform.MoveWindowToPosition(hwnd, -20000, -20000)
		a.syncGlobalHotkeys()
	}
	a.pet = newPetManager(a)
	a.pet.start()

	go a.watchExternalChanges(ctx)
}

// domReady 在窗口就绪后设置应用图标，并在前端完成事件绑定后触发一次到期/过期复习检查。
// 参数：Wails 传入的上下文（当前未使用）。
// 返回：无；检查在后台延迟执行。
func (a *App) domReady(context.Context) {
	if hwnd := platform.MainWindowHandle(); hwnd != 0 {
		platform.SetWindowIcon(hwnd)
	}
	if a.settingsOnly {
		a.installSettingsTabHook()
		return
	}
	go func() {
		time.Sleep(250 * time.Millisecond)
		if a.triggerQuiz() {
			logging.Infof("启动时已立即弹出到期/过期复习组")
		}
	}()
}

// shutdown 停止桌宠、托盘、设置子进程、调度器、数据库和词典并释放资源。
// 参数 ctx 为 Wails 提供的上下文（当前未使用）。
// 返回：无。
func (a *App) shutdown(ctx context.Context) {
	if !a.settingsOnly {
		if a.pet != nil {
			a.pet.stop()
		}
		platform.RemoveTrayIcon()
		platform.SetPetMenuHandler(nil)
		a.stopSettingsChild()
	}
	if a.scheduler != nil {
		a.scheduler.Stop()
	}
	if a.store != nil {
		a.store.Close()
	}
	a.closeDictionary()
	logging.Infof("wordling 后端已关闭")
}

// closeDictionary 关闭当前打开的本地词典并清空缓存句柄。
// 参数：无。
// 返回：无。
func (a *App) closeDictionary() {
	a.dictMu.Lock()
	dict := a.dict
	a.dict = nil
	a.dictMu.Unlock()
	if dict != nil {
		_ = dict.Close()
	}
}

// stopSettingsChild 结束由本进程启动的设置窗口子进程（如果仍然存在）。
// 参数：无。
// 返回：无。
func (a *App) stopSettingsChild() {
	a.settingsMu.Lock()
	proc := a.settingsProc
	a.settingsProc = nil
	a.settingsMu.Unlock()
	if proc != nil {
		_ = proc.Kill()
		logging.Infof("已结束设置窗口进程")
	}
}

// watchExternalChanges 每 500 毫秒同步一次复习组和全局快捷键，直到上下文结束。
// 参数 ctx 用于在应用退出时结束监听循环。
// 返回：无；ctx 结束时阻塞返回。
func (a *App) watchExternalChanges(ctx context.Context) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			a.syncThemeFromStore(ctx)
			a.syncQuizWithStore()
			a.syncGlobalHotkeys()
		}
	}
}
