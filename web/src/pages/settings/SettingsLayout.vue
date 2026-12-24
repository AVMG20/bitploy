<script setup lang="ts">
import { computed } from 'vue'
import { RouterView, useRoute } from 'vue-router'
import SectionNav from '@/components/shell/SectionNav.vue'

const route = useRoute()
const sections = [
  { key: 'settings', label: 'Account' },
  { key: 'settings-tokens', label: 'API tokens' },
  { key: 'settings-notifications', label: 'Notifications' },
  { key: 'settings-github', label: 'GitHub' },
  { key: 'settings-sessions', label: 'Sessions' },
].map((t) => ({ ...t, to: { name: t.key } }))
const current = computed(() => String(route.name))
</script>

<template>
  <div class="mx-auto w-full max-w-5xl">
    <SectionNav label="Settings" :items="sections" :current="current" />
    <h1 class="sr-only">Settings: {{ sections.find((s) => s.key === current)?.label }}</h1>
    <RouterView />
  </div>
</template>
