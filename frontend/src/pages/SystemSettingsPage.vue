<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { AppService, type AppInfo } from '../../bindings/github.com/shia404/mhxy'
import AppIcon from '../components/AppIcon.vue'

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
  { label: '运行环境', value: info.value?.environment ?? '—' },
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
  <div class="page settings-page">
    <header class="page-heading">
      <div>
        <p class="page-eyebrow">Settings</p>
        <h1 class="page-title">系统设置</h1>
        <p class="page-description">查看应用与后端运行信息，后续的系统级配置项将在此管理。</p>
      </div>
      <span class="page-tag">只读运行信息</span>
    </header>

    <section class="settings-grid" aria-label="系统运行信息">
      <article class="settings-card connection-card">
        <div class="connection-orb" :class="`is-${state}`" aria-hidden="true">
          <AppIcon v-if="state === 'loading'" name="refresh" :size="24" class="orb-spinner" />
          <AppIcon v-else-if="state === 'ready'" name="check" :size="25" :stroke-width="2.1" />
          <AppIcon v-else name="alert" :size="25" />
        </div>

        <div class="connection-summary" role="status" aria-live="polite">
          <p class="card-kicker">后端连接</p>
          <h2 class="connection-title">{{ statusCopy.title }}</h2>
          <p class="connection-desc">{{ statusCopy.description }}</p>
        </div>

        <div class="connection-actions">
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
            <AppIcon name="refresh" :size="15" :class="{ spinning: state === 'loading' }" />
            {{ actionLabel }}
          </button>
        </div>
      </article>

      <article class="settings-card info-card">
        <header class="card-header">
          <div>
            <p class="card-kicker">运行信息</p>
            <h2 class="card-title">应用与运行环境</h2>
          </div>
          <span class="pane-caption">
            <span class="pane-indicator" :class="`is-${state}`" aria-hidden="true"></span>
            {{ paneCaption }}
          </span>
        </header>

        <dl class="info-list">
          <div v-for="row in infoRows" :key="row.label" class="info-row">
            <dt>{{ row.label }}</dt>
            <dd>
              <span v-if="state === 'loading'" class="skeleton" aria-hidden="true"></span>
              <span v-else class="info-value">{{ row.value }}</span>
            </dd>
          </div>
        </dl>
      </article>
    </section>

    <section class="settings-note">
      <span class="settings-note-icon" aria-hidden="true">
        <AppIcon name="settings" :size="15" />
      </span>
      <p>当前页面展示应用与运行环境的只读信息；后续系统级配置项将集中在此管理，敏感密钥仅保存在本地配置文件中。</p>
    </section>
  </div>
</template>

<style scoped>
.settings-page {
  gap: 18px;
}

.settings-grid {
  display: grid;
  grid-template-columns: minmax(238px, 0.8fr) minmax(0, 1.3fr);
  gap: 18px;
  align-items: stretch;
}

.settings-card {
  position: relative;
  display: flex;
  flex-direction: column;
  min-width: 0;
  padding: 20px 22px;
  overflow: hidden;
  border: 1px solid var(--border);
  border-radius: 18px;
  background: linear-gradient(180deg, rgba(20, 29, 49, 0.84), rgba(13, 19, 34, 0.84));
  box-shadow:
    0 20px 50px rgba(2, 6, 23, 0.35),
    inset 0 1px 0 rgba(255, 255, 255, 0.05);
  -webkit-backdrop-filter: blur(16px);
  backdrop-filter: blur(16px);
}

.settings-card > * {
  position: relative;
  z-index: 1;
}

.connection-card {
  background:
    radial-gradient(340px 220px at 0% 0%, rgba(45, 212, 191, 0.1), transparent 70%),
    linear-gradient(180deg, rgba(20, 29, 49, 0.84), rgba(13, 19, 34, 0.84));
}

.connection-card::after {
  content: "";
  position: absolute;
  right: -70px;
  bottom: -80px;
  width: 200px;
  height: 200px;
  border-radius: 50%;
  background: rgba(99, 102, 241, 0.08);
  filter: blur(30px);
  pointer-events: none;
}

.connection-orb {
  position: relative;
  display: grid;
  place-items: center;
  width: 54px;
  height: 54px;
  margin-bottom: 18px;
  border: 1px solid transparent;
  border-radius: 16px;
  transition:
    color 0.25s ease,
    background 0.25s ease,
    border-color 0.25s ease,
    box-shadow 0.25s ease;
}

.connection-orb.is-loading {
  color: #99f6e4;
  background: rgba(45, 212, 191, 0.1);
  border-color: rgba(94, 234, 212, 0.25);
}

.connection-orb.is-loading::before,
.connection-orb.is-loading::after {
  content: "";
  position: absolute;
  inset: -1px;
  border-radius: inherit;
  border: 1px solid rgba(94, 234, 212, 0.35);
  animation: ping 1.8s cubic-bezier(0, 0, 0.2, 1) infinite;
}

.connection-orb.is-loading::after {
  animation-delay: 0.6s;
}

.connection-orb.is-ready {
  color: var(--accent);
  background: linear-gradient(145deg, rgba(45, 212, 191, 0.2), rgba(16, 185, 129, 0.08));
  border-color: rgba(94, 234, 212, 0.35);
  box-shadow: 0 0 32px rgba(45, 212, 191, 0.16);
}

