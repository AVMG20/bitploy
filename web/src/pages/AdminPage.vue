<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { TabsContent } from '@/components/ui/tabs'
import { useQueryParam } from '@/composables/useQueryParam'
import AdminApps from './admin/AdminApps.vue'
import AdminAudit from './admin/AdminAudit.vue'
import AdminDomains from './admin/AdminDomains.vue'
import AdminGithub from './admin/AdminGithub.vue'
import AdminInvites from './admin/AdminInvites.vue'
import AdminJobs from './admin/AdminJobs.vue'
import AdminServer from './admin/AdminServer.vue'
import AdminSignups from './admin/AdminSignups.vue'
import AdminTabBar from './admin/AdminTabBar.vue'
import AdminUsers from './admin/AdminUsers.vue'
import { ADMIN_PAGE_TABS, type AdminTab } from './admin/adminTabs'

const route = useRoute()

// The open tab is in the address (?tab=apps), so a reload or a link keeps it.
// "database" has a wide page of its own (AdminDatabasePage) under the same sections.
const param = useQueryParam<AdminTab>('tab', 'users', ADMIN_PAGE_TABS)
// GitHub sends the admin back here with ?code=...&state=... after creating the app.
const tab = computed<AdminTab>(() => (route.query.code && !route.query.tab ? 'github' : param.value))
</script>

<template>
  <div class="min-w-0">
    <AdminTabBar :tab="tab">
      <TabsContent value="users"><AdminUsers /></TabsContent>
      <TabsContent value="invites"><AdminInvites /></TabsContent>
      <TabsContent value="signups"><AdminSignups /></TabsContent>
      <TabsContent value="server"><AdminServer /></TabsContent>
      <TabsContent value="jobs"><AdminJobs /></TabsContent>
      <TabsContent value="apps"><AdminApps /></TabsContent>
      <TabsContent value="domains"><AdminDomains /></TabsContent>
      <TabsContent value="github"><AdminGithub /></TabsContent>
      <TabsContent value="audit"><AdminAudit /></TabsContent>
    </AdminTabBar>
  </div>
</template>
