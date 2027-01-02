package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"wordling/internal/logging"

	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

const progressEvent = "update:progress"

// updater 保存一次设置窗口生命周期内的更新状态。
type updater struct {
	mu          sync.Mutex
	client      *http.Client
	endpoint    string
	dir         string
	checking    bool
	downloading bool
	installing  bool
	info        UpdateInfo
	stop        context.CancelFunc
	path        string
}

// CheckUpdate 按当前代理配置查询 GitHub 最新 Release 并与当前版本比较。
// 参数：无。
// 返回：当前版本、最新版本和下载信息；查询或解析失败时返回错误。
func (a *App) CheckUpdate() (UpdateInfo, error) {
	client, err := a.updateHTTPClient()
	if err != nil {
		return UpdateInfo{}, err
	}
	return a.update.check(appVersion, client)
}

// DownloadUpdate 按当前代理配置下载已检查到的更新包，并通过 update:progress 事件向前端发送进度。
// 参数：无。
// 返回：下载或准备下载失败时返回错误，否则返回 nil。
func (a *App) DownloadUpdate() error {
	client, err := a.updateHTTPClient()
	if err != nil {
		return err
	}
	return a.update.download(a.emitProgress, client)
}

// CancelUpdate 取消当前更新下载。
// 参数：无。
// 返回：无。
func (a *App) CancelUpdate() {
	a.update.cancel()
}

// InstallUpdate 校验已下载的安装包，并在应用退出后启动安装程序。
// 参数：无。
// 返回：校验、准备或启动安装程序失败时返回错误，否则返回 nil。
func (a *App) InstallUpdate() error {
	return a.update.install(func(path string) error {
		return runInstaller(a, path)
	})
}

// emitProgress 通过 update:progress 事件把下载进度发送给前端。
// 参数 progress 为要发送的进度快照。
// 返回：无；前端上下文尚未就绪时不发送。
func (a *App) emitProgress(progress UpdateProgress) {
	if a.ctx != nil {
		wailsruntime.EventsEmit(a.ctx, progressEvent, progress)
	}
}

// updateHTTPClient 返回更新检查与下载使用的 HTTP 客户端。
// 参数：无。
// 返回：测试注入的客户端；未注入时按已保存的本地代理配置创建，关闭代理时返回默认客户端。
func (a *App) updateHTTPClient() (*http.Client, error) {
	if a.update.client != nil {
		return a.update.client, nil
	}
	config, err := a.loadProxyConfig()
	if err != nil {
		return nil, err
	}
	return newUpdaterHTTPClient(config)
}

// apiURL 返回更新接口地址。
// 参数：无。
// 返回：updater 指定的地址；未指定时返回默认 Release 接口。
func (u *updater) apiURL() string {
	if endpoint := strings.TrimSpace(u.endpoint); endpoint != "" {
		return endpoint
	}
	return releaseAPI
}

