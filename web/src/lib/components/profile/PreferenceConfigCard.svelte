<script lang="ts">
  import { onMount, tick } from 'svelte';
  import { SlidersHorizontal } from '@lucide/svelte';
  import { api } from '#lib/api.js';
  import { EMPLOYMENT_TYPE_OPTIONS, SENIORITY_OPTIONS } from '#lib/facets.js';
  import type { components } from '#lib/generated/api.js';
  import { locale } from '#lib/i18n/currentLocale.svelte.js';
  import { format, t } from '#lib/i18n/t.js';
  import { SaveStatus } from '#lib/saveStatus.svelte.js';
  import { Button, Input } from '#lib/ui/index.js';
  import SaveStatusLine from '../SaveStatus.svelte';
  import { messages } from './PreferenceConfigCard.messages';

  type PreferenceConfig = components['schemas']['PreferenceConfig'];
  type WeightedTerm = components['schemas']['WeightedPreferenceTerm'];
  type WeightedField = 'roles' | 'skills';

  class WeightedTermError extends Error {
    readonly field: WeightedField;

    constructor(message: string, field: WeightedField) {
      super(message);
      this.field = field;
    }
  }

  const id = $props.id();
  const s = $derived(t(messages, locale()));
  const status = new SaveStatus();
  let draft = $state<PreferenceConfig>({
    remote_only: true,
    employment_types: [],
    seniority: [],
    locations: [],
    blocked_locations: [],
    exclude: [],
    role_keywords: [],
    skills: [],
    search_queries: [],
    min_score: 50,
    digest_threshold: 70,
  });
  let roles = $state('');
  let skills = $state('');
  let locations = $state('');
  let blockedLocations = $state('');
  let excluded = $state('');
  let queries = $state('');
  let minimumScore = $state('50');
  let digestThreshold = $state('70');
  let loading = $state(true);
  let loadFailed = $state(false);
  let validation = $state<string | null>(null);
  let invalidField = $state<WeightedField | null>(null);
  let rolesField = $state<HTMLTextAreaElement>();
  let skillsField = $state<HTMLTextAreaElement>();

  function splitList(value: string): string[] {
    return value
      .split(/[\n,]/)
      .map((item) => item.trim())
      .filter(Boolean);
  }

  function formatWeightedTerms(terms: WeightedTerm[]): string {
    return terms.map((term) => `${term.term}: ${term.weight}`).join('\n');
  }

  function parseWeightedTerms(value: string, label: string, field: WeightedField): WeightedTerm[] {
    return value.split(/[\n,]/).flatMap((item, index) => {
      const line = item.trim();
      if (!line) return [];
      const separator = line.lastIndexOf(':');
      const term = separator > 0 ? line.slice(0, separator).trim() : '';
      const weight = separator > 0 ? Number(line.slice(separator + 1)) : Number.NaN;
      if (!term || !Number.isFinite(weight) || weight < 1 || weight > 100) {
        throw new WeightedTermError(format(s.invalidWeight, { label, line: String(index + 1) }), field);
      }
      return [{ term, weight }];
    });
  }

  function applyConfig(config: PreferenceConfig) {
    draft = config;
    roles = formatWeightedTerms(config.role_keywords);
    skills = formatWeightedTerms(config.skills);
    locations = config.locations.join('\n');
    blockedLocations = config.blocked_locations.join('\n');
    excluded = config.exclude.join('\n');
    queries = config.search_queries.join('\n');
    minimumScore = String(config.min_score);
    digestThreshold = String(config.digest_threshold);
  }

  async function load() {
    loading = true;
    loadFailed = false;
    try {
      applyConfig(await api.getPreferenceConfig());
    } catch {
      loadFailed = true;
    } finally {
      loading = false;
    }
  }

  async function save() {
    if (status.saving) return;
    validation = null;
    invalidField = null;
    let config: PreferenceConfig;
    try {
      config = {
        ...draft,
        locations: splitList(locations),
        blocked_locations: splitList(blockedLocations),
        exclude: splitList(excluded),
        role_keywords: parseWeightedTerms(roles, s.weightedRoles, 'roles'),
        skills: parseWeightedTerms(skills, s.weightedSkills, 'skills'),
        search_queries: splitList(queries),
        min_score: Number(minimumScore),
        digest_threshold: Number(digestThreshold),
      };
    } catch (error) {
      if (!(error instanceof WeightedTermError)) throw error;
      validation = error.message;
      invalidField = error.field;
      await tick();
      (error.field === 'roles' ? rolesField : skillsField)?.focus();
      return;
    }
    await status.run(async () => applyConfig(await api.savePreferenceConfig(config)));
  }

  onMount(() => {
    void load();
  });
