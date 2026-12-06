<script setup lang="ts">
import { RouterLink } from 'vue-router'
import { ArrowLeft } from 'lucide-vue-next'
import AuthShell from '@/components/AuthShell.vue'
import { Button } from '@/components/ui/button'
</script>

<template>
  <AuthShell title="Page not found" description="Nothing lives at this address. Check the link.">
    <Button as-child size="lg" class="w-full"><RouterLink to="/"><ArrowLeft /> Back to your projects</RouterLink></Button>
  </AuthShell>
</template>
