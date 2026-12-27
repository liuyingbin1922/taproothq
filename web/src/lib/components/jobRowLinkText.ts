import { countryLabel, skillLabel } from '#lib/facets.js';
import { ghostBadge, supersedesReality } from '#lib/ghost.js';
import { realityBadge } from '#lib/reality.js';
import { directApplyTooltip } from './DirectApplyBadge.svelte';
import { appliedCompanyTooltip } from './AppliedCompanyBadge.svelte';

export interface RowTooltipInput {
  linkName: string;
  summary: string;
  directApply: boolean;
  appliedToCompany: boolean;
  shownSkills: string[];
  countries: string[];
  maxFlags: number;
  freshnessTooltips: string[];
  ghost: Parameters<typeof ghostBadge>[0];
  reality: Parameters<typeof realityBadge>[0];
  credentialTooltips: string[];
  backerAlts: string[];
  aiInterviewReports?: number;
  locale: Parameters<typeof supersedesReality>[1];
  hideCompany: boolean;
}

export function rowSummaryText(parts: Array<string | null | undefined>): string {
  return parts.filter(Boolean).join(', ');
}

export function rowLinkTooltip(i: RowTooltipInput): string {
  return [
    i.linkName,
    i.summary,
    i.directApply ? directApplyTooltip : '',
    i.appliedToCompany ? appliedCompanyTooltip : '',
    i.shownSkills.length ? `Skills: ${i.shownSkills.map(skillLabel).join(', ')}` : '',
    ...i.countries.slice(0, i.maxFlags).map(countryLabel),
    ...i.freshnessTooltips,
    supersedesReality(i.ghost, i.locale) ? ghostBadge(i.ghost, i.locale)?.tooltip : realityBadge(i.reality)?.tooltip,
    ...(!i.hideCompany ? i.credentialTooltips : []),
    ...(!i.hideCompany ? i.backerAlts : []),
    i.aiInterviewReports ? `AI interview reports: ${i.aiInterviewReports}` : '',
  ]
    .filter(Boolean)
    .join('\n');
}
