<script setup>
import { computed, nextTick, ref } from 'vue'

import { POS_OPTIONS } from '../wordFields'
import ChipEditor from './ChipEditor.vue'

// SenseEditor 按词性分组编辑释义；每组包含一个词性选择和一组释义气泡。
const props = defineProps({
  modelValue: { type: Array, default: () => [] },
  placeholder: { type: String, default: '添加释义' },
  ariaLabel: { type: String, default: '释义' },
  variant: { type: String, default: 'pill' },
})
const emit = defineEmits(['update:modelValue', 'finish'])

const rootEl = ref(null)

const groups = computed(() => (Array.isArray(props.modelValue) ? props.modelValue : []))
const posOptions = computed(() => {
  const options = [{ value: '', label: '不限词性' }, ...POS_OPTIONS]
  const known = new Set(options.map((option) => option.value))
  for (const group of groups.value) {
    const value = String(group?.label || '').trim()
    if (known.has(value)) continue
    known.add(value)
    options.push({ value, label: value })
  }
  return options
})

function replaceGroup(index, nextGroup) {
  emit('update:modelValue', groups.value.map((group, i) => (i === index ? nextGroup : group)))
}

function setLabel(index, label) {
  replaceGroup(index, { ...groups.value[index], label })
}

function setMeanings(index, meanings) {
  replaceGroup(index, { ...groups.value[index], meanings })
}

function removeGroup(index) {
  emit('update:modelValue', groups.value.filter((_, i) => i !== index))
}

// addGroup 追加一个空词性分组，并把焦点放到新分组的释义输入框。
function addGroup() {
  emit('update:modelValue', [...groups.value, { label: 'n.', meanings: [] }])
  nextTick(() => {
    const inputs = rootEl.value?.querySelectorAll('.chip-editor__input')
    inputs?.[inputs.length - 1]?.focus()
  })
}

function onFinish() {
  emit('finish')
}

// focus 把焦点放到第一个分组的释义输入框。
function focus() {
  nextTick(() => {
    rootEl.value?.querySelector('.chip-editor__input')?.focus()
  })
}

defineExpose({ focus })
</script>

<template>
  <div ref="rootEl" class="sense-editor">
    <div v-for="(group, index) in groups" :key="index" class="sense-group">
      <select
        class="sense-group__pos"
        :value="group.label || ''"
        aria-label="词性"
        @change="setLabel(index, $event.target.value)"
      >
        <option v-for="option in posOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
      </select>
      <ChipEditor
        class="sense-group__meanings"
        :model-value="group.meanings || []"
        :placeholder="placeholder"
        :aria-label="ariaLabel"
        :variant="variant"
        @update:model-value="setMeanings(index, $event)"
        @finish="onFinish"
      />
      <button
        class="sense-group__remove"
        type="button"
        title="删除词性"
        aria-label="删除词性"
        @click="removeGroup(index)"
      >×</button>
    </div>
    <button class="sense-editor__add" type="button" @click="addGroup">＋ 添加词性</button>
  </div>
</template>
