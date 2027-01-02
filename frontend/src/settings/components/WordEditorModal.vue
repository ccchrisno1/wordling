<script setup>
import { computed, inject, nextTick, onBeforeUnmount, onMounted, reactive, ref } from 'vue'

import { backend, errorText, speak } from '../../shared/wails'
import {
  parseDefinitionGroups,
  parseFormItems,
  parseTagItems,
  parseTranslationGroups,
  serializeDefinitionGroups,
  serializeFormItems,
  serializeTagItems,
  serializeTranslationGroups,
} from '../wordFields'
import AppIcon from './AppIcon.vue'
import ChipEditor from './ChipEditor.vue'
import SenseEditor from './SenseEditor.vue'

const props = defineProps({
  entry: { type: Object, default: null },
})
const emit = defineEmits(['close', 'saved'])

const showToast = inject('toast', () => {})

const original = props.entry ? props.entry.word : null
const isEdit = original !== null

const form = reactive({
  word: props.entry?.word || '',
  phonetic: props.entry?.phonetic || '',
})
const translationGroups = ref(parseTranslationGroups(props.entry?.translation || ''))
const definitionGroups = ref(parseDefinitionGroups(props.entry?.definition || ''))
const formItems = ref(parseFormItems(props.entry?.forms || ''))
const tagItems = ref(parseTagItems(props.entry?.tags || ''))
const tab = ref('translation')
const editing = ref(null)
const lookup = reactive({
  text: '',
  kind: '',
})
const saving = ref(false)
const wordEl = ref(null)
const senseEditorEl = ref(null)
const definitionEditorEl = ref(null)
const formsEditorEl = ref(null)
const tagsEditorEl = ref(null)

let timer = null
let seq = 0

const FIELD_NAMES = {
  translation: '释义',
  definition: '英文释义',
  forms: '词形变化',
  tags: '标签',
}

const phonetic = computed(() => {
  const value = form.phonetic.trim().replace(/^\/+|\/+$/g, '')
  return value ? `/${value}/` : '—'
})
const translationText = computed(() => serializeTranslationGroups(translationGroups.value))
const definitionText = computed(() => serializeDefinitionGroups(definitionGroups.value))

function setStatus(message, kind = '') {
  lookup.text = message || ''
  lookup.kind = kind
}

function clearDict() {
  form.phonetic = ''
  translationGroups.value = []
  definitionGroups.value = []
  formItems.value = []
  tagItems.value = []
}

function setTab(value) {
  tab.value = value === 'definition' ? 'definition' : 'translation'
  editing.value = null
}

// focusEditor 将焦点放到当前字段的气泡输入框。
function focusEditor() {
  nextTick(() => {
    if (editing.value === 'translation') senseEditorEl.value?.focus()
    else if (editing.value === 'definition') definitionEditorEl.value?.focus()
    else if (editing.value === 'forms') formsEditorEl.value?.focus()
    else if (editing.value === 'tags') tagsEditorEl.value?.focus()
  })
}

// toggleField 切换字段的编辑状态；进入释义或英文释义编辑时保证至少有一个词性分组。
function toggleField(field) {
  if (editing.value === field) {
    finishField()
    return
  }
  const groups = field === 'translation'
    ? translationGroups
    : field === 'definition' ? definitionGroups : null
  if (groups && !groups.value.length) {
    groups.value = [{ label: 'n.', meanings: [] }]
  }
  editing.value = field
  focusEditor()
}

function finishField() {
  editing.value = null
}

function pencilLabel(field) {
  return editing.value === field
    ? `完成编辑${FIELD_NAMES[field]}`
    : `编辑${FIELD_NAMES[field]}`
}

function cancelLookup() {
  clearTimeout(timer)
  timer = null
  seq += 1
}

