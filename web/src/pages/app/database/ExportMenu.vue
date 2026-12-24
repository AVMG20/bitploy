<script setup lang="ts">
import { Copy, Download, FileJson, FileSpreadsheet } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuTrigger } from '@/components/ui/dropdown-menu'
import { countCut, toCsv, toJson } from '@/lib/dbGrid'
import { formatCount } from '@/lib/format'
import { copyText, toastWarn } from '@/lib/notify'
import type { DbValue } from '@/lib/types'

// Takes the rows on screen along, as a file or on the clipboard.
const props = defineProps<{ name: string; columns: string[]; rows: DbValue[][] }>()

function warnCut() {
  const n = countCut(props.rows)
  if (n) toastWarn(n === 1 ? 'One value is not complete' : `${formatCount(n)} values are not complete`, 'Long texts and BLOBs hold only the part that is shown here.')
}
function download(kind: 'csv' | 'json') {
  // The mark at the start tells Excel that the text is UTF-8.
  const text = kind === 'csv' ? '﻿' + toCsv(props.columns, props.rows) : toJson(props.columns, props.rows)
  const url = URL.createObjectURL(new Blob([text], { type: kind === 'csv' ? 'text/csv;charset=utf-8' : 'application/json' }))
  const a = document.createElement('a')
  a.href = url
  a.download = `${props.name.replace(/[^\w.-]+/g, '_') || 'rows'}.${kind}`
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 10_000)
  warnCut()
}
async function copyJson() {
  if (await copyText(toJson(props.columns, props.rows), 'Rows copied as JSON')) warnCut()
}
</script>

<template>
  <DropdownMenu>
    <DropdownMenuTrigger as-child>
      <Button variant="ghost" size="icon-sm" class="text-muted-foreground" :disabled="!rows.length" aria-label="Export rows" title="Export rows"><Download /></Button>
    </DropdownMenuTrigger>
    <DropdownMenuContent align="end" class="w-56">
      <DropdownMenuLabel>{{ rows.length === 1 ? 'The row' : `The ${formatCount(rows.length)} rows` }} on this page</DropdownMenuLabel>
      <DropdownMenuItem @select="download('csv')"><FileSpreadsheet /> Download as CSV</DropdownMenuItem>
      <DropdownMenuItem @select="download('json')"><FileJson /> Download as JSON</DropdownMenuItem>
      <DropdownMenuItem @select="copyJson"><Copy /> Copy as JSON</DropdownMenuItem>
    </DropdownMenuContent>
  </DropdownMenu>
</template>
