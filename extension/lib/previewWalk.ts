import { chooseOption, type ProposedRow, type RowStatus } from './fillProposal';
import type { FillStatus, RuntimeMessage } from './protocol';

/** Transport and clock seams so the walk runs in tests without Chrome or timers. */
export interface PreviewWalkDeps {
  send(message: RuntimeMessage): Promise<RuntimeMessage | undefined>;
  sleep(ms: number): Promise<void>;
}

export interface PreviewWalkHooks {
  onStatus(key: string, status: RowStatus, note: string): void;
  onProgress(done: number, total: number): void;
  shouldStop(): boolean;
}

export interface PreviewWalkResult {
  filled: number;
  manual: number;
  stopped: boolean;
  /** Rows that actually landed on the page (for saving new answers to the bank). */
  completed: ProposedRow[];
}

const DEFAULT_STEP_MS = 150;

const FILL_MISS_NOTES: Partial<Record<FillStatus, string>> = {
  no_option: 'No matching option — choose it on the page.',
  not_found: 'No longer on the page — the form may have moved on.',
  ambiguous: 'More than one field has this label.',
  not_fillable: 'This field is not editable right now.',
  wrong_form: 'The form changed before filling — refresh and retry.',
  deferred_combobox: 'Pick this custom dropdown on the page.',
};

/**
 * Fills the selected preview rows one at a time, revealing each on the page and stopping
 * cleanly when asked. Native selects/radio/text use FILL_BY_LABEL (frame- and form-scoped);
 * custom comboboxes are driven step by step via open -> options -> select -> verify in
 * their own frame, committing ONLY an option text offered by the widget.
 */
export async function runPreviewWalk(
  rows: ProposedRow[],
  deps: PreviewWalkDeps,
  hooks: PreviewWalkHooks,
  stepMs = DEFAULT_STEP_MS,
): Promise<PreviewWalkResult> {
  const targets = rows.filter((r) => r.enabled && r.value.trim() !== '' && !r.duplicate);
  const completed: ProposedRow[] = [];
  let filled = 0;
  let manual = 0;
  let stopped = false;

  const finishRow = (row: ProposedRow, status: RowStatus, note = '') => {
    hooks.onStatus(row.key, status, note);
    if (status === 'filled') {
      filled++;
      completed.push(row);
    } else {
      manual++;
    }
  };

  let index = 0;
  for (const row of targets) {
    if (hooks.shouldStop()) {
      stopped = true;
      break;
    }
    hooks.onStatus(row.key, 'filling', '');
    hooks.onProgress(index, targets.length);

    try {
      if (row.combo) {
        await driveCombobox(row, deps, finishRow);
      } else {
        const applied = await deps.send({
          kind: 'FILL_BY_LABEL',
          fills: [{ label: row.label, value: row.value, frame: row.frame, form: row.form }],
          reveal: true,
        } satisfies RuntimeMessage);
        const outcome = applied?.kind === 'FILL_OUTCOMES' ? applied.outcomes[0] : undefined;
        if (outcome?.status === 'filled') {
          finishRow(row, 'filled', '');
        } else {
          const note = (outcome && FILL_MISS_NOTES[outcome.status]) || 'Check this field on the page.';
          finishRow(row, 'manual', note);
        }
      }
    } catch {
      finishRow(row, 'manual', 'Could not reach this frame — fill it on the page.');
    }

    hooks.onProgress(index + 1, targets.length);
    index++;
    if (hooks.shouldStop()) {
      stopped = true;
      break;
    }
    if (stepMs > 0) await deps.sleep(stepMs);
  }

  return { filled, manual, stopped, completed };
}

async function driveCombobox(
  row: ProposedRow,
  deps: PreviewWalkDeps,
  finishRow: (row: ProposedRow, status: RowStatus, note?: string) => void,
): Promise<void> {
  // Bring the dropdown into view first so the user sees what is being opened.
  await deps.send({
    kind: 'REVEAL_FIELD',
    request: { label: row.label, frame: row.frame, form: row.form },
  } satisfies RuntimeMessage);

  const step = (action: 'open' | 'options' | 'select' | 'verify', value = '') =>
    deps.send({
      kind: 'COMBOBOX_STEP_FOR_FRAME',
      frame: row.frame,
      step: { action, label: row.label, value },
    } satisfies RuntimeMessage);

  const opened = (await step('open')) as Extract<RuntimeMessage, { kind: 'COMBOBOX_REPLY' }> | undefined;
  if (opened?.kind !== 'COMBOBOX_REPLY' || opened.reply.status !== 'opened') {
    finishRow(
      row,
      'manual',
      opened?.reply?.status === 'ambiguous'
        ? 'Several dropdowns share this label — pick on page.'
        : 'Dropdown did not open — pick it on the page.',
    );
    return;
  }

  const listed = (await step('options')) as Extract<RuntimeMessage, { kind: 'COMBOBOX_REPLY' }> | undefined;
  const options = listed?.kind === 'COMBOBOX_REPLY' ? (listed.reply.options ?? []) : [];
  if (options.length === 0) {
    finishRow(row, 'manual', 'This dropdown loads options as you type — choose it on the page.');
    return;
  }

  const chosen = chooseOption(row.value, options);
  if (!chosen) {
    // Leave the listbox open so the person can pick from it immediately.
    finishRow(row, 'manual', 'No matching option — pick one from the open list.');
    return;
  }

  const selected = (await step('select', chosen)) as Extract<RuntimeMessage, { kind: 'COMBOBOX_REPLY' }> | undefined;
  if (selected?.kind !== 'COMBOBOX_REPLY' || selected.reply.status !== 'selected') {
    finishRow(row, 'manual', 'The dropdown did not accept that option — check it on the page.');
    return;
  }

  const verified = (await step('verify', chosen)) as Extract<RuntimeMessage, { kind: 'COMBOBOX_REPLY' }> | undefined;
  if (verified?.kind === 'COMBOBOX_REPLY' && verified.reply.status === 'verified') {
    finishRow(row, 'filled', '');
    return;
  }
  finishRow(row, 'manual', 'Selection was not confirmed by the widget — verify it on the page.');
}
