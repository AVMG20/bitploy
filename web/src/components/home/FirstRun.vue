<script setup lang="ts">
// A new account with no projects: a short checklist instead of an empty page,
// how a project and an app differ, and the limits in one sentence.
import { RouterLink } from 'vue-router'
import { ArrowRight, Check, Database, FolderClosed, Gauge, Globe, LayoutGrid, Server, Sparkles } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { formatMB } from '@/lib/format'
import { useServerUsage } from './useServerUsage'
import { computed } from 'vue'

defineProps<{ name: string }>()
const { quota, unlimited } = useServerUsage()
const sentence = computed(() => {
  const q = quota.value
  if (!q) return ''
  if (unlimited.value) return `Up to ${q.apps} apps. Memory and CPU have no limit for you. Plain websites cost nothing.`
  return `Up to ${q.apps} apps that reserve ${formatMB(q.memory_mb)} memory together. Plain websites cost nothing.`
})
</script>

<template>
  <div class="mx-auto grid w-full max-w-5xl gap-6">
    <header>
      <h1 class="text-[28px] leading-tight font-semibold tracking-[-0.02em]">Welcome to bitploy<template v-if="name">, {{ name }}</template></h1>
      <p class="mt-1.5 text-sm text-muted-foreground">Your code, online at its own address, in a few minutes.</p>
    </header>

    <div class="grid gap-6 lg:grid-cols-[minmax(0,1fr)_20rem]">
      <section class="overflow-hidden rounded-xl border bg-card shadow-card" aria-labelledby="first-run-title">
        <div class="flex items-center justify-between gap-4 px-5 pt-4 pb-3.5">
          <div>
            <h2 id="first-run-title" class="text-[15px] font-semibold tracking-tight">Get started</h2>
            <p class="mt-0.5 text-xs text-muted-foreground tabular-nums">1 of 4 done</p>
          </div>
          <div role="img" aria-label="1 of 4 steps done" class="h-1.5 w-32 overflow-hidden rounded-full bg-muted sm:w-40">
            <div class="h-full w-1/4 rounded-full bg-brand" />
          </div>
        </div>

        <ol class="divide-y border-t">
          <li class="flex items-center gap-3.5 px-5 py-3.5">
            <span class="flex size-7 shrink-0 items-center justify-center rounded-full border border-success/30 bg-success/8 text-success"><Check class="size-3.5" aria-hidden="true" /></span>
            <div class="text-sm text-muted-foreground line-through decoration-muted-foreground/40">Make your account</div>
          </li>

          <li class="relative flex gap-3.5 bg-linear-to-r from-brand/[0.07] to-transparent to-70% px-5 py-5">
            <span class="absolute inset-y-0 left-0 w-0.5 bg-brand" aria-hidden="true" />
            <span class="flex size-7 shrink-0 items-center justify-center rounded-full bg-foreground text-xs font-semibold text-background tabular-nums">2</span>
            <div class="min-w-0 flex-1">
              <div class="text-sm font-semibold">Deploy something</div>
              <p class="mt-1 text-[13px] text-muted-foreground">Let your AI assistant do it, use GitHub, or drop a folder.</p>
              <div class="mt-3.5 flex flex-wrap gap-2">
                <Button as-child><RouterLink :to="{ name: 'new-app' }">Deploy my code <ArrowRight /></RouterLink></Button>
                <Button variant="outline" as-child><RouterLink :to="{ name: 'ready-made' }"><LayoutGrid class="text-muted-foreground" /> Try a ready-made app</RouterLink></Button>
              </div>
            </div>
          </li>

          <li class="flex flex-wrap items-center gap-3.5 px-5 py-4">
            <span class="flex size-7 shrink-0 items-center justify-center rounded-full border bg-card text-xs font-medium text-muted-foreground tabular-nums">3</span>
            <div class="min-w-0 flex-1">
              <div class="text-sm font-medium">Connect your AI assistant</div>
              <p class="mt-0.5 text-[13px] text-muted-foreground">So it can deploy, read logs and fix failures for you.</p>
            </div>
            <Button size="sm" variant="outline" class="ml-10.5 sm:ml-0" as-child>
              <RouterLink :to="{ name: 'connect' }"><Sparkles class="text-primary-text" /> Connect</RouterLink>
            </Button>
          </li>

          <li class="flex items-center gap-3.5 px-5 py-4">
            <span class="flex size-7 shrink-0 items-center justify-center rounded-full border bg-card text-xs font-medium text-muted-foreground tabular-nums">4</span>
            <div class="min-w-0 flex-1">
              <div class="text-sm font-medium">Use your own domain <span class="text-xs font-normal text-muted-foreground">· optional</span></div>
              <p class="mt-0.5 text-[13px] text-muted-foreground">Add it to an app once it runs; it gets HTTPS by itself.</p>
            </div>
          </li>
        </ol>
      </section>

      <div class="grid content-start gap-4">
        <section class="rounded-xl border bg-card px-5 py-4 shadow-card">
          <h2 class="text-[13px] font-medium text-muted-foreground">How it fits together</h2>
          <div class="mt-3 rounded-lg border border-dashed bg-muted/30 p-3 dark:bg-white/[0.02]">
            <div class="flex items-center gap-1.5 text-xs text-muted-foreground">
              <FolderClosed class="size-3.5" aria-hidden="true" />Project <span class="font-medium text-foreground">Shop</span>
            </div>
            <div class="mt-2.5 grid grid-cols-3 gap-2 text-center text-xs">
              <div class="rounded-md border border-brand/25 bg-card px-2 py-2.5 shadow-card">
                <Globe class="mx-auto size-3.5 text-primary-text" aria-hidden="true" />
                <div class="mt-1.5">website</div>
              </div>
              <div class="rounded-md border bg-card px-2 py-2.5 shadow-card">
                <Server class="mx-auto size-3.5 text-muted-foreground" aria-hidden="true" />
                <div class="mt-1.5">API</div>
              </div>
              <div class="rounded-md border bg-card px-2 py-2.5 shadow-card">
                <Database class="mx-auto size-3.5 text-muted-foreground" aria-hidden="true" />
                <div class="mt-1.5">database</div>
              </div>
            </div>
          </div>
          <p class="mt-3 text-[13px] text-muted-foreground">
            <span class="font-medium text-foreground">A project</span> is one product. <span class="font-medium text-foreground">An app</span> is one running part of it. Apps in a project reach each other privately.
          </p>
        </section>

        <section v-if="sentence" class="flex gap-3 rounded-xl border bg-card px-5 py-4 shadow-card">
          <span class="flex size-8 shrink-0 items-center justify-center rounded-lg border bg-muted/50 text-muted-foreground"><Gauge class="size-4" aria-hidden="true" /></span>
          <div class="min-w-0">
            <h2 class="text-sm font-medium">What you can run</h2>
            <p class="mt-0.5 text-[13px] text-muted-foreground">{{ sentence }}</p>
          </div>
        </section>
      </div>
    </div>
  </div>
</template>
