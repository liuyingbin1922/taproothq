<script lang="ts">
  import { page } from '$app/state';
  import { resolve } from '$app/paths';
  import { ArrowLeft, ArrowRight } from '@lucide/svelte';
  import Seo from '#lib/components/Seo.svelte';
  import { breadcrumbJsonLd, jsonLdScript } from '#lib/seo.js';
  import { articleJsonLd } from '#lib/seoAppJsonLd.js';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  const canonical = $derived(`${page.url.origin}/blog/${data.meta.slug}`);
  const ogImage = $derived(`${page.url.origin}/blog/${data.meta.slug}/og.png`);
  const jsonLd = $derived(
    jsonLdScript([
      articleJsonLd(data.meta, page.url.origin),
      breadcrumbJsonLd([
        { name: 'taproot', url: `${page.url.origin}/` },
        { name: 'Blog', url: `${page.url.origin}/blog` },
        { name: data.meta.title, url: canonical },
      ]),
    ]),
  );

  const Body = $derived(data.component);

  const dateFmt = new Intl.DateTimeFormat('en-US', { dateStyle: 'long', timeZone: 'UTC' });
  const formatDate = (iso: string) => dateFmt.format(new Date(iso));
</script>

<Seo title="{data.meta.title} · taproot" description={data.meta.summary} {canonical} ogType="article" image={ogImage} />

<svelte:head>
  <!-- eslint-disable-next-line svelte/no-at-html-tags -- non-executable JSON-LD built by jsonLdScript, which escapes `<`; raw injection is the only way to emit a structured-data <script> -->
  {@html jsonLd}
</svelte:head>

<div class="mx-auto w-full max-w-3xl px-4 py-8 sm:py-12">
  <a
    href={resolve('/blog')}
    class="inline-flex items-center gap-1.5 text-sm font-medium text-muted-foreground transition-colors hover:text-primary"
  >
    <ArrowLeft class="size-4" /> All guides
  </a>

  <article class="mt-6">
    <header class="mb-8 border-b border-border pb-7">
      <div class="mb-4 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
        <time datetime={data.meta.date}>{formatDate(data.meta.date)}</time>
        {#each data.meta.tags as tag (tag)}
          <span class="rounded-full bg-secondary px-2.5 py-0.5 font-medium text-secondary-foreground">{tag}</span>
        {/each}
      </div>
      <h1 class="text-3xl leading-tight font-semibold tracking-tight text-foreground sm:text-4xl">
        {data.meta.title}
      </h1>
      <p class="mt-4 text-base leading-relaxed text-muted-foreground">{data.meta.summary}</p>
    </header>

    <div
      class="prose max-w-none text-foreground prose-neutral prose-headings:text-foreground prose-a:text-primary prose-strong:text-foreground dark:prose-invert"
    >
      <Body />
    </div>

    <aside class="mt-12 rounded-2xl border border-primary/25 bg-secondary/40 p-6 sm:p-8">
      <h2 class="text-xl font-semibold tracking-tight text-foreground">Ready to find your next role?</h2>
      <p class="mt-2 text-sm leading-relaxed text-muted-foreground">
        Search live openings straight from company career boards on taproot, filtered by stack, seniority, region and
        visa sponsorship.
      </p>
      <div class="mt-4 flex flex-wrap gap-3">
        <a
          href={resolve('/jobs')}
          class="inline-flex items-center gap-1.5 rounded-lg bg-primary px-4 py-2.5 text-sm font-medium text-primary-foreground transition-opacity hover:opacity-90"
        >
          Browse open jobs <ArrowRight class="size-4" />
        </a>
        <a
          href={resolve('/features/advanced-search')}
          class="inline-flex items-center rounded-lg border border-border bg-background px-4 py-2.5 text-sm font-medium text-foreground transition-colors hover:border-primary"
        >
          Explore search filters
        </a>
      </div>
    </aside>
  </article>

  {#if data.related.length > 0}
    <section class="mt-12">
      <h2 class="mb-4 text-lg font-semibold tracking-tight text-foreground">Keep reading</h2>
      <ul class="grid gap-4 sm:grid-cols-3">
        {#each data.related as post (post.slug)}
          <li class="rounded-xl border border-border bg-card p-4">
            <a
              href={resolve('/blog/[slug]', { slug: post.slug })}
              class="text-sm font-medium text-foreground hover:text-primary"
            >
              {post.title}
            </a>
          </li>
        {/each}
      </ul>
    </section>
  {/if}
</div>
