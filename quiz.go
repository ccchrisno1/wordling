package main

import (
	"fmt"
	"time"

	"wordling/internal/ebbinghaus"
	"wordling/internal/logging"
	"wordling/internal/platform"
	"wordling/internal/scoring"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const (
	// 下次复习时间相差不超过 10 分钟的单词视为同一组。
	reviewGroupWindow = 10 * time.Minute
)

// QuizPayload 推送给前端的一张复习卡。
type QuizPayload struct {
	Word           string `json:"word"`
	Phonetic       string `json:"phonetic"`
	Detail         string `json:"detail"`
	Scope          string `json:"scope"`          // 本次提问的词性，例如“名词”或“形容词”
	Index          int    `json:"index"`          // 当前是组内第几个单词（从 1 开始）
	Total          int    `json:"total"`          // 当前组一共几个单词
	PromptIndex    int    `json:"promptIndex"`    // 当前是这个词的第几个词性问题（从 1 开始）
	PromptTotal    int    `json:"promptTotal"`    // 当前这个词一共要回答几个词性问题
	Overdue        bool   `json:"overdue"`        // 当前批次是否为过期补复习
	OverdueSeconds int64  `json:"overdueSeconds"` // 当前单词已经过期了多少秒
	OverdueText    string `json:"overdueText"`    // 当前单词的过期时长展示文本
}

type quizSession struct {
	cards                  []*ebbinghaus.Card
	index                  int
	prompts                []quizScope // 当前单词本次要依次回答的词性问题
	promptIndex            int
	answered               bool
	source                 string
	overdue                bool
	originalReviewAtByWord map[string]time.Time
}

// ReviewOverview 是设置页“复习计划”展示的内置节奏和整体进度。
type ReviewOverview struct {
	Stages        []ebbinghaus.StageInfo `json:"stages"`
	TotalWords    int                    `json:"totalWords"`
	MasteredWords int                    `json:"masteredWords"`
	NextReviewAt  int64                  `json:"nextReviewAt"`
	DueWords      int                    `json:"dueWords"`
	PetName       string                 `json:"petName"`
}

// currentCardLocked 返回当前待答卡；调用前必须持有 a.mu。
// 参数：无。
// 返回：当前待答卡；未开始复习或下标越界时返回 nil。
func (a *App) currentCardLocked() *ebbinghaus.Card {
	if a.session == nil || a.session.index < 0 || a.session.index >= len(a.session.cards) {
		return nil
	}
	return a.session.cards[a.session.index]
}

// currentCard 加锁获取当前待答卡。
// 参数：无。
// 返回：当前需要回答的单词卡；没有进行中的复习时返回 nil。
func (a *App) currentCard() *ebbinghaus.Card {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.currentCardLocked()
}

// currentPromptLocked 返回当前单词正在考察的词性问题；调用前必须持有 a.mu。
// 参数：无。
// 返回：当前词性问题；没有进行中的复习或下标越界时返回 nil。
func (a *App) currentPromptLocked() *quizScope {
	if a.session == nil || a.session.promptIndex < 0 || a.session.promptIndex >= len(a.session.prompts) {
		return nil
	}
	return &a.session.prompts[a.session.promptIndex]
}

// emitCurrentQuiz 向前端推送当前组的当前单词，并在需要时让桌宠滑到测验位置。
// 参数 source 为触发来源文案（如“到点复习”“开始复习”），用于日志。
// 返回：成功推送时为 true；没有会话、卡片无效或会话状态已变化时为 false。
func (a *App) emitCurrentQuiz(source string) bool {
	a.mu.Lock()
	if a.session == nil {
		a.mu.Unlock()
		return false
	}
	card := a.currentCardLocked()
	index := a.session.index + 1
	total := len(a.session.cards)
	needsPrompts := len(a.session.prompts) == 0
	a.mu.Unlock()
	if card == nil {
		return false
	}

	entry, err := a.store.GetWord(card.Word)
	if err != nil {
		logging.Warnf("读取单词 %s 失败: %v", card.Word, err)
	}
	phonetic, detail := "", ""
	if entry != nil {
		phonetic = entry.Phonetic
		detail = entry.Detail
	}
	if needsPrompts {
		prompts := chooseQuizPrompts(entry)
		a.mu.Lock()
		if a.session == nil || a.session.index != index-1 {
			a.mu.Unlock()
			return false
		}
		if len(a.session.prompts) == 0 {
			a.session.prompts = prompts
			a.session.promptIndex = 0
		}
		a.mu.Unlock()
	}

	a.mu.Lock()
	if a.session == nil || a.session.index != index-1 ||
		len(a.session.prompts) == 0 || a.session.promptIndex >= len(a.session.prompts) {
		a.mu.Unlock()
		return false
	}
	prompt := a.session.prompts[a.session.promptIndex]
	promptIndex := a.session.promptIndex + 1
	promptTotal := len(a.session.prompts)
	overdue := a.session.overdue
	var originalReviewTime time.Time
	if overdue {
		originalReviewTime = a.session.originalReviewAtByWord[card.Word]
	}
	a.mu.Unlock()
	var overdueSeconds int64
	overdueText := ""
	if overdue && !originalReviewTime.IsZero() {
		elapsed := time.Since(originalReviewTime)
		if elapsed < 0 {
			elapsed = 0
		}
		overdueSeconds = int64(elapsed / time.Second)
		overdueText = formatOverdueDuration(elapsed)
	}
	if hwnd := a.petWindowHandle(); hwnd != 0 {
		platform.ShowPetForQuiz(hwnd)
	}
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "quiz:show", QuizPayload{
			Word: card.Word, Phonetic: phonetic, Detail: detail, Scope: prompt.Label,
			Index: index, Total: total, PromptIndex: promptIndex, PromptTotal: promptTotal,
			Overdue: overdue, OverdueSeconds: overdueSeconds, OverdueText: overdueText,
		})
	}
	logging.Infof("%s: 弹出第 %d/%d 个单词 %s（提问范围：%s，词性问题 %d/%d，过期=%v）",
		source, index, total, card.Word, prompt.Label, promptIndex, promptTotal, overdue)
	return true
}

