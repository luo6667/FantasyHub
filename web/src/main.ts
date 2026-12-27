import { createPinia } from 'pinia'
import { createApp } from 'vue'
import 'element-plus/es/components/input/style/css'
import AppLayout from './layouts/AppLayout.vue'
import { router } from './router'
import './styles/main.css'

createApp(AppLayout).use(createPinia()).use(router).mount('#app')
