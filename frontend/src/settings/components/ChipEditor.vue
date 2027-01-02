<script setup>
import { nextTick, ref } from 'vue'

// ChipEditor 提供可增删的气泡列表编辑器；调用方通过 v-model 传入并接收字符串数组。
const props = defineProps({
  modelValue: { type: Array, default: () => [] },
  placeholder: { type: String, default: '' },
  ariaLabel: { type: String, default: '' },
  variant: { type: String, default: 'pill' },
})
const emit = defineEmits(['update:modelValue', 'finish'])

const draft = ref('')
const inputEl = ref(null)

function currentItems() {
  return Array.isArray(props.modelValue) ? props.modelValue : []
}

// addValue 把文本整理为一个新条目；空值或重复条目会被忽略。
function addValue(value) {
  const text = String(value || '').trim()
  if (!text) return false
  const items = currentItems()
  if (items.includes(text)) return false
  emit('update:modelValue', [...items, text])
  return true
}

// commit 把输入框里尚未提交的文本转为一个气泡。
function commit() {
  const text = draft.value.trim()
  if (!text) return
  addValue(text)
  draft.value = ''
}

// removeAt 删除指定位置的气泡。
function removeAt(index) {
  const items = currentItems()
  if (index < 0 || index >= items.length) return
  emit('update:modelValue', items.filter((_, i) => i !== index))
}

function onKeydown(event) {
  if (event.isComposing || event.keyCode === 229) return
  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    draft.value = ''
    emit('finish')
    return
  }
  if (event.key === 'Enter') {
    event.preventDefault()
    commit()
    return
  }
  if (event.key === 'Tab') {
    commit()
    return
  }
  if (event.key === 'Backspace' && !draft.value && currentItems().length) {
    event.preventDefault()
    removeAt(currentItems().length - 1)
  }
}

// focus 把焦点放回输入框（由父组件在打开字段编辑时调用）。
function focus() {
  nextTick(() => inputEl.value?.focus())
}

defineExpose({ focus })
</script>

<template>
  <div class="chip-editor" :class="`chip-editor--${variant}`" @click="inputEl?.focus()">
    <span v-for="(item, index) in modelValue" :key="`${index}-${item}`" class="chip">
      <span class="chip__text">{{ item }}</span>
      <button
        class="chip__remove"
        type="button"
        :title="`移除 ${item}`"
        :aria-label="`移除 ${item}`"
        @click.stop="removeAt(index)"
      >×</button>
    </span>
    <input
      ref="inputEl"
      v-model="draft"
      class="chip-editor__input"
      type="text"
      :placeholder="placeholder"
      :aria-label="ariaLabel || placeholder"
      autocomplete="off"
      @keydown="onKeydown"
      @blur="commit"
    />
  </div>
</template>
