<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { Browser } from '@wailsio/runtime'
import { SyncService } from '../../bindings/github.com/shia404/mhxy'
import AppIcon from '../components/AppIcon.vue'

const bitableUrl = ref('')
const loading = ref(true)
const loadError = ref('')
const openError = ref('')

async function loadBitableUrl() {
  loading.value = true
  loadError.value = ''
  try {
    const overview = await SyncService.GetOverview()
    bitableUrl.value = (overview.bitableUrl || '').trim()
  } catch (error) {
    console.error(error)
    loadError.value = error instanceof Error ? error.message : String(error)
  } finally {
    loading.value = false
  }
}

async function openBitable() {
  if (!bitableUrl.value) return
  openError.value = ''
  try {
    await Browser.OpenURL(bitableUrl.value)
  } catch (error) {
    console.error(error)
    openError.value = error instanceof Error ? error.message : String(error)
  }
}

onMounted(() => {
  void loadBitableUrl()
})
</script>

<template>
  <div class="page">
    <header class="page-heading">
      <div>
        <p class="page-eyebrow">Price Management</p>
        <h1 class="page-title">物价列表</h1>
        <p class="page-description">物价数据由飞书多维表格按区服分表统一处理，客户端负责截图识别并按唯一索引更新价格区间。</p>
      </div>
      <span class="page-tag">多维表格处理</span>
    </header>

    <section class="empty-card" aria-label="物价列表说明">
      <div class="empty-icon" aria-hidden="true">
        <AppIcon name="price-list" :size="30" :stroke-width="1.6" />
      </div>
      <h2 class="empty-title">请在飞书多维表格查看物价信息</h2>
      <p class="empty-description">
        客户端会读取截图左上角区服并自动写入对应区服的数据表（如“畅玩服-梦幻西游”），再按 物品名称 + 等级 + 物品详情 归并价格：普通摊位更新摊位售卖最低价/最高价，收购摊位更新摊位收购最低价/最高价；相同物品在表中只保留一行。
      </p>

      <div class="bitable-access">
        <span class="bitable-access-label">飞书多维表格地址</span>
        <p v-if="loading" class="bitable-access-status">正在读取配置…</p>
        <template v-else-if="bitableUrl">
          <a
            class="bitable-url"
            :href="bitableUrl"
            :title="bitableUrl"
            @click.prevent="openBitable"
          >
            <span class="bitable-url-text">{{ bitableUrl }}</span>
            <AppIcon name="external-link" :size="14" />
          </a>
          <button type="button" class="bitable-open" @click="openBitable">
            <AppIcon name="external-link" :size="13" />
            在浏览器中打开
          </button>
          <p v-if="openError" class="bitable-access-error" role="alert">无法打开浏览器：{{ openError }}</p>
        </template>
        <p v-else class="bitable-access-status is-warning">
          {{ loadError ? `读取配置失败：${loadError}` : '尚未配置飞书多维表格地址（config.yaml 的 feishu.bitable_url）' }}
        </p>
      </div>

      <span class="empty-hint">
        <AppIcon name="price-management" :size="13" />
        按物品名称 + 等级 + 物品详情 合并售卖/收购最低价与最高价
      </span>
    </section>
  </div>
</template>

<style scoped>
.bitable-access {
  position: relative;
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 8px;
  width: min(100%, 560px);
  margin-top: 22px;
  padding: 14px 16px;
  border: 1px solid rgba(94, 234, 212, 0.18);
  border-radius: 12px;
  background: rgba(8, 13, 25, 0.45);
}

.bitable-access-label {
  color: #94a3b8;
  font-size: 11px;
  letter-spacing: 0.06em;
}

.bitable-url {
  display: inline-flex;
  flex-wrap: wrap;
  align-items: center;
  justify-content: center;
  gap: 7px;
  max-width: 100%;
  color: #99f6e4;
  font-family: var(--mono);
  font-size: 12px;
  line-height: 1.6;
  text-align: center;
  text-decoration: underline;
  text-decoration-color: rgba(153, 246, 228, 0.35);
  text-underline-offset: 3px;
  cursor: pointer;
  --wails-draggable: no-drag;
}

.bitable-url:hover {
  color: #ccfbf1;
  text-decoration-color: currentColor;
}

.bitable-url-text {
  overflow-wrap: anywhere;
}

.bitable-url:focus-visible,
.bitable-open:focus-visible {
  outline: 2px solid rgba(94, 234, 212, 0.8);
  outline-offset: 2px;
}

.bitable-open {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 11px;
  border: 1px solid rgba(94, 234, 212, 0.28);
  border-radius: 8px;
  background: rgba(45, 212, 191, 0.1);
  color: #ccfbf1;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  transition:
    background 0.2s ease,
    border-color 0.2s ease;
  --wails-draggable: no-drag;
}

.bitable-open:hover {
  border-color: rgba(94, 234, 212, 0.5);
  background: rgba(45, 212, 191, 0.16);
}

.bitable-access-status {
  margin: 0;
  color: var(--muted);
  font-size: 12px;
  text-align: center;
}

.bitable-access-status.is-warning {
  color: #fcd34d;
}

.bitable-access-error {
  margin: 0;
  color: #fda4af;
  font-size: 11.5px;
  text-align: center;
  overflow-wrap: anywhere;
}
</style>