.connection-orb.is-error {
  color: #fda4af;
  background: rgba(251, 113, 133, 0.12);
  border-color: rgba(251, 113, 133, 0.3);
}

.orb-spinner {
  animation: spin 1s linear infinite;
}

.card-kicker {
  margin: 0 0 6px;
  color: var(--faint);
  font-size: 10.5px;
  font-weight: 600;
  letter-spacing: 0.14em;
  text-transform: uppercase;
}

.connection-title {
  margin: 0;
  color: #f1f5f9;
  font-size: 19px;
  font-weight: 630;
  letter-spacing: -0.01em;
}

.connection-desc {
  margin: 8px 0 0;
  min-height: 44px;
  color: var(--muted);
  font-size: 13px;
  line-height: 1.7;
  overflow-wrap: anywhere;
}

.connection-actions {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 12px;
  width: 100%;
  margin-top: auto;
  padding-top: 16px;
}

.error-hint {
  margin: 0;
  color: #fda4af;
  font-size: 12px;
  line-height: 1.65;
}

.error-hint code {
  padding: 1px 5px;
  border-radius: 5px;
  background: rgba(251, 113, 133, 0.12);
  font-family: var(--mono);
  font-size: 11.5px;
}

.refresh-button {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 8px 14px;
  border: 1px solid rgba(94, 234, 212, 0.25);
  border-radius: 10px;
  background: rgba(94, 234, 212, 0.08);
  color: #ccfbf1;
  font-size: 13px;
  font-weight: 600;
  cursor: pointer;
  transition:
    background 0.2s ease,
    border-color 0.2s ease,
    transform 0.2s ease;
  --wails-draggable: no-drag;
}

.refresh-button:hover:not(:disabled) {
  border-color: rgba(94, 234, 212, 0.4);
  background: rgba(94, 234, 212, 0.14);
  transform: translateY(-1px);
}

.refresh-button:active:not(:disabled) {
  transform: translateY(0);
}

.refresh-button:disabled {
  opacity: 0.7;
  cursor: progress;
}

.refresh-button:focus-visible {
  outline: 2px solid rgba(94, 234, 212, 0.8);
  outline-offset: 3px;
}

.refresh-button .spinning {
  animation: spin 1s linear infinite;
}

.card-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  margin-bottom: 10px;
}

.card-title {
  margin: 0;
  color: #f1f5f9;
  font-size: 16px;
  font-weight: 630;
  letter-spacing: -0.01em;
}

.pane-caption {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding-top: 2px;
  color: var(--faint);
  font-size: 11.5px;
  white-space: nowrap;
}

.pane-indicator {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: var(--faint);
}

.pane-indicator.is-loading {
  background: var(--accent);
  animation: pulse 1.4s ease-in-out infinite;
}

.pane-indicator.is-ready {
  background: var(--accent);
  box-shadow: 0 0 0 3px rgba(94, 234, 212, 0.12);
}

.pane-indicator.is-error {
  background: var(--danger);
  box-shadow: 0 0 0 3px rgba(251, 113, 133, 0.12);
}

.info-list {
  margin: 0;
}

.info-row {
  display: grid;
  grid-template-columns: 84px minmax(0, 1fr);
  align-items: center;
  gap: 14px;
  padding: 8px 0;
  border-bottom: 1px solid var(--border-soft);
}

.info-row:last-child {
  padding-bottom: 0;
  border-bottom: 0;
}

.info-row dt {
  color: var(--muted);
  font-size: 12.5px;
}

.info-row dd {
  display: flex;
  min-width: 0;
  margin: 0;
}

.info-value {
  display: inline-flex;
  align-items: center;
  max-width: 100%;
  padding: 3px 9px;
  border: 1px solid rgba(148, 163, 184, 0.09);
  border-radius: 7px;
  background: rgba(148, 163, 184, 0.07);
  color: #dbe7f5;
  font-family: var(--mono);
  font-size: 12px;
  line-height: 1.5;
  overflow-wrap: anywhere;
  -webkit-user-select: text;
  user-select: text;
}

.skeleton {
  display: inline-block;
  width: 96px;
  height: 25px;
  border-radius: 7px;
  background: linear-gradient(
    90deg,
    rgba(148, 163, 184, 0.08) 25%,
    rgba(148, 163, 184, 0.16) 37%,
    rgba(148, 163, 184, 0.08) 63%
  );
  background-size: 400% 100%;
  animation: shimmer 1.4s ease infinite;
}

.info-row:nth-child(1) .skeleton {
  width: 108px;
}

.info-row:nth-child(2) .skeleton {
  width: 64px;
}

.info-row:nth-child(3) .skeleton {
  width: 88px;
}

.info-row:nth-child(4) .skeleton {
  width: 78px;
}

.info-row:nth-child(6) .skeleton {
  width: 124px;
}

.settings-note {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  padding: 11px 14px;
  border: 1px solid var(--border-soft);
  border-radius: 12px;
  background: rgba(148, 163, 184, 0.035);
  color: var(--faint);
  font-size: 12px;
  line-height: 1.65;
}

.settings-note p {
  margin: 0;
}

.settings-note-icon {
  display: inline-flex;
  flex: none;
  margin-top: 1px;
  color: var(--accent);
}

@media (max-width: 860px) {
  .settings-grid {
    grid-template-columns: 1fr;
  }

  .connection-desc {
    min-height: 0;
  }

  .connection-actions {
    margin-top: 0;
    padding-top: 14px;
  }
}
</style>
