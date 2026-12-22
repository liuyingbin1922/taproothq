<script lang="ts">
  import type { Snippet } from 'svelte';
  import { cn } from './cn.js';

  let { class: className, children }: { class?: string; children: Snippet } = $props();
</script>

<div class={cn('rounded-lg border border-line bg-surface text-card-foreground', className)}>
  {@render children()}
</div>
