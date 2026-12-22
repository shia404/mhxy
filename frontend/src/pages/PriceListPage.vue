<script setup lang="ts">
import AppIcon from '../components/AppIcon.vue'
</script>

<template>
  <div class="page">
    <header class="page-heading">
      <div>
        <p class="page-eyebrow">Price Management</p>
        <h1 class="page-title">物价列表</h1>
        <p class="page-description">集中查看物品价格与行情变化，数据同步完成后将在此展示。</p>
      </div>
      <span class="page-tag">功能待接入</span>
    </header>

    <section class="empty-card" aria-label="物价列表空状态">
      <div class="empty-icon" aria-hidden="true">
        <AppIcon name="price-list" :size="30" :stroke-width="1.6" />
      </div>
      <h2 class="empty-title">暂无物价数据</h2>
      <p class="empty-description">
        物价列表模块已就绪。接入物价数据源与同步服务后，这里将展示可查询、可筛选的物品价格。
      </p>
      <span class="empty-hint">
        <AppIcon name="price-management" :size="13" />
        后续可接入物价同步与查询能力
      </span>
    </section>
  </div>
</template>
