/** One page of an app. Shared by the page and the quick switcher. */
export interface AppTab {
  name: string
  label: string
  /** Only for apps with a web address (not background workers). */
  webOnly?: boolean
  /** Only when the app's saved files hold a SQLite database. */
  database?: boolean
  /** Only when the viewer may open a shell in the app's container (terminalOffered). */
  terminal?: boolean
}

/** Every page of an app, in the order of the section row and the quick switcher. */
export const APP_TABS: AppTab[] = [
  { name: 'app', label: 'Overview' },
  { name: 'app-deployments', label: 'Deployments' },
  { name: 'app-logs', label: 'Logs' },
  { name: 'app-traffic', label: 'Metrics' },
  { name: 'app-variables', label: 'Variables' },
  { name: 'app-domains', label: 'Domains', webOnly: true },
  { name: 'app-storage', label: 'Storage' },
  { name: 'app-database-default', label: 'Database', database: true },
  { name: 'app-terminal', label: 'Terminal', terminal: true },
  { name: 'app-settings', label: 'Settings' },
]

/** Pages with forms and lists to change things: one readable column. */
const CONFIG_NAMES = new Set(['app-settings', 'app-variables', 'app-domains', 'app-storage'])
export const isConfigRoute = (name: unknown): boolean => CONFIG_NAMES.has(String(name ?? ''))