// onInput 在输入停顿后查询本地词典；后续输入或关闭弹窗时丢弃旧结果。
function onInput(event) {
  if (isEdit) return
  clearTimeout(timer)
  const query = event.target.value.trim()
  const current = ++seq
  if (!query) {
    clearDict()
    editing.value = null
    setStatus('')
    return
  }
  setStatus('正在查询本地词典…')
  timer = setTimeout(async () => {
    if (current !== seq || isEdit || !backend) return
    try {
      const entry = await backend.LookupWord(query)
      if (current !== seq) return
      if (entry && entry.word) {
        form.phonetic = entry.phonetic || ''
        translationGroups.value = parseTranslationGroups(entry.translation || '')
        definitionGroups.value = parseDefinitionGroups(entry.definition || '')
        formItems.value = parseFormItems(entry.forms || '')
        tagItems.value = parseTagItems(entry.tags || '')
        editing.value = null
        setStatus('已匹配本地词典', 'ok')
      } else {
        clearDict()
        editing.value = null
        setStatus('本地词典未收录', 'warn')
      }
    } catch (error) {
      if (current === seq) {
        setStatus('查询本地词典失败：' + errorText(error), 'error')
      }
    }
  }, 350)
}

function onKeydown(event) {
  if (event.key !== 'Enter' || event.isComposing || event.keyCode === 229) return
  event.preventDefault()
  save()
}

function speakWord() {
  const word = form.word.trim()
  if (!word) {
    showToast('请先输入英文单词', 'error')
    return
  }
  const result = speak(word)
  if (result.ok) return
  showToast(result.reason === 'unsupported' ? '当前环境不支持系统朗读' : '朗读失败：' + errorText(result.reason), 'error')
}

// save 提交表单；成功后通知父组件关闭弹窗，失败时保留当前内容并提示。
async function save() {
  if (!backend || saving.value) return
  const word = form.word.trim()
  if (!word) {
    wordEl.value?.focus()
    showToast('请输入英文单词', 'error')
    return
  }
  const translation = translationText.value
  if (!translation) {
    showToast('请至少填写一条中文释义', 'error')
    return
  }
  saving.value = true
  try {
    await backend.SaveWordForm({
      originalWord: original === null ? '' : original,
      word,
      phonetic: form.phonetic.trim(),
      translation,
      definition: definitionText.value,
      forms: serializeFormItems(formItems.value),
      tags: serializeTagItems(tagItems.value),
    })
    cancelLookup()
    showToast(isEdit ? `已保存：${word}` : `已添加：${word}`)
    emit('saved')
  } catch (error) {
    console.warn('保存单词失败', error)
    showToast((isEdit ? '保存失败：' : '添加失败：') + errorText(error), 'error')
  } finally {
    saving.value = false
  }
}

function close() {
  if (saving.value) return
  emit('close')
}

function onEscape(event) {
  if (event.key === 'Escape') close()
}

onMounted(() => {
  document.addEventListener('keydown', onEscape)
  setTimeout(() => {
    const input = wordEl.value
    if (!input) return
    input.focus()
    if (isEdit) input.select()
  }, 30)
})

onBeforeUnmount(() => {
  document.removeEventListener('keydown', onEscape)
  cancelLookup()
})
</script>

