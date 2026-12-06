<script setup lang="ts">
import { ref } from 'vue'
import { RouterLink, useRoute, useRouter } from 'vue-router'
import { useForm } from 'vee-validate'
import { toTypedSchema } from '@vee-validate/zod'
import { z } from 'zod'
import AuthShell from '@/components/AuthShell.vue'
import { Button } from '@/components/ui/button'
import { FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/components/ui/form'
import { Input } from '@/components/ui/input'
import { Alert, AlertDescription, AlertTitle } from '@/components/ui/alert'
import { api, ApiError } from '@/lib/api'
import { queryClient } from '@/lib/queryClient'
import { SESSION_KEY } from '@/composables/useSession'
import { useSignupRules } from '@/composables/queries'
import { safeNext } from '@/lib/utils'

const route = useRoute()
const router = useRouter()
const failure = ref<ApiError | null>(null)
const busy = ref(false)
// With open signup (Admin > Signups) anyone can make an account on /invite/open.
const rules = useSignupRules()

const { handleSubmit } = useForm({
  initialValues: { email: '', password: '' },
  validationSchema: toTypedSchema(
    z.object({
      // Only the shape: the server knows which addresses have an account (a@b.c can be one).
      email: z.string().trim().min(1, 'Enter your email address.').regex(/^[^\s@]+@[^\s@]+$/, 'An email address has an @ in it, like ada@example.com.'),
      password: z.string().min(1, 'Enter your password.'),
    }),
  ),
})

const submit = handleSubmit(async (values) => {
  if (busy.value) return
  busy.value = true
  failure.value = null
  try {
    await api.login(values.email.trim(), values.password)
    await queryClient.fetchQuery({ queryKey: SESSION_KEY, queryFn: api.session, staleTime: 0 })
    await router.replace(safeNext(route.query.next))
  } catch (e) {
    failure.value = e instanceof ApiError ? e : new ApiError(0, { message: 'Could not log in.' })
  } finally {
    busy.value = false
  }
})
</script>

<template>
  <AuthShell title="Log in">
    <form class="grid gap-4" novalidate @submit.prevent="submit">
      <Alert v-if="failure" variant="destructive">
        <AlertTitle>{{ failure.message }}</AlertTitle>
        <AlertDescription v-if="failure.hint">{{ failure.hint }}</AlertDescription>
      </Alert>
      <FormField v-slot="{ componentField }" name="email">
        <FormItem>
          <FormLabel>Email</FormLabel>
          <FormControl>
            <Input type="email" autocomplete="username" autofocus v-bind="componentField" />
          </FormControl>
          <FormMessage />
        </FormItem>
      </FormField>
      <FormField v-slot="{ componentField }" name="password">
        <FormItem>
          <FormLabel>Password</FormLabel>
          <FormControl>
            <Input type="password" autocomplete="current-password" v-bind="componentField" />
          </FormControl>
          <FormMessage />
        </FormItem>
      </FormField>
      <Button type="submit" size="lg" :disabled="busy" class="mt-1 w-full">{{ busy ? 'Logging in...' : 'Log in' }}</Button>
      <div class="mt-1 grid gap-1.5 border-t pt-4 text-center text-xs text-muted-foreground">
        <template v-if="rules.data.value?.open_signup">
          <p>No account yet? <RouterLink to="/invite/open" class="font-medium text-foreground underline-offset-4 hover:underline">Make one</RouterLink>.</p>
          <p>Forgot your password? Ask an admin for a reset link.</p>
        </template>
        <p v-else>No account, or forgot your password? Ask an admin of this server.</p>
      </div>
    </form>
  </AuthShell>
</template>