// showReviewBatch 把一批复习卡片设为当前会话并弹出第一张卡。
// 参数 batch 为要复习的批次；source 为触发来源，用于日志。
// 返回：成功开始新会话并推送首卡时为 true；已有会话、正在快速添加或批次无效时为 false。
func (a *App) showReviewBatch(batch *reviewBatch, source string) bool {
	if a.store == nil || batch == nil || len(batch.cards) == 0 {
		return false
	}
	a.mu.Lock()
	if a.session != nil || a.quickAddOpen {
		current := a.currentCardLocked()
		quickAddOpen := a.quickAddOpen
		a.mu.Unlock()
		if current != nil {
			logging.Debugf("上一组复习尚未完成（当前单词 %s），本次跳过", current.Word)
		} else if quickAddOpen {
			logging.Debugf("正在快速添加单词，本次跳过复习")
		}
		return false
	}
	a.session = &quizSession{
		cards:                  batch.cards,
		source:                 source,
		overdue:                batch.overdue,
		originalReviewAtByWord: batch.originalReviewAtByWord,
	}
	a.mu.Unlock()
	return a.emitCurrentQuiz(source)
}

// triggerQuiz 是定时调度器的回调：优先立即复习所有过期组，否则复习已到点的普通组。
// 参数：无。
// 返回：确实开始了一组复习时为 true；无需复习或无法开始时为 false。
func (a *App) triggerQuiz() bool {
	if a.store == nil || a.currentCard() != nil {
		return false
	}
	if a.isDoNotDisturbActive() {
		logging.Debugf("勿扰模式已开启，跳过到点复习")
		return false
	}
	if a.isQuickAddOpen() {
		logging.Debugf("正在快速添加单词，跳过到点复习")
		return false
	}
	now := time.Now()
	plan, err := a.buildReviewPlan(now)
	if err != nil {
		logging.Warnf("查询复习分组失败: %v", err)
		return false
	}
	batch := plan.nextReviewBatch()
	if batch == nil {
		logging.Debugf("暂无到期复习组")
		return false
	}
	if !batch.overdue && batch.reviewAt.After(now) {
		return false
	}
	if batch.overdue {
		logging.Infof("发现 %d 个过期单词，合并过期组立即复习", len(batch.cards))
		return a.showReviewBatch(batch, "过期单词复习")
	}
	return a.showReviewBatch(batch, "到点复习")
}

