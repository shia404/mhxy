<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { Events } from '@wailsio/runtime'
import { SyncUpdated } from '../../bindings/events'
import { SyncService, type SyncBatchView, type SyncOverview } from '../../bindings/github.com/shia404/mhxy'
import AppIcon from '../components/AppIcon.vue'

type Tone = 'info' | 'success' | 'danger' | 'muted'

interface StatusMeta {
  label: string
  tone: Tone
}

const STATUS_META: Record<string, StatusMeta> = {
  processing: { label: '处理中', tone: 'info' },
  uploading: { label: '上传中', tone: 'info' },
  synced: { label: '已同步', tone: 'success' },
  upload_failed: { label: '上传失败', tone: 'danger' },
  recognition_failed: { label: '识别失败', tone: 'danger' },
  capture_failed: { label: '截图失败', tone: 'danger' },
  no_items: { label: '未识别到物品', tone: 'muted' },
}

const STALL_META: Record<string, StatusMeta> = {
  normal: { label: '普通摊位', tone: 'success' },
  buying: { label: '收购摊位', tone: 'info' },
  unknown: { label: '未知摊位', tone: 'muted' },
}

const numberFormatter = new Intl.NumberFormat('zh-CN')

const batches = ref<SyncBatchView[]>([])
const overview = ref<SyncOverview | null>(null)
const loading = ref(true)
const refreshing = ref(false)
const loadError = ref('')
const expandedIds = ref<Record<string, boolean>>({})
const retryingIds = ref<Record<string, boolean>>({})
const retryErrors = ref<Record<string, string>>({})

let expansionInitialized = false
let offSync: (() => void) | undefined
let refreshTimer: number | undefined

const hotkeyLabel = computed(() => overview.value?.hotkey || 'Ctrl+Shift+S')
const hotkeyReady = computed(() => overview.value?.hotkeyRegistered !== false)
const hotkeyDescription = computed(() => {
  if (overview.value && !overview.value.hotkeyRegistered) {
    return overview.value.hotkeyError || '全局快捷键未注册成功，请检查快捷键是否被其他程序占用。'
  }
  return '切换到梦幻西游摊位界面后按快捷键，自动截取前台窗口、识别摊位并写入飞书多维表格。同一物品按唯一索引合并价格区间，不删除线上记录。'
})

function normalizeError(error: unknown): string {
  if (error instanceof Error) return error.message
  if (typeof error === 'string') return error
  return '操作失败，请稍后重试'
}

function statusMeta(status: string): StatusMeta {
  return STATUS_META[status] ?? { label: status || '未知状态', tone: 'muted' }
}

function stallMeta(stallType: string): StatusMeta {
  return STALL_META[stallType] ?? STALL_META.unknown
}

function formatNumber(value: number): string {
  return numberFormatter.format(value)
}

function ensureInitialExpansion() {
  if (expansionInitialized || batches.value.length === 0) return
  expansionInitialized = true
  expandedIds.value = { [batches.value[0].id]: true }
}

async function loadHistory(showButtonSpinner = false) {
  if (showButtonSpinner) {
    refreshing.value = true
  }
  try {
    const [history, overviewResult] = await Promise.all([SyncService.GetHistory(), SyncService.GetOverview()])
    batches.value = history ?? []
    overview.value = overviewResult
    loadError.value = ''
    ensureInitialExpansion()
  } catch (error) {
    console.error(error)
    if (batches.value.length === 0) {
      loadError.value = normalizeError(error)
    }
  } finally {
    loading.value = false
    refreshing.value = false
  }
}

function scheduleRefresh() {
  if (refreshTimer) {
    window.clearTimeout(refreshTimer)
  }
  refreshTimer = window.setTimeout(() => {
    void loadHistory(false)
  }, 180)
}

function toggleExpanded(id: string) {
  expandedIds.value = {
    ...expandedIds.value,
    [id]: !expandedIds.value[id],
  }
}

