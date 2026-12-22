<script lang="ts">
  import type { HTMLAttributes } from 'svelte/elements';
  import { cn } from '#lib/ui/index.js';

  let { children, class: className, ...rest }: HTMLAttributes<HTMLHeadingElement> = $props();
</script>

<h1
  {...rest}
  class={cn('break-words font-display text-3xl font-semibold tracking-tight text-ink max-lg:text-2xl', className)}
>
  {@render children?.()}
</h1>
