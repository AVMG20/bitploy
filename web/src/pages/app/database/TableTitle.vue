<script setup lang="ts">
import { Tabs, TabsList, TabsTrigger } from '@/components/ui/tabs'
import type { DbTable } from '@/lib/types'

// The name of the open table and its two sides, at the start of the bar above them.
defineProps<{ table: DbTable; tab: 'data' | 'structure' }>()
const emit = defineEmits<{ tab: [tab: 'data' | 'structure'] }>()
</script>

<template>
  <div class="flex min-w-0 items-center gap-3">
    <h2 class="min-w-0 truncate text-[15px] font-semibold tracking-tight max-md:sr-only" :title="table.name">{{ table.name }}</h2>
    <Tabs :model-value="tab" @update:model-value="(v) => emit('tab', v as 'data' | 'structure')">
      <TabsList class="h-8!">
        <TabsTrigger value="data">Data</TabsTrigger>
        <TabsTrigger value="structure">Structure</TabsTrigger>
      </TabsList>
    </Tabs>
  </div>
</template>
