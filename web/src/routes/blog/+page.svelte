<script lang="ts">
  import { page } from '$app/state';
  import { resolve } from '$app/paths';
  import { ArrowRight, Rss } from '@lucide/svelte';
  import Seo from '#lib/components/Seo.svelte';
  import { breadcrumbJsonLd, jsonLdScript } from '#lib/seo.js';
  import { blogJsonLd } from '#lib/seoAppJsonLd.js';
  import type { PageData } from './$types';

  let { data }: { data: PageData } = $props();

  const origin = $derived(page.url.origin);
  const canonical = $derived(`${origin}/blog`);
  const description =
    'Practical guides to remote tech jobs, visa sponsorship and job search, plus original data on where tech openings come from and how long they stay open.';
  const jsonLd = $derived(
    jsonLdScript([
      blogJsonLd(data.posts, origin),
      breadcrumbJsonLd([
        { name: 'taproot', url: `${origin}/` },
        { name: 'Blog', url: canonical },
      ]),
    ]),
  );

  const featured = $derived(data.posts[0]);
  const rest = $derived(data.posts.slice(1));

  const dateFmt = new Intl.DateTimeFormat('en-US', { dateStyle: 'medium', timeZone: 'UTC' });
  const formatDate = (iso: string) => dateFmt.format(new Date(iso));

  const exploreLinks = [
    { href: resolve('/jobs'), label: 'Search tech jobs' },
    { href: resolve('/roles'), label: 'Jobs by role' },
    { href: resolve('/collections'), label: 'Remote job collections' },
    { href: resolve('/salaries'), label: 'Salary insights' },
    { href: resolve('/features/ghost-jobs'), label: 'Spot ghost jobs' },
    { href: resolve('/mcp'), label: 'Search with an AI agent' },
  ];
</script>

<Seo title="Tech Job Search Guides & Market Insights · taproot" {description} {canonical} />

<svelte:head>
  <!-- eslint-disable-next-line svelte/no-at-html-tags -- non-executable JSON-LD built by jsonLdScript, which escapes `<`; raw injection is the only way to emit a structured-data <script> -->
  {@html jsonLd}
</svelte:head>

<div class="mx-auto w-full max-w-5xl px-4 py-10 sm:py-14">
  <header class="mb-10 border-b border-border pb-8">
    <div class="flex flex-wrap items-end justify-between gap-6">
      <div class="max-w-2xl">
        <p class="mb-3 font-mono text-xs font-semibold tracking-widest text-primary uppercase">Taproot Blog</p>
        <h1 class="text-3xl font-semibold tracking-tight text-foreground sm:text-4xl">
          Tech job search guides &amp; market insights
        </h1>
        <p class="mt-3 text-base leading-relaxed text-muted-foreground">{description}</p>
      </div>
      <div class="flex flex-wrap items-center gap-3">
        <a
          href={resolve('/jobs')}
          class="inline-flex items-center gap-2 rounded-lg bg-primary px-4 py-2.5 text-sm font-medium text-primary-foreground transition-opacity hover:opacity-90"
        >
          Search open roles <ArrowRight class="size-4" />
        </a>
        <a
          href={resolve('/blog/rss.xml')}
          class="inline-flex items-center gap-1.5 rounded-lg border border-border px-3.5 py-2.5 text-sm font-medium text-muted-foreground transition-colors hover:text-foreground"
        >
          <Rss class="size-4" /> RSS
        </a>
      </div>
    </div>
  </header>

  {#if featured}
    <section class="mb-10 rounded-2xl border border-border bg-card p-6 sm:p-8">
      <div class="mb-3 flex flex-wrap items-center gap-3 text-xs text-muted-foreground">
        <span class="rounded-full bg-secondary px-2.5 py-1 font-medium text-secondary-foreground">Latest guide</span>
        <time datetime={featured.date}>{formatDate(featured.date)}</time>
      </div>
      <h2 class="max-w-3xl text-2xl font-semibold tracking-tight sm:text-3xl">
        <a href={resolve('/blog/[slug]', { slug: featured.slug })} class="text-foreground hover:text-primary">
          {featured.title}
        </a>
      </h2>
      <p class="mt-3 max-w-3xl text-base leading-relaxed text-muted-foreground">{featured.summary}</p>
      <a
        href={resolve('/blog/[slug]', { slug: featured.slug })}
        class="mt-5 inline-flex items-center gap-1.5 text-sm font-medium text-primary hover:underline"
      >
        Read the guide <ArrowRight class="size-4" />
      </a>
    </section>
  {/if}

  <ul class="grid gap-5 md:grid-cols-2">
    {#each rest as post (post.slug)}
      <li class="flex flex-col rounded-xl border border-border bg-card p-6 transition-colors hover:border-primary/40">
        <div class="mb-3 flex flex-wrap items-center gap-2 text-xs text-muted-foreground">
          <time datetime={post.date}>{formatDate(post.date)}</time>
          {#if post.tags[0]}
            <span aria-hidden="true">·</span>
            <span class="text-primary">{post.tags[0]}</span>
          {/if}
        </div>
        <h2 class="text-xl font-semibold tracking-tight">
          <a href={resolve('/blog/[slug]', { slug: post.slug })} class="text-foreground hover:text-primary">
            {post.title}
          </a>
        </h2>
        <p class="mt-2 flex-1 text-sm leading-relaxed text-muted-foreground">{post.summary}</p>
        <div class="mt-4 flex items-center justify-between pt-2">
          <a
            href={resolve('/blog/[slug]', { slug: post.slug })}
            class="text-sm font-medium text-primary hover:underline"
          >
            Read article →
          </a>
          <div class="flex gap-1.5">
            {#each post.tags.slice(0, 2) as tag (tag)}
              <span class="rounded-md bg-muted px-2 py-0.5 text-xs text-muted-foreground">{tag}</span>
            {/each}
          </div>
        </div>
      </li>
    {/each}
  </ul>

  <section class="mt-14 rounded-2xl border border-border bg-secondary/40 p-6 sm:p-8">
    <h2 class="text-lg font-semibold text-foreground">Explore jobs on taproot</h2>
    <p class="mt-1 text-sm text-muted-foreground">
      Thousands of openings indexed straight from company career boards — deduplicated and tagged.
    </p>
    <div class="mt-4 flex flex-wrap gap-2.5">
      {#each exploreLinks as item (item.href)}
        <a
          href={item.href}
          class="rounded-lg border border-border bg-background px-3.5 py-2 text-sm font-medium text-foreground transition-colors hover:border-primary hover:text-primary"
        >
          {item.label}
        </a>
      {/each}
    </div>
  </section>
</div>
