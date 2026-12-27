package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"wordling/internal/ecdict"
	"wordling/internal/logging"
	"wordling/internal/storage"
)

// dictionary 懒加载内置 ECDICT 词典（首次使用时解压到用户数据目录）。
// 参数：无。
// 返回：已打开的词典句柄；打开失败时返回错误。
func (a *App) dictionary() (*ecdict.Dictionary, error) {
	a.dictMu.Lock()
	defer a.dictMu.Unlock()
	if a.dict != nil {
		return a.dict, nil
	}
	dataDir := a.dataDir
	if dataDir == "" {
		dbFile, err := appDatabasePath()
		if err != nil {
			return nil, err
		}
		dataDir = filepath.Dir(dbFile)
	}
	dict, err := ecdict.Open(dataDir)
	if err != nil {
		return nil, err
	}
	a.dict = dict
	return dict, nil
}

// LookupWord 在本地 ECDICT 中查询单词并返回可自动填充的表单内容，不写入数据库。
// 参数 word 为要查询的英文单词，首尾空白会被忽略。
// 返回：匹配到的词条；空单词或未收录时返回零值，词典打开或查询失败时返回错误。
func (a *App) LookupWord(word string) (storage.WordEntry, error) {
	word = strings.TrimSpace(word)
	if word == "" {
		return storage.WordEntry{}, nil
	}
	dict, err := a.dictionary()
	if err != nil {
		logging.Warnf("打开本地 ECDICT 词典失败: %v", err)
		return storage.WordEntry{}, err
	}
	found, err := dict.Lookup(word)
	if err != nil {
		logging.Warnf("查询本地 ECDICT 词典失败: %v", err)
		return storage.WordEntry{}, err
	}
	if found == nil {
		return storage.WordEntry{}, nil
	}
	data := found.ToWordData()
	return storage.WordEntry{
		Word: found.Word, Phonetic: data.Phonetic, Accepted: data.Accepted, Pos: data.Pos, Detail: data.Detail,
		Translation: data.Translation, Definition: data.Definition, Forms: data.Forms, Tags: data.Tags,
	}, nil
}

// WordForm 是设置页词典式单词表单提交的数据。
type WordForm struct {
	OriginalWord string `json:"originalWord"`
	Word         string `json:"word"`
	Phonetic     string `json:"phonetic"`
	Translation  string `json:"translation"`
	Definition   string `json:"definition"`
	Forms        string `json:"forms"`
	Tags         string `json:"tags"`
}

// SaveWordForm 保存词典式单词表单；词性、可接受释义和详情由结构化字段重新计算。
// 参数 form 为设置页提交的单词表单，OriginalWord 为空表示新增。
// 返回：单词为空、缺少释义或保存失败时返回错误，否则返回 nil。
func (a *App) SaveWordForm(form WordForm) error {
	originalWord := strings.TrimSpace(form.OriginalWord)
	word := strings.TrimSpace(form.Word)
	if word == "" {
		return fmt.Errorf("单词不能为空")
	}
	data := ecdict.BuildData(word, form.Phonetic, form.Translation, form.Definition, form.Forms, form.Tags)
	if len(data.Accepted) == 0 {
		return fmt.Errorf("请至少填写一条包含中文释义的内容（例如：n. 苹果）")
	}
	entry := storage.WordEntry{
		Word: word, Phonetic: data.Phonetic, Accepted: data.Accepted, Pos: data.Pos, Detail: data.Detail,
		Translation: data.Translation, Definition: data.Definition, Forms: data.Forms, Tags: data.Tags,
	}
	if originalWord == "" {
		if err := a.store.UpsertWord(entry); err != nil {
			logging.Warnf("添加单词 %s 失败: %v", entry.Word, err)
			return err
		}
		logging.Infof("已保存单词: %s", entry.Word)
		return nil
	}
	if err := a.store.UpdateWord(originalWord, entry); err != nil {
		logging.Warnf("编辑单词 %s 失败: %v", originalWord, err)
		return err
	}
	if originalWord != entry.Word {
		a.cancelQuizContainingWord(originalWord)
	}
	logging.Infof("已编辑单词: %s -> %s", originalWord, entry.Word)
	return nil
}

