<script setup lang="ts">
import { computed } from 'vue'
import CodeBlock from '@/components/CodeBlock.vue'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { clientSnippets } from '@/lib/mcp'

const props = defineProps<{ mcpUrl: string; token: string }>()
const snippets = computed(() => clientSnippets(props.mcpUrl, props.token))
</script>

<template>
  <Tabs default-value="claude-code" class="min-w-0 gap-3">
    <!-- The tool picker scrolls sideways on a phone instead of squeezing the names. -->
    <div class="-mx-1 overflow-x-auto px-1 [scrollbar-width:none] [&::-webkit-scrollbar]:hidden">
      <TabsList>
        <TabsTrigger v-for="s in snippets" :key="s.id" :value="s.id" class="px-3 text-[13px]">{{ s.label }}</TabsTrigger>
      </TabsList>
    </div>
    <TabsContent v-for="s in snippets" :key="s.id" :value="s.id" class="mt-0 grid min-w-0 grid-cols-[minmax(0,1fr)] gap-2.5">
      <p class="text-[13px] text-muted-foreground">{{ s.where }}</p>
      <CodeBlock :code="s.code" :what="`${s.label} setup copied`" />
      <p v-if="s.note" class="text-xs text-muted-foreground">{{ s.note }}</p>
    </TabsContent>
  </Tabs>
</template>
