// What a paid plan adds, shown on /pricing and on the tailoring landing. The daily
// amounts come from the backend's plan matrix, so nothing here quotes a number.
import { resolve } from '$app/paths';

export const PRO_PERKS: { text: string; href: string }[] = [
  { text: 'Instant or batched saved-search alerts, not only a daily digest', href: resolve('/features/notifications') },
  { text: 'CV tailoring for each vacancy, with cover letters', href: resolve('/features/tailor') },
  { text: 'AI fit analysis on matched roles', href: resolve('/features/matches') },
  { text: 'AI assistant', href: resolve('/features/tailor') },
];
