<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { Check, CircleCheck, KeyRound, LoaderCircle, Sparkles } from 'lucide-vue-next'
import CodeBlock from '@/components/CodeBlock.vue'
import RelativeTime from '@/components/RelativeTime.vue'
import McpSnippets from '@/components/McpSnippets.vue'
import PageHeader from '@/components/PageHeader.vue'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { keys, useMe } from '@/composables/queries'
import { api } from '@/lib/api'
import { connectToken, rememberToken, STARTER_PROMPT } from '@/lib/mcp'
import { toastError, toastOk } from '@/lib/notify'
import { cn } from '@/lib/utils'

const qc = useQueryClient()
const me = useMe()
const mcpUrl = computed(() => `${me.data.value?.public_url ?? window.location.origin}/mcp`)
const pasted = ref('')

// The token on this page, found by its prefix, and whether an assistant used
// it yet. The list is polled while it waits, so the page turns green by itself.
const tokens = useQuery({
  queryKey: keys.tokens,
  queryFn: api.tokens,
  enabled: computed(() => !!connectToken.value),
  refetchInterval: (q) => {
    const list = q.state.data
    const t = list?.find((x) => !x.revoked_at && connectToken.value.startsWith(x.prefix))
    return t?.last_used_at ? false : 5000
  },
})
const current = computed(() => tokens.data.value?.find((t) => !t.revoked_at && connectToken.value.startsWith(t.prefix)))

const create = useMutation({
  mutationFn: () => api.createToken({ name: 'Connect AI', scope: 'deploy' }),
  onSuccess: (t) => {
    rememberToken(t.value)
    toastOk('Token created', 'It is filled in below. Copy the setup for your tool.')
    void qc.invalidateQueries({ queryKey: keys.tokens })
  },
  onError: (e) => toastError(e),
})

function usePasted() {
  const v = pasted.value.trim()
  if (v) {
    rememberToken(v)
    pasted.value = ''
  }
}
</script>

