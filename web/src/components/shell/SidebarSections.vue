<script setup lang="ts">
// The pages of one app, unfolded under it in the sidebar.
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { useDataRoot } from '@/composables/queries'
import { useSession } from '@/composables/useSession'
import { appRoute } from '@/lib/appLinks'
import { APP_TABS } from '@/lib/appTabs'
import { isServerDb, pickDatabase } from '@/lib/dbvalue'
import { isPublicApp } from '@/lib/projects'
import { isMulti } from '@/lib/services'
import { terminalOffered } from '@/lib/terminal'
import type { App } from '@/lib/types'
import SidebarRow from './SidebarRow.vue'

const props = defineProps<{
  app: App
  depth: number
  /** Under the app's own row, which already is its first page. */
  underRow?: boolean
}>()
const route = useRoute()
const { user } = useSession()

const here = computed(() => route.params.slug === props.app.slug)
const onDatabase = computed(() => here.value && String(route.name ?? '').startsWith('app-database'))
// Only read, never asked for here: looking for a SQLite file starts a helper container.
const dataRoot = useDataRoot(() => props.app.slug, () => false)
const hasDatabase = computed(() => isServerDb(props.app) || onDatabase.value || !!pickDatabase(dataRoot.data.value?.items ?? [], props.app.slug))
const tabs = computed(() =>
  APP_TABS.filter((t) => !(props.underRow && t.name === 'app') && (!t.webOnly || isPublicApp(props.app)) && (!t.terminal || terminalOffered(props.app, user.value?.id ?? '')) && (!t.database || hasDatabase.value)),
)
const isCurrent = (name: string) => here.value && (name === 'app-database-default' ? onDatabase.value : route.name === name)
</script>

<template>
  <ul>
    <li v-for="t in tabs" :key="t.name">
      <SidebarRow :to="appRoute(app, t.name)" :depth="depth" :current="isCurrent(t.name)" quiet>{{ isMulti(app) && t.name === 'app' ? 'Services' : t.label }}</SidebarRow>
    </li>
  </ul>
</template>
