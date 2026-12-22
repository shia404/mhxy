<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { SyncService, type SyncOverview } from '../../bindings/github.com/shia404/mhxy'
import AppIcon from '../components/AppIcon.vue'

type Tone = 'success' | 'danger' | 'muted' | 'info'

const MODIFIER_KEYS = new Set(['Control', 'Shift', 'Alt', 'Meta'])

interface IntegrationTile {
  label: string
  value: string
  hint: string
  tone: Tone
}

const syncOverview = ref<SyncOverview | null>(null)
const overviewError = ref('')

const hotkeyDraft = ref('')
const isRecording = ref(false)
const savingHotkey = ref(false)
const hotkeyError = ref('')
const hotkeySuccess = ref('')

const currentHotkey = computed(() => syncOverview.value?.hotkey || '')
const hotkeyDirty = computed(() => hotkeyDraft.value.trim() !== '' && hotkeyDraft.value.trim() !== currentHotkey.value)
const hotkeyReady = computed(() => syncOverview.value?.hotkeyRegistered === true)
const hotkeyHint = computed(() => {
  if (isRecording.value) {
    return '请按住 Ctrl / Alt / Shift 等修饰键并按下主键，或直接按 F1–F24；按 Esc 取消录入。'
  }
  if (overviewError.value) return overviewError.value
  if (!syncOverview.value) return '正在读取快捷键配置…'
  if (!syncOverview.value.hotkeyRegistered) {
    return syncOverview.value.hotkeyError || '快捷键未生效，请重新录入并保存。'
  }
  return '点击“录入快捷键”后按下新的组合键，例如 Ctrl+Shift+S 或 F8；保存后立即生效。'
})

const integrationTiles = computed<IntegrationTile[]>(() => {
  const current = syncOverview.value
  if (!current) {
    return [
      { label: '识别服务', value: '—', hint: overviewError.value || '尚未读取配置', tone: 'muted' },
      { label: '飞书多维表格', value: '—', hint: overviewError.value || '尚未读取配置', tone: 'muted' },
    ]
  }
  return [
    {
      label: '识别服务',
      value: current.deepSeekConfigured ? '已配置' : '未配置',
      hint: current.deepSeekConfigured ? '截图识别服务已就绪' : '尚未配置识别服务',
      tone: current.deepSeekConfigured ? 'success' : 'danger',
    },
    {
      label: '飞书多维表格',
      value: current.feishuConfigured ? '已配置' : '未配置',
      hint: current.feishuConfigured ? '按区服自动分表，同步服务已就绪' : '尚未配置飞书多维表格',
      tone: current.feishuConfigured ? 'success' : 'danger',
    },
  ]
})

function normalizeError(error: unknown): string {
  if (error instanceof Error) return error.message
  if (typeof error === 'string') return error
  return '操作失败，请稍后重试'
}

function normalizeHotkeyKey(event: KeyboardEvent): string | null {
  const code = event.code || ''
  if (/^Key[A-Z]$/.test(code)) return code.slice(3)
  if (/^Digit[0-9]$/.test(code)) return code.slice(5)
  if (/^F([1-9]|1[0-9]|2[0-4])$/.test(event.key)) return event.key.toUpperCase()

  const namedKeys: Record<string, string> = {
    ' ': 'Space',
    Spacebar: 'Space',
    Tab: 'Tab',
    Enter: 'Enter',
    Backspace: 'Backspace',
    Delete: 'Delete',
    Home: 'Home',
    End: 'End',
    PageUp: 'Page Up',
    PageDown: 'Page Down',
    ArrowUp: 'Up',
    ArrowDown: 'Down',
    ArrowLeft: 'Left',
    ArrowRight: 'Right',
  }
  if (namedKeys[event.key]) return namedKeys[event.key]
  if (event.key === '+') return 'Plus'
  if (event.key.length === 1 && event.key.trim() !== '') return event.key.toUpperCase()
  return null
}

