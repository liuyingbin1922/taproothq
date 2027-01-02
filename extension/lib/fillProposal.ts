import { matchFieldKey, normalizeLabel } from './fieldKeys';
import { scopeToApplication } from './fillPlan';
import { profileToValues } from './form';
import type { AutofillProfile, AutofillSuggestionItem, AutofillSuggestFieldInput, BankedAnswerItem } from './taproot';
import type { FieldTag, FramedField, FramedUpload } from './protocol';

export type RowSource = 'profile' | 'bank' | 'llm' | 'none';
export type RowStatus = 'idle' | 'filling' | 'filled' | 'manual';
export type RowGroup = 'ready' | 'needs' | 'answered';

export interface ProposedRow {
  /** Unique key `frame:form:index` — labels repeat on real forms. */
  key: string;
  label: string;
  frame: number;
  form: number;
  index: number;
  tag: FieldTag;
  type: string;
  combo: boolean;
  options?: string[];
  required: boolean;
  /** Value the page already held on the last read. */
  currentValue: string;
  /** Value to write when enabled (user-editable in the panel). */
  value: string;
  source: RowSource;
  enabled: boolean;
  /** Set once the user edits value in the panel — merges never overwrite it. */
  dirty: boolean;
  /** True when the same label appears more than once in this frame+form: never auto-filled. */
  duplicate: boolean;
  status: RowStatus;
  note: string;
}

/** Comparison form used for question/option matching: letters and digits across scripts only. */
export function normWords(s: string): string {
  return s
    .toLowerCase()
    .replace(/[^\p{L}\p{N}]+/gu, ' ')
    .trim();
}

function singleChoiceField(r: { tag: FieldTag; type: string }): boolean {
  return r.tag === 'select' || r.type === 'radio';
}

function loneCheckbox(r: { tag: FieldTag; type: string; options?: string[] }): boolean {
  return r.type === 'checkbox' && !r.options?.length;
}

/**
 * Picks one exact option from `options` for `wanted`, or null when nothing or MORE THAN ONE
 * option matches. Never substring-guesses "No" into "Norfolk Island": boolean aliases only
 * match whole option prefixes ("yes"/"no" as a word).
 */
export function chooseOption(wanted: string, options: string[]): string | null {
  const clean = options.map((o) => o.trim()).filter(Boolean);
  const want = normWords(wanted);
  if (!want) return null;

  const exact = clean.filter((o) => normWords(o) === want);
  if (exact.length >= 1) return exact[0] ?? null;

  const yesWords = new Set(['yes', 'y', 'true', '1']);
  const noWords = new Set(['no', 'n', 'false', '0']);
  const boolPrefix = yesWords.has(want) ? 'yes' : noWords.has(want) ? 'no' : null;
  if (boolPrefix) {
    const boolOpts = clean.filter((o) => {
      const nw = normWords(o);
      return nw === boolPrefix || nw.startsWith(`${boolPrefix} `);
    });
    if (boolOpts.length > 0) return boolOpts.toSorted((a, b) => a.length - b.length)[0] ?? null;
  }

  if (want.length < 4) return null;
  const prefixMatches = clean.filter((o) => {
    const ow = normWords(o);
    return ow.startsWith(`${want} `) || want.startsWith(`${ow} `);
  });
  // Unique normalized option only — "United" matching both "United States" and
  // "United Kingdom" is ambiguous and must not be guessed.
  const distinct = [...new Set(prefixMatches.map((o) => normWords(o)))];
  if (distinct.length === 1) {
    return clean.find((o) => normWords(o) === distinct[0]) ?? null;
  }
  return null;
}

const BANK_RECALL_BLOCK_TERMS = ['authoriz', 'right to work', 'sponsor', 'visa'];

/** Mirrors answertopic.Recallable (internal/dict/answertopic/recall.go). */
export function bankRecallable(label: string): boolean {
  const lower = label.toLowerCase();
  return !BANK_RECALL_BLOCK_TERMS.some((t) => lower.includes(t));
}

/** Recalls a candidate-authored bank entry whose question asks the exact same thing. */
export function recallBankForLabel(label: string, bank: BankedAnswerItem[]): string {
  if (!bankRecallable(label)) return '';
  const want = normWords(label);
  if (!want) return '';
  for (const item of bank) {
    if (item.provenance !== 'candidate') continue;
    const ans = item.answer.trim();
    if (!ans || normWords(item.question) !== want) continue;
    return ans;
  }
  return '';
}

function privacyCheckboxLabel(label: string): boolean {
  const n = normalizeLabel(label);
  return (n.includes('privacy') || n.includes('gdpr')) && n.includes('agree');
}

function prettyYesNo(v: string): string {
  if (normalizeLabel(v) === 'yes') return 'Yes';
  if (normalizeLabel(v) === 'no') return 'No';
  return v;
}

