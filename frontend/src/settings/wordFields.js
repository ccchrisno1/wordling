// 词性选项：选项值沿用 ECDICT 的词性标记，界面展示中文名。
export const POS_OPTIONS = [
  { value: 'n.', label: 'n. 名词' },
  { value: 'v.', label: 'v. 动词' },
  { value: 'vt.', label: 'vt. 及物动词' },
  { value: 'vi.', label: 'vi. 不及物动词' },
  { value: 'adj.', label: 'adj. 形容词' },
  { value: 'a.', label: 'a. 形容词' },
  { value: 'adv.', label: 'adv. 副词' },
  { value: 'ad.', label: 'ad. 副词' },
  { value: 'prep.', label: 'prep. 介词' },
  { value: 'pron.', label: 'pron. 代词' },
  { value: 'conj.', label: 'conj. 连词' },
  { value: 'num.', label: 'num. 数词' },
  { value: 'art.', label: 'art. 冠词' },
  { value: 'int.', label: 'int. 感叹词' },
  { value: 'interj.', label: 'interj. 感叹词' },
  { value: 'aux.', label: 'aux. 助动词' },
  { value: 'abbr.', label: 'abbr. 缩写' },
  { value: 'pref.', label: 'pref. 前缀' },
  { value: 'suf.', label: 'suf. 后缀' },
  { value: 'pl.', label: 'pl. 复数' },
  { value: 'det.', label: 'det. 限定词' },
  { value: 'vbl.', label: 'vbl. 动词' },
]

const POS_KEYS = new Set(POS_OPTIONS.map((item) => item.value))

function splitMeanings(text) {
  const seen = new Set()
  const meanings = []
  for (const part of String(text || '').split(/[,，;；]/)) {
    const value = part.trim()
    if (!value || seen.has(value)) continue
    seen.add(value)
    meanings.push(value)
  }
  return meanings
}

function parseSenseLine(line) {
  const original = String(line || '').trim()
  if (!original) return null
  let rest = original
  let consumed = 0

  let match = rest.match(/^\[[^\]]+\]\s*/)
  while (match) {
    consumed += match[0].length
    rest = rest.slice(match[0].length)
    match = rest.match(/^\[[^\]]+\]\s*/)
  }

  match = rest.match(/^([A-Za-z]{1,7})\.\s*/)
  while (match) {
    const key = `${match[1].toLowerCase()}.`
    if (!POS_KEYS.has(key)) break
    consumed += match[0].length
    rest = rest.slice(match[0].length)
    const separator = rest.match(/^[&/和]\s*/)
    if (!separator) break
    consumed += separator[0].length
    rest = rest.slice(separator[0].length)
    match = rest.match(/^([A-Za-z]{1,7})\.\s*/)
  }

  const meanings = splitMeanings(rest)
  if (!meanings.length) return null
  return { label: original.slice(0, consumed).trim(), meanings }
}

/**
 * parseTranslationGroups 把中文释义文本解析为可编辑的词性分组。
 * @param {string} text 原始释义文本，每行一个词性及若干以逗号/分号分隔的释义。
 * @returns {{ label: string, meanings: string[] }[]} 词性分组列表。
 */
export function parseTranslationGroups(text = '') {
  const groups = []
  for (const line of String(text || '').replace(/\r\n?/g, '\n').split('\n')) {
    const group = parseSenseLine(line)
    if (group) groups.push(group)
  }
  return groups
}

/**
 * serializeTranslationGroups 把词性分组还原为后端使用的释义文本。
 * @param {{ label?: string, meanings?: string[] }[]} groups 词性分组列表。
 * @returns {string} 每行一个词性及释义的文本。
 */
export function serializeTranslationGroups(groups = []) {
  return (Array.isArray(groups) ? groups : [])
    .map((group) => ({
      label: String(group?.label || '').trim(),
      meanings: splitMeanings((group?.meanings || []).join(',')),
    }))
    .filter((group) => group.meanings.length)
    .map((group) => `${group.label ? `${group.label} ` : ''}${group.meanings.join(', ')}`)
    .join('\n')
}

// WordNet/ECDICT 英文释义里会出现非标准的词性缩写，统一成界面可选的词性标记。
const DEFINITION_POS_ALIASES = {
  's.': 'adj.',
  'r.': 'adv.',
  r: 'adv.',
}