function handleRecordKey(event: KeyboardEvent) {
  if (!isRecording.value) return
  event.preventDefault()
  event.stopPropagation()
  if (event.repeat) return

  if (event.key === 'Escape') {
    cancelRecording()
    return
  }
  if (MODIFIER_KEYS.has(event.key)) return

  const key = normalizeHotkeyKey(event)
  if (!key) {
    hotkeyError.value = '不支持该按键，请使用字母、数字、方向键、F1–F24 等组合键'
    return
  }

  const modifiers: string[] = []
  if (event.ctrlKey) modifiers.push('Ctrl')
  if (event.altKey) modifiers.push('Alt')
  if (event.shiftKey) modifiers.push('Shift')
  if (event.metaKey) modifiers.push('Super')

  const isFunctionKey = /^F\d{1,2}$/.test(key)
  if (modifiers.length === 0 && !isFunctionKey) {
    hotkeyError.value = '全局快捷键需要至少一个修饰键（Ctrl / Alt / Shift），或使用 F1–F24 功能键'
    return
  }

  hotkeyDraft.value = [...modifiers, key].join('+')
  hotkeyError.value = ''
  hotkeySuccess.value = ''
  stopRecording()
}

function stopRecording() {
  isRecording.value = false
  window.removeEventListener('keydown', handleRecordKey, true)
}

function cancelRecording() {
  stopRecording()
  hotkeyDraft.value = currentHotkey.value
  hotkeyError.value = ''
}

function startRecording() {
  if (savingHotkey.value) return
  if (isRecording.value) {
    cancelRecording()
    return
  }
  hotkeyError.value = ''
  hotkeySuccess.value = ''
  isRecording.value = true
  window.addEventListener('keydown', handleRecordKey, true)
}

async function saveHotkey() {
  if (isRecording.value || savingHotkey.value) return
  const value = hotkeyDraft.value.trim()
  if (!value) {
    hotkeyError.value = '请先录入新的快捷键组合'
    return
  }
  if (value === currentHotkey.value) return

  savingHotkey.value = true
  hotkeyError.value = ''
  hotkeySuccess.value = ''
  try {
    await SyncService.UpdateHotkey(value)
    await loadSyncOverview()
    hotkeyDraft.value = syncOverview.value?.hotkey || value
    hotkeySuccess.value = `快捷键已更新为 ${hotkeyDraft.value}，已立即生效`
  } catch (error) {
    console.error(error)
    hotkeyError.value = normalizeError(error)
  } finally {
    savingHotkey.value = false
  }
}

async function loadSyncOverview() {
  try {
    const next = await SyncService.GetOverview()
    syncOverview.value = next
    overviewError.value = ''
    if (!isRecording.value && (!hotkeyDirty.value || hotkeySuccess.value)) {
      hotkeyDraft.value = next.hotkey || ''
    }
  } catch (error) {
    console.error(error)
    syncOverview.value = null
    overviewError.value = normalizeError(error)
  }
}

onMounted(() => {
  void loadSyncOverview()
})

onUnmounted(() => {
  stopRecording()
})
</script>

