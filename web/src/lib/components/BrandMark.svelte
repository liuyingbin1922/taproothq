<script lang="ts">
  // The Taproot brand mark — an upward arrow rising from a taproot. `fill="currentColor"`
  // carries the semantic forest tone in light mode and sage in dark mode, exactly
  // like the wordmark beside it. Shared by the desktop header (TopBar) and the
  // mobile drawer (HeaderMenu) so the geometry lives in one place. aria-hidden:
  // callers pair it with the visible "taproot" text, which names the link. The
  // OG-image copy in server/og/shared.ts is a separately rendered PNG (satori)
  // and intentionally does not route through here.
  let { class: cls = 'size-5 shrink-0 text-brand-strong' }: { class?: string } = $props();
</script>

<svg viewBox="0 0 512 512" class={cls} fill="currentColor" aria-hidden="true" xmlns="http://www.w3.org/2000/svg">
  <path d="M256 40 344 168H296V336H216V168H168Z" />
  <path d="M232 316 108 452l24 28 120-116z" />
  <path d="M280 316 404 452l-24 28-120-116z" />
  <path d="M238 316h36l-6 164h-24z" />
</svg>
