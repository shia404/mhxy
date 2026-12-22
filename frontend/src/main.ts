import { createApp } from 'vue'
import App from './App.vue'
import ToastNotificationPage from './pages/ToastNotificationPage.vue'
import router from './router'
import './style.css'

if (new URLSearchParams(window.location.search).has('toast')) {
  document.documentElement.classList.add('toast-window')
  createApp(ToastNotificationPage).mount('#app')
} else {
  createApp(App).use(router).mount('#app')
}
