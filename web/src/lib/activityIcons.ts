import { Check, Database, Globe, KeyRound, Rocket, Sparkles, TriangleAlert, User } from 'lucide-vue-next'
import { auditGroup } from './audit'

// The icon and tone of one activity entry, the same on Home (Recent activity)
// and in the activity timelines: red for what broke, the accent for what an AI
// assistant did, green for what went live, grey for everything else.

export type ActivityTone = 'mcp' | 'ok' | 'bad' | 'muted'

const ICONS = { apps: Globe, deploys: Rocket, data: Database, domains: Globe, access: KeyRound, github: Rocket, admin: User } as const
const BAD_ACTIONS = new Set(['deployment.failed', 'app.crashed', 'app.container_died', 'app.oom', 'app.unhealthy', 'app.disk_stopped', 'backup.restore_failed', 'domain.failed'])
const OK_ACTIONS = new Set(['deployment.running', 'app.healthy', 'domain.active'])

export function activityTone(r: { action: string; channel: string }): ActivityTone {
  if (BAD_ACTIONS.has(r.action)) return 'bad'
  if (r.channel === 'mcp') return 'mcp'
  if (OK_ACTIONS.has(r.action)) return 'ok'
  return 'muted'
}

export function activityIcon(r: { action: string; channel: string }) {
  const tone = activityTone(r)
  if (tone === 'bad') return TriangleAlert
  if (tone === 'mcp') return Sparkles
  if (tone === 'ok') return Check
  return ICONS[auditGroup(r.action)]
}

/** Classes for the round icon tile in front of an entry. */
export const ACTIVITY_ICON_CLASS: Record<ActivityTone, string> = {
  mcp: 'border-brand/30 text-primary-text',
  ok: 'border-success/30 text-success',
  bad: 'border-destructive/35 text-destructive',
  muted: 'text-muted-foreground',
}
