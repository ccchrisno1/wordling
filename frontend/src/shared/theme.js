export const THEME_OPTIONS = [
  { value: 'light', label: '浅色' },
  { value: 'dark', label: '深色' },
  { value: 'system', label: '跟随系统' },
]

const THEME_STORAGE_KEY = 'wordling.theme'
const DEFAULT_THEME = 'light'
let currentPreference = DEFAULT_THEME
let mediaListenerBound = false

// normalizeThemePreference 把未知值回退为浅色，保证缓存或旧数据不会产生无效主题。
export function normalizeThemePreference(value) {
  const normalized = String(value ?? '').trim().toLowerCase()
  return THEME_OPTIONS.some((item) => item.value === normalized) ? normalized : DEFAULT_THEME
}

// getThemeOptionLabel 返回主题选项的中文名，用于提示信息。
export function getThemeOptionLabel(value) {
  const normalized = normalizeThemePreference(value)
  return THEME_OPTIONS.find((item) => item.value === normalized)?.label || '浅色'
}

function systemPrefersDark() {
  return typeof window.matchMedia === 'function'
    && window.matchMedia('(prefers-color-scheme: dark)').matches
}

// applyThemePreference 将主题偏好应用到根元素；跟随系统时按当前媒体查询结果解析出实际主题。
export function applyThemePreference(value, { persist = true } = {}) {
  const preference = normalizeThemePreference(value)
  currentPreference = preference
  const resolvedDark = preference === 'dark' || (preference === 'system' && systemPrefersDark())
  const root = document.documentElement
  root.dataset.theme = resolvedDark ? 'dark' : 'light'
  root.dataset.themePreference = preference
  if (persist) {
    try {
      window.localStorage.setItem(THEME_STORAGE_KEY, preference)
    } catch (error) {
      console.warn('保存主题缓存失败', error)
    }
  }
  return preference
}

function readCachedThemePreference() {
  try {
    return normalizeThemePreference(window.localStorage.getItem(THEME_STORAGE_KEY))
  } catch (error) {
    console.warn('读取主题缓存失败', error)
    return DEFAULT_THEME
  }
}

// initTheme 在应用挂载前先用本地缓存避免闪烁，并注册系统主题变化监听。
export function initTheme() {
  applyThemePreference(readCachedThemePreference(), { persist: false })
  if (!mediaListenerBound && typeof window.matchMedia === 'function') {
    const query = window.matchMedia('(prefers-color-scheme: dark)')
    const onSystemThemeChange = () => {
      if (currentPreference === 'system') {
        applyThemePreference('system', { persist: false })
      }
    }
    if (typeof query.addEventListener === 'function') {
      query.addEventListener('change', onSystemThemeChange)
    } else if (typeof query.addListener === 'function') {
      query.addListener(onSystemThemeChange)
    }
    mediaListenerBound = true
  }
  return currentPreference
}
