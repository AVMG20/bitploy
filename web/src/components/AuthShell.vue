<script setup lang="ts">
import BrandMark from './BrandMark.vue'
import ThemeToggle from './ThemeToggle.vue'

defineProps<{ title: string; description?: string }>()

const steps = [
  { title: 'Add your app', text: 'Ask your AI assistant, pick a GitHub repo, or upload the files. A single HTML file works too.' },
  { title: 'Get a link', text: 'bitploy builds it on this server and gives you an address to share.' },
  { title: 'Change it any time', text: 'Push to GitHub, upload a new version or ask your AI again. Every version is kept, so you can go back.' },
]
</script>

<template>
  <div class="auth-canvas relative isolate flex min-h-svh flex-col items-center overflow-hidden px-4 pt-16 pb-10 sm:pt-20">
    <div class="absolute top-3 right-3 z-10"><ThemeToggle /></div>

    <main class="my-auto w-full max-w-[400px]">
      <div class="flex flex-col items-center text-center">
        <span class="flex items-center gap-2.5">
          <span class="flex size-10 items-center justify-center rounded-lg bg-foreground text-background shadow-raised">
            <BrandMark class="size-6 text-background" />
          </span>
          <span class="text-lg font-semibold tracking-tight">bitploy</span>
        </span>
        <h1 class="mt-8 text-[22px] leading-tight font-semibold tracking-[-0.02em] text-balance">{{ title }}</h1>
        <p v-if="description" class="mt-2 max-w-[22rem] text-sm text-balance text-muted-foreground">{{ description }}</p>
      </div>

      <div class="mt-7 rounded-xl border bg-card p-6 shadow-raised sm:p-7">
        <slot />
      </div>
    </main>

    <footer class="mt-14 w-full max-w-3xl">
      <p class="text-center text-[13px] text-muted-foreground">
        <span class="font-medium text-foreground">Put your apps online.</span>
        bitploy hosts websites and small apps on your own server.
      </p>
      <ol class="mt-6 hidden gap-6 sm:grid sm:grid-cols-3">
        <li v-for="(step, i) in steps" :key="step.title" class="flex gap-3">
          <span class="flex size-5 shrink-0 items-center justify-center rounded-full border bg-card text-[11px] font-medium text-muted-foreground tabular-nums">{{ i + 1 }}</span>
          <div class="min-w-0">
            <p class="text-[13px] font-medium">{{ step.title }}</p>
            <p class="mt-0.5 text-xs text-muted-foreground">{{ step.text }}</p>
          </div>
        </li>
      </ol>
      <p class="mt-6 text-center text-xs text-muted-foreground">Plain HTML, Node, Python, PHP, or anything with a Dockerfile.</p>
    </footer>
  </div>
</template>

<style scoped>
/* A faint dot grid that fades out from the top, under a soft wash of the accent. */
.auth-canvas {
  background-color: var(--background);
}
.auth-canvas::before,
.auth-canvas::after {
  content: '';
  position: absolute;
  inset: 0;
  z-index: -1;
  pointer-events: none;
}
.auth-canvas::before {
  background-image: radial-gradient(circle at 1px 1px, color-mix(in oklch, var(--foreground) 10%, transparent) 1px, transparent 0);
  background-size: 22px 22px;
  mask-image: radial-gradient(ellipse 70% 55% at 50% 0%, black 30%, transparent 100%);
}
.auth-canvas::after {
  background: radial-gradient(ellipse 50% 40% at 50% -5%, color-mix(in oklch, var(--brand) 12%, transparent), transparent 70%);
}
</style>