// StartReview 手动开始复习：优先补做过期组，其次到期组，没有到期词时提前复习最近的一组。
// 参数：无。
// 返回：成功开始并推送首卡时为 true；勿扰模式、正在快速添加、已有会话、词库为空或查询失败时为 false。
func (a *App) StartReview() bool {
	if a.settingsOnly || a.store == nil {
		return false
	}
	if a.isDoNotDisturbActive() {
		logging.Debugf("勿扰模式已开启，跳过手动复习")
		return false
	}
	if a.isQuickAddOpen() {
		a.emitPetNotice("先完成正在添加的单词，再开始复习")
		return false
	}
	if a.currentCard() != nil {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "pet:notice", "还有一组单词没复习完哦")
		}
		return false
	}

	now := time.Now()
	plan, err := a.buildReviewPlan(now)
	if err != nil {
		logging.Warnf("查询复习分组失败: %v", err)
		return false
	}
	batch := plan.nextReviewBatch()
	if batch == nil {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "pet:notice", "单词列表还是空的，先去添加单词吧")
		}
		return false
	}
	if batch.overdue {
		logging.Infof("开始复习: 发现 %d 个过期单词，立即复习", len(batch.cards))
		return a.showReviewBatch(batch, "开始复习（过期）")
	}
	if batch.reviewAt.After(now) {
		logging.Infof("开始复习: 暂无到期单词，提前复习最近的一组（%d 个）", len(batch.cards))
		return a.showReviewBatch(batch, "开始复习（提前）")
	}
	return a.showReviewBatch(batch, "开始复习")
}

// NextQuizWord 切到当前单词的下一词性问题，或组内的下一个单词。
// 参数：无。
// 返回：已推送新卡时为 true；没有进行中的复习或本组结束时为 false。
func (a *App) NextQuizWord() bool {
	a.mu.Lock()
	if a.session == nil {
		a.mu.Unlock()
		return false
	}
	a.session.answered = false
	if a.session.promptIndex+1 < len(a.session.prompts) {
		a.session.promptIndex++
		source := a.session.source
		a.mu.Unlock()
		return a.emitCurrentQuiz(source)
	}
	return a.advanceToNextWordLocked()
}

// advanceToNextWordLocked 跳过当前单词剩余的词性问题，进入组内下一个单词；调用前必须持有 a.mu。
// 参数：无。
// 返回：还有下一张卡并已推送时为 true；本组结束时清空会话并返回 false。
func (a *App) advanceToNextWordLocked() bool {
	a.session.index++
	a.session.prompts = nil
	a.session.promptIndex = 0
	a.session.answered = false
	if a.session.index >= len(a.session.cards) {
		a.session = nil
		a.mu.Unlock()
		logging.Infof("本组复习完成")
		return false
	}
	source := a.session.source
	a.mu.Unlock()
	return a.emitCurrentQuiz(source)
}

// QuizDismissed 在前端整组复习完成或关闭后调用：没有进行中的复习时收起桌宠。
// 参数：无。
// 返回：无。
func (a *App) QuizDismissed() {
	if a.currentCard() != nil {
		return
	}
	if hwnd := a.petWindowHandle(); hwnd != 0 {
		platform.HidePetAfterQuiz(hwnd)
	}
}

// SubmitAnswer 接收用户输入的释义并判分，同时更新该单词的掌握程度和复习计划。
// 参数 userInput 为用户输入的答案文本。
// 返回：判分结果；没有可判分的单词时返回未答对且质量分为 0 的结果。
func (a *App) SubmitAnswer(userInput string) scoring.Result {
	a.mu.Lock()
	card := a.currentCardLocked()
	prompt := a.currentPromptLocked()
	if card == nil || prompt == nil || a.session.answered {
		a.mu.Unlock()
		logging.Debugf("SubmitAnswer: 当前没有可判分的单词")
		return scoring.Result{Correct: false, Quality: 0, Matched: ""}
	}
	a.session.answered = true
	scope := *prompt
	a.mu.Unlock()

	entry, err := a.store.GetWord(card.Word)
	if err != nil {
		logging.Warnf("读取单词 %s 失败: %v", card.Word, err)
	}
	accepted := []string{}
	if len(scope.Accepted) > 0 {
		accepted = scope.Accepted
	} else if entry != nil {
		accepted = entry.Accepted
	}
	result := scoring.Grade(userInput, accepted)

	card.Review(result.Quality, time.Now())
	if err := a.store.SaveCard(card); err != nil {
		logging.Warnf("保存单词 %s 的记忆卡失败: %v", card.Word, err)
	}
	logging.Infof("判分: word=%s scope=%q quality=%d correct=%v 掌握程度=%d stage=%d",
		card.Word, scope.Label, result.Quality, result.Correct, card.Mastery, card.Stage)
	return result
}

