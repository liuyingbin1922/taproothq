<script lang="ts" module>
  import { tv, type VariantProps } from 'tailwind-variants';

  export const badgeVariants = tv({
    base: 'inline-flex items-center rounded-sm border px-1.5 py-0.5 font-mono text-xs font-medium uppercase tracking-wider tabular-nums',
    variants: {
      variant: {
        secondary: 'border-transparent bg-sage text-brand-strong',
        outline: 'border-line text-muted-ink',
        brand: 'border-transparent bg-brand text-brand-foreground',
        missing: 'border-clay/30 bg-clay/10 text-clay',
      },
    },
    defaultVariants: { variant: 'secondary' },
  });

  export type BadgeVariant = VariantProps<typeof badgeVariants>['variant'];
</script>

<script lang="ts">
  import type { Snippet } from 'svelte';
  import { cn } from './cn.js';

  let {
    variant = 'secondary',
    class: className,
    children,
  }: { variant?: BadgeVariant; class?: string; children: Snippet } = $props();
</script>

<span class={cn(badgeVariants({ variant }), className)}>
  {@render children()}
</span>
