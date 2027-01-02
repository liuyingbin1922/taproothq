import { browser } from 'wxt/browser';
import { getToken } from '../../lib/auth';
import { PlanRefused } from '../../lib/planRefused';
import {
  buildProposalRows,
  applyServerSuggestions,
  groupForRow,
  unmappedFieldsForServer,
  type ProposedRow,
  type RowGroup,
} from '../../lib/fillProposal';
import { runPreviewWalk } from '../../lib/previewWalk';
import { getAutofillProfile, listBankAnswers, saveBankAnswer, suggestAutofillBatch } from '../../lib/taproot';
import type { FramedField, RuntimeMessage } from '../../lib/protocol';
import { pageIdentity } from '../../lib/assistant/pageIdentity';

const fieldWord = (n: number) => `field${n === 1 ? '' : 's'}`;

const BROWSER_DEPS = {
  send: (message: RuntimeMessage) => browser.runtime.sendMessage(message) as Promise<RuntimeMessage | undefined>,
  sleep: (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms)),
};

/**
 * State behind the side panel's Autofill workspace: a live, editable preview of the
 * form's questions, filled from profile + bank instantly and enriched once by the
 * server's batch suggester, then written on the user's click (never auto-submitted).
 */
export class AutofillPreview {
  rows = $state<ProposedRow[]>([]);
  loading = $state(false);
  suggesting = $state(false);
  filling = $state(false);
  walkStop = $state(false);
  notice = $state('');
  aiNote = $state('');
  progress = $state({ done: 0, total: 0 });
  saveAnswers = $state(true);

  #pageKey = '';
  #reading = false;
  #again = false;
  #suggestSeq = 0;
  #suggestSignature = '';

  constructor(private readonly onPageWritten?: () => void) {}

  get ready() {
    return this.rows.filter((r) => groupForRow(r) === 'ready');
  }
  get needs() {
    return this.rows.filter((r) => groupForRow(r) === 'needs');
  }
  get answered() {
    return this.rows.filter((r) => groupForRow(r) === 'answered');
  }
  get selectedCount() {
    return this.rows.filter((r) => r.enabled && r.value.trim() !== '' && !r.duplicate).length;
  }
  get requiredStats() {
    const req = this.rows.filter((r) => r.required && !r.duplicate);
    const done = req.filter((r) => r.currentValue.trim() !== '').length;
    return { answered: done, total: req.length };
  }

  /** Full open/refresh: reads page + profile + bank, then runs batch suggest once per field set. */
  async load(forceSuggest = false): Promise<void> {
    if (forceSuggest) this.#suggestSignature = '';
    await this.#refreshFromPage(true);
  }

  /** Reacts to the page announcing FORM_CHANGED: updates page values only, never calls the model. */
  async formChanged(): Promise<void> {
    if (this.rows.length === 0 || this.filling) return;
    await this.#refreshFromPage(false);
  }

  resetPage(): void {
    this.#suggestSeq++;
    this.#pageKey = '';
    this.#suggestSignature = '';
    this.rows = [];
    this.notice = '';
    this.aiNote = '';
  }

  setValue(key: string, value: string): void {
    this.rows = this.rows.map((r) =>
      r.key === key
        ? {
            ...r,
            value,
            dirty: true,
            enabled: !r.duplicate && value.trim() !== '',
            status: r.status === 'manual' ? 'idle' : r.status,
            note: r.status === 'manual' ? '' : r.note,
          }
        : r,
    );
  }

  setEnabled(key: string, enabled: boolean): void {
    this.rows = this.rows.map((r) => (r.key === key && !r.duplicate ? { ...r, enabled } : r));
  }

  setGroupEnabled(group: RowGroup, enabled: boolean): void {
    this.rows = this.rows.map((r) =>
      groupForRow(r) === group && !r.duplicate && r.value.trim() !== '' ? { ...r, enabled } : r,
    );
  }

