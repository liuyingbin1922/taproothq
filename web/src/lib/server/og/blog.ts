// Builds the HTML for a blog post's Open Graph card (1200×630) on the Taproot
// editorial palette: sage paper, forest accent, dark ink type, shared brand footer.
import type { PostMeta } from '#lib/blog.js';
import { OG_HEIGHT, OG_WIDTH, brandFooter, esc } from './shared';

const dateFmt = new Intl.DateTimeFormat('en-US', { dateStyle: 'long', timeZone: 'UTC' });

export function buildBlogCard(post: PostMeta): string {
  const eyebrow = `TAPROOT BLOG · ${dateFmt.format(new Date(post.date)).toUpperCase()}`;

  return `
<div style="display:flex;flex-direction:column;justify-content:space-between;width:${OG_WIDTH}px;height:${OG_HEIGHT}px;padding:64px 72px;background:#f5f7f3;color:#1c2b22;font-family:Inter">
  <div style="display:flex;flex-direction:column;gap:28px">
    <div style="display:flex;font-size:24px;font-weight:700;letter-spacing:0.08em;color:#255a41">${esc(eyebrow)}</div>
    <div style="display:flex;font-size:58px;line-height:1.12;font-weight:700;letter-spacing:-0.03em;overflow:hidden">${esc(post.title)}</div>
    <div style="display:flex;font-size:28px;line-height:1.35;color:#3e4f45;overflow:hidden">${esc(post.summary)}</div>
  </div>
  ${brandFooter()}
</div>`.trim();
}
