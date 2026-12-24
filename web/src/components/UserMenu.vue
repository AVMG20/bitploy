<script setup lang="ts">
import { computed } from 'vue'
import { useRouter } from 'vue-router'
import { LogOut, Monitor, Moon, Settings, ShieldCheck, Sun } from 'lucide-vue-next'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { useSession } from '@/composables/useSession'
import { api } from '@/lib/api'
import { forgetThisBrowser } from '@/lib/push'
import { queryClient } from '@/lib/queryClient'
import { toastError } from '@/lib/notify'
import { setTheme, theme, type ThemeChoice } from '@/lib/theme'

const router = useRouter()
const { user, isAdmin } = useSession()

const initials = computed(() => {
  const n = user.value?.name || user.value?.email || '?'
  return n
    .split(/\s+/)
    .map((p) => p[0])
    .slice(0, 2)
    .join('')
    .toUpperCase()
})

async function logout() {
  try {
    await forgetThisBrowser()
    await api.logout()
  } catch (e) {
    toastError(e)
  }
  queryClient.clear()
  await router.replace({ name: 'login' })
}
</script>

<template>
  <DropdownMenu>
    <DropdownMenuTrigger as-child>
      <button type="button" class="ml-0.5 rounded-full outline-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring" aria-label="Account menu">
        <Avatar class="size-8">
          <AvatarFallback class="bg-primary/12 text-xs font-semibold text-primary-text">{{ initials }}</AvatarFallback>
        </Avatar>
      </button>
    </DropdownMenuTrigger>
    <DropdownMenuContent align="end" class="w-64">
      <div class="px-2.5 pt-1.5 pb-2.5">
        <p class="truncate text-sm font-medium">{{ user?.name || user?.email }}</p>
        <p v-if="user?.name" class="truncate text-[13px] text-muted-foreground">{{ user?.email }}</p>
      </div>
      <DropdownMenuSeparator />
      <DropdownMenuItem @click="router.push('/settings')"><Settings /> Settings</DropdownMenuItem>
      <DropdownMenuItem v-if="isAdmin" @click="router.push('/admin')"><ShieldCheck /> Admin</DropdownMenuItem>
      <DropdownMenuSeparator />
      <DropdownMenuLabel>Theme</DropdownMenuLabel>
      <DropdownMenuRadioGroup :model-value="theme" @update:model-value="(v) => setTheme(v as ThemeChoice)">
        <DropdownMenuRadioItem value="light"><Sun /> Light</DropdownMenuRadioItem>
        <DropdownMenuRadioItem value="dark"><Moon /> Dark</DropdownMenuRadioItem>
        <DropdownMenuRadioItem value="system"><Monitor /> Match my device</DropdownMenuRadioItem>
      </DropdownMenuRadioGroup>
      <DropdownMenuSeparator />
      <DropdownMenuItem @click="logout"><LogOut /> Log out</DropdownMenuItem>
    </DropdownMenuContent>
  </DropdownMenu>
</template>