/** Maps a raw suggested value onto the row's control constraints (options/checkbox format). */
export function constrainValueForRow(
  row: Pick<ProposedRow, 'type' | 'tag' | 'options' | 'combo'>,
  rawValue: string,
): string {
  const raw = rawValue.trim();
  if (!raw) return '';
  if (loneCheckbox(row)) {
    const yes = new Set(['yes', 'true', '1']);
    const no = new Set(['no', 'false', '0']);
    const nw = normWords(raw);
    if (yes.has(nw)) return 'true';
    if (no.has(nw)) return 'false';
    return '';
  }
  if (!row.combo && singleChoiceField(row) && row.options?.length) {
    return chooseOption(raw, row.options) ?? '';
  }
  return prettyYesNo(raw);
}

function profileSeed(label: string, p: AutofillProfile, values: Record<string, string>): string {
  const key = matchFieldKey(label);
  if (key) return values[key] ?? '';
  if (privacyCheckboxLabel(label) && p.privacy_consent) return p.privacy_consent;
  return '';
}

export function groupForRow(r: ProposedRow): RowGroup {
  if (r.currentValue.trim() !== '') return 'answered';
  if (r.value.trim() !== '') return 'ready';
  return 'needs';
}

export function buildProposalRows(
  fields: FramedField[],
  uploads: FramedUpload[],
  profile: AutofillProfile,
  bank: BankedAnswerItem[],
): ProposedRow[] {
  const scoped = (uploads.length > 0 ? scopeToApplication(fields, uploads) : fields).filter(
    (f) => f.label.trim() !== '',
  );
  const values = profileToValues(profile);
  const labelCounts = new Map<string, number>();
  const seenCounts = new Map<string, number>();
  for (const f of scoped) {
    const lk = `${f.frame}:${f.form}:${normWords(f.label)}`;
    labelCounts.set(lk, (labelCounts.get(lk) ?? 0) + 1);
  }

  return scoped.map((f) => {
    const lk = `${f.frame}:${f.form}:${normWords(f.label)}`;
    const ordinal = (seenCounts.get(lk) ?? 0) + 1;
    seenCounts.set(lk, ordinal);
    const duplicate = (labelCounts.get(lk) ?? 0) > 1 && ordinal > 1;

    const profileRaw = profileSeed(f.label, profile, values);
    let value = profileRaw ? constrainValueForRow(f, profileRaw) : '';
    let source: RowSource = value ? 'profile' : 'none';
    if (!value) {
      const bankRaw = recallBankForLabel(f.label, bank);
      value = bankRaw ? constrainValueForRow(f, bankRaw) : '';
      source = value ? 'bank' : 'none';
    }

    const currentValue = f.value ?? '';
    const enabled = !duplicate && value.trim() !== '' && currentValue.trim() === '';
    return {
      key: `${f.frame}:${f.form}:${f.index}`,
      label: f.label,
      frame: f.frame,
      form: f.form,
      index: f.index,
      tag: f.tag,
      type: f.type,
      combo: f.combo,
      options: f.options,
      required: f.required,
      currentValue,
      value,
      source,
      enabled,
      dirty: false,
      duplicate,
      status: 'idle',
      note: duplicate ? 'Label appears more than once — fill the other copies on the page.' : '',
    };
  });
}

/**
 * Merges server batch suggestions into rows that have no proposal yet and were not edited
 * by the user. Pure: returns a new array with new row objects for the changed rows.
 */
export function applyServerSuggestions(rows: ProposedRow[], suggestions: AutofillSuggestionItem[]): ProposedRow[] {
  const next = rows.map((r) => ({ ...r }));
  const claimed = new Set<number>();
  for (const s of suggestions) {
    if (!s.value || !s.value.trim()) continue;
    let idx = next.findIndex(
      (r, i) => !claimed.has(i) && r.label === s.label && r.frame === s.frame && r.form === s.form,
    );
    if (idx < 0) {
      const matches = next
        .map((r, i) => ({ r, i }))
        .filter(({ r, i }) => !claimed.has(i) && r.label === s.label && !r.duplicate);
      if (matches.length === 1) idx = matches[0]?.i ?? -1;
    }
    const row = next[idx];
    if (idx < 0 || !row) continue;
    if (row.dirty || row.value.trim() !== '') continue;
    const value = constrainValueForRow(row, s.value);
    if (!value) continue;
    claimed.add(idx);
    row.value = value;
    row.source = s.source === 'bank' ? 'bank' : 'llm';
    if (row.status === 'manual' && value) row.status = 'idle';
    if (!row.duplicate && row.currentValue.trim() === '') row.enabled = true;
  }
  return next;
}

/** Fields still lacking a proposal — what to ask the server batch suggester about. */
export function unmappedFieldsForServer(rows: ProposedRow[]): AutofillSuggestFieldInput[] {
  return rows
    .filter((r) => !r.duplicate && r.value.trim() === '')
    .slice(0, 120)
    .map((r) => ({
      label: r.label,
      tag: r.tag,
      type: r.type,
      value: r.currentValue,
      required: r.required,
      combo: r.combo,
      options: r.options,
      frame: r.frame,
      form: r.form,
    }));
}
