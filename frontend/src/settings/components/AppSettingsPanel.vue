<script setup>
import { computed, inject, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'

import {
  applyThemePreference,
  getThemeOptionLabel,
  normalizeThemePreference,
  THEME_OPTIONS,
} from '../../shared/theme'
import { backend, errorText } from '../../shared/wails'
import { useHotkeys } from '../composables/useHotkeys'
import { useUpdater } from '../composables/useUpdater'
import UpdateDialog from './UpdateDialog.vue'

const props = defineProps({
  active: { type: Boolean, default: false },
})

const showToast = inject('toast', () => {})
const {
  checking,
  visible,
  phase,
  info,
  error: updateError,
  progress,
  busy,
  check,
  show,
  hide,
  download,
  cancel,
  install,
} = useUpdater(showToast)

const settings = reactive({
  version: '',
  autoStart: false,
  doNotDisturb: false,
  gameDetected: false,
  theme: 'light',
  proxy: {
    enabled: false,
    url: '',
  },
  hotkeys: [],
})
const loaded = ref(false)
const autoSaving = ref(false)
const dndSaving = ref(false)
const themeSaving = ref(false)
const proxySaving = ref(false)
const proxyDraft = ref('')
const proxyDirty = ref(false)
let pollTimer = null
let reloadSeq = 0

const dndHint = computed(() => (
  settings.gameDetected
    ? '检测到游戏，已自动开启'
    : ''
))
const updateLabel = computed(() => {
  if (checking.value) return '检查中…'
  if (phase.value === 'downloading') return '下载中…'
  if (phase.value === 'verifying') return '校验中…'
  if (phase.value === 'installing') return '安装中…'
  if (info.value && info.value.hasUpdate) {
    return phase.value === 'downloaded' ? '安装更新' : '查看更新'
  }
  return '检查更新'
})
const versionText = computed(() => {
  const current = settings.version || '未知'
  if (checking.value) return `当前版本 ${current}，正在检查更新…`
  const item = info.value
  if (!item || !item.hasUpdate) return `当前版本 ${current}`
  if (phase.value === 'downloaded') return `当前版本 ${current}，v${item.latestVersion} 更新包已下载`
  if (phase.value === 'installing') return `当前版本 ${current}，正在启动安装程序…`
  if (phase.value === 'downloading' || phase.value === 'verifying') {
    return `当前版本 ${current}，正在下载 v${item.latestVersion}`
  }
  return `当前版本 ${current}，发现 v${item.latestVersion}`
})

// reload 读取设置并更新页面状态；请求失败时抛出错误。
async function reload() {
  if (!backend) return
  const seq = ++reloadSeq
  const result = await backend.GetAppSettings()
  if (seq !== reloadSeq) return
  settings.version = (result && result.version) || ''
  settings.autoStart = !!(result && result.autoStart)
  settings.doNotDisturb = !!(result && result.doNotDisturb)
  settings.gameDetected = !!(result && result.gameDetected)
  settings.theme = normalizeThemePreference(result && result.theme)
  const proxy = (result && result.proxy) || {}
  settings.proxy.enabled = !!proxy.enabled
  settings.proxy.url = typeof proxy.url === 'string' ? proxy.url : ''
  if (!proxyDirty.value) proxyDraft.value = settings.proxy.url
  settings.hotkeys = Array.isArray(result && result.hotkeys) ? result.hotkeys : []
  loaded.value = true
}

// reloadSafe 重新读取设置，失败时提示；用于初始化和手动切换标签。
function reloadSafe() {
  return reload().catch((error) => {
    console.warn('刷新软件设置失败', error)
    showToast('刷新设置失败：' + errorText(error), 'error')
  })
}

// reloadQuiet 重新读取设置，失败时只记录日志；用于轮询。
function reloadQuiet() {
  return reload().catch((error) => {
    console.warn('刷新软件设置失败', error)
  })
}

// onAutoStart 保存开机自启开关，失败时恢复原状态。
async function onAutoStart(event) {
  if (!backend) return
  const enabled = event.target.checked
  autoSaving.value = true
  try {
    await backend.SetAutoStart(enabled)
    settings.autoStart = enabled
    showToast(enabled ? '已开启开机自启' : '已关闭开机自启')
  } catch (error) {
    event.target.checked = !enabled
    console.warn('开机自启设置失败', error)
    showToast('开机自启设置失败：' + errorText(error), 'error')
  } finally {
    autoSaving.value = false
  }
}

// onDnd 保存勿扰模式开关，失败时恢复原状态。
async function onDnd(event) {
  if (!backend) return
  const enabled = event.target.checked
  dndSaving.value = true
  try {
    await backend.SetDoNotDisturb(enabled)
    showToast(enabled ? '已开启勿扰模式' : '已关闭勿扰模式')
    await reload()
  } catch (error) {
    event.target.checked = !enabled
    console.warn('勿扰模式设置失败', error)
    showToast('勿扰模式设置失败：' + errorText(error), 'error')
  } finally {
    dndSaving.value = false
  }
}

// onTheme 保存主题选择并立即应用到设置窗口；保存失败时恢复下拉框原值。
async function onTheme(event) {
  if (!backend || typeof backend.SetTheme !== 'function' || themeSaving.value) return
  const select = event.target
  const previous = settings.theme
  const next = normalizeThemePreference(select.value)
  reloadSeq++
  themeSaving.value = true
  try {
    await backend.SetTheme(next)
    settings.theme = next
    applyThemePreference(next)
    showToast(`主题已切换为“${getThemeOptionLabel(next)}”`)
  } catch (error) {
    select.value = previous
    console.warn('保存主题设置失败', error)
    showToast('切换主题失败：' + errorText(error), 'error')
  } finally {
    themeSaving.value = false
  }
}

// applyProxyResult 把后端返回的规范化代理配置同步到页面状态和输入框。
function applyProxyResult(config) {
  settings.proxy.enabled = !!(config && config.enabled)
  settings.proxy.url = config && typeof config.url === 'string' ? config.url : ''
  proxyDraft.value = settings.proxy.url
  proxyDirty.value = false
}

// onProxyToggle 切换本地代理开关；开启时使用当前输入地址，关闭时始终使用上次保存的有效地址。
async function onProxyToggle(event) {
  if (!backend || typeof backend.SetProxyConfig !== 'function' || proxySaving.value) return
  const enabled = event.target.checked
  const previous = settings.proxy.enabled
  reloadSeq++
  proxySaving.value = true
  try {
    const url = enabled ? proxyDraft.value : (settings.proxy.url || proxyDraft.value)
    const saved = await backend.SetProxyConfig({ enabled, url })
    applyProxyResult(saved)
    showToast(enabled ? '已开启本地代理' : '已关闭本地代理')
  } catch (error) {
    event.target.checked = previous
    console.warn('保存代理开关失败', error)
    showToast('保存代理设置失败：' + errorText(error), 'error')
  } finally {
    proxySaving.value = false
  }
}

// onSaveProxy 保存当前输入的代理地址，同时保留代理开关状态。
async function onSaveProxy() {
  if (!backend || typeof backend.SetProxyConfig !== 'function' || proxySaving.value) return
  reloadSeq++
  proxySaving.value = true
  try {
    const saved = await backend.SetProxyConfig({ enabled: settings.proxy.enabled, url: proxyDraft.value })
    applyProxyResult(saved)
    showToast('代理设置已保存')
  } catch (error) {
    console.warn('保存代理设置失败', error)
    showToast('保存代理设置失败：' + errorText(error), 'error')
  } finally {
    proxySaving.value = false
  }
}

// onUpdate 在已知更新时打开弹窗，否则发起检查。
function onUpdate() {
  if (info.value && info.value.hasUpdate) show()
  else check()
}

const {
  recording,
  saving,
  isRecording,
  rowStatus,
  buttonLabel,
  buttonClass,
  ariaLabel,
  start,
  reset,
} = useHotkeys(reload, showToast)

watch(
  () => props.active,
  (active) => {
    if (active) reloadSafe()
  },
)

onMounted(() => {
  reloadSafe()
  pollTimer = setInterval(() => {
    if (
      !props.active
      || dndSaving.value
      || autoSaving.value
      || themeSaving.value
      || proxySaving.value
      || recording.value
      || saving.value
    ) return
    reloadQuiet()
  }, 3000)
})

onBeforeUnmount(() => {
  clearInterval(pollTimer)
})
</script>

<template>
  <section class="tab-panel" data-panel="app" role="tabpanel">
    <div class="app-settings">
      <section class="settings-section" aria-labelledby="generalSettingsTitle">
        <div class="settings-section__head">
          <h3 id="generalSettingsTitle" class="settings-section__title">通用</h3>
        </div>
        <div class="settings-row">
          <span class="settings-row__label">开机自启</span>
          <label class="switch" aria-label="开机自启">
            <input
              id="autoStartToggle"
              type="checkbox"
              :checked="settings.autoStart"
              :disabled="!loaded || autoSaving"
              @change="onAutoStart"
            />
            <span class="switch__track"><span class="switch__thumb"></span></span>
          </label>
        </div>
        <div class="settings-row">
          <div class="settings-row__text">
            <span class="settings-row__label">勿扰模式</span>
            <span v-if="dndHint" id="doNotDisturbDescription" class="settings-row__hint">{{ dndHint }}</span>
          </div>
          <label class="switch" aria-label="勿扰模式">
            <input
              id="doNotDisturbToggle"
              type="checkbox"
              :checked="settings.doNotDisturb"
              :disabled="!loaded || settings.gameDetected || dndSaving"
              @change="onDnd"
            />
            <span class="switch__track"><span class="switch__thumb"></span></span>
          </label>
        </div>
        <div class="settings-row">
          <label class="settings-row__text" for="themeSelect">
            <span class="settings-row__label">主题</span>
            <span class="settings-row__hint">跟随系统时，随 Windows 的浅色 / 深色模式自动切换</span>
          </label>
          <select
            id="themeSelect"
            class="select-input"
            :value="settings.theme"
            :disabled="!loaded || themeSaving"
            @change="onTheme"
          >
            <option v-for="item in THEME_OPTIONS" :key="item.value" :value="item.value">
              {{ item.label }}
            </option>
          </select>
        </div>
        <div class="settings-row">
          <div class="settings-row__text">
            <span class="settings-row__label">版本更新</span>
            <span id="appVersionText" class="settings-row__hint">{{ versionText }}</span>
          </div>
          <button
            id="btnCheckUpdate"
            class="btn btn--soft btn--sm"
            type="button"
            :disabled="checking || busy"
            @click="onUpdate"
          >{{ updateLabel }}</button>
        </div>
      </section>

      <section class="settings-section" aria-labelledby="advancedSettingsTitle">
        <div class="settings-section__head">
          <h3 id="advancedSettingsTitle" class="settings-section__title">高级</h3>
        </div>
        <div class="settings-row">
          <div class="settings-row__text">
            <span class="settings-row__label">本地代理</span>
            <span class="settings-row__hint">版本检查和更新下载会经过此代理；关闭时按默认网络方式连接。</span>
          </div>
          <label class="switch" aria-label="使用本地代理">
            <input
              id="proxyEnabledToggle"
              type="checkbox"
              :checked="settings.proxy.enabled"
              :disabled="!loaded || proxySaving"
              @change="onProxyToggle"
            />
            <span class="switch__track"><span class="switch__thumb"></span></span>
          </label>
        </div>
        <div class="settings-row settings-row--proxy">
          <label class="settings-row__text" for="proxyUrlInput">
            <span class="settings-row__label">代理地址</span>
            <span class="settings-row__hint">支持 http / https / socks5，保存后对后续更新请求生效</span>
          </label>
          <div class="proxy-field">
            <input
              id="proxyUrlInput"
              v-model="proxyDraft"
              class="select-input proxy-input"
              type="text"
              inputmode="url"
              maxlength="256"
              placeholder="http://127.0.0.1:7890"
              autocomplete="off"
              spellcheck="false"
              :disabled="!loaded || proxySaving"
              @input="proxyDirty = true"
              @keydown.enter.prevent="onSaveProxy"
            />
            <button
              id="btnSaveProxy"
              class="btn btn--soft btn--sm"
              type="button"
              aria-label="保存代理地址"
              :disabled="!loaded || proxySaving"
              @click="onSaveProxy"
            >{{ proxySaving ? '保存中…' : '保存' }}</button>
          </div>
        </div>
      </section>

      <section class="settings-section" aria-labelledby="hotkeySettingsTitle">
        <div class="settings-section__head">
          <h3 id="hotkeySettingsTitle" class="settings-section__title">全局快捷键</h3>
          <button
            id="btnResetHotkeys"
            class="btn btn--soft btn--sm"
            type="button"
            :disabled="saving"
            @click="reset"
          >恢复默认</button>
        </div>
        <div id="hotkeyList" class="hotkey-list" aria-live="polite">
          <div v-if="!settings.hotkeys.length" class="hotkey-empty">暂无快捷键配置</div>
          <div
            v-for="item in settings.hotkeys"
            :key="item.action"
            class="hotkey-row"
            :data-action="item.action"
          >
            <div class="hotkey-row__text">
              <div class="hotkey-row__label">{{ item.label || '快捷键' }}</div>
              <div class="hotkey-row__status" :class="rowStatus(item).kind">
                {{ rowStatus(item).text }}
              </div>
            </div>
            <button
              class="hotkey-key"
              :class="buttonClass(item)"
              type="button"
              :disabled="saving"
              :title="isRecording(item) ? '按下新的组合键' : '点击重新录制'"
              :aria-label="ariaLabel(item)"
              @click.stop="start(item.action)"
            >{{ buttonLabel(item) }}</button>
          </div>
        </div>
      </section>
    </div>

    <UpdateDialog
      v-if="visible && info"
      :info="info"
      :phase="phase"
      :progress="progress"
      :error="updateError"
      @close="hide"
      @download="download"
      @cancel="cancel"
      @install="install"
    />
  </section>
</template>
