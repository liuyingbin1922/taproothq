# Blog content & publishing guide

Taproot's blog lives at `/blog` and is built from `.svx` files in `web/src/posts/`. The blog is for **search-intent guides and original market data**, not a product changelog — keep posts focused on what a job seeker types into Google.

## Give us an outline

You do not need to write markdown yourself. Send an outline in chat with:

- Target reader and search intent (for example: *Java developers looking for visa sponsorship in Germany*).
- 4–8 section headings or rough bullet points you want covered.
- Any opinion, data point or personal experience you want included.
- Optional target keyword you are aiming at.

We write the `.svx` post, check facts against real product features, link it to relevant internal pages, build, deploy and verify it live.

## File and frontmatter format

File name: `web/src/posts/YYYY-MM-DD-descriptive-slug.svx`. The slug becomes `/blog/YYYY-MM-DD-descriptive-slug`.

Frontmatter rules (validated by `parseFrontmatter` in `web/src/lib/blog.ts` — invalid frontmatter throws and fails tests):

```yaml
---
title: "Short keyword-led title under 65 characters"
date: 2026-12-27
summary: "One or two sentence meta description, 120–160 characters, quoted as a string."
type: article
tags:
  - remote-work
  - visa-sponsorship
draft: false
```

Important:

- Always quote `title` and `summary`. A YAML plain scalar containing `: ` breaks the parser.
- `type` must be `article` (or `changelog` for release notes; keep the public blog focused on `article`).
- `draft: true` is visible in local dev and hidden in production.

## Body structure

- The template renders `<h1>` from `title` — **start body headings at `##`**, then `###`, never `#` in the post body.
- Answer the reader's question in the first 100 words, then expand with concrete examples, steps or tables.
- Use original phrasing; do not invent statistics. Cite live catalogue figures from `/api/v1/stats/catalog` or the [catalogue stats page](https://taproothq.work/api/v1/stats/catalog) as a reference point rather than hardcoding volatile totals.
- Link 2–5 relevant **existing** internal pages naturally (`/jobs`, `/roles`, `/companies`, `/collections`, `/salaries`, `/insights`, `/mcp`, `/features/*`). Never link to `/open` or `/contributors` (removed).
- Add a relevant FAQ or checklist section near the end where it fits naturally.

## Publish & verify

From the repo root:

```bash
cd web
pnpm exec vitest run src/lib/blogPosts.spec.ts src/lib/blog.test.ts
ORIGIN=https://taproothq.work pnpm run build
```

Then deploy the fresh `web/build` directory to `/app/build` in `taproot-web-1`, restart and commit the `taproot-web` image (the exact steps are in [deploy.md](deploy.md)). After deployment verify:

1. `/blog` and `/blog/<slug>` return HTTP 200 with canonical URL, `Article` JSON-LD and no `noindex`.
2. `/blog/<slug>/og.png` returns `image/png` (200).
3. `/sitemap-pages.xml` lists the new post URL.
4. `/blog/rss.xml` includes the new item.