async function retryUpload(batch: SyncBatchView) {
  if (retryingIds.value[batch.id]) return
  retryingIds.value = { ...retryingIds.value, [batch.id]: true }
  retryErrors.value = { ...retryErrors.value, [batch.id]: '' }
  try {
    await SyncService.RetryUpload(batch.id)
    await loadHistory(false)
  } catch (error) {
    console.error(error)
    retryErrors.value = {
      ...retryErrors.value,
      [batch.id]: normalizeError(error),
    }
  } finally {
    retryingIds.value = { ...retryingIds.value, [batch.id]: false }
  }
}

onMounted(() => {
  void loadHistory(false)
  offSync = Events.On(SyncUpdated, () => {
    scheduleRefresh()
  })
})

onUnmounted(() => {
  offSync?.()
  if (refreshTimer) {
    window.clearTimeout(refreshTimer)
  }
})
</script>

<template>
  <div class="page history-page">
    <header class="page-heading">
      <div>
        <p class="page-eyebrow">Sync History</p>
        <h1 class="page-title">同步记录</h1>
        <p class="page-description">记录每次快捷键截图的识别结果与飞书上传状态，历史仅保存在本地。</p>
      </div>
      <div class="heading-actions">
        <span class="page-tag">本地最近 100 条</span>
        <button type="button" class="ghost-button" :disabled="refreshing" @click="loadHistory(true)">
          <AppIcon name="refresh" :size="15" :class="{ spinning: refreshing }" />
          {{ refreshing ? '刷新中…' : '刷新' }}
        </button>
      </div>
    </header>

    <section class="hotkey-banner" :class="{ 'is-error': !hotkeyReady }">
      <div class="hotkey-copy">
        <span class="hotkey-icon" aria-hidden="true">
          <AppIcon name="camera" :size="19" />
        </span>
        <div>
          <p class="hotkey-title">{{ hotkeyReady ? '快捷键截图识别' : '快捷键未就绪' }}</p>
          <p class="hotkey-desc">{{ hotkeyDescription }}</p>
        </div>
      </div>
      <kbd class="hotkey-key">{{ hotkeyLabel }}</kbd>
    </section>

    <div v-if="loading" class="history-skeleton" aria-hidden="true">
      <div v-for="index in 3" :key="index" class="skeleton-card">
        <span class="skeleton-badge"></span>
        <span class="skeleton-line"></span>
        <span class="skeleton-count"></span>
      </div>
    </div>

    <section v-else-if="loadError && batches.length === 0" class="empty-card" aria-label="历史加载失败">
      <div class="empty-icon is-error" aria-hidden="true">
        <AppIcon name="alert" :size="30" :stroke-width="1.6" />
      </div>
      <h2 class="empty-title">同步记录读取失败</h2>
      <p class="empty-description">{{ loadError }}</p>
      <button type="button" class="ghost-button empty-retry" @click="loadHistory(true)">
        <AppIcon name="refresh" :size="15" />
        重新加载
      </button>
    </section>

    <section v-else-if="batches.length === 0" class="empty-card" aria-label="暂无同步记录">
      <div class="empty-icon" aria-hidden="true">
        <AppIcon name="sync-history" :size="30" :stroke-width="1.6" />
      </div>
      <h2 class="empty-title">暂无同步记录</h2>
      <p class="empty-description">
        切换到梦幻西游摊位窗口后按 <kbd class="inline-kbd">{{ hotkeyLabel }}</kbd>，识别完成后记录会出现在这里。
      </p>
      <span class="empty-hint">
        <AppIcon name="upload" :size="13" />
        同一物品自动合并价格区间，不删除线上数据
      </span>
    </section>

    <div v-else class="history-list">
      <article
        v-for="batch in batches"
        :key="batch.id"
        class="history-card"
        :class="[`tone-${statusMeta(batch.status).tone}`, { 'is-expanded': expandedIds[batch.id] }]"
      >
        <button
          type="button"
          class="history-summary"
          :aria-expanded="!!expandedIds[batch.id]"
          :aria-controls="`batch-${batch.id}`"
          @click="toggleExpanded(batch.id)"
        >
          <span class="status-badge" :class="`is-${statusMeta(batch.status).tone}`">
            <span class="status-dot" aria-hidden="true"></span>
            {{ statusMeta(batch.status).label }}
          </span>

          <span class="summary-main">
            <span class="summary-time">{{ batch.capturedAt }}</span>
            <span class="summary-sub">
              <span class="summary-id">{{ batch.id }}</span>
              <span v-if="batch.windowTitle" class="summary-window">· {{ batch.windowTitle }}</span>
            </span>
          </span>

          <span class="summary-counts">
            {{ batch.itemCount }} 条物品
            <span v-if="batch.stallCount > 0"> · {{ batch.stallCount }} 个摊位</span>
          </span>

          <AppIcon name="chevron" :size="16" class="summary-chevron" />
        </button>

        <div v-show="expandedIds[batch.id]" :id="`batch-${batch.id}`" class="history-detail">
          <div v-if="batch.errorMessage" class="detail-alert" role="alert">
            <AppIcon name="alert" :size="15" />
            <span>{{ batch.errorMessage }}</span>
          </div>

          <div v-if="batch.warnings" class="detail-warning">
            <span class="detail-warning-label">识别提示</span>
            <span>{{ batch.warnings }}</span>
          </div>

          <dl class="detail-meta">
            <div>
              <dt>区服</dt>
              <dd>{{ batch.server || '—' }}</dd>
            </div>
            <div>
              <dt>目标数据表</dt>
              <dd>{{ batch.targetSheet || '—' }}</dd>
            </div>
            <div>
              <dt>远端写入记录</dt>
              <dd>{{ batch.remoteRange || '—' }}</dd>
            </div>
            <div>
              <dt>上传尝试</dt>
              <dd>{{ batch.attemptCount }} 次</dd>
            </div>
            <div>
              <dt>完成时间</dt>
              <dd>{{ batch.completedAt || '—' }}</dd>
            </div>
          </dl>

          <div v-if="batch.items && batch.items.length > 0" class="items-table-wrap">
            <table class="items-table">
              <thead>
                <tr>
                  <th>物品名称</th>
                  <th>物品详情</th>
                  <th class="num">等级</th>
                  <th class="num">金额</th>
                  <th>摊位类型</th>
                  <th>摊位名称</th>
                  <th class="num">原始金额</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="item in batch.items" :key="`${batch.id}-${item.position}`">
                  <td class="item-name">{{ item.itemName }}</td>
                  <td class="muted-cell">{{ item.detail || '—' }}</td>
                  <td class="num">{{ item.level > 0 ? item.level : '—' }}</td>
                  <td class="num price-cell">{{ formatNumber(item.price) }}</td>
                  <td>
                    <span class="stall-badge" :class="`is-${stallMeta(item.stallType).tone}`">
                      {{ stallMeta(item.stallType).label }}
                    </span>
                  </td>
                  <td class="muted-cell">{{ item.stallName || '—' }}</td>
                  <td class="num muted-cell">{{ item.rawPrice || '—' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <p v-else class="no-items-note">本次没有可展示的识别物品。</p>

          <div v-if="batch.status === 'upload_failed'" class="detail-actions">
            <button
              type="button"
              class="retry-button"
              :disabled="!!retryingIds[batch.id]"
              @click="retryUpload(batch)"
            >
              <AppIcon name="refresh" :size="14" :class="{ spinning: !!retryingIds[batch.id] }" />
              {{ retryingIds[batch.id] ? '正在重试…' : '重试上传' }}
            </button>
            <span class="retry-hint">重新计算并写入这批识别结果对应的价格区间，不会删除线上记录。</span>
          </div>
          <p v-if="retryErrors[batch.id]" class="retry-error" role="alert">{{ retryErrors[batch.id] }}</p>
        </div>
      </article>
    </div>
  </div>
</template>

<style scoped>
.history-page {
  gap: 18px;
}

.heading-actions {
  display: flex;
  align-items: center;
  gap: 10px;
}

.ghost-button {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 7px 12px;
  border: 1px solid var(--border);
  border-radius: 9px;
  background: rgba(148, 163, 184, 0.06);
  color: #dbe7f5;
  font-size: 12.5px;
  font-weight: 600;
  cursor: pointer;
  transition:
    background 0.2s ease,
    border-color 0.2s ease,
    color 0.2s ease;
  --wails-draggable: no-drag;
}

.ghost-button:hover:not(:disabled) {
  border-color: rgba(94, 234, 212, 0.32);
  background: rgba(94, 234, 212, 0.1);
  color: #ccfbf1;
}

.ghost-button:disabled {
  opacity: 0.65;
  cursor: progress;
}

.ghost-button:focus-visible,
.history-summary:focus-visible,
.retry-button:focus-visible {
  outline: 2px solid rgba(94, 234, 212, 0.8);
  outline-offset: 2px;
}

.ghost-button .spinning,
.retry-button .spinning {
  animation: spin 1s linear infinite;
}

.hotkey-banner {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 18px;
  padding: 15px 18px;
  border: 1px solid rgba(94, 234, 212, 0.16);
  border-radius: 14px;
  background:
    linear-gradient(90deg, rgba(45, 212, 191, 0.08), rgba(99, 102, 241, 0.05)),
    rgba(14, 21, 37, 0.72);
}

.hotkey-banner.is-error {
  border-color: rgba(251, 113, 133, 0.28);
  background:
    linear-gradient(90deg, rgba(251, 113, 133, 0.1), rgba(99, 102, 241, 0.04)),
    rgba(14, 21, 37, 0.72);
}

.hotkey-copy {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  min-width: 0;
}

.hotkey-icon {
  display: grid;
  place-items: center;
  flex: none;
  width: 36px;
  height: 36px;
  border: 1px solid rgba(94, 234, 212, 0.22);
  border-radius: 10px;
  background: rgba(45, 212, 191, 0.1);
  color: #99f6e4;
}

.hotkey-banner.is-error .hotkey-icon {
  border-color: rgba(251, 113, 133, 0.25);
  background: rgba(251, 113, 133, 0.1);
  color: #fda4af;
}

.hotkey-title {
  margin: 0;
  color: #f1f5f9;
  font-size: 13.5px;
  font-weight: 630;
}

.hotkey-desc {
  margin: 4px 0 0;
  color: var(--muted);
  font-size: 12.5px;
  line-height: 1.6;
}

.hotkey-key,
.inline-kbd {
  display: inline-flex;
  align-items: center;
  padding: 3px 9px;
  border: 1px solid rgba(94, 234, 212, 0.25);
  border-bottom-width: 2px;
  border-radius: 7px;
  background: rgba(8, 13, 25, 0.7);
  color: #ccfbf1;
  font-family: var(--mono);
  font-size: 12px;
  font-weight: 600;
  white-space: nowrap;
}

.hotkey-key {
  flex: none;
  padding: 6px 12px;
  font-size: 12.5px;
  letter-spacing: 0.02em;
}

.inline-kbd {
  margin: 0 3px;
  vertical-align: baseline;
}

.history-list {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.history-card {
  overflow: hidden;
  border: 1px solid var(--border);
  border-radius: 15px;
  background: linear-gradient(180deg, rgba(20, 29, 49, 0.82), rgba(13, 19, 34, 0.84));
  box-shadow:
    0 14px 36px rgba(2, 6, 23, 0.28),
    inset 0 1px 0 rgba(255, 255, 255, 0.04);
  transition: border-color 0.2s ease;
}

.history-card.is-expanded {
  border-color: rgba(148, 163, 184, 0.24);
}

.history-summary {
  display: flex;
  align-items: center;
  gap: 14px;
  width: 100%;
  padding: 14px 16px;
  border: 0;
  background: transparent;
  text-align: left;
  cursor: pointer;
  --wails-draggable: no-drag;
}

.history-summary:hover {
  background: rgba(148, 163, 184, 0.035);
}

.status-badge {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  flex: none;
  min-width: 92px;
  padding: 5px 10px;
  border: 1px solid transparent;
  border-radius: 999px;
  font-size: 11.5px;
  font-weight: 600;
  line-height: 1.3;
  white-space: nowrap;
}

.status-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
  background: currentColor;
}

.status-badge.is-success {
  border-color: rgba(94, 234, 212, 0.22);
  background: rgba(45, 212, 191, 0.1);
  color: #99f6e4;
}

.status-badge.is-info {
  border-color: rgba(125, 211, 252, 0.22);
  background: rgba(56, 189, 248, 0.1);
  color: #bae6fd;
}

.status-badge.is-danger {
  border-color: rgba(251, 113, 133, 0.25);
  background: rgba(251, 113, 133, 0.1);
  color: #fda4af;
}

.status-badge.is-muted {
  border-color: var(--border);
  background: rgba(148, 163, 184, 0.07);
  color: var(--muted);
}

.summary-main {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.summary-time {
  color: #e8edf8;
  font-size: 13.5px;
  font-weight: 600;
}

.summary-sub {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
  color: var(--faint);
  font-size: 11.5px;
}

.summary-id {
  font-family: var(--mono);
  white-space: nowrap;
}

.summary-window {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.summary-counts {
  flex: none;
  color: var(--muted);
  font-size: 12px;
  white-space: nowrap;
}

.summary-chevron {
  flex: none;
  color: var(--faint);
  transition: transform 0.2s ease;
}

.history-card.is-expanded .summary-chevron {
  transform: rotate(180deg);
}

.history-detail {
  padding: 0 16px 16px;
  border-top: 1px solid var(--border-soft);
}

.detail-alert {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  margin-top: 13px;
  padding: 10px 12px;
  border: 1px solid rgba(251, 113, 133, 0.22);
  border-radius: 10px;
  background: rgba(251, 113, 133, 0.08);
  color: #fecdd3;
  font-size: 12.5px;
  line-height: 1.6;
  overflow-wrap: anywhere;
}

.detail-alert svg {
  flex: none;
  margin-top: 2px;
}

.detail-warning {
  display: flex;
  align-items: flex-start;
  gap: 9px;
  margin-top: 13px;
  padding: 9px 12px;
  border: 1px solid rgba(250, 204, 21, 0.16);
  border-radius: 10px;
  background: rgba(250, 204, 21, 0.055);
  color: #e7d8a8;
  font-size: 12px;
  line-height: 1.65;
  white-space: pre-line;
}

.detail-warning-label {
  flex: none;
  color: #fde68a;
  font-weight: 600;
}

.detail-meta {
  display: grid;
  grid-template-columns: repeat(5, minmax(0, 1fr));
  gap: 10px;
  margin: 14px 0 0;
}

.detail-meta > div {
  min-width: 0;
  padding: 9px 11px;
  border: 1px solid var(--border-soft);
  border-radius: 10px;
  background: rgba(148, 163, 184, 0.035);
}

.detail-meta dt {
  margin-bottom: 4px;
  color: var(--faint);
  font-size: 10.5px;
  letter-spacing: 0.04em;
}

.detail-meta dd {
  margin: 0;
  overflow: hidden;
  color: #cbd5e1;
  font-family: var(--mono);
  font-size: 11.5px;
  line-height: 1.5;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.items-table-wrap {
  margin-top: 14px;
  overflow-x: auto;
  border: 1px solid var(--border-soft);
  border-radius: 11px;
  background: rgba(8, 13, 25, 0.35);
}

.items-table {
  width: 100%;
  border-collapse: collapse;
  font-size: 12.5px;
}

.items-table th {
  padding: 9px 12px;
  border-bottom: 1px solid var(--border-soft);
  background: rgba(148, 163, 184, 0.045);
  color: var(--faint);
  font-size: 11px;
  font-weight: 600;
  letter-spacing: 0.04em;
  text-align: left;
  white-space: nowrap;
}

.items-table td {
  padding: 9px 12px;
  border-bottom: 1px solid rgba(148, 163, 184, 0.06);
  color: #dbe7f5;
  vertical-align: middle;
  white-space: nowrap;
}

.items-table tbody tr:last-child td {
  border-bottom: 0;
}

.items-table .num {
  text-align: right;
  font-family: var(--mono);
  font-variant-numeric: tabular-nums;
}

.items-table th.num {
  font-family: inherit;
}

.item-name {
  color: #f1f5f9 !important;
  font-weight: 600;
}

.price-cell {
  color: #99f6e4 !important;
  font-weight: 600;
}

.muted-cell {
  color: var(--muted) !important;
}

.stall-badge {
  display: inline-flex;
  align-items: center;
  padding: 3px 8px;
  border: 1px solid transparent;
  border-radius: 999px;
  font-size: 11px;
  font-weight: 600;
  line-height: 1.4;
}

.stall-badge.is-success {
  border-color: rgba(94, 234, 212, 0.2);
  background: rgba(45, 212, 191, 0.09);
  color: #99f6e4;
}

.stall-badge.is-info {
  border-color: rgba(125, 211, 252, 0.2);
  background: rgba(56, 189, 248, 0.09);
  color: #bae6fd;
}

.stall-badge.is-muted {
  border-color: var(--border);
  background: rgba(148, 163, 184, 0.07);
  color: var(--muted);
}

.no-items-note {
  margin: 14px 0 0;
  color: var(--faint);
  font-size: 12.5px;
}

.detail-actions {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  margin-top: 14px;
}

.retry-button {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  padding: 7px 12px;
  border: 1px solid rgba(251, 113, 133, 0.28);
  border-radius: 9px;
  background: rgba(251, 113, 133, 0.09);
  color: #fecdd3;
  font-size: 12.5px;
  font-weight: 600;
  cursor: pointer;
  transition:
    background 0.2s ease,
    border-color 0.2s ease;
  --wails-draggable: no-drag;
}

.retry-button:hover:not(:disabled) {
  border-color: rgba(251, 113, 133, 0.45);
  background: rgba(251, 113, 133, 0.15);
}

.retry-button:disabled {
  opacity: 0.65;
  cursor: progress;
}

.retry-hint {
  color: var(--faint);
  font-size: 11.5px;
  line-height: 1.5;
}

.retry-error {
  margin: 10px 0 0;
  color: #fda4af;
  font-size: 12px;
  line-height: 1.6;
  overflow-wrap: anywhere;
}

.empty-icon.is-error {
  border-color: rgba(251, 113, 133, 0.25);
  background: rgba(251, 113, 133, 0.1);
  color: #fda4af;
}

.empty-retry {
  position: relative;
  margin-top: 20px;
}

.history-skeleton {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.skeleton-card {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 18px 16px;
  border: 1px solid var(--border-soft);
  border-radius: 15px;
  background: rgba(20, 29, 49, 0.5);
}

.skeleton-badge,
.skeleton-line,
.skeleton-count {
  display: inline-block;
  border-radius: 8px;
  background: linear-gradient(
    90deg,
    rgba(148, 163, 184, 0.07) 25%,
    rgba(148, 163, 184, 0.14) 37%,
    rgba(148, 163, 184, 0.07) 63%
  );
  background-size: 400% 100%;
  animation: shimmer 1.4s ease infinite;
}

.skeleton-badge {
  width: 92px;
  height: 26px;
  border-radius: 999px;
}

.skeleton-line {
  flex: 1;
  height: 22px;
}

.skeleton-count {
  width: 110px;
  height: 18px;
}

@media (max-width: 860px) {
  .detail-meta {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }

  .summary-counts {
    display: none;
  }
}

@media (max-width: 640px) {
  .hotkey-banner {
    align-items: flex-start;
    flex-direction: column;
  }

  .history-summary {
    gap: 10px;
  }

  .detail-meta {
    grid-template-columns: 1fr;
  }
}
</style>
