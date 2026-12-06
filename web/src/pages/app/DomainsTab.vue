<script setup lang="ts">
import { computed, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useMutation, useQuery, useQueryClient } from '@tanstack/vue-query'
import { useForm } from 'vee-validate'
import { toTypedSchema } from '@vee-validate/zod'
import { z } from 'zod'
import { ArrowUpRight, Globe, Plus, RefreshCw, Trash2, TriangleAlert } from 'lucide-vue-next'
import ConfirmDialog from '@/components/ConfirmDialog.vue'
import CopyButton from '@/components/CopyButton.vue'
import QueryError from '@/components/QueryError.vue'
import RelativeTime from '@/components/RelativeTime.vue'
import StatusBadge from '@/components/StatusBadge.vue'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { FormControl, FormDescription, FormField, FormItem, FormMessage } from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import { keys, livePoll, REFRESH_MS, useApp } from '@/composables/queries'
import { api } from '@/lib/api'
import { domainStatusInfo, hostOf } from '@/lib/format'
import { toastError, toastOk } from '@/lib/notify'
import type { Domain } from '@/lib/types'

const props = defineProps<{ slug: string }>()
const qc = useQueryClient()
const app = useApp(() => props.slug)
const domains = useQuery({
  queryKey: computed(() => keys.domains(props.slug)),
  queryFn: () => api.domains(props.slug),
  refetchInterval: livePoll(REFRESH_MS * 3),
})

function refresh() {
  void qc.invalidateQueries({ queryKey: keys.domains(props.slug) })
  void qc.invalidateQueries({ queryKey: keys.app(props.slug) })
}