<template>
  <div class="page settings-page">
    <header class="page-heading">
      <div>
        <p class="page-eyebrow">Settings</p>
        <h1 class="page-title">系统设置</h1>
        <p class="page-description">修改截图快捷键，查看同步服务的配置状态。</p>
      </div>
      <span class="page-tag">快捷键可修改</span>
    </header>

    <section class="settings-card sync-card" aria-label="快捷键与同步配置">
      <header class="card-header">
        <div>
          <p class="card-kicker">同步配置</p>
          <h2 class="card-title">快捷键与同步配置</h2>
        </div>
        <span class="pane-caption">
          <span class="pane-indicator is-ready" aria-hidden="true"></span>
          配置状态
        </span>
      </header>

      <div class="hotkey-editor" :class="{ 'is-recording': isRecording, 'is-dirty': hotkeyDirty }">
        <div class="hotkey-editor-main">
          <span class="integration-label">截图快捷键</span>
          <div class="hotkey-editor-row">
            <kbd class="hotkey-chip" :class="{ 'is-recording': isRecording }">
              {{ isRecording ? '请按下新的快捷键组合…' : hotkeyDraft || '—' }}
            </kbd>
            <span
              v-if="!isRecording"
              class="hotkey-state"
              :class="hotkeyDirty ? 'is-pending' : hotkeyReady ? 'is-ok' : 'is-error'"
            >
              <span
                class="pane-indicator"
                :class="hotkeyDirty ? '' : hotkeyReady ? 'is-ready' : 'is-error'"
                aria-hidden="true"
              ></span>
              {{ hotkeyDirty ? '未保存' : hotkeyReady ? '当前生效' : '未注册' }}
            </span>
          </div>
          <p class="hotkey-editor-hint">{{ hotkeyHint }}</p>
          <p v-if="hotkeyError" class="hotkey-feedback is-error" role="alert">{{ hotkeyError }}</p>
          <p v-if="hotkeySuccess" class="hotkey-feedback is-success" role="status">{{ hotkeySuccess }}</p>
        </div>

        <div class="hotkey-editor-actions">
          <button type="button" class="hotkey-button" :disabled="savingHotkey" @click="startRecording">
            <AppIcon :name="isRecording ? 'alert' : 'camera'" :size="15" />
            {{ isRecording ? '取消录入' : '录入快捷键' }}
          </button>
          <button
            type="button"
            class="hotkey-save-button"
            :disabled="!hotkeyDirty || isRecording || savingHotkey"
            :aria-busy="savingHotkey"
            @click="saveHotkey"
          >
            <AppIcon :name="savingHotkey ? 'refresh' : 'check'" :size="15" :class="{ spinning: savingHotkey }" />
            {{ savingHotkey ? '保存中…' : '保存快捷键' }}
          </button>
        </div>
      </div>

      <div class="integration-grid">
        <div
          v-for="tile in integrationTiles"
          :key="tile.label"
          class="integration-tile"
          :class="`tone-${tile.tone}`"
        >
          <span class="integration-label">{{ tile.label }}</span>
          <span class="integration-value">{{ tile.value }}</span>
          <span class="integration-hint" :title="tile.hint">{{ tile.hint }}</span>
        </div>
      </div>
    </section>

    <section class="settings-note">
      <span class="settings-note-icon" aria-hidden="true">
        <AppIcon name="settings" :size="15" />
      </span>
      <p>截图快捷键可在此录入并保存，保存后立即生效。同步服务密钥仅保存在本地配置中，不会显示在此页面。</p>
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

.sync-card {
  gap: 4px;
}

.sync-card .card-header {
  margin-bottom: 10px;
}

.hotkey-editor {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 18px;
  margin-bottom: 12px;
  padding: 14px 16px;
  border: 1px solid rgba(94, 234, 212, 0.16);
  border-radius: 13px;
  background:
    linear-gradient(90deg, rgba(45, 212, 191, 0.075), rgba(99, 102, 241, 0.045)),
    rgba(8, 13, 25, 0.35);
  transition:
    border-color 0.2s ease,
    background 0.2s ease;
}

.hotkey-editor.is-dirty {
  border-color: rgba(250, 204, 21, 0.28);
}

.hotkey-editor.is-recording {
  border-color: rgba(94, 234, 212, 0.42);
  background:
    linear-gradient(90deg, rgba(45, 212, 191, 0.13), rgba(99, 102, 241, 0.07)),
    rgba(8, 13, 25, 0.4);
}

.hotkey-editor-main {
  display: flex;
  flex: 1;
  flex-direction: column;
  gap: 8px;
  min-width: 0;
}

.hotkey-editor-row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
  min-width: 0;
}

.hotkey-chip {
  display: inline-flex;
  align-items: center;
  min-height: 36px;
  padding: 6px 13px;
  border: 1px solid rgba(94, 234, 212, 0.25);
  border-bottom-width: 2px;
  border-radius: 9px;
  background: rgba(8, 13, 25, 0.7);
  color: #ccfbf1;
  font-family: var(--mono);
  font-size: 15px;
  font-weight: 600;
  letter-spacing: 0.02em;
  white-space: nowrap;
}

