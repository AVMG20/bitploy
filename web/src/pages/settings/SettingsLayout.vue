<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink, RouterView, useRoute } from 'vue-router'
import PageHeader from '@/components/PageHeader.vue'
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'

const route = useRoute()
const tabs = [
  { name: 'settings', label: 'Account' },
  { name: 'settings-tokens', label: 'API tokens' },
  { name: 'settings-notifications', label: 'Notifications' },
  { name: 'settings-github', label: 'GitHub' },
  { name: 'settings-sessions', label: 'Sessions' },
]
const current = computed(() => String(route.name))
</script>

<template>
  <div class="grid gap-6">
    <PageHeader title="Settings" />
    <Tabs :model-value="current" class="min-w-0">
      <div class="overflow-x-auto overflow-y-hidden border-b [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
        <TabsList variant="line" class="h-auto! items-end gap-6 p-0">
          <TabsTrigger
            v-for="t in tabs"
            :key="t.name"
            :value="t.name"
            as-child
            class="h-auto flex-none rounded-none border-0 px-1 pt-1 pb-3 text-muted-foreground hover:text-foreground data-active:text-foreground group-data-horizontal/tabs:after:bottom-0 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset"
          >
            <RouterLink :to="{ name: t.name }">{{ t.label }}</RouterLink>
          </TabsTrigger>
        </TabsList>
      </div>
    </Tabs>
    <div><RouterView /></div>
  </div>
</template>