  async applySelected(onPageWritten?: () => void): Promise<void> {
    const token = await getToken();
    if (!token || this.filling) return;
    this.filling = true;
    this.walkStop = false;
    this.notice = '';
    try {
      const res = await runPreviewWalk(this.rows, BROWSER_DEPS, {
        onStatus: (key, status, note) => {
          this.rows = this.rows.map((r) => (r.key === key ? { ...r, status, note } : r));
        },
        onProgress: (done, total) => {
          this.progress = { done, total };
        },
        shouldStop: () => this.walkStop,
      });

      onPageWritten?.();
      this.onPageWritten?.();
      await this.#refreshFromPage(false);

      let savedText = '';
      if (this.saveAnswers && res.completed.length > 0) {
        const toSave = res.completed.filter(
          (r) => r.source !== 'profile' && r.value.trim() !== '' && !(r.type === 'checkbox' && !r.options?.length),
        );
        let saved = 0;
        for (const r of toSave) {
          try {
            await saveBankAnswer(r.label, r.value.trim(), token);
            saved++;
          } catch {
            // One unkeyable/too-long question does not block the rest.
          }
        }
        if (saved > 0) savedText = ` Saved ${saved} new answer${saved === 1 ? '' : 's'} for next time.`;
      }

      if (res.stopped) {
        this.notice = `Stopped — ${res.filled} ${fieldWord(res.filled)} filled.${savedText}`;
      } else if (res.filled === 0 && res.manual === 0) {
        this.notice = 'Nothing selected to fill.';
      } else {
        this.notice =
          res.manual > 0
            ? `Filled ${res.filled} ${fieldWord(res.filled)}; ${res.manual} need${res.manual === 1 ? 's' : ''} a look on the page.${savedText} Review before submitting.`
            : `✓ Filled ${res.filled} ${fieldWord(res.filled)} — review before submitting.${savedText}`;
      }
    } catch (err) {
      this.notice = `Fill failed: ${err instanceof Error ? err.message : 'error'}`;
    } finally {
      this.filling = false;
    }
  }

  async #refreshFromPage(suggest: boolean): Promise<void> {
    if (this.#reading) {
      this.#again = true;
      return;
    }
    this.#reading = true;
    this.loading = this.rows.length === 0;
    try {
      do {
        this.#again = false;
        const token = await getToken();
        if (!token) {
          this.rows = [];
          return;
        }
        const [tab] = await browser.tabs.query({ active: true, currentWindow: true });
        const key = pageIdentity(tab?.url ?? '');
        const pageChanged = key !== this.#pageKey;
        if (pageChanged) {
          this.#pageKey = key;
          this.#suggestSeq++;
          this.#suggestSignature = '';
          this.rows = [];
          this.notice = '';
          this.aiNote = '';
        }

        const [reply, profile, bank] = await Promise.all([
          browser.runtime.sendMessage({ kind: 'GET_FRAMED_FORM' } satisfies RuntimeMessage) as Promise<
            RuntimeMessage | undefined
          >,
          getAutofillProfile(token),
          listBankAnswers(token).catch(() => []),
        ]);
        const fields: FramedField[] = reply?.kind === 'FRAMED_FORM' ? reply.fields : [];
        const uploads = reply?.kind === 'FRAMED_FORM' ? reply.uploads : [];
        const built = buildProposalRows(fields, uploads, profile, bank);

        // Keep in-session choices and edits for rows that still exist on the page.
        const prevByKey: Record<string, ProposedRow> = {};
        for (const old of this.rows) prevByKey[old.key] = old;
        for (const r of built) {
          const prev = prevByKey[r.key];
          if (!prev) continue;
          const keepValue = prev.dirty || prev.value.trim() !== '';
          r.value = keepValue ? prev.value : r.value;
          r.source = keepValue ? prev.source : r.source;
          r.enabled = prev.dirty ? prev.enabled : prev.enabled || r.enabled;
          r.dirty = prev.dirty;
          r.status = prev.status;
          r.note = prev.status === 'manual' ? prev.note : r.note;
        }
        this.rows = built;
        this.loading = false;

        if (suggest) await this.#runServerSuggest(token);
      } while (this.#again);
    } catch (err) {
      this.loading = false;
      this.notice = `Could not read this page: ${err instanceof Error ? err.message : 'error'}`;
    } finally {
      this.#reading = false;
      this.loading = false;
    }
  }

  async #runServerSuggest(token: string): Promise<void> {
    const pending = unmappedFieldsForServer(this.rows);
    if (pending.length === 0) return;
    const signature = JSON.stringify(pending.map((f) => `${f.frame}:${f.form}:${f.label}`));
    if (signature === this.#suggestSignature) return;

    const seq = ++this.#suggestSeq;
    this.suggesting = true;
    this.aiNote = '';
    try {
      const suggestions = await suggestAutofillBatch(token, pending);
      if (seq !== this.#suggestSeq) return;
      this.#suggestSignature = signature;
      this.rows = applyServerSuggestions(this.rows, suggestions);
    } catch (err) {
      if (seq !== this.#suggestSeq) return;
      this.#suggestSignature = signature; // do not hammer on every tab switch either
      this.aiNote =
        err instanceof PlanRefused
          ? 'Profile and saved answers are ready. AI suggestions for extra questions require a paid plan.'
          : 'AI suggestions are unavailable right now — profile and saved answers still fill.';
    } finally {
      if (seq === this.#suggestSeq) this.suggesting = false;
    }
  }
}