<template>
  <div class="mx-auto grid w-full max-w-3xl gap-8">
    <PageHeader title="Connect your AI assistant" description="Your assistant can put your code online for you.">
      <template #icon>
        <span class="flex size-10 items-center justify-center rounded-lg border border-brand/30 bg-brand/10 text-primary-text"><Sparkles class="size-5" /></span>
      </template>
    </PageHeader>

    <ol class="grid gap-4">
      <!-- 1. A token -->
      <li class="relative grid grid-cols-[1.75rem_minmax(0,1fr)] gap-x-4">
        <span class="absolute top-9 bottom-[-1rem] left-[13px] w-px bg-border" aria-hidden="true" />
        <span
          :class="cn(
            'relative z-[1] mt-4 flex size-7 items-center justify-center rounded-full text-xs font-semibold tabular-nums',
            connectToken ? 'border border-success/30 bg-success/8 text-success' : 'bg-foreground text-background',
          )"
        >
          <Check v-if="connectToken" class="size-3.5" aria-label="Done" />
          <template v-else>1</template>
        </span>
        <Card>
          <CardHeader>
            <CardTitle>Get a token</CardTitle>
            <CardDescription>The token lets your assistant use bitploy as you. Keep it private, like a password.</CardDescription>
          </CardHeader>
          <CardContent class="grid gap-4">
            <div v-if="connectToken" class="flex flex-wrap items-center gap-2.5 rounded-lg border border-success/30 bg-success/6 px-3 py-2 text-[13px]">
              <KeyRound class="size-4 shrink-0 text-success" />
              <span class="flex-1">Your token is filled in below.</span>
              <Button size="sm" variant="ghost" class="-my-1 h-7" @click="rememberToken('')">Forget it</Button>
            </div>
            <div class="flex flex-wrap gap-2">
              <Button :disabled="create.isPending.value" @click="create.mutate()">
                <KeyRound /> {{ create.isPending.value ? 'Creating...' : connectToken ? 'Make another token' : 'Create a token for me' }}
              </Button>
              <Button as-child variant="outline"><RouterLink :to="{ name: 'settings-tokens' }">Manage tokens</RouterLink></Button>
            </div>
            <div class="flex items-center gap-3 text-xs text-muted-foreground">
              <span class="h-px flex-1 bg-border" />
              or
              <span class="h-px flex-1 bg-border" />
            </div>
            <form class="flex max-w-lg gap-2" @submit.prevent="usePasted">
              <Input v-model="pasted" class="font-mono text-xs placeholder:font-sans placeholder:text-sm" placeholder="Paste a token you already have" autocomplete="off" spellcheck="false" aria-label="Existing token" />
              <Button type="submit" variant="outline" :disabled="!pasted.trim()">Use it</Button>
            </form>
            <p class="text-xs text-muted-foreground">The token is only kept in this browser tab and is gone when you close it.</p>
          </CardContent>
        </Card>
      </li>

      <!-- 2. The setup for the tool -->
      <li class="relative grid grid-cols-[1.75rem_minmax(0,1fr)] gap-x-4">
        <span class="absolute top-9 bottom-[-1rem] left-[13px] w-px bg-border" aria-hidden="true" />
        <span
          :class="cn(
            'relative z-[1] mt-4 flex size-7 items-center justify-center rounded-full text-xs font-semibold tabular-nums',
            connectToken ? 'bg-foreground text-background' : 'border bg-card text-muted-foreground',
          )"
        >2</span>
        <Card>
          <CardHeader>
            <CardTitle>Add bitploy to your tool</CardTitle>
            <CardDescription>
              Pick the tool you use and copy the setup.
              <template v-if="!connectToken"> Until you create a token it shows <code class="rounded bg-muted px-1 py-0.5 text-xs">bp_YOUR_TOKEN</code>, which you replace by hand.</template>
            </CardDescription>
          </CardHeader>
          <CardContent>
            <McpSnippets :mcp-url="mcpUrl" :token="connectToken" />
          </CardContent>
        </Card>
      </li>

      <!-- 3. The first prompt, and whether it worked -->
      <li class="relative grid grid-cols-[1.75rem_minmax(0,1fr)] gap-x-4">
        <span
          :class="cn(
            'relative z-[1] mt-4 flex size-7 items-center justify-center rounded-full text-xs font-semibold tabular-nums',
            current?.last_used_at ? 'border border-success/30 bg-success/8 text-success' : 'border bg-card text-muted-foreground',
          )"
        >
          <Check v-if="current?.last_used_at" class="size-3.5" aria-label="Done" />
          <template v-else>3</template>
        </span>
        <Card>
          <CardHeader>
            <CardTitle>Ask your assistant</CardTitle>
            <CardDescription>Open your code folder in your tool, then paste this.</CardDescription>
          </CardHeader>
          <CardContent class="grid gap-3">
            <CodeBlock :code="STARTER_PROMPT" what="Prompt copied" wrap />
            <p class="text-[13px] text-muted-foreground">
              Your assistant sends the files, builds the app and gives you a link. You can watch it on the <RouterLink to="/" class="font-medium text-foreground underline-offset-4 hover:underline">Projects page</RouterLink>.
            </p>
            <p v-if="current?.last_used_at" class="flex items-center gap-2.5 rounded-lg border border-success/30 bg-success/6 px-3 py-2.5 text-[13px]" role="status" data-testid="token-used">
              <CircleCheck class="size-4 shrink-0 text-success" />
              <span>It works: your assistant used this token <RelativeTime :date="current.last_used_at" />.</span>
            </p>
            <p v-else-if="current" class="flex items-center gap-2.5 rounded-lg bg-muted/50 px-3 py-2.5 text-[13px] text-muted-foreground" role="status" data-testid="token-waiting">
              <LoaderCircle class="size-4 shrink-0 animate-spin motion-reduce:animate-none" />
              <span>Waiting for your assistant to use this token. This turns green once it has.</span>
            </p>
          </CardContent>
        </Card>
      </li>
    </ol>
  </div>
</template>
