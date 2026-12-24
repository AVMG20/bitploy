import type { VariantProps } from 'class-variance-authority'
import { cva } from 'class-variance-authority'

export { default as Button } from './Button.vue'

export const buttonVariants = cva(
  'group/button inline-flex shrink-0 items-center justify-center rounded-lg border border-transparent bg-clip-padding text-sm font-medium whitespace-nowrap transition-[color,background-color,border-color,box-shadow,scale] duration-150 outline-none select-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring active:not-aria-[haspopup]:scale-[0.98] disabled:pointer-events-none disabled:opacity-50 aria-invalid:border-destructive [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*=size-])]:size-4 motion-reduce:active:scale-100',
  {
    variants: {
      variant: {
        // Disabled: grey with readable text, not a pale green with white text on it.
        default: 'bg-primary text-primary-foreground hover:bg-primary/88 disabled:bg-muted disabled:text-muted-foreground disabled:opacity-100',
        outline: 'border-input bg-card text-foreground hover:bg-muted aria-expanded:bg-muted dark:bg-transparent dark:hover:bg-accent dark:aria-expanded:bg-accent',
        secondary: 'bg-secondary text-secondary-foreground hover:bg-foreground/10 aria-expanded:bg-foreground/10',
        ghost: 'hover:bg-foreground/6 hover:text-foreground aria-expanded:bg-foreground/6 aria-expanded:text-foreground',
        destructive: 'bg-destructive/9 text-destructive hover:bg-destructive/16 focus-visible:outline-destructive dark:bg-destructive/14 dark:hover:bg-destructive/22',
        link: 'text-primary-text underline-offset-4 hover:underline',
      },
      size: {
        'default': 'h-9 gap-2 px-3.5 has-data-[icon=inline-end]:pr-3 has-data-[icon=inline-start]:pl-3',
        'xs': 'h-7 gap-1.5 rounded-md px-2 text-xs [&_svg:not([class*=size-])]:size-3.5',
        'sm': 'h-8 gap-1.5 rounded-md px-3 text-[13px] [&_svg:not([class*=size-])]:size-3.5',
        'lg': 'h-10 gap-2 px-4',
        'icon': 'size-9',
        'icon-xs': 'size-7 rounded-md [&_svg:not([class*=size-])]:size-3.5',
        'icon-sm': 'size-8 rounded-md',
        'icon-lg': 'size-10',
      },
    },
    defaultVariants: {
      variant: 'default',
      size: 'default',
    },
  },
)
export type ButtonVariants = VariantProps<typeof buttonVariants>