</script>

<section id="preference-fit" class="mt-8 scroll-mt-20 border-t border-border pt-6">
  <div class="flex items-baseline justify-between gap-3">
    <h2 id="{id}-heading" class="flex items-center gap-2 text-base font-semibold">
      <SlidersHorizontal class="size-4.5" aria-hidden="true" />{s.heading}
    </h2>
    <SaveStatusLine {status} />
  </div>
  <p class="mt-2 text-sm text-muted-foreground">{s.description}</p>

  {#if loading}
    <p role="status" class="mt-4 text-sm text-muted-foreground">{s.loading}</p>
  {:else if loadFailed}
    <div class="mt-4 flex items-center gap-3 text-sm text-muted-foreground" role="status">
      {s.loadFailed}
      <Button type="button" size="sm" onclick={() => void load()}>{s.retry}</Button>
    </div>
  {:else}
    <form
      action="/api/v1/me/preference-config"
      method="post"
      aria-labelledby="{id}-heading"
      class="mt-5 flex flex-col gap-6"
      onsubmit={(event) => {
        event.preventDefault();
        void save();
      }}
    >
      <label class="flex min-h-11 items-center gap-3 text-sm font-medium">
        <input type="checkbox" name="remote_only" bind:checked={draft.remote_only} class="size-4 accent-brand" />
        {s.remoteOnly}
      </label>

      <div class="grid gap-5 md:grid-cols-2">
        <div class="flex flex-col gap-1.5">
          <label for="{id}-roles" class="text-sm font-medium">{s.weightedRoles}</label>
          <textarea
            bind:this={rolesField}
            bind:value={roles}
            id="{id}-roles"
            name="role_keywords"
            rows="4"
            aria-invalid={invalidField === 'roles'}
            aria-describedby="{id}-roles-hint{invalidField === 'roles' ? ` ${id}-validation` : ''}"
            oninput={() => {
              if (invalidField === 'roles') {
                validation = null;
                invalidField = null;
              }
            }}
            class="w-full resize-y rounded-lg border border-input bg-transparent px-3 py-2 text-base placeholder:text-muted-foreground focus-visible:border-ring focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring dark:bg-input/30"
          ></textarea>
          <p id="{id}-roles-hint" class="text-xs text-muted-foreground">{s.weightedHint}</p>
        </div>
        <div class="flex flex-col gap-1.5">
          <label for="{id}-skills" class="text-sm font-medium">{s.weightedSkills}</label>
          <textarea
            bind:this={skillsField}
            bind:value={skills}
            id="{id}-skills"
            name="skills"
            rows="4"
            aria-invalid={invalidField === 'skills'}
            aria-describedby="{id}-skills-hint{invalidField === 'skills' ? ` ${id}-validation` : ''}"
            oninput={() => {
              if (invalidField === 'skills') {
                validation = null;
                invalidField = null;
              }
            }}
            class="w-full resize-y rounded-lg border border-input bg-transparent px-3 py-2 text-base placeholder:text-muted-foreground focus-visible:border-ring focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring dark:bg-input/30"
          ></textarea>
          <p id="{id}-skills-hint" class="text-xs text-muted-foreground">{s.weightedHint}</p>
        </div>
      </div>

      {#snippet listField(name: string, label: string, value: string)}
        <div class="flex flex-col gap-1.5">
          <label for="{id}-{name}" class="text-sm font-medium">{label}</label>
          <textarea
            id="{id}-{name}"
            {name}
            {value}
            rows="2"
            oninput={(event) => {
              const next = event.currentTarget.value;
              if (name === 'locations') locations = next;
              else if (name === 'blocked_locations') blockedLocations = next;
              else if (name === 'exclude') excluded = next;
              else queries = next;
            }}
            aria-describedby="{id}-{name}-hint"
            class="w-full resize-y rounded-lg border border-input bg-transparent px-3 py-2 text-base placeholder:text-muted-foreground focus-visible:border-ring focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring dark:bg-input/30"
          ></textarea>
          <p id="{id}-{name}-hint" class="text-xs text-muted-foreground">{s.listHint}</p>
        </div>
      {/snippet}

      <div class="grid gap-5 md:grid-cols-2">
        {@render listField('locations', s.locations, locations)}
        {@render listField('blocked_locations', s.blockedLocations, blockedLocations)}
        {@render listField('exclude', s.excluded, excluded)}
        {@render listField('search_queries', s.queries, queries)}
      </div>

      <div class="grid gap-5 md:grid-cols-2">
        <fieldset>
          <legend class="text-sm font-medium">{s.employment}</legend>
          <p class="mt-1 text-xs text-muted-foreground">{s.employmentHint}</p>
          <div class="mt-3 flex flex-wrap gap-x-4 gap-y-2">
            {#each EMPLOYMENT_TYPE_OPTIONS as option (option.value)}
              <label class="flex min-h-11 items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  name="employment_types"
                  value={option.value}
                  bind:group={draft.employment_types}
                  class="size-4 accent-brand"
                />
                {option.label}
              </label>
            {/each}
          </div>
        </fieldset>
        <fieldset>
          <legend class="text-sm font-medium">{s.seniority}</legend>
          <p class="mt-1 text-xs text-muted-foreground">{s.seniorityHint}</p>
          <div class="mt-3 flex flex-wrap gap-x-4 gap-y-2">
            {#each SENIORITY_OPTIONS as option (option.value)}
              <label class="flex min-h-11 items-center gap-2 text-sm">
                <input
                  type="checkbox"
                  name="seniority"
                  value={option.value}
                  bind:group={draft.seniority}
                  class="size-4 accent-brand"
                />
                {option.label}
              </label>
            {/each}
          </div>
        </fieldset>
      </div>

      <div class="grid gap-5 sm:grid-cols-2">
        <div class="flex flex-col gap-1.5">
          <label for="{id}-minimum" class="text-sm font-medium">{s.minimum}</label>
          <Input
            id="{id}-minimum"
            name="min_score"
            type="number"
            min="0"
            max="100"
            required
            bind:value={minimumScore}
            aria-describedby="{id}-thresholds-hint"
            class="w-full"
          />
        </div>
        <div class="flex flex-col gap-1.5">
          <label for="{id}-digest" class="text-sm font-medium">{s.digest}</label>
          <Input
            id="{id}-digest"
            name="digest_threshold"
            type="number"
            min="0"
            max="100"
            required
            bind:value={digestThreshold}
            aria-describedby="{id}-thresholds-hint"
            class="w-full"
          />
        </div>
        <p id="{id}-thresholds-hint" class="text-xs text-muted-foreground sm:col-span-2">{s.thresholdsHint}</p>
      </div>

      {#if validation}
        <p id="{id}-validation" role="alert" class="text-sm text-destructive">{validation}</p>
      {/if}
      <div>
        <Button type="submit" variant="primary" size="lg" disabled={status.saving}>{s.save}</Button>
      </div>
    </form>
  {/if}
</section>