function parseDefinitionLine(line) {
  const original = String(line || '').trim()
  if (!original) return null
  const dotted = original.match(/^([A-Za-z]{1,7})\.\s+(.*)$/)
  if (dotted) {
    const key = `${dotted[1].toLowerCase()}.`
    const label = POS_KEYS.has(key) ? key : DEFINITION_POS_ALIASES[key] || ''
    if (label) return { label, meaning: dotted[2].trim() }
  }
  const bare = original.match(/^([A-Za-z])\s+(.+)$/)
  if (bare) {
    const label = DEFINITION_POS_ALIASES[bare[1].toLowerCase()] || ''
    if (label) return { label, meaning: bare[2].trim() }
  }
  return { label: '', meaning: original }
}

/**
 * parseDefinitionGroups 把英文释义文本解析为按词性分组的可编辑结构。
 * 每行英文释义独占一个气泡，不按逗号或分号拆分，避免拆坏完整句意。
 * @param {string} text 每行一条英文释义的文本，行首可带 n./v./a. 等词性标记。
 * @returns {{ label: string, meanings: string[] }[]} 词性分组列表；相同词性的行合并到同一组。
 */
export function parseDefinitionGroups(text = '') {
  const groups = []
  const byLabel = new Map()
  for (const raw of String(text || '').replace(/\r\n?/g, '\n').split('\n')) {
    const parsed = parseDefinitionLine(raw)
    if (!parsed || !parsed.meaning) continue
    let group = byLabel.get(parsed.label)
    if (!group) {
      group = { label: parsed.label, meanings: [] }
      byLabel.set(parsed.label, group)
      groups.push(group)
    }
    if (!group.meanings.includes(parsed.meaning)) group.meanings.push(parsed.meaning)
  }
  return groups
}

/**
 * serializeDefinitionGroups 把英文释义分组还原为每行一条、以词性开头的文本。
 * @param {{ label?: string, meanings?: string[] }[]} groups 词性分组列表。
 * @returns {string} 英文释义文本。
 */
export function serializeDefinitionGroups(groups = []) {
  const lines = []
  for (const group of Array.isArray(groups) ? groups : []) {
    const label = String(group?.label || '').trim()
    const seen = new Set()
    for (const item of Array.isArray(group?.meanings) ? group.meanings : []) {
      const meaning = String(item || '').trim()
      if (!meaning || seen.has(meaning)) continue
      seen.add(meaning)
      lines.push(label ? `${label} ${meaning}` : meaning)
    }
  }
  return lines.join('\n')
}

/**
 * parseFormItems 把词形变化文本拆为可编辑条目。
 * @param {string} text 以分号或换行分隔的词形变化文本。
 * @returns {string[]} 词形变化条目列表。
 */
export function parseFormItems(text = '') {
  return String(text || '')
    .replace(/\r\n?/g, '\n')
    .split(/[;；\n]+/)
    .map((item) => item.trim())
    .filter(Boolean)
}

/**
 * serializeFormItems 把词形变化条目还原为以中文分号分隔的文本。
 * @param {string[]} items 词形变化条目列表。
 * @returns {string} 词形变化文本。
 */
export function serializeFormItems(items = []) {
  return (Array.isArray(items) ? items : [])
    .map((item) => String(item || '').trim())
    .filter(Boolean)
    .join('；')
}

/**
 * parseTagItems 把标签文本拆为可编辑条目。
 * @param {string} text 以斜杠、逗号、分号或换行分隔的标签文本。
 * @returns {string[]} 去重后的标签列表。
 */
export function parseTagItems(text = '') {
  const seen = new Set()
  const tags = []
  for (const part of String(text || '').replace(/\r\n?/g, '\n').split(/[,，;；/\n]+/)) {
    const value = part.trim()
    if (!value || seen.has(value)) continue
    seen.add(value)
    tags.push(value)
  }
  return tags
}

/**
 * serializeTagItems 把标签条目还原为以斜杠分隔的文本。
 * @param {string[]} items 标签列表。
 * @returns {string} 标签文本。
 */
export function serializeTagItems(items = []) {
  return (Array.isArray(items) ? items : [])
    .map((item) => String(item || '').trim())
    .filter(Boolean)
    .join(' / ')
}