const { handleSubmit, resetForm } = useForm({
  validationSchema: toTypedSchema(
    z.object({
      hostname: z
        .string()
        .trim()
        .min(1, 'Type the web address you want to use.')
        .transform((v) => v.toLowerCase().replace(/^https?:\/\//, '').replace(/\/.*$/, ''))
        .refine((v) => /^([a-z0-9]([a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,}$/.test(v), 'Use a full address like www.example.com (no https://).'),
    }),
  ),
})

const add = useMutation({
  mutationFn: (hostname: string) => api.addDomain(props.slug, hostname),
  onSuccess: (d) => {
    if (d.status === 'active') toastOk(`${d.hostname} is working`)
    else toastOk(`Added ${d.hostname}`, 'Add the DNS records shown below.')
    resetForm()
    refresh()
  },
  onError: (e) => toastError(e),
})
const submit = handleSubmit((v) => add.mutate(v.hostname))

const checking = ref<string | null>(null)
const check = useMutation({
  mutationFn: (host: string) => {
    checking.value = host
    return api.checkDomain(props.slug, host)
  },
  onSuccess: (d) => {
    const info = domainStatusInfo(d.status)
    if (d.status === 'active') toastOk(`${d.hostname} is working`)
    else toastOk(`${d.hostname}: ${info.label}`, d.last_error || 'Not ready yet. DNS changes can take a while.')
    refresh()
  },
  onError: (e) => toastError(e),
  onSettled: () => (checking.value = null),
})

const toRemove = ref<Domain | null>(null)
const removeOpen = computed({
  get: () => toRemove.value !== null,
  set: (v) => {
    if (!v) toRemove.value = null
  },
})
const remove = useMutation({
  mutationFn: (host: string) => api.removeDomain(props.slug, host),
  onSuccess: () => {
    toastOk('Domain removed')
    toRemove.value = null
    refresh()
  },
  onError: (e) => toastError(e),
})
</script>

<template>
  <div class="grid gap-6">
    <Card>
      <CardHeader>
        <CardTitle>Address</CardTitle>
        <CardDescription>
          Keeps working when you add your own domain. Change it in
          <RouterLink :to="{ name: 'app-settings', params: { slug }, hash: '#general' }" class="font-medium text-foreground underline-offset-4 hover:underline">Settings</RouterLink>.
        </CardDescription>
      </CardHeader>
      <CardContent v-if="app.data.value">
        <div class="flex items-center gap-2 rounded-lg border bg-muted/40 py-1 pr-1 pl-3 dark:bg-white/[0.02]">
          <Globe class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
          <a :href="app.data.value.url" target="_blank" rel="noopener noreferrer" class="inline-flex min-w-0 flex-1 items-center gap-1 text-sm font-medium hover:underline hover:underline-offset-4">
            <span class="truncate">{{ hostOf(app.data.value.url) }}</span>
            <ArrowUpRight class="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
          </a>
          <CopyButton :value="app.data.value.url" what="Link copied" label="Copy link" />
        </div>
      </CardContent>
      <CardContent v-else><Skeleton class="h-10 w-full" /></CardContent>
    </Card>

    <Card>
      <CardHeader>
        <CardTitle>Your own domain</CardTitle>
        <CardDescription>Use a domain you own, like www.example.com. You add a few DNS records where you bought it. A name on one of bitploy's own app domains needs no records and works at once.</CardDescription>
      </CardHeader>
      <CardContent>
        <form class="flex flex-col gap-2 sm:flex-row sm:items-start" novalidate @submit.prevent="submit">
          <FormField v-slot="{ componentField }" name="hostname">
            <FormItem class="flex-1">
              <FormControl><Input placeholder="www.example.com" autocapitalize="off" spellcheck="false" aria-label="Domain name" v-bind="componentField" /></FormControl>
              <FormDescription class="text-xs">Only the address, without https://</FormDescription>
              <FormMessage />
            </FormItem>
          </FormField>
          <Button type="submit" :disabled="add.isPending.value"><Plus /> {{ add.isPending.value ? 'Adding...' : 'Add domain' }}</Button>
        </form>
      </CardContent>
    </Card>

    <QueryError v-if="domains.isError.value" :error="domains.error.value" @retry="domains.refetch()" />
    <Skeleton v-else-if="domains.isPending.value" class="h-32 w-full rounded-xl" />

    <Card v-for="d in domains.data.value ?? []" :key="d.id">
      <CardHeader>
        <div class="flex flex-wrap items-center gap-x-3 gap-y-2">
          <span class="flex size-8 shrink-0 items-center justify-center rounded-lg border bg-muted/50 text-muted-foreground" aria-hidden="true">
            <Globe class="size-4" />
          </span>
          <div class="grid min-w-0 flex-1 gap-0.5">
            <div class="flex min-w-0 flex-wrap items-center gap-2">
              <CardTitle class="min-w-0 break-all">{{ d.hostname }}</CardTitle>
              <StatusBadge v-bind="domainStatusInfo(d.status)" />
            </div>
            <CardDescription class="text-xs">
              Last checked <RelativeTime :date="d.last_checked_at" empty="not yet" />
            </CardDescription>
          </div>
          <div class="flex gap-2">
            <Button size="sm" variant="outline" :disabled="check.isPending.value" :aria-label="`Check ${d.hostname} now`" @click="check.mutate(d.hostname)">
              <RefreshCw :class="checking === d.hostname && 'animate-spin'" /> Check now
            </Button>
            <Button size="sm" variant="destructive" :aria-label="`Remove ${d.hostname}`" @click="toRemove = d"><Trash2 /> Remove</Button>
          </div>
        </div>
      </CardHeader>
      <CardContent v-if="d.last_error || (d.status !== 'active' && d.records?.length) || d.notes?.length || d.status === 'active'" class="grid gap-4">
        <div v-if="d.last_error" class="flex items-start gap-3 rounded-xl border border-destructive/30 bg-destructive/6 px-4 py-3">
          <span class="flex size-8 shrink-0 items-center justify-center rounded-full bg-destructive/15 text-destructive" aria-hidden="true">
            <TriangleAlert class="size-4" />
          </span>
          <p class="min-w-0 self-center text-[13px] text-destructive">{{ d.last_error }}</p>
        </div>
        <template v-if="d.status !== 'active' && d.records?.length">
          <p class="text-[13px] text-muted-foreground">Add these records where you bought the domain. bitploy checks every 5 minutes; DNS changes can take a few hours to show up.</p>
          <div class="overflow-x-auto rounded-xl border bg-card">
            <table class="w-full text-sm">
              <thead class="bg-muted/40 text-left text-xs text-muted-foreground dark:bg-white/[0.015]">
                <tr><th class="px-4 py-2.5 font-medium">Type</th><th class="px-4 py-2.5 font-medium">Name</th><th class="px-4 py-2.5 font-medium">Value</th></tr>
              </thead>
              <tbody>
                <tr v-for="(r, i) in d.records" :key="i" class="border-t align-top">
                  <td class="px-4 py-3 font-mono text-[13px]">{{ r.type }}</td>
                  <td class="px-4 py-3"><div class="flex items-center gap-1"><span class="font-mono text-[13px] break-all">{{ r.name }}</span><CopyButton :value="r.name" what="Name copied" :label="`Copy the name of the ${r.type} record`" icon /></div></td>
                  <td class="px-4 py-3"><div class="flex items-center gap-1"><span class="font-mono text-[13px] break-all">{{ r.value }}</span><CopyButton :value="r.value" what="Value copied" :label="`Copy the value of the ${r.type} record`" icon /></div></td>
                </tr>
              </tbody>
            </table>
          </div>
        </template>
        <ul v-if="d.notes?.length" class="grid list-disc gap-1 pl-5 text-[13px] text-muted-foreground">
          <li v-for="(n, i) in d.notes" :key="i">{{ n }}</li>
        </ul>
        <p v-if="d.status === 'active'" class="text-[13px]">
          <a :href="`https://${d.hostname}`" target="_blank" rel="noopener noreferrer" class="inline-flex items-center gap-1 font-medium text-primary-text underline-offset-4 hover:underline">
            Open {{ d.hostname }} <ArrowUpRight class="size-3.5" aria-hidden="true" />
          </a>
        </p>
      </CardContent>
    </Card>

    <ConfirmDialog
      v-model:open="removeOpen"
      title="Remove this domain?"
      :description="`${toRemove?.hostname ?? 'This domain'} will stop showing your app. Its bitploy address keeps working.`"
      confirm-label="Remove domain"
      :loading="remove.isPending.value"
      @confirm="toRemove && remove.mutate(toRemove.hostname)"
    />
  </div>
</template>
