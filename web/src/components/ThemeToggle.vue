<script setup lang="ts">
import { Check, Monitor, Moon, Sun } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { setTheme, theme } from '@/lib/theme'

const OPTIONS = [
  { value: 'light', label: 'Light', icon: Sun },
  { value: 'dark', label: 'Dark', icon: Moon },
  { value: 'system', label: 'Match my device', icon: Monitor },
] as const
</script>

<template>
  <DropdownMenu>
    <DropdownMenuTrigger as-child>
      <Button variant="ghost" size="icon" class="text-muted-foreground hover:text-foreground" aria-label="Change theme">
        <Sun class="dark:hidden" />
        <Moon class="hidden dark:block" />
      </Button>
    </DropdownMenuTrigger>
    <DropdownMenuContent align="end" class="min-w-44">
      <DropdownMenuItem v-for="o in OPTIONS" :key="o.value" :class="theme === o.value && 'font-medium text-foreground'" @click="setTheme(o.value)">
        <component :is="o.icon" class="text-muted-foreground" /> {{ o.label }}
        <Check v-if="theme === o.value" class="ml-auto" aria-hidden="true" />
      </DropdownMenuItem>
    </DropdownMenuContent>
  </DropdownMenu>
</template>
