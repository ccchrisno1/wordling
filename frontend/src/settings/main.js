import { createApp } from 'vue'

import App from './App.vue'
import { mountWithTheme } from '../shared/bootstrap'
import '../shared/theme.css'
import './settings.css'

void mountWithTheme(() => {
  createApp(App).mount('#app')
  console.log('wordling 设置页前端已就绪')
})
