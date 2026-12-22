<script setup lang="ts">
import AppIcon from '../components/AppIcon.vue'
</script>

<template>
  <div class="page">
    <header class="page-heading">
      <div>
        <p class="page-eyebrow">Sync History</p>
        <h1 class="page-title">同步记录</h1>
        <p class="page-description">查看物价同步任务的执行历史与结果，便于追踪每次数据更新。</p>
      </div>
      <span class="page-tag">功能待接入</span>
    </header>

    <section class="empty-card" aria-label="同步记录空状态">
      <div class="empty-icon" aria-hidden="true">
        <AppIcon name="sync-history" :size="30" :stroke-width="1.6" />
      </div>
      <h2 class="empty-title">暂无同步记录</h2>
      <p class="empty-description">
        同步记录模块已就绪。完成首次物价同步后，这里将展示任务时间、执行状态与变更摘要。
      </p>
      <span class="empty-hint">
        <AppIcon name="sync-history" :size="13" />
        后续可展示同步任务历史与结果
      </span>
    </section>
  </div>
</template>
