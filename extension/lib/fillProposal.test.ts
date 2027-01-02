import { describe, expect, it } from 'vitest';

function must<T>(v: T | undefined): T {
  if (v === undefined) throw new Error('expected value to be defined');
  return v;
}
import {
  applyServerSuggestions,
  buildProposalRows,
  chooseOption,
  groupForRow,
  recallBankForLabel,
  unmappedFieldsForServer,
  type ProposedRow,
} from './fillProposal';
import type { AutofillProfile, BankedAnswerItem } from './taproot';
import type { FramedField, FramedUpload } from './protocol';

function profile(over: Partial<AutofillProfile> = {}): AutofillProfile {
  return {
    full_name: 'Ada Lovelace',
    first_name: 'Ada',
    last_name: 'Lovelace',
    email: 'ada@example.com',
    phone: '+65 1234 5678',
    location: 'Singapore',
    linkedin: 'https://linkedin.com/in/ada',
    github: '',
    portfolio: '',
    authorized_countries: 'SG',
    visa_sponsorship_needed: 'yes',
    desired_salary: '120000 SGD/year',
    notice_period: '30 days',
    willing_to_relocate: 'no',
    age_18_or_older: 'yes',
    privacy_consent: 'yes',
    ...over,
  };
}

function field(over: Partial<FramedField>): FramedField {
  return {
    index: 0,
    frame: 0,
    form: 0,
    tag: 'input',
    type: 'text',
    label: 'Field',
    name: '',
    required: false,
    value: '',
    combo: false,
    ...over,
  };
}

const uploads: FramedUpload[] = [{ frame: 0, form: 0 }];

describe('chooseOption', () => {
  it('never maps "No" into "Norfolk Island" or "Norway"', () => {
    expect(chooseOption('No', ['Norfolk Island', 'Norway', 'Yes', 'No'])).toBe('No');
    expect(chooseOption('no', ['Norfolk Island', 'Norway'])).toBeNull();
  });

  it('matches exact case-insensitively and returns exact option text', () => {
    expect(chooseOption('germany', ['Afghanistan', 'Germany', 'Ghana'])).toBe('Germany');
    expect(chooseOption('yes', ['No', 'Yes'])).toBe('Yes');
  });

  it('refuses ambiguous prefixes instead of guessing', () => {
    expect(chooseOption('United', ['United States', 'United Kingdom', 'Spain'])).toBeNull();
    expect(chooseOption('United States', ['United States of America', 'United Kingdom'])).toBe(
      'United States of America',
    );
  });
});

