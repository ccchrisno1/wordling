import { createApp } from 'vue'

import App from './App.vue'
import { mountWithTheme } from '../shared/bootstrap'
import '../shared/theme.css'
import './pet.css'

void mountWithTheme(() => {
  createApp(App).mount('#app')
  console.log('wordling 桌宠前端已就绪')
})
