<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'
import { Events } from '@wailsio/runtime'
import { HotkeyUpdated, SyncUpdated } from '../bindings/events'
import { SyncService, type SyncOverview } from '../bindings/github.com/shia404/mhxy'
import AppIcon from './components/AppIcon.vue'

interface MenuItem {
  label: string
  to: string
  icon: string
}

type ToastTone = 'info' | 'success' | 'danger' | 'muted'

const route = useRoute()
const isPriceGroupOpen = ref(true)
const overview = ref<SyncOverview | null>(null)
const toast = ref<{ visible: boolean; message: string; tone: ToastTone }>({
  visible: false,
  message: '',
  tone: 'info',
})

let offSync: (() => void) | undefined
let offHotkey: (() => void) | undefined
let toastTimer: number | undefined

const priceMenuItems: MenuItem[] = [
  { label: '物价列表', to: '/price-management/list', icon: 'price-list' },
  { label: '同步记录', to: '/price-management/sync-history', icon: 'sync-history' },
  { label: '系统设置', to: '/price-management/settings', icon: 'settings' },
]

const currentTitle = computed(() => {
  const title = route.meta.title
  return typeof title === 'string' ? title : '物价列表'
})

const isPriceManagement = computed(() => route.path.startsWith('/price-management'))
const hotkeyLabel = computed(() => overview.value?.hotkey || 'Ctrl+Shift+S')

function toneForStatus(status: string): ToastTone {
  if (status === 'synced') return 'success'
  if (status.endsWith('_failed')) return 'danger'
  if (status === 'no_items') return 'muted'
  return 'info'
}

function showToast(status: string, message: string) {
  toast.value = {
    visible: true,
    message,
    tone: toneForStatus(status),
  }
  if (toastTimer) {
    window.clearTimeout(toastTimer)
  }
  toastTimer = window.setTimeout(() => {
    toast.value.visible = false
  }, 5000)
}

async function loadOverview() {
  try {
    overview.value = await SyncService.GetOverview()
  } catch (error) {
    console.error(error)
  }
}

onMounted(() => {
  void loadOverview()
  offSync = Events.On(SyncUpdated, (event) => {
    const data = event.data
    if (data?.message) {
      showToast(data.status, data.message)
    }
  })
  offHotkey = Events.On(HotkeyUpdated, (event) => {
    const hotkey = event.data?.hotkey
    if (!hotkey) return
    if (overview.value) {
      overview.value = {
        ...overview.value,
        hotkey,
        hotkeyRegistered: true,
        hotkeyError: '',
      }
    } else {
      void loadOverview()
    }
    showToast('synced', `截图快捷键已更新为 ${hotkey}`)
  })
})

onUnmounted(() => {
  offSync?.()
  offHotkey?.()
  if (toastTimer) {
    window.clearTimeout(toastTimer)
  }
})
</script>

<template>
  <div class="backdrop" aria-hidden="true"></div>

  <div class="shell">
    <aside class="sidebar">
      <div class="sidebar-brand">
        <img class="brand-logo" src="/favicon.svg" alt="" />
        <div class="brand-text">
          <strong class="brand-title">梦幻西游助手</strong>
          <span class="brand-subtitle">物价管理客户端</span>
        </div>
      </div>

      <nav class="sidebar-nav" aria-label="主菜单">
        <p class="nav-label">功能菜单</p>

        <div class="menu-group" :class="{ 'is-open': isPriceGroupOpen }">
          <button
            type="button"
            class="menu-group-trigger"
            :class="{ 'is-active': isPriceManagement }"
            :aria-expanded="isPriceGroupOpen"
            aria-controls="menu-price-management"
            @click="isPriceGroupOpen = !isPriceGroupOpen"
          >
            <AppIcon name="price-management" :size="18" />
            <span class="menu-group-label">物价管理</span>
            <AppIcon name="chevron" :size="15" class="menu-chevron" />
          </button>

          <div v-show="isPriceGroupOpen" id="menu-price-management" class="menu-children">
            <RouterLink v-for="item in priceMenuItems" :key="item.to" :to="item.to" class="menu-link">
              <AppIcon :name="item.icon" :size="16" />
              <span>{{ item.label }}</span>
            </RouterLink>
          </div>
        </div>
      </nav>

      <div class="sidebar-footer">
        <span class="sidebar-footer-dot" aria-hidden="true"></span>
        <div class="sidebar-footer-text">
          <span class="sidebar-footer-title">本地桌面客户端</span>
          <span class="sidebar-footer-subtitle">截图快捷键 <kbd class="footer-hotkey">{{ hotkeyLabel }}</kbd></span>
        </div>
      </div>
    </aside>

    <div class="workspace">
      <header class="workspace-header">
        <div class="breadcrumb" aria-label="面包屑">
          <span>物价管理</span>
          <span class="breadcrumb-sep" aria-hidden="true">/</span>
          <span class="breadcrumb-current" aria-current="page">{{ currentTitle }}</span>
        </div>

        <div class="stack-badge">
          <span class="stack-dot" aria-hidden="true"></span>
          Wails v3 · Vue 3 · TypeScript
        </div>
      </header>

      <main class="workspace-main">
        <RouterView v-slot="{ Component }">
          <Transition name="page" mode="out-in">
            <component :is="Component" />
          </Transition>
        </RouterView>
      </main>
    </div>
  </div>

  <Transition name="toast">
    <div v-if="toast.visible" class="sync-toast" :class="`tone-${toast.tone}`" role="status" aria-live="polite">
      <span class="sync-toast-dot" aria-hidden="true"></span>
      <span class="sync-toast-message">{{ toast.message }}</span>
    </div>
  </Transition>
</template>
