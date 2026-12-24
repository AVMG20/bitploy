<script setup lang="ts">
// bitploy's own database, under the Admin sections like the other Admin pages.
import DatabasePage from '../app/database/DatabasePage.vue'
import AdminTabBar from './AdminTabBar.vue'
</script>

<template>
  <div class="grid min-w-0 gap-6">
    <AdminTabBar tab="database" />
    <DatabasePage admin />
  </div>
</template>
