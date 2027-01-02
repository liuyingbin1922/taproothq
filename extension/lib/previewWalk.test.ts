import { describe, expect, it, vi } from 'vitest';
import { runPreviewWalk, type PreviewWalkDeps } from './previewWalk';
import type { ProposedRow } from './fillProposal';
import type { RuntimeMessage } from './protocol';

function row(over: Partial<ProposedRow>): ProposedRow {
  return {
    key: `${over.frame ?? 0}:${over.form ?? 0}:${over.index ?? 0}`,
    label: 'Label',
    frame: 0,
    form: 0,
    index: 0,
    tag: 'input',
    type: 'text',
    combo: false,
    required: true,
    currentValue: '',
    value: 'v',
    source: 'profile',
    enabled: true,
    dirty: false,
    duplicate: false,
    status: 'idle',
    note: '',
    ...over,
  };
}

function harness(handler: (m: RuntimeMessage) => RuntimeMessage | undefined) {
  const sent: RuntimeMessage[] = [];
  const statuses: [string, string, string][] = [];
  const deps: PreviewWalkDeps = {
    send: vi.fn(async (m: RuntimeMessage) => {
      sent.push(m);
      return handler(m);
    }),
    sleep: async () => {},
  };
  return { deps, sent, statuses };
}

describe('runPreviewWalk', () => {
  it('writes frame/form-scoped FILL_BY_LABEL and marks filled rows', async () => {
    const h = harness(() => ({ kind: 'FILL_OUTCOMES', outcomes: [{ label: 'Email', status: 'filled' }] }));
    const res = await runPreviewWalk(
      [row({ label: 'Email', frame: 2, form: 3, value: 'a@b.c' })],
      h.deps,
      { onStatus: (k, s, n) => h.statuses.push([k, s, n]), onProgress: () => {}, shouldStop: () => false },
      0,
    );
    expect(res.filled).toBe(1);
    expect(res.manual).toBe(0);
    expect(h.sent[0]).toEqual({
      kind: 'FILL_BY_LABEL',
      fills: [{ label: 'Email', value: 'a@b.c', frame: 2, form: 3 }],
      reveal: true,
    });
  });

  it('drives combobox open->options->select->verify only with an offered option and frame scoping', async () => {
    const actions: string[] = [];
    const h = harness((m) => {
      if (m.kind === 'REVEAL_FIELD') return { kind: 'REVEAL_RESULT', found: true };
      if (m.kind === 'COMBOBOX_STEP_FOR_FRAME') {
        expect(m.frame).toBe(5);
        actions.push(`${m.step.action}:${m.step.value}`);
        if (m.step.action === 'open') return { kind: 'COMBOBOX_REPLY', reply: { status: 'opened' } } as RuntimeMessage;
        if (m.step.action === 'options')
          return {
            kind: 'COMBOBOX_REPLY',
            reply: { status: 'open', options: ['Norway', 'No', 'Yes'] },
          } as RuntimeMessage;
        if (m.step.action === 'select')
          return { kind: 'COMBOBOX_REPLY', reply: { status: 'selected' } } as RuntimeMessage;
        return { kind: 'COMBOBOX_REPLY', reply: { status: 'verified', committed: 'No' } } as RuntimeMessage;
      }
      return undefined;
    });
    const res = await runPreviewWalk(
      [row({ label: 'Sponsor?', combo: true, value: 'No', frame: 5 })],
      h.deps,
      { onStatus: () => {}, onProgress: () => {}, shouldStop: () => false },
      0,
    );
    expect(res.filled).toBe(1);
    expect(actions).toEqual(['open:', 'options:', 'select:No', 'verify:No']);
  });

  it('leaves combobox unmatched when no option fits instead of clicking first option', async () => {
    const actions: string[] = [];
    const h = harness((m) => {
      if (m.kind === 'REVEAL_FIELD') return { kind: 'REVEAL_RESULT', found: true };
      if (m.kind === 'COMBOBOX_STEP_FOR_FRAME') {
        actions.push(m.step.action);
        if (m.step.action === 'open') return { kind: 'COMBOBOX_REPLY', reply: { status: 'opened' } } as RuntimeMessage;
        if (m.step.action === 'options')
          return { kind: 'COMBOBOX_REPLY', reply: { status: 'open', options: ['Norfolk Island', 'Norway'] } };
      }
      return undefined;
    });
    const res = await runPreviewWalk(
      [row({ label: 'Sponsor?', combo: true, value: 'No' })],
      h.deps,
      { onStatus: () => {}, onProgress: () => {}, shouldStop: () => false },
      0,
    );
    expect(res.filled).toBe(0);
    expect(res.manual).toBe(1);
    expect(actions).toEqual(['open', 'options']); // never select / verify
  });

  it('stops between rows when asked and never touches unselected or later rows', async () => {
    let completed = 0;
    const h = harness(() => ({ kind: 'FILL_OUTCOMES', outcomes: [{ label: 'x', status: 'filled' }] }));
    const res = await runPreviewWalk(
      [row({ label: 'A', index: 1 }), row({ label: 'B', index: 2 }), row({ label: 'C', index: 3, enabled: false })],
      h.deps,
      {
        onStatus: (_k, status) => {
          if (status === 'filled') completed++;
        },
        onProgress: () => {},
        shouldStop: () => completed >= 1,
      },
      0,
    );
    expect(res.stopped).toBe(true);
    expect(res.filled).toBe(1);
    expect(h.sent.filter((m) => m.kind === 'FILL_BY_LABEL')).toHaveLength(1);
  });
});
