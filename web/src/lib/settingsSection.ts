import type { InjectionKey } from 'vue'

/** Provided by a page with a side menu: its SettingsSections put their heading above the cards. */
export const STACK_SECTIONS: InjectionKey<boolean> = Symbol('stack-sections')
