<script setup lang="ts">
// The sections of Admin, in the header. The Database section is a page of its
// own (/admin/database), and Server and People open pages below them
// (/admin/disk, /admin/people/<id>); all of them render this, so the admin
// keeps their place. The content of the open section is in the slot.
import { computed } from 'vue'
import SectionNav from '@/components/shell/SectionNav.vue'
import { Tabs } from '@/components/ui/tabs'
import type { AdminTab } from './adminTabs'

const props = defineProps<{ tab: AdminTab }>()

const tabs: { value: AdminTab; label: string }[] = [
  { value: 'users', label: 'People' },
  { value: 'invites', label: 'Invites' },
  { value: 'signups', label: 'Signups' },
  { value: 'server', label: 'Server' },
  { value: 'jobs', label: 'Jobs' },
  { value: 'apps', label: 'All apps' },
  { value: 'domains', label: 'Domains' },
  { value: 'github', label: 'GitHub' },
  { value: 'audit', label: 'Activity log' },
  { value: 'database', label: 'Database' },
]
const sections = tabs.map((t) => ({
  key: t.value,
  label: t.label,
  to: t.value === 'database' ? { name: 'admin-database' } : { name: 'admin', query: { tab: t.value === 'users' ? undefined : t.value } },
}))
const label = computed(() => tabs.find((t) => t.value === props.tab)?.label ?? '')
</script>

<template>
  <SectionNav label="Admin" :items="sections" :current="tab" />
  <h1 class="sr-only">Admin: {{ label }}</h1>
  <Tabs v-if="$slots.default" :model-value="tab" class="min-w-0 gap-0"><slot /></Tabs>
</template>