// check 查询最新 Release 并更新缓存信息；本地已有完整安装包时会把 Downloaded 置为 true。
// 参数 current 为当前应用版本号，client 为已按代理配置创建的 HTTP 客户端。
// 返回：检查得到的更新信息；已有检查/下载/安装进行中或查询解析失败时返回错误。
func (u *updater) check(current string, client *http.Client) (UpdateInfo, error) {
	u.mu.Lock()
	if u.checking || u.downloading || u.installing {
		u.mu.Unlock()
		return UpdateInfo{}, errors.New("更新检查或下载正在进行中，请稍候")
	}
	u.checking = true
	u.mu.Unlock()

	defer func() {
		u.mu.Lock()
		u.checking = false
		u.mu.Unlock()
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	rel, err := fetchRelease(ctx, client, u.apiURL())
	if err != nil {
		return UpdateInfo{}, err
	}
	info, err := buildInfo(current, rel)
	if err != nil {
		return UpdateInfo{}, err
	}
	info = preferLatestInstallerURL(info)

	path, cached := u.cachedFile(info)
	if cached {
		info.Downloaded = true
	}

	u.mu.Lock()
	u.info = info
	if cached {
		u.path = path
	} else {
		u.path = ""
	}
	u.mu.Unlock()

	if info.HasUpdate {
		logging.Infof("发现新版本: v%s，当前版本 %s", info.LatestVersion, info.CurrentVersion)
	} else {
		logging.Infof("检查更新完成，当前版本 %s 已是最新（GitHub 最新发布 v%s）", info.CurrentVersion, info.LatestVersion)
	}
	return info, nil
}

// download 下载当前已检查到的更新包，并通过 notify 发送进度。
// 参数 notify 为进度回调，不能为 nil；client 为已按代理配置创建的 HTTP 客户端。
// 返回：没有可下载更新、正在检查/下载/安装中、下载地址为空、清理旧包或下载校验失败时返回错误，否则返回 nil。
func (u *updater) download(notify func(UpdateProgress), client *http.Client) error {
	u.mu.Lock()
	if u.installing {
		u.mu.Unlock()
		return errors.New("正在启动更新安装程序")
	}
	if u.downloading {
		u.mu.Unlock()
		return errors.New("更新包正在下载")
	}
	if u.checking {
		u.mu.Unlock()
		return errors.New("正在检查更新，请稍候")
	}
	if !u.info.HasUpdate {
		u.mu.Unlock()
		return errors.New("当前没有可下载的更新")
	}
	info := u.info
	u.downloading = true
	ctx, cancel := context.WithCancel(context.Background())
	u.stop = cancel
	u.mu.Unlock()

	defer func() {
		cancel()
		u.mu.Lock()
		u.downloading = false
		u.stop = nil
		u.mu.Unlock()
	}()

	if strings.TrimSpace(info.DownloadURL) == "" {
		return errors.New("更新包下载地址为空")
	}
	path, err := u.filePath(info)
	if err != nil {
		return err
	}
	if valid, matchErr := fileMatches(path, info.AssetSize, info.Digest); matchErr == nil && valid {
		u.markReady(info, path)
		notify(doneProgress(info.AssetSize))
		return nil
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("清理旧更新包失败: %w", err)
	}

	part := path + ".part"
	_ = os.Remove(part)
	notify(UpdateProgress{Phase: "downloading"})
	logging.Infof("开始下载更新包: %s", info.DownloadURL)
	if err := downloadFile(ctx, client, info, part, notify); err != nil {
		_ = os.Remove(part)
		if ctx.Err() != nil {
			return errors.New("下载已取消")
		}
		return err
	}
	if err := os.Rename(part, path); err != nil {
		_ = os.Remove(part)
		return fmt.Errorf("保存更新包失败: %w", err)
	}

	u.markReady(info, path)
	logging.Infof("更新包下载并校验完成: %s", path)
	notify(doneProgress(info.AssetSize))
	return nil
}

// cancel 取消正在进行的更新下载。
// 参数：无。
// 返回：无；当前没有下载时忽略。
func (u *updater) cancel() {
	u.mu.Lock()
	cancel := u.stop
	u.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// install 校验已下载的安装包并调用 launch 启动安装；launch 返回错误时会恢复可重试状态。
// 参数 launch 为接收安装包路径并执行安装的回调。
// 返回：没有已下载更新、正在检查/下载/安装中、安装包无效或 launch 失败时返回错误，否则返回 nil。
func (u *updater) install(launch func(string) error) error {
	u.mu.Lock()
	if u.installing {
		u.mu.Unlock()
		return errors.New("正在启动更新安装程序")
	}
	if u.downloading || u.checking {
		u.mu.Unlock()
		return errors.New("更新检查或下载尚未完成")
	}
	if !u.info.HasUpdate {
		u.mu.Unlock()
		return errors.New("当前没有已下载的更新")
	}
	info := u.info
	path := u.path
	if path == "" {
		u.mu.Unlock()
		return errors.New("请先下载更新包")
	}
	u.installing = true
	u.mu.Unlock()

	fail := func(err error) error {
		u.mu.Lock()
		u.installing = false
		u.mu.Unlock()
		return err
	}

	valid, err := fileMatches(path, info.AssetSize, info.Digest)
	if err != nil {
		return fail(fmt.Errorf("校验更新包失败: %w", err))
	}
	if !valid {
		return fail(errors.New("更新包不存在或已损坏，请重新下载"))
	}
	if err := launch(path); err != nil {
		return fail(err)
	}
	return nil
}

// markReady 记录已下载安装包的路径并把更新标记为已下载。
// 参数 info 为更新信息，path 为已下载的安装包路径。
// 返回：无。
func (u *updater) markReady(info UpdateInfo, path string) {
	u.mu.Lock()
	u.path = path
	u.info.Downloaded = true
	u.mu.Unlock()
}

// doneProgress 构造下载完成事件；total 为安装包总字节数。
func doneProgress(total int64) UpdateProgress {
	return UpdateProgress{
		Phase:      "downloaded",
		Downloaded: total,
		Total:      total,
		Percent:    100,
	}
}
