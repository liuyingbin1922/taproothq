import { render } from '@testing-library/svelte';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import ProfilePage from './+page.svelte';

const { preferenceCard } = vi.hoisted(() => ({ preferenceCard: vi.fn() }));
vi.mock('$app/state', () => ({ page: { data: { locale: 'en' } } }));
vi.mock('#lib/profile.svelte.js', () => ({ profileStore: { profile: { specializations: [] }, reads: 0 } }));
vi.mock('#lib/resume.svelte.js', () => ({ resumeStore: { meta: null, present: false } }));
vi.mock('./actions', () => ({
  handleCvDeleted: vi.fn(),
  handleCvUploaded: vi.fn(),
  handleSaved: vi.fn(),
}));
vi.mock('#lib/components/AccountTimezone.svelte', () => ({ default: () => {} }));
vi.mock('#lib/components/CandidateContactsEditor.svelte', () => ({ default: () => {} }));
vi.mock('#lib/components/ProfileForm.svelte', () => ({ default: () => {} }));
vi.mock('#lib/components/profile/CvSummaryCard.svelte', () => ({ default: () => {} }));
vi.mock('#lib/components/profile/JobLanguagesCard.svelte', () => ({ default: () => {} }));
vi.mock('#lib/components/profile/LocationCard.svelte', () => ({ default: () => {} }));
vi.mock('#lib/components/profile/RoleCard.svelte', () => ({ default: () => {} }));
vi.mock('#lib/components/profile/PreferenceConfigCard.svelte', () => ({ default: preferenceCard }));

beforeEach(() => preferenceCard.mockReset());

describe('profile page preference editor', () => {
  it('mounts the preference editor alongside the existing role settings', () => {
    render(ProfilePage);
    expect(preferenceCard).toHaveBeenCalledOnce();
  });
});