// SkipCurrent 把当前单词推迟 10 分钟后进入组内下一个单词；不判分、不改掌握程度。
// 参数：无。
// 返回：还有下一张卡时为 true；没有当前卡或本组结束时为 false。
func (a *App) SkipCurrent() bool {
	a.mu.Lock()
	card := a.currentCardLocked()
	a.mu.Unlock()
	if card == nil {
		return false
	}
	card.DueAt = time.Now().Add(skipPostpone)
	if err := a.store.SaveCard(card); err != nil {
		logging.Warnf("保存单词 %s 的记忆卡失败: %v", card.Word, err)
	}
	logging.Infof("跳过本次复习: %s（推迟到 %s）", card.Word, card.DueAt.Format("15:04:05"))
	a.mu.Lock()
	if a.session == nil {
		a.mu.Unlock()
		return false
	}
	return a.advanceToNextWordLocked()
}

// syncQuizWithStore 检查当前复习组的单词是否已被删除或重命名，若是则取消整组复习。
// 参数：无。
// 返回：无；取消时向前端发送 quiz:cancel。
func (a *App) syncQuizWithStore() {
	a.mu.Lock()
	if a.session == nil {
		a.mu.Unlock()
		return
	}
	words := make([]string, 0, len(a.session.cards))
	for _, card := range a.session.cards {
		words = append(words, card.Word)
	}
	a.mu.Unlock()

	missing := false
	for _, word := range words {
		entry, err := a.store.GetWord(word)
		if err == nil && entry == nil {
			missing = true
			break
		}
	}
	if !missing {
		return
	}
	a.mu.Lock()
	hadSession := a.session != nil
	a.session = nil
	a.mu.Unlock()
	if hadSession {
		logging.Infof("复习组中的单词已被删除或重命名，取消当前复习")
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "quiz:cancel")
		}
	}
}

// cancelQuizContainingWord 在编辑或删除单词时检查并取消包含该词的当前复习组。
// 参数 word 为发生变化的单词。
// 返回：该词在当前复习组中并已取消时为 true，否则为 false。
func (a *App) cancelQuizContainingWord(word string) bool {
	a.mu.Lock()
	if a.session == nil {
		a.mu.Unlock()
		return false
	}
	found := false
	for _, card := range a.session.cards {
		if card.Word == word {
			found = true
			break
		}
	}
	if found {
		a.session = nil
	}
	a.mu.Unlock()
	if found && a.ctx != nil {
		runtime.EventsEmit(a.ctx, "quiz:cancel")
	}
	return found
}

// GetReviewOverview 返回复习计划页所需的阶段数据、词数统计和下一组待复习信息。
// 参数：无。
// 返回：复习概览；数据库查询失败时返回错误。
func (a *App) GetReviewOverview() (ReviewOverview, error) {
	overview := ReviewOverview{
		Stages:  ebbinghaus.Stages(),
		PetName: petDisplayName,
	}
	if a.store == nil {
		return overview, nil
	}
	now := time.Now()
	stats, err := a.store.GetCardStats()
	if err != nil {
		return overview, err
	}
	overview.TotalWords = stats.TotalWords
	overview.MasteredWords = stats.MasteredWords

	plan, err := a.buildReviewPlan(now)
	if err != nil {
		return overview, err
	}
	if batch := plan.nextReviewBatch(); batch != nil {
		overview.NextReviewAt = batch.reviewAt.Unix()
		overview.DueWords = len(batch.cards)
	}
	return overview, nil
}

// formatOverdueDuration 把过期时长格式化成答题卡上的简短中文。
func formatOverdueDuration(d time.Duration) string {
	if d < time.Minute {
		return "不到 1 分钟"
	}
	minutes := int(d / time.Minute)
	if minutes < 60 {
		return fmt.Sprintf("%d 分钟", minutes)
	}
	hours := minutes / 60
	remainMinutes := minutes % 60
	if hours < 24 {
		if remainMinutes > 0 {
			return fmt.Sprintf("%d 小时 %d 分钟", hours, remainMinutes)
		}
		return fmt.Sprintf("%d 小时", hours)
	}
	days := hours / 24
	remainHours := hours % 24
	if remainHours > 0 {
		return fmt.Sprintf("%d 天 %d 小时", days, remainHours)
	}
	return fmt.Sprintf("%d 天", days)
}
