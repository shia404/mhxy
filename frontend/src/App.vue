<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { AppService, type AppInfo } from '../bindings/github.com/shia404/mhxy'

type LoadState = 'loading' | 'ready' | 'error'

interface InfoRow {
  label: string
  value: string
}

const OS_LABELS: Record<string, string> = {
  windows: 'Windows',
  darwin: 'macOS',
  linux: 'Linux',
}

const state = ref<LoadState>('loading')
const info = ref<AppInfo | null>(null)
const errorMessage = ref('')

const platformLabel = computed(() => {
  const current = info.value
  if (!current) return '—'
  return `${OS_LABELS[current.os] ?? current.os} · ${current.arch}`
})

const infoRows = computed<InfoRow[]>(() => [
  { label: '应用名称', value: info.value?.name ?? '—' },
  { label: '应用版本', value: formatVersion(info.value?.version ?? '') },
  { label: 'Go 版本', value: info.value?.goVersion ?? '—' },
  { label: 'Wails 版本', value: formatVersion(info.value?.wailsVersion ?? '') },
  { label: '运行平台', value: platformLabel.value },
])

const statusCopy = computed(() => {
  switch (state.value) {
    case 'ready':
      return {
        title: 'Go 后端已连接',
        description: '服务调用成功，前后端通信正常。',
      }
    case 'error':
      return {
        title: 'Go 后端连接失败',
        description: errorMessage.value || '无法调用后端服务，请重试。',
      }
    default:
      return {
        title: '正在连接 Go 后端…',
        description: '正在读取应用与运行环境信息。',
      }
  }
})

const actionLabel = computed(() => (state.value === 'loading' ? '检测中…' : '重新检测'))
const paneCaption = computed(() => {
  if (state.value === 'ready') return '实时数据'
  if (state.value === 'error') return '不可用'
  return '读取中'
})

function formatVersion(version: string): string {
  if (!version) return '—'
  return version.startsWith('v') ? version : `v${version}`
}

async function loadAppInfo() {
  state.value = 'loading'
  errorMessage.value = ''

  try {
    info.value = await AppService.GetAppInfo()
    state.value = 'ready'
  } catch (error) {
    console.error(error)
    info.value = null
    errorMessage.value = error instanceof Error ? error.message : String(error)
    state.value = 'error'
  }
}

onMounted(loadAppInfo)
</script>

<template>
  <div class="backdrop" aria-hidden="true"></div>

  <div class="app">
    <header class="topbar">
      <div class="brand">
        <span class="brand-mark" aria-hidden="true">
          <svg viewBox="0 0 24 24" fill="none">
            <path d="M4 17V7.5L12 13l8-5.5V17" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round" />
            <circle cx="12" cy="13" r="1.4" fill="currentColor" />
          </svg>
        </span>
        <span class="brand-name">mhxy</span>
        <span class="brand-tag">Desktop Client</span>
      </div>

      <div class="stack-badge">
        <span class="stack-dot" aria-hidden="true"></span>
        Wails v3 · Vue 3 · TypeScript
      </div>
    </header>

    <main class="content">
      <section class="hero" aria-labelledby="page-title">
        <p class="eyebrow">Getting Started</p>
        <h1 id="page-title">mhxy <span class="accent">桌面客户端</span></h1>
        <p class="hero-copy">
          基于 Wails v3、Vue 3 与 TypeScript 的基础脚手架，通过类型安全的 Go 服务调用连接前后端。
        </p>
      </section>

      <section class="panel" aria-label="应用状态与运行信息">
        <div class="status-pane">
          <div class="status-orb" :class="`is-${state}`" aria-hidden="true">
            <svg v-if="state === 'loading'" class="orb-spinner" viewBox="0 0 24 24" fill="none">
              <path d="M12 3a9 9 0 1 0 9 9" stroke="currentColor" stroke-width="2" stroke-linecap="round" />
            </svg>
            <svg v-else-if="state === 'ready'" viewBox="0 0 24 24" fill="none">
              <path d="m5 12.5 4.2 4.2L19 7" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" />
            </svg>
            <svg v-else viewBox="0 0 24 24" fill="none">
              <circle cx="12" cy="12" r="9" stroke="currentColor" stroke-width="1.8" />
              <path d="M12 7.5v5.2" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" />
              <circle cx="12" cy="16.3" r="1.1" fill="currentColor" />
            </svg>
          </div>

          <div class="status-summary" role="status" aria-live="polite">
            <h2 class="status-title">{{ statusCopy.title }}</h2>
            <p class="status-desc">{{ statusCopy.description }}</p>
          </div>

          <div class="status-actions">
            <p v-if="state === 'error'" class="error-hint">
              请确认应用通过 <code>wails3 dev</code> 或构建后的客户端启动，然后重试。
            </p>
            <button
              type="button"
              class="refresh-button"
              :disabled="state === 'loading'"
              :aria-busy="state === 'loading'"
              @click="loadAppInfo"
            >
              <svg :class="{ spinning: state === 'loading' }" viewBox="0 0 24 24" fill="none" aria-hidden="true">
                <path d="M20 11a8 8 0 1 0-2.3 6.3M20 5v6h-6" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" />
              </svg>
              {{ actionLabel }}
            </button>
          </div>
        </div>

        <div class="info-pane">
          <div class="pane-header">
            <h2 class="pane-title">运行信息</h2>
            <span class="pane-caption">
              <span class="pane-indicator" :class="`is-${state}`" aria-hidden="true"></span>
              {{ paneCaption }}
            </span>
          </div>

          <dl class="info-list">
            <div v-for="row in infoRows" :key="row.label" class="info-row">
              <dt>{{ row.label }}</dt>
              <dd>
                <span v-if="state === 'loading'" class="skeleton" aria-hidden="true"></span>
                <span v-else class="info-value">{{ row.value }}</span>
              </dd>
            </div>
          </dl>
        </div>
      </section>
    </main>

    <footer class="footer">
      <span class="footer-repo">github.com/shia404/mhxy</span>
      <span class="footer-meta">Go 并发后端 · 类型安全绑定</span>
    </footer>
  </div>
</template>
