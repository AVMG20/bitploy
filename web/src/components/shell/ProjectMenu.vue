<script setup lang="ts">
// The project switcher behind the arrow next to a project's name in the
// header: every project with its status, in your own order (Home sets it).
import type { HTMLAttributes } from 'vue'
import { RouterLink } from 'vue-router'
import { Check, ChevronsUpDown, CircleAlert, LayoutGrid, Plus, Users } from 'lucide-vue-next'
import StatusDot from '@/components/StatusDot.vue'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuSeparator, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { useActiveBuilds, useProjects } from '@/composables/queries'
import { projectRoute } from '@/lib/appLinks'
import { ownerName, projectHealth } from '@/lib/projects'
import { cn } from '@/lib/utils'

defineProps<{ current: string; class?: HTMLAttributes['class'] }>()
const projects = useProjects()
const { phaseOf } = useActiveBuilds()

const statusOf = (apps: Parameters<typeof projectHealth>[0]) => {
  const s = projectHealth(apps).status
  return s === 'empty' ? 'new' : s
}
/** A project with an app that failed or crashed shows a small alert. */
const hasFailed = (apps: readonly { status: string }[]) => apps.some((a) => a.status === 'failed' || a.status === 'crashed')
</script>

<template>
  <DropdownMenu>
    <DropdownMenuTrigger
      :class="cn('inline-flex h-8 w-6 shrink-0 items-center justify-center rounded-md text-muted-foreground transition-colors outline-none hover:bg-foreground/6 hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring aria-expanded:bg-foreground/6', $props.class)"
      aria-label="Switch to another project"
    >
      <ChevronsUpDown class="size-3.5" />
    </DropdownMenuTrigger>
    <DropdownMenuContent align="start" class="w-72">
      <DropdownMenuItem as-child>
        <RouterLink to="/"><LayoutGrid /> All projects</RouterLink>
      </DropdownMenuItem>
      <DropdownMenuSeparator />
      <div class="max-h-80 overflow-y-auto">
        <DropdownMenuItem v-for="p in projects.data.value?.projects ?? []" :key="p.id" as-child>
          <RouterLink :to="projectRoute(p.id)" :class="p.id === current && 'font-medium'">
            <span class="grid size-4 shrink-0 place-items-center"><StatusDot :status="statusOf(p.apps)" :building="phaseOf(p.apps)" /></span>
            <span class="min-w-0 flex-1 truncate">{{ p.name }}</span>
            <CircleAlert v-if="hasFailed(p.apps)" class="size-3.5! text-destructive" aria-label="An app failed" />
            <span v-if="p.shared" class="inline-flex" :title="`Shared by ${ownerName(p)}`"><Users class="size-3.5!" aria-hidden="true" /><span class="sr-only">Shared by {{ ownerName(p) }}</span></span>
            <span v-if="p.apps.length > 1" class="text-xs text-muted-foreground tabular-nums">{{ p.apps.length }}</span>
            <Check v-if="p.id === current" class="size-3.5!" />
          </RouterLink>
        </DropdownMenuItem>
      </div>
      <DropdownMenuSeparator />
      <DropdownMenuItem as-child><RouterLink :to="{ name: 'new-app' }"><Plus /> New project</RouterLink></DropdownMenuItem>
    </DropdownMenuContent>
  </DropdownMenu>
</template>
