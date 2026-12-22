<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Events } from '@wailsio/runtime'
import { ToastService } from '../../bindings/github.com/shia404/mhxy'

interface ToastState {
  visible: boolean
  thumbnail: string
  server: string
  itemCount: number
  status: string
  message: string
  tone: string
}

const state = ref<ToastState>({
  visible: false,
  thumbnail: '',
  server: '',
  itemCount: 0,
  status: '',
  message: '',
  tone: 'info',
})

const STATUS_LABELS: Record<string, string> = {
  processing: '识别中',
  uploading: '上传中',
  synced: '同步完成',
  upload_failed: '上传失败',
  recognition_failed: '识别失败',
  capture_failed: '截图失败',
  no_items: '未识别到物品',
}

const statusLabel = computed(() => STATUS_LABELS[state.value.status] ?? state.value.status)

function apply(next: Partial<ToastState> | null | undefined) {
  if (!next) return
  state.value = {
    visible: !!next.visible,
    thumbnail: next.thumbnail || '',
    server: next.server || '',
    itemCount: typeof next.itemCount === 'number' ? next.itemCount : 0,
    status: next.status || '',
    message: next.message || '',
    tone: next.tone || 'info',
  }
}

let offToast: (() => void) | undefined

onMounted(async () => {
  try {
    apply((await ToastService.GetState()) as unknown as ToastState)
  } catch (error) {
    console.error(error)
  }
  offToast = Events.On('toast:updated', (event: { data?: Partial<ToastState> }) => {
    apply(event?.data)
  })
})

onUnmounted(() => {
  offToast?.()
})
</script>

<template>
  <div class="toast-window" :class="[`tone-${state.tone}`, { 'is-hidden': !state.visible }]">
    <div class="toast-card">
      <div class="thumb-box">
        <img v-if="state.thumbnail" :src="state.thumbnail" alt="" class="thumb-img" />
        <div v-else class="thumb-placeholder">截图</div>
      </div>

      <div class="toast-content">
        <div class="toast-head">
          <span class="toast-dot" aria-hidden="true"></span>
          <span class="toast-server">{{ state.server || '正在识别区服…' }}</span>
        </div>

        <p class="toast-message">{{ state.message || '准备中…' }}</p>

        <div class="toast-meta">
          <span class="toast-count">{{ state.itemCount }} 条物品</span>
          <span class="toast-status">{{ statusLabel }}</span>
        </div>
      </div>
    </div>
  </div>
</template>

<style>
html.toast-window,
html.toast-window body,
html.toast-window #app {
  width: 100%;
  height: 100%;
  margin: 0;
  padding: 0;
  overflow: hidden;
  background: #0f172a;
}
</style>

<style scoped>
.toast-window {
  box-sizing: border-box;
  width: 100%;
  height: 100%;
  padding: 8px;
  background: #0f172a;
  font-family:
    'Microsoft YaHei UI', 'Microsoft YaHei', 'PingFang SC', system-ui, sans-serif;
  transition: opacity 0.18s ease;
  --accent: #38bdf8;
}

.toast-window.tone-success {
  --accent: #2dd4bf;
}

.toast-window.tone-danger {
  --accent: #fb7185;
}

.toast-window.tone-muted {
  --accent: #94a3b8;
}

.toast-window.is-hidden {
  opacity: 0;
}

.toast-card {
  box-sizing: border-box;
  display: flex;
  align-items: stretch;
  gap: 12px;
  width: 100%;
  height: 100%;
  padding: 10px;
  border: 1px solid color-mix(in srgb, var(--accent) 32%, #334155);
  border-radius: 12px;
  background:
    linear-gradient(135deg, color-mix(in srgb, var(--accent) 10%, transparent), transparent 55%),
    #111a2e;
  box-shadow: 0 10px 28px rgba(2, 6, 23, 0.45);
}

.thumb-box {
  flex: none;
  width: 132px;
  height: 100%;
  overflow: hidden;
  border: 1px solid rgba(148, 163, 184, 0.2);
  border-radius: 8px;
  background: rgba(2, 6, 23, 0.55);
}

.thumb-img {
  display: block;
  width: 100%;
  height: 100%;
  object-fit: cover;
}

.thumb-placeholder {
  display: grid;
  place-items: center;
  width: 100%;
  height: 100%;
  color: #64748b;
  font-size: 12px;
}

.toast-content {
  display: flex;
  flex: 1;
  flex-direction: column;
  justify-content: space-between;
  min-width: 0;
  padding: 2px 2px 2px 0;
}

.toast-head {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
}

.toast-dot {
  flex: none;
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background: var(--accent);
  box-shadow: 0 0 0 3px color-mix(in srgb, var(--accent) 18%, transparent);
}

.toast-server {
  overflow: hidden;
  color: #f1f5f9;
  font-size: 13.5px;
  font-weight: 700;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.toast-message {
  display: -webkit-box;
  margin: 4px 0;
  overflow: hidden;
  color: #cbd5e1;
  font-size: 12px;
  line-height: 1.5;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
}

.toast-meta {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 11.5px;
}

.toast-count {
  color: var(--accent);
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}

.toast-status {
  padding: 2px 8px;
  border: 1px solid color-mix(in srgb, var(--accent) 28%, transparent);
  border-radius: 999px;
  background: color-mix(in srgb, var(--accent) 10%, transparent);
  color: var(--accent);
  font-weight: 600;
  white-space: nowrap;
}
</style>
