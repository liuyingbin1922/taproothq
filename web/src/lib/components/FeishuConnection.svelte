<script lang="ts">
  import { Check, Copy, MessageSquareText } from '@lucide/svelte';
  import { announce } from '#lib/announce.svelte.js';
  import { notifications } from '#lib/notifications.svelte.js';
  import { errorMessage } from '#lib/utils.js';
  import { Badge, Button } from '#lib/ui/index.js';

  const feishu = $derived(notifications.feishu);
  let busy = $state(false);
  let connecting = $state(false);
  let command = $state('');
  let instructions = $state('');
  let error = $state('');
  let copyFeedback = $state('');

  async function connect() {
    if (busy) return;
    busy = true;
    error = '';
    copyFeedback = '';
    try {
      const link = await notifications.linkFeishu();
      command = `/start ${link.token}`;
      instructions = link.instructions;
      connecting = true;
    } catch (e) {
      error = errorMessage(e, 'Could not start the Feishu connection. Please try again.');
      announce(error, 'assertive');
    } finally {
      busy = false;
    }
  }

  async function copyCommand() {
    const field = document.getElementById('feishu-link-command');
    if (!(field instanceof HTMLInputElement) || !field.value) return;
    try {
      await navigator.clipboard.writeText(field.value);
      copyFeedback = 'Copied';
    } catch {
      copyFeedback = 'Copy failed';
    }
  }

  async function recheck() {
    if (busy) return;
    busy = true;
    error = '';
    try {
      await notifications.refreshFeishu();
      if (notifications.feishu.linked) {
        connecting = false;
        command = '';
        instructions = '';
        announce('Feishu connected.');
      } else {
        error = 'Not connected yet — send the command to the Feishu bot, then retry.';
        announce(error, 'assertive');
      }
    } catch (e) {
      error = errorMessage(e, 'Could not check the connection. Please try again.');
      announce(error, 'assertive');
    } finally {
      busy = false;
    }
  }

  async function disconnect() {
    if (busy) return;
    busy = true;
    error = '';
    try {
      await notifications.unlinkFeishu();
      announce('Feishu disconnected.');
    } catch (e) {
      error = errorMessage(e, 'Could not disconnect Feishu. Please try again.');
      announce(error, 'assertive');
    } finally {
      busy = false;
    }
  }
</script>

{#if feishu.enabled}
  <div class="rounded-xl border border-border bg-card p-4">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <div class="min-w-0">
        <div class="flex items-center gap-2 text-sm font-medium">
          <MessageSquareText class="h-4 w-4" aria-hidden="true" /> Feishu / Lark
          {#if feishu.linked}
            <Badge variant="outline" class="border-brand-ring/40 text-brand-strong">Connected</Badge>
          {/if}
        </div>
        <p class="mt-1 text-xs text-muted-foreground">
          {feishu.linked
            ? 'Turn on alerts for individual saved searches from the search itself.'
            : 'Connect the bot once, then turn on alerts from any saved search.'}
        </p>
      </div>
      <div class="shrink-0">
        {#if feishu.linked}
          <Button variant="outline" size="sm" disabled={busy} onclick={disconnect}>
            {busy ? 'Disconnecting…' : 'Disconnect'}
          </Button>
        {:else}
          <Button variant="primary" size="sm" disabled={busy} onclick={connect}>
            {busy ? 'Starting…' : 'Connect'}
          </Button>
        {/if}
      </div>
    </div>

    {#if connecting && !feishu.linked}
      <div class="mt-3 flex flex-col gap-2 border-t border-border pt-3">
        <p class="text-xs text-muted-foreground">{instructions}</p>
        <div class="flex flex-wrap items-center gap-2">
          <input
            id="feishu-link-command"
            aria-label="Feishu link command"
            class="min-w-0 flex-1 basis-56 rounded-md border border-border bg-background px-3 py-2 font-mono text-xs"
            readonly
            value={command}
            onfocus={(event) => event.currentTarget.select()}
          />
          <Button type="button" variant="outline" size="sm" onclick={copyCommand}>
            {#if copyFeedback === 'Copied'}
              <Check class="size-4" aria-hidden="true" />
            {:else}
              <Copy class="size-4" aria-hidden="true" />
            {/if}
            Copy command
          </Button>
          <span role="status" class="min-h-4 text-xs text-muted-foreground">{copyFeedback}</span>
        </div>
        <p class="text-xs text-muted-foreground">
          Sent the command?
          <button
            type="button"
            onclick={recheck}
            disabled={busy}
            class="font-medium text-foreground underline underline-offset-2 hover:opacity-80"
          >
            I’ve connected
          </button>.
        </p>
      </div>
    {/if}
    {#if error}
      <p class="mt-2 text-xs text-destructive" role="alert">{error}</p>
    {/if}
  </div>
{/if}