<template>
  <div id="wordModal" class="modal" role="dialog" aria-modal="true" @mousedown.self="close">
    <div class="modal__dialog modal__dialog--word">
      <div class="modal__head">
        <h3 id="wordModalTitle">{{ isEdit ? '编辑单词' : '添加单词' }}</h3>
        <button class="modal__close" type="button" aria-label="关闭" @click="close">×</button>
      </div>
      <div class="modal__body">
        <div class="word-head">
          <label class="word-head__word">
            <span class="word-head__label">单词 <em>*</em></span>
            <input
              id="newWord"
              ref="wordEl"
              v-model="form.word"
              type="text"
              placeholder="输入英文单词"
              autocomplete="off"
              @input="onInput"
              @keydown="onKeydown"
            />
          </label>
          <div class="word-head__phonetic">
            <span class="word-head__label">音标</span>
            <div id="wordPhoneticArea" class="word-phonetic-area">
              <span class="word-phonetic-text">{{ phonetic }}</span>
              <button class="word-speak-btn" type="button" title="朗读单词" aria-label="朗读单词" @click="speakWord"><AppIcon name="speaker" /></button>
            </div>
          </div>
        </div>
        <div
          v-if="lookup.text"
          id="wordLookupStatus"
          class="word-lookup__status"
          :class="lookup.kind ? `word-lookup__status--${lookup.kind}` : ''"
        >{{ lookup.text }}</div>
        <div class="word-tabs" role="tablist" aria-label="释义类型">
          <button
            class="word-tab"
            :class="{ 'is-active': tab === 'translation' }"
            type="button"
            role="tab"
            :aria-selected="tab === 'translation'"
            @click="setTab('translation')"
          >释义</button>
          <button
            class="word-tab"
            :class="{ 'is-active': tab === 'definition' }"
            type="button"
            role="tab"
            :aria-selected="tab === 'definition'"
            @click="setTab('definition')"
          >英文释义</button>
        </div>
        <div id="wordDict" class="word-dict">
          <div class="word-def-panel">
            <div class="word-def-panel__content">
              <SenseEditor
                v-if="editing === 'translation' && tab === 'translation'"
                ref="senseEditorEl"
                v-model="translationGroups"
                @finish="finishField"
              />
              <SenseEditor
                v-else-if="editing === 'definition' && tab === 'definition'"
                ref="definitionEditorEl"
                v-model="definitionGroups"
                variant="block"
                placeholder="添加英文释义"
                aria-label="英文释义"
                @finish="finishField"
              />
              <template v-else-if="tab === 'translation'">
                <pre v-if="translationText" class="word-def-text">{{ translationText }}</pre>
                <span v-else class="dict-placeholder">暂无释义</span>
              </template>
              <template v-else>
                <pre v-if="definitionText" class="word-def-text">{{ definitionText }}</pre>
                <span v-else class="dict-placeholder">暂无英文释义</span>
              </template>
            </div>
            <button
              class="dict-pencil"
              type="button"
              :title="pencilLabel(tab)"
              :aria-label="pencilLabel(tab)"
              @click="toggleField(tab)"
            ><AppIcon :name="editing === tab ? 'check' : 'edit'" /></button>
          </div>

          <div class="word-section__title">词形变化</div>
          <div class="word-inline-section">
            <ChipEditor
              v-if="editing === 'forms'"
              ref="formsEditorEl"
              v-model="formItems"
              placeholder="添加词形变化"
              aria-label="词形变化"
              @finish="finishField"
            />
            <div v-else-if="formItems.length" class="word-chips">
              <span v-for="(item, index) in formItems" :key="index" class="word-tag">{{ item }}</span>
            </div>
            <span v-else class="dict-placeholder">暂无词形变化</span>
            <button
              class="dict-pencil"
              type="button"
              :title="pencilLabel('forms')"
              :aria-label="pencilLabel('forms')"
              @click="toggleField('forms')"
            ><AppIcon :name="editing === 'forms' ? 'check' : 'edit'" /></button>
          </div>

          <div class="word-section__title">标签</div>
          <div class="word-inline-section">
            <ChipEditor
              v-if="editing === 'tags'"
              ref="tagsEditorEl"
              v-model="tagItems"
              placeholder="添加标签"
              aria-label="标签"
              @finish="finishField"
            />
            <div v-else-if="tagItems.length" class="word-chips">
              <span v-for="(tag, index) in tagItems" :key="index" class="word-tag">{{ tag }}</span>
            </div>
            <span v-else class="dict-placeholder">暂无标签</span>
            <button
              class="dict-pencil"
              type="button"
              :title="pencilLabel('tags')"
              :aria-label="pencilLabel('tags')"
              @click="toggleField('tags')"
            ><AppIcon :name="editing === 'tags' ? 'check' : 'edit'" /></button>
          </div>
        </div>
      </div>
      <div class="modal__actions">
        <button class="btn btn--ghost" type="button" @click="close">取消</button>
        <button id="btnAddWord" class="btn btn--primary" type="button" :disabled="saving" @click="save">
          {{ isEdit ? '保存' : '添加' }}
        </button>
      </div>
    </div>
  </div>
</template>