describe('buildProposalRows', () => {
  it('scopes to the upload form, proposes profile + bank values, and leaves page-filled rows unchecked', () => {
    const bank: BankedAnswerItem[] = [
      {
        id: 1,
        topic: 't',
        question: 'How did you hear about us?',
        answer: 'From a friend',
        provenance: 'candidate',
        updated_at: '',
      },
    ];
    const fields: FramedField[] = [
      field({ index: 0, form: 0, label: 'First Name *' }),
      field({ index: 1, form: 0, label: 'Email', tag: 'input', type: 'email' }),
      field({
        index: 2,
        form: 0,
        label: 'Country',
        tag: 'select',
        type: 'select',
        options: ['Select...', 'Singapore', 'Malaysia'],
      }),
      field({ index: 3, form: 0, label: 'How did you hear about us?', tag: 'textarea', type: 'textarea' }),
      field({ index: 4, form: 0, label: 'Phone', value: 'already typed', required: true }),
      field({ index: 5, form: 9, label: 'Signup First Name' }),
    ];
    const rows = buildProposalRows(fields, uploads, profile(), bank);
    // form 9 signup excluded by upload scoping; labels scoped
    expect(rows.map((r) => r.label)).not.toContain('Signup First Name');

    const first = must(rows.find((r) => r.label === 'First Name *'));
    expect(first.value).toBe('Ada');
    expect(first.enabled).toBe(true);
    expect(groupForRow(first)).toBe('ready');

    const email = must(rows.find((r) => r.label === 'Email'));
    expect(email.value).toBe('ada@example.com');

    // Country isn't in the local profileToValues keys: left for bank/LLM layer, then snapped to options
    expect(unmappedFieldsForServer(rows).map((f) => f.label)).toContain('Country');
    const after = applyServerSuggestions(rows, [
      { label: 'Country', value: 'singapore', frame: 0, form: 0, source: 'profile' },
    ]);
    expect(must(after.find((r) => r.label === 'Country')).value).toBe('Singapore');

    const heard = must(rows.find((r) => r.label === 'How did you hear about us?'));
    expect(heard.value).toBe('From a friend');
    expect(heard.source).toBe('bank');

    const phone = must(rows.find((r) => r.label === 'Phone'));
    expect(phone.enabled).toBe(false);
    expect(groupForRow(phone)).toBe('answered');
  });

  it('sets lone visa checkbox value to true for fillField and never checks it twice', () => {
    const fields: FramedField[] = [
      field({ index: 0, label: 'Will you now or in the future require sponsorship?', type: 'checkbox' }),
    ];
    const rows = buildProposalRows(fields, uploads, profile(), []);
    expect(must(rows[0]).value).toBe('true');
    expect(must(rows[0]).enabled).toBe(true);
  });

  it('marks repeated labels after the first as duplicate and never auto-fills them', () => {
    const fields: FramedField[] = [field({ index: 0, label: 'School' }), field({ index: 1, label: 'School' })];
    const rows = buildProposalRows(fields, [], profile(), []);
    expect(rows).toHaveLength(2);
    expect(must(rows[0]).duplicate).toBe(false);
    expect(must(rows[1]).duplicate).toBe(true);
  });

  it('never recalls agent-inferred bank rows or work authorization from the bank', () => {
    const bank: BankedAnswerItem[] = [
      {
        id: 1,
        topic: 't',
        question: 'Custom question?',
        answer: 'Agent guess',
        provenance: 'agent_inferred',
        updated_at: '',
      },
    ];
    expect(recallBankForLabel('Custom question?', bank)).toBe('');
    expect(recallBankForLabel('Are you authorized to work in Germany?', bank)).toBe('');
  });
});

describe('applyServerSuggestions', () => {
  it('fills only empty non-dirty rows and snaps select values to options', () => {
    const rows: ProposedRow[] = buildProposalRows(
      [
        field({ index: 0, label: 'Notice period' }),
        field({
          index: 1,
          label: 'Work mode preference',
          tag: 'select',
          type: 'select',
          options: ['Remote', 'Hybrid', 'Onsite'],
        }),
        field({ index: 2, label: 'Extra context' }),
      ],
      uploads,
      profile({ notice_period: '30 days' }),
      [],
    );
    must(rows[0]).dirty = true; // user edited
    must(rows[2]).enabled = false;

    const merged = applyServerSuggestions(rows, [
      { label: 'Notice period', value: '60 days', frame: 0, form: 0, source: 'profile' },
      { label: 'Work mode preference', value: 'remote', frame: 0, form: 0, source: 'profile' },
      { label: 'Extra context', value: 'From saved profile note', frame: 0, form: 0, source: 'bank' },
    ]);
    expect(must(merged[0]).value).not.toBe('60 days'); // dirty row untouched
    expect(must(merged[1]).value).toBe('Remote');
    expect(must(merged[1]).enabled).toBe(true);
    expect(must(merged[1]).source).toBe('llm');
    expect(must(merged[2]).value).toBe('From saved profile note');
    expect(must(merged[2]).source).toBe('bank');
  });

  it('unmappedFieldsForServer only sends unanswered non-duplicate rows capped at 120', () => {
    const fields = Array.from({ length: 130 }, (_, i) => field({ index: i, label: `Custom question ${i}` }));
    const rows = buildProposalRows(fields, [], profile(), []);
    expect(unmappedFieldsForServer(rows)).toHaveLength(120);
  });
});
