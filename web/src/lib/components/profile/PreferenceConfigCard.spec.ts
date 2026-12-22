import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { components } from '#lib/generated/api.js';
import PreferenceConfigCard from './PreferenceConfigCard.svelte';

type PreferenceConfig = components['schemas']['PreferenceConfig'];

const saved: PreferenceConfig = {
  remote_only: true,
  employment_types: ['full_time'],
  seniority: ['senior'],
  locations: ['apac'],
  blocked_locations: ['us-only'],
  exclude: ['php'],
  role_keywords: [{ term: 'AI Engineer', weight: 42 }],
  skills: [{ term: 'Go', weight: 10 }],
  search_queries: ['AI Agent'],
  min_score: 55,
  digest_threshold: 75,
};

const mock = vi.hoisted(() => ({ get: vi.fn(), save: vi.fn(), locale: 'en' }));
vi.mock('$app/state', () => ({
  page: {
    get data() {
      return { locale: mock.locale };
    },
  },
}));
vi.mock('#lib/api.js', () => ({
  ApiError: class extends Error {
    constructor(
      public status: number,
      message: string,
    ) {
      super(message);
    }
  },
  api: { getPreferenceConfig: mock.get, savePreferenceConfig: mock.save },
}));

beforeEach(() => {
  mock.locale = 'en';
  mock.get.mockReset().mockResolvedValue(structuredClone(saved));
  mock.save.mockReset().mockImplementation(async (config: PreferenceConfig) => config);
});
afterEach(cleanup);

describe('PreferenceConfigCard', () => {
  it('loads and displays every saved preference group', async () => {
    render(PreferenceConfigCard);

    expect(((await screen.findByRole('textbox', { name: 'Weighted roles' })) as HTMLTextAreaElement).value).toBe(
      'AI Engineer: 42',
    );
    expect((screen.getByRole('textbox', { name: 'Weighted skills' }) as HTMLTextAreaElement).value).toBe('Go: 10');
    expect((screen.getByRole('textbox', { name: 'Preferred locations' }) as HTMLTextAreaElement).value).toBe('apac');
    expect((screen.getByRole('textbox', { name: 'Blocked locations' }) as HTMLTextAreaElement).value).toBe('us-only');
    expect((screen.getByRole('textbox', { name: 'Excluded title keywords' }) as HTMLTextAreaElement).value).toBe('php');
    expect((screen.getByRole('textbox', { name: 'Search queries' }) as HTMLTextAreaElement).value).toBe('AI Agent');
    expect((screen.getByRole('checkbox', { name: 'Remote roles only' }) as HTMLInputElement).checked).toBe(true);
    expect((screen.getByRole('checkbox', { name: 'Full-time' }) as HTMLInputElement).checked).toBe(true);
    expect((screen.getByRole('checkbox', { name: 'Senior' }) as HTMLInputElement).checked).toBe(true);
    expect(screen.getByRole('spinbutton', { name: 'Minimum preference score' })).toHaveProperty('valueAsNumber', 55);
    expect(screen.getByRole('spinbutton', { name: 'Digest threshold' })).toHaveProperty('valueAsNumber', 75);
  });

  it('saves one complete edited config only after explicit submission', async () => {
    render(PreferenceConfigCard);
    const roles = await screen.findByRole('textbox', { name: 'Weighted roles' });
    expect(mock.save).not.toHaveBeenCalled();

    await fireEvent.input(roles, { target: { value: 'AI Engineer: 42\nBackend Engineer: 28' } });
    await fireEvent.input(screen.getByRole('textbox', { name: 'Weighted skills' }), {
      target: { value: 'Go: 10, TypeScript: 10' },
    });
    await fireEvent.input(screen.getByRole('textbox', { name: 'Preferred locations' }), {
      target: { value: 'APAC, Europe' },
    });
    await fireEvent.input(screen.getByRole('textbox', { name: 'Blocked locations' }), {
      target: { value: 'US-only\nCanada-only' },
    });
    await fireEvent.input(screen.getByRole('textbox', { name: 'Excluded title keywords' }), {
      target: { value: 'PHP, WordPress' },
    });
    await fireEvent.input(screen.getByRole('textbox', { name: 'Search queries' }), {
      target: { value: 'AI Agent\nLLM Engineer' },
    });
    await fireEvent.click(screen.getByRole('checkbox', { name: 'Remote roles only' }));
    await fireEvent.click(screen.getByRole('checkbox', { name: 'Part-time' }));
    await fireEvent.click(screen.getByRole('checkbox', { name: 'Junior' }));
    await fireEvent.input(screen.getByRole('spinbutton', { name: 'Minimum preference score' }), {
      target: { value: '60' },
    });
    await fireEvent.input(screen.getByRole('spinbutton', { name: 'Digest threshold' }), {
      target: { value: '80' },
    });
    await fireEvent.click(screen.getByRole('button', { name: 'Save preferences' }));

    await waitFor(() =>
      expect(mock.save).toHaveBeenCalledWith({
        remote_only: false,
        employment_types: ['full_time', 'part_time'],
        seniority: ['junior', 'senior'],
        locations: ['APAC', 'Europe'],
        blocked_locations: ['US-only', 'Canada-only'],
        exclude: ['PHP', 'WordPress'],
        role_keywords: [
          { term: 'AI Engineer', weight: 42 },
          { term: 'Backend Engineer', weight: 28 },
        ],
        skills: [
          { term: 'Go', weight: 10 },
          { term: 'TypeScript', weight: 10 },
        ],
        search_queries: ['AI Agent', 'LLM Engineer'],
        min_score: 60,
        digest_threshold: 80,
      }),
    );
    expect(await screen.findByText('Saved')).toBeTruthy();
  });

  it('rejects an invalid weighted term, focuses it and preserves the draft', async () => {
    render(PreferenceConfigCard);
    const roles = await screen.findByRole('textbox', { name: 'Weighted roles' });
    await fireEvent.input(roles, { target: { value: 'AI Engineer: 0' } });
    await fireEvent.click(screen.getByRole('button', { name: 'Save preferences' }));

    expect((await screen.findByRole('alert')).textContent).toContain(
      'Weighted roles on line 1 needs a weight from 1 to 100.',
    );
    expect(mock.save).not.toHaveBeenCalled();
    expect(roles).toHaveProperty('value', 'AI Engineer: 0');
    await waitFor(() => expect(document.activeElement).toBe(roles));
  });

  it('offers a retry after the initial preference read fails', async () => {
    mock.get.mockRejectedValueOnce(new Error('offline'));
    render(PreferenceConfigCard);

    expect(await screen.findByText('Could not load preferences.')).toBeTruthy();
    await fireEvent.click(screen.getByRole('button', { name: 'Retry' }));
    expect(await screen.findByRole('textbox', { name: 'Weighted roles' })).toBeTruthy();
    expect(mock.get).toHaveBeenCalledTimes(2);
  });

  it('shows the server error and keeps edits when saving fails', async () => {
    mock.save.mockRejectedValue(new Error('offline'));
    render(PreferenceConfigCard);
    const queries = await screen.findByRole('textbox', { name: 'Search queries' });
    await fireEvent.input(queries, { target: { value: 'Platform Engineer' } });
    await fireEvent.click(screen.getByRole('button', { name: 'Save preferences' }));

    expect(await screen.findByText(/Couldn.t save|Could not save/)).toBeTruthy();
    expect(queries).toHaveProperty('value', 'Platform Engineer');
  });
});
