<script lang="ts" module>
  import { tv, type VariantProps } from 'tailwind-variants';

  export const chipVariants = tv({
    base: 'inline-flex items-center rounded-sm border px-1.5 py-0.5 font-mono text-xs font-medium uppercase tracking-wider transition-colors',
    variants: {
      variant: {
        default: 'border-line bg-transparent text-muted-ink',
        primary: 'border-transparent bg-brand text-brand-foreground',
        secondary: 'border-transparent bg-sage text-brand-strong',
        brand: 'border-transparent bg-sage text-brand-strong',
        destructive: 'border-clay/30 bg-clay/10 text-clay',
      },
    },
    defaultVariants: { variant: 'default' },
  });

  export type ChipVariant = VariantProps<typeof chipVariants>['variant'];
</script>

<script lang="ts">
  import type { Snippet } from 'svelte';
  import { cn } from './cn.js';

  let {
    variant = 'default',
    class: className,
    children,
  }: { variant?: ChipVariant; class?: string; children: Snippet } = $props();
</script>

<span class={cn(chipVariants({ variant }), className)}>
  {@render children()}
</span>