.hotkey-chip.is-recording {
  border-style: dashed;
  border-color: rgba(94, 234, 212, 0.5);
  color: #99f6e4;
  font-family: inherit;
  font-size: 13px;
  font-weight: 500;
  letter-spacing: 0;
  animation: pulse 1.5s ease-in-out infinite;
}

.hotkey-state {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
  font-weight: 600;
  white-space: nowrap;
}

.hotkey-state.is-ok {
  color: #99f6e4;
}

.hotkey-state.is-pending {
  color: #fde68a;
}

.hotkey-state.is-error {
  color: #fda4af;
}

.hotkey-state.is-pending .pane-indicator {
  background: #fde68a;
}

.hotkey-editor-hint {
  margin: 0;
  color: var(--muted);
  font-size: 12px;
  line-height: 1.6;
}

.hotkey-feedback {
  margin: 0;
  font-size: 12px;
  font-weight: 600;
  line-height: 1.55;
  overflow-wrap: anywhere;
}

.hotkey-feedback.is-error {
  color: #fda4af;
}

.hotkey-feedback.is-success {
  color: #99f6e4;
}

.hotkey-editor-actions {
  display: flex;
  flex: none;
  flex-direction: column;
  gap: 8px;
  width: 132px;
  --wails-draggable: no-drag;
}

.hotkey-button,
.hotkey-save-button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 7px;
  width: 100%;
  padding: 8px 12px;
  border-radius: 9px;
  font-size: 12.5px;
  font-weight: 600;
  white-space: nowrap;
  cursor: pointer;
  transition:
    background 0.2s ease,
    border-color 0.2s ease,
    opacity 0.2s ease;
}

.hotkey-button {
  border: 1px solid var(--border);
  background: rgba(148, 163, 184, 0.06);
  color: #dbe7f5;
}

.hotkey-button:hover:not(:disabled) {
  border-color: rgba(94, 234, 212, 0.32);
  background: rgba(94, 234, 212, 0.1);
  color: #ccfbf1;
}

.hotkey-save-button {
  border: 1px solid rgba(94, 234, 212, 0.35);
  background: linear-gradient(135deg, rgba(45, 212, 191, 0.24), rgba(99, 102, 241, 0.2));
  color: #ccfbf1;
}

.hotkey-save-button:hover:not(:disabled) {
  border-color: rgba(94, 234, 212, 0.55);
  background: linear-gradient(135deg, rgba(45, 212, 191, 0.34), rgba(99, 102, 241, 0.28));
}

.hotkey-button:disabled,
.hotkey-save-button:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.hotkey-button:focus-visible,
.hotkey-save-button:focus-visible {
  outline: 2px solid rgba(94, 234, 212, 0.8);
  outline-offset: 2px;
}

.hotkey-button .spinning,
.hotkey-save-button .spinning {
  animation: spin 1s linear infinite;
}

.integration-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}

.integration-tile {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
  padding: 12px 14px;
  border: 1px solid var(--border-soft);
  border-radius: 12px;
  background: rgba(148, 163, 184, 0.035);
}

.integration-label {
  color: var(--faint);
  font-size: 10.5px;
  font-weight: 600;
  letter-spacing: 0.08em;
  text-transform: uppercase;
}

.integration-value {
  color: #f1f5f9;
  font-family: var(--mono);
  font-size: 15px;
  font-weight: 600;
  overflow-wrap: anywhere;
}

.integration-tile.tone-success .integration-value {
  color: #99f6e4;
}

.integration-tile.tone-danger .integration-value {
  color: #fda4af;
}

.integration-hint {
  color: var(--muted);
  font-size: 11.5px;
  line-height: 1.55;
  overflow-wrap: anywhere;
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

  .integration-grid {
    grid-template-columns: 1fr;
  }

  .hotkey-editor {
    align-items: stretch;
    flex-direction: column;
  }

  .hotkey-editor-actions {
    flex-direction: row;
    width: 100%;
  }

  .hotkey-button,
  .hotkey-save-button {
    flex: 1;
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