// ImportWords 从 CSV 文件批量导入生词；格式为 word,accepted(/ 分隔同义词),pos,detail，首行为表头。
// 参数 csvPath 为 CSV 文件路径。
// 返回：成功导入的数量；文件打开或 CSV 解析失败时返回错误。
func (a *App) ImportWords(csvPath string) (int, error) {
	f, err := os.Open(csvPath)
	if err != nil {
		return 0, err
	}
	defer f.Close()

	r := csv.NewReader(f)
	rows, err := r.ReadAll()
	if err != nil {
		return 0, err
	}
	count := 0
	for i, row := range rows {
		if i == 0 || len(row) < 2 {
			continue
		}
		word := strings.TrimSpace(row[0])
		if word == "" {
			continue
		}
		accepted := splitCSV(row[1])
		if len(accepted) == 0 {
			logging.Warnf("导入跳过 %s: 没有释义", word)
			continue
		}
		pos, detail := "", ""
		if len(row) > 2 {
			pos = strings.TrimSpace(row[2])
		}
		if len(row) > 3 {
			detail = strings.TrimSpace(row[3])
		}
		if err := a.store.UpsertWord(storage.WordEntry{Word: word, Accepted: accepted, Pos: pos, Detail: detail}); err != nil {
			logging.Warnf("导入 %s 失败: %v", word, err)
			continue
		}
		count++
	}
	logging.Infof("CSV 导入完成: 成功 %d 个（%s）", count, csvPath)
	return count, nil
}

// ListWordsPage 返回全局单词列表的分页结果，并补充每行展示用的统一复习时间。
// 参数 search 为搜索词；masteryFilter 为掌握程度筛选；page 为页码；pageSize 为每页数量。
// 返回：分页结果；数据库查询或复习计划计算失败时返回错误。
func (a *App) ListWordsPage(search, masteryFilter string, page, pageSize int) (storage.WordPage, error) {
	if a.store == nil {
		size := storage.NormalizeWordPageSize(pageSize)
		return storage.WordPage{Items: []storage.WordItem{}, Page: 1, PageSize: size, TotalPages: 1}, nil
	}
	result, err := a.store.ListWordsPage(search, masteryFilter, page, pageSize)
	if err != nil || len(result.Items) == 0 {
		return result, err
	}
	now := time.Now()
	plan, err := a.buildReviewPlan(now)
	if err != nil {
		return result, err
	}
	displayByWord := nextReviewTimesByWord(plan)
	for i := range result.Items {
		if displayAt, ok := displayByWord[result.Items[i].Word]; ok {
			result.Items[i].NextReviewDisplay = displayAt
		}
	}
	return result, nil
}

// DeleteWord 从全局单词列表删除一个单词及其记忆卡，并取消包含它的当前复习组。
// 参数 word 为要删除的单词。
// 返回：单词为空或删除失败时返回错误，否则返回 nil。
func (a *App) DeleteWord(word string) error {
	word = strings.TrimSpace(word)
	if word == "" {
		return fmt.Errorf("单词不能为空")
	}
	if err := a.store.DeleteWord(word); err != nil {
		logging.Warnf("删除单词 %s 失败: %v", word, err)
		return err
	}
	a.cancelQuizContainingWord(word)
	logging.Infof("已删除单词: %s", word)
	return nil
}

// ResetWordsForRelearning 把指定单词的掌握程度清零，并从第一阶段（20 分钟后）重新开始复习。
// 参数 words 为需要重新学习的单词列表。
// 返回：实际重置的数量；数据库操作失败时返回错误。
func (a *App) ResetWordsForRelearning(words []string) (int, error) {
	n, err := a.store.ResetWordsForRelearning(words, time.Now())
	if err != nil {
		logging.Warnf("重置重新学习失败: %v", err)
		return 0, err
	}
	for _, word := range words {
		a.cancelQuizContainingWord(strings.TrimSpace(word))
	}
	if n > 0 {
		logging.Infof("已将 %d 个单词重置为重新学习", n)
	}
	return n, nil
}

// GetWordDetail 返回单词的详细说明，供答错后“看详情”使用。
// 参数 word 为要查询的单词。
// 返回：详情文本；单词不存在或读取失败时返回空字符串。
func (a *App) GetWordDetail(word string) (string, error) {
	entry, err := a.store.GetWord(word)
	if err != nil || entry == nil {
		return "", nil
	}
	return entry.Detail, nil
}

func splitCSV(s string) []string {
	parts := strings.FieldsFunc(s, func(r rune) bool {
		switch r {
		case ',', '，', '/':
			return true
		}
		return false
	})
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}
