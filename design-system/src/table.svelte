<script lang="ts" module>
  import { tv } from 'tailwind-variants';

  /**
   * The component renders `table`/`thead`/`tbody`; rows and cells stay with the
   * caller, since only the caller knows the columns. Hence `tr`/`th`/`td` are
   * exported as classes to apply by hand:
   * `<td class={tableVariants().td()}>`.
   */
  export const tableVariants = tv({
    base: 'w-full caption-bottom text-sm',
    slots: {
      thead: 'border-b border-line [&_tr]:border-b',
      tbody: '[&_tr:last-child]:border-0',
      tr: 'border-b border-line transition-colors hover:bg-sage/30',
      th: 'h-10 px-3 text-left font-mono text-xs font-medium uppercase tracking-widest text-muted-ink',
      td: 'p-3 align-middle',
    },
  });
</script>

<script lang="ts">
  import type { Snippet } from 'svelte';
  import { cn } from './cn.js';

  let { class: className, header, children }: { class?: string; header?: Snippet; children: Snippet } = $props();

  const slots = tableVariants();
</script>

<div class={cn('w-full overflow-x-auto', className)}>
  <table class={slots.base()}>
    {#if header}
      <thead class={slots.thead()}>
        {@render header()}
      </thead>
    {/if}
    <tbody class={slots.tbody()}>
      {@render children()}
    </tbody>
  </table>
</div>
