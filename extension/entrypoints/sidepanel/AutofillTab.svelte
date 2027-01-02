<script lang="ts">
  import { Button, Card } from 'freehire-design-system';
  import {
    AlertCircle,
    Check,
    ChevronDown,
    Crosshair,
    Loader,
    RectangleEllipsis,
    RefreshCw,
    Square,
  } from '@lucide/svelte';
  import type { HireUser } from '../../lib/auth';
  import type { ProposedRow } from '../../lib/fillProposal';
  import type { AutofillPreview } from './autofillPreview.svelte';

  let {
    user,
    authReady,
    preview,
    onSignIn,
    onReveal,
  }: {
    user: HireUser | null;
    authReady: boolean;
    preview: AutofillPreview;
    onSignIn: () => void;
    onReveal: (label: string, frame: number, form: number) => void;
  } = $props();

  function sourceBadge(source: ProposedRow['source']): string {
    if (source === 'profile') return 'Profile';
    if (source === 'bank') return 'Saved';
    if (source === 'llm') return 'AI';
    return '';
  }

  function isLoneCheckbox(row: ProposedRow): boolean {
    return row.type === 'checkbox' && !row.options?.length;
  }
</script>

{#snippet rowCard(row: ProposedRow)}
  <div class="row" class:filled={row.status === 'filled'} class:manual={row.status === 'manual'}>
    <div class="row-top">
      {#if !row.duplicate}
        <input
          type="checkbox"
          class="tick"
          checked={row.enabled}
          disabled={preview.filling || (row.value.trim() === '' && row.status !== 'filled')}
          aria-label="Include {row.label}"
          onchange={(e) => preview.setEnabled(row.key, e.currentTarget.checked)}
        />
      {/if}
      <button
        type="button"
        class="row-label"
        title="Show this field on the page"
        onclick={() => onReveal(row.label, row.frame, row.form)}
      >
        {row.label}{#if row.required}<span class="req" aria-hidden="true">*</span>{/if}
      </button>
      <div class="row-side">
        {#if sourceBadge(row.source)}
          <span class="badge" class:llm={row.source === 'llm'}>{sourceBadge(row.source)}</span>
        {/if}
        {#if row.status === 'filling'}
          <Loader class="size-3.5 spin" />
        {:else if row.status === 'filled'}
          <Check class="size-3.5 done" />
        {:else if row.status === 'manual'}
          <AlertCircle class="size-3.5 warn" />
        {/if}
        <button
          type="button"
          class="icon-btn"
          aria-label="Locate {row.label} on page"
          title="Show on page"
          onclick={() => onReveal(row.label, row.frame, row.form)}
        >
          <Crosshair class="size-3.5" />
        </button>
      </div>
    </div>

    {#if row.duplicate}
      <p class="row-note">{row.note}</p>
    {:else if isLoneCheckbox(row)}
      <select
        class="control"
        value={row.value}
        disabled={preview.filling}
        onchange={(e) => preview.setValue(row.key, e.currentTarget.value)}
      >
        <option value="">Don't set</option>
        <option value="true">Check</option>
        <option value="false">Uncheck</option>
      </select>
    {:else if !row.combo && row.tag === 'select' && row.options?.length}
      <select
        class="control"
        value={row.value}
        disabled={preview.filling}
        onchange={(e) => preview.setValue(row.key, e.currentTarget.value)}
      >
        <option value="">Select an option…</option>
        {#each row.options.filter((o) => o.trim() !== '') as opt (opt)}
          <option value={opt}>{opt}</option>
        {/each}
      </select>
    {:else}
      <input
        type="text"
        class="control"
        placeholder={row.combo ? 'Option to look for in dropdown…' : 'Type an answer…'}
        value={row.value}
        disabled={preview.filling}
        oninput={(e) => preview.setValue(row.key, e.currentTarget.value)}
      />
    {/if}
    {#if row.note && row.status === 'manual'}
      <p class="row-note warn-text">{row.note}</p>
    {/if}
  </div>
{/snippet}

<div class="autofill-panel">
  <div class="scroll">
    {#if user}
      <Card class="summary-card">
        <div class="summary-head">
          <div>
            <p class="title">Autofill application form</p>
            <p class="sub">
              {preview.rows.length > 0
                ? `${preview.rows.length} field${preview.rows.length === 1 ? '' : 's'} on this page`
                : 'Open the application form on the page, then press Refresh.'}
            </p>
          </div>
          <button
            type="button"
            class="icon-btn refresh"
            title="Reload fields and answers from page"
            aria-label="Refresh form"
            disabled={preview.loading || preview.filling}
            onclick={() => preview.load(true)}
          >
            <RefreshCw class="size-4" />
          </button>
        </div>

        {#if preview.requiredStats.total > 0}
          {@const st = preview.requiredStats}
          <div class="req-bar-row">
            <span class="req-count">Required answered: {st.answered}/{st.total}</span>
          </div>
          <div class="bar">
            <div class="fill" style="width: {st.total ? (st.answered / st.total) * 100 : 0}%"></div>
          </div>
        {/if}
        {#if preview.suggesting}
          <p class="ai-status">Finding answers from your profile for the remaining questions…</p>
        {/if}
        {#if preview.aiNote}
          <p class="ai-note">{preview.aiNote}</p>
        {/if}
      </Card>

      {#if preview.loading && preview.rows.length === 0}
        <p class="empty">Reading this page's form…</p>
      {:else if preview.rows.length === 0}
        <p class="empty">
          No form fields found yet. On a careers site, click <strong>Apply</strong> on the page first so the application form
          opens, then press the refresh button above.
        </p>
      {:else}
        {#if preview.ready.length > 0}
          <section>
            <div class="group-head">
              <span class="group-title">Ready to fill ({preview.ready.length})</span>
              <button
                type="button"
                class="mini-link"
                onclick={() =>
                  preview.setGroupEnabled(
                    'ready',
                    preview.ready.some((r) => !r.enabled),
                  )}
              >
                {preview.ready.every((r) => r.enabled) ? 'Uncheck all' : 'Check all'}
              </button>
            </div>
            <div class="rows">
              {#each preview.ready as row (row.key)}
                {@render rowCard(row)}
              {/each}
            </div>
          </section>
        {/if}

        {#if preview.needs.length > 0}
          <section>
            <div class="group-head">
              <span class="group-title">Needs an answer ({preview.needs.length})</span>
            </div>
            <p class="group-hint">Type an answer once here — it fills onto the page with the others.</p>
            <div class="rows">
              {#each preview.needs as row (row.key)}
                {@render rowCard(row)}
              {/each}
            </div>
          </section>
        {/if}

        {#if preview.answered.length > 0}
          <details class="answered">
            <summary>
              <ChevronDown class="size-3.5 chevron" />
              Already answered on page ({preview.answered.length})
            </summary>
            <p class="group-hint">Tick a row only if you want to overwrite what's on the page.</p>
            <div class="rows">
              {#each preview.answered as row (row.key)}
                {@render rowCard(row)}
              {/each}
            </div>
          </details>
        {/if}

        {#if preview.notice}
          <p class="notice">{preview.notice}</p>
        {/if}
      {/if}
    {:else if authReady}
      <div class="signed-out">
        <p>Sign in to taproot to autofill application forms with your profile and saved answers.</p>
        <Button variant="primary" onclick={onSignIn}>Sign in</Button>
      </div>
    {/if}
  </div>

  {#if user && preview.rows.length > 0}
    <div class="footer">
      {#if preview.filling}
        <p class="progress-text">
          Filling {preview.progress.done} of {preview.progress.total} — {preview.rows.find(
            (r) => r.status === 'filling',
          )?.label ?? ''}
        </p>
        <Button
          class="w-full"
          variant="outline"
          size="lg"
          onclick={() => (preview.walkStop = true)}
          disabled={preview.walkStop}
        >
          {preview.walkStop ? 'Stopping…' : 'Stop'}
          <Square class="size-4" />
        </Button>
      {:else}
        <label class="save-toggle">
          <input type="checkbox" bind:checked={preview.saveAnswers} />
          Save new answers for future forms
        </label>
        <Button
          class="w-full"
          variant="primary"
          size="lg"
          disabled={preview.selectedCount === 0}
          onclick={() => preview.applySelected()}
        >
          Fill {preview.selectedCount > 0 ? `${preview.selectedCount} ` : ''}selected {preview.selectedCount === 1
            ? 'field'
            : 'fields'}
          <RectangleEllipsis class="size-4" />
        </Button>
        <p class="no-submit">Never submits the application — you review and submit.</p>
      {/if}
    </div>
  {/if}
</div>

<style>
  .autofill-panel {
    flex: 1;
    min-height: 0;
    display: flex;
    flex-direction: column;
  }
  .scroll {
    flex: 1;
    min-height: 0;
    overflow-y: auto;
    padding: 12px;
    display: flex;
    flex-direction: column;
    gap: 12px;
  }
  .scroll > :global(*) {
    flex-shrink: 0;
  }
  :global(.summary-card) {
    padding: 12px 14px;
  }
  .summary-head {
    display: flex;
    justify-content: space-between;
    align-items: flex-start;
    gap: 8px;
  }
  .title {
    margin: 0;
    font-size: 13px;
    font-weight: 600;
    color: var(--foreground);
  }
  .sub {
    margin: 2px 0 0;
    font-size: 12px;
    color: var(--muted-foreground);
  }
  .req-bar-row {
    margin-top: 8px;
  }
  .req-count {
    font-size: 11px;
    color: var(--muted-foreground);
  }
  .bar {
    margin-top: 5px;
    height: 5px;
    border-radius: 999px;
    background: var(--muted);
    overflow: hidden;
  }
  .fill {
    height: 100%;
    background: var(--brand);
    transition: width 200ms ease-out;
  }
  .ai-status {
    margin: 8px 0 0;
    font-size: 11px;
    color: var(--brand-strong);
  }
  .ai-note {
    margin: 8px 0 0;
    font-size: 11px;
    color: var(--muted-foreground);
  }
  .group-head {
    display: flex;
    justify-content: space-between;
    align-items: center;
    padding: 0 2px 6px;
  }
  .group-title {
    font-size: 11px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--muted-foreground);
  }
  .group-hint {
    margin: -2px 2px 6px;
    font-size: 11px;
    color: var(--muted-foreground);
  }
  .mini-link {
    border: 0;
    background: none;
    color: var(--brand-strong);
    font: inherit;
    font-size: 11px;
    cursor: pointer;
    padding: 0;
  }
  .rows {
    display: flex;
    flex-direction: column;
    gap: 6px;
  }
  .row {
    padding: 8px 10px;
    border: 1px solid var(--border);
    border-radius: 8px;
    background: var(--background);
  }
  .row.filled {
    border-color: var(--brand);
  }
  .row.manual {
    border-color: var(--warning);
  }
  .row-top {
    display: flex;
    align-items: flex-start;
    gap: 6px;
    margin-bottom: 6px;
  }
  .tick {
    margin: 3px 0 0;
    flex-shrink: 0;
    accent-color: var(--brand);
  }
  .row-label {
    flex: 1;
    min-width: 0;
    border: 0;
    background: none;
    padding: 1px 0;
    text-align: left;
    font: inherit;
    font-size: 12px;
    font-weight: 500;
    line-height: 1.35;
    color: var(--foreground);
    cursor: pointer;
    word-break: break-word;
  }
  .row-label:hover {
    color: var(--brand-strong);
  }
  .req {
    color: var(--warning-strong);
    margin-left: 2px;
  }
  .row-side {
    display: flex;
    align-items: center;
    gap: 4px;
    flex-shrink: 0;
  }
  .badge {
    font-size: 10px;
    padding: 1px 6px;
    border-radius: 999px;
    background: var(--brand-muted);
    color: var(--brand-strong);
  }
  .badge.llm {
    background: var(--accent);
  }
  .icon-btn {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    border: 0;
    background: none;
    color: var(--muted-foreground);
    padding: 3px;
    border-radius: 4px;
    cursor: pointer;
  }
  .icon-btn:hover {
    background: var(--accent);
    color: var(--foreground);
  }
  .control {
    width: 100%;
    box-sizing: border-box;
    padding: 6px 8px;
    font: inherit;
    font-size: 12px;
    color: var(--foreground);
    background: var(--background);
    border: 1px solid var(--border);
    border-radius: 6px;
  }
  .control:focus {
    outline: 2px solid var(--brand);
    outline-offset: -1px;
    border-color: transparent;
  }
  .row-note {
    margin: 4px 0 0;
    font-size: 11px;
    color: var(--muted-foreground);
  }
  .warn-text {
    color: var(--warning-strong);
  }
  .answered summary {
    display: flex;
    align-items: center;
    gap: 4px;
    cursor: pointer;
    font-size: 11px;
    font-weight: 600;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: var(--muted-foreground);
    padding: 4px 2px 8px;
    list-style: none;
  }
  .answered summary::-webkit-details-marker {
    display: none;
  }
  .answered .rows {
    margin-top: 6px;
  }
  .notice {
    margin: 0;
    padding: 9px 11px;
    border-radius: 8px;
    background: var(--brand-muted);
    color: var(--brand-strong);
    font-size: 12px;
    line-height: 1.4;
  }
  .empty {
    margin: 8px 2px;
    font-size: 12px;
    line-height: 1.5;
    color: var(--muted-foreground);
  }
  .signed-out {
    text-align: center;
    padding: 24px 8px;
    display: flex;
    flex-direction: column;
    gap: 12px;
    align-items: center;
    font-size: 13px;
    color: var(--muted-foreground);
  }
  .footer {
    flex-shrink: 0;
    padding: 10px 12px;
    border-top: 1px solid var(--border);
  }
  .save-toggle {
    display: flex;
    align-items: center;
    gap: 6px;
    font-size: 11px;
    color: var(--muted-foreground);
    margin-bottom: 8px;
    cursor: pointer;
  }
  .save-toggle input {
    accent-color: var(--brand);
    margin: 0;
  }
  .no-submit {
    margin: 6px 0 0;
    text-align: center;
    font-size: 10px;
    color: var(--muted-foreground);
  }
  .progress-text {
    margin: 0 0 8px;
    font-size: 11px;
    color: var(--muted-foreground);
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  :global(.done) {
    color: var(--brand-strong);
  }
  :global(.warn) {
    color: var(--warning-strong);
  }
  :global(.spin) {
    animation: spin 1s linear infinite;
  }
  @keyframes spin {
    to {
      transform: rotate(360deg);
    }
  }
</style>
