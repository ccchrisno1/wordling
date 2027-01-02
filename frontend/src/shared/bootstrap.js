import { applyThemePreference, initTheme } from './theme'
import { backend } from './wails'

// mountWithTheme 在挂载前先应用缓存主题，再使用后端保存的偏好覆盖，最后创建并挂载应用。
// 读取后端失败时保留缓存主题继续挂载，不让主题读取阻塞整个窗口。
export async function mountWithTheme(mount) {
  initTheme()
  if (backend && typeof backend.GetTheme === 'function') {
    try {
      applyThemePreference(await backend.GetTheme())
    } catch (error) {
      console.warn('读取主题设置失败', error)
    }
  }
  mount()
}
