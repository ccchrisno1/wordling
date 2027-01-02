<script setup>
import { computed, onBeforeUnmount, onMounted, provide, reactive, ref } from 'vue'

import { backend, errorText, onEvent } from '../shared/wails'
import AboutPanel from './components/AboutPanel.vue'
import AppSettingsPanel from './components/AppSettingsPanel.vue'
import PlanPanel from './components/PlanPanel.vue'
import WordsPanel from './components/WordsPanel.vue'

const tabs = [
  { id: 'plan', label: '复习计划' },
  { id: 'words', label: '单词库', badge: true },
  { id: 'app', label: '设置' },
  { id: 'about', label: '关于' },
]

const tab = ref('plan')
const body = ref(null)
const overview = reactive({
  stages: [],
  totalWords: 0,
  masteredWords: 0,
  nextReviewAt: 0,
  dueWords: 0,
  petName: '团子',
})
const toast = reactive({ visible: false, text: '', kind: 'ok' })
const version = ref('')
let timer = null
let offSettingsTab = () => {}

const wordCount = computed(() => Number(overview.totalWords) || 0)

// showToast 显示提示；text 为内容，kind 为 'error' 时使用错误样式。
function showToast(text, kind = 'ok') {
  clearTimeout(timer)
  toast.text = text
  toast.kind = kind
  toast.visible = true
  timer = setTimeout(() => {
    toast.visible = false
  }, 2600)
}

provide('toast', showToast)

// loadPlan 读取复习计划；失败时保留上次数据并提示错误。
async function loadPlan() {
  if (!backend) return
  try {
    const data = await backend.GetReviewOverview()
    overview.stages = Array.isArray(data && data.stages) ? data.stages : []
    overview.totalWords = Number(data && data.totalWords) || 0
    overview.masteredWords = Number(data && data.masteredWords) || 0
    overview.nextReviewAt = Number(data && data.nextReviewAt) || 0
    overview.dueWords = Number(data && data.dueWords) || 0
    overview.petName = (data && data.petName) || '团子'
  } catch (error) {
    console.warn('读取复习计划失败', error)
    showToast('读取复习计划失败：' + errorText(error), 'error')
  }
}

// selectTab 切换标签并重置滚动位置；计划页和关于页会刷新计划数据。
function selectTab(name) {
  tab.value = name
  if (body.value) body.value.scrollTop = 0
  if (name === 'plan' || name === 'about') loadPlan()
}

// consumeSettingsTab 读取后端保留的标签切换请求；请求可能早于事件监听注册而到达。
async function consumeSettingsTab() {
  if (!backend || typeof backend.ConsumeSettingsTab !== 'function') return
  try {
    const name = await backend.ConsumeSettingsTab()
    if (name && tabs.some((item) => item.id === name)) selectTab(name)
  } catch (error) {
    console.warn('读取设置标签请求失败', error)
  }
}

// loadAppVersion 读取应用版本号，固定在窗口页脚显示；失败时不影响设置页使用。
async function loadAppVersion() {
  if (!backend || typeof backend.GetAppVersion !== 'function') return
  try {
    const value = await backend.GetAppVersion()
    version.value = String(value || '').trim()
  } catch (error) {
    console.warn('读取应用版本号失败', error)
  }
}

onMounted(() => {
  offSettingsTab = onEvent('settings:tab-requested', consumeSettingsTab)
  consumeSettingsTab()
  loadAppVersion()
  loadPlan()
})

onBeforeUnmount(() => {
  clearTimeout(timer)
  offSettingsTab()
})
</script>

<template>
  <div id="settings" class="settings" role="dialog" aria-label="Wordling">
    <nav class="settings__tabs" role="tablist" aria-label="设置分类">
      <button
        v-for="item in tabs"
        :key="item.id"
        class="tab"
        :class="{ 'is-active': tab === item.id }"
        :data-tab="item.id"
        role="tab"
        :aria-selected="tab === item.id"
        @click="selectTab(item.id)"
      >
        {{ item.label }}
        <span v-if="item.badge" id="wordCount" class="tab__badge">{{ wordCount }}</span>
      </button>
    </nav>

    <div id="settingsBody" ref="body" class="settings__body">
      <PlanPanel v-show="tab === 'plan'" :overview="overview" @go-about="selectTab('about')" />
      <WordsPanel v-show="tab === 'words'" :active="tab === 'words'" @changed="loadPlan" />
      <AppSettingsPanel v-show="tab === 'app'" :active="tab === 'app'" />
      <AboutPanel v-show="tab === 'about'" :overview="overview" />
    </div>

    <footer class="settings__footer" aria-label="应用信息">
      <span class="settings__footer-name">Wordling</span>
      <span
        v-if="version"
        class="settings__footer-version"
        :aria-label="`版本 ${version}`"
      >v{{ version }}</span>
    </footer>

    <div
      id="settingsToast"
      class="settings__toast"
      :class="{ hidden: !toast.visible, 'settings__toast--error': toast.kind === 'error' }"
      role="status"
    >{{ toast.text }}</div>
  </div>
</template>
