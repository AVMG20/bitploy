<script setup lang="ts">
// The buttons of a project or an app. From lg up they sit in the header next
// to the sections, so they stay in reach on every tab and while you scroll; on
// a narrow screen they are the first row of the page.
import { useMediaQuery } from '@vueuse/core'

const wide = useMediaQuery('(min-width: 1024px)')
</script>

<template>
  <Teleport :key="String(wide)" defer :to="wide ? '#page-actions' : '#page-actions-narrow'">
    <div class="flex flex-wrap items-center gap-2 max-lg:w-full max-lg:pb-5 lg:flex-nowrap"><slot /></div>
  </Teleport>
</template>
