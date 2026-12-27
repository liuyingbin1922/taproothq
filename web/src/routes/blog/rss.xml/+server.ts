import { listPosts } from '#lib/blogPosts.js';
import { blogRssXml } from '#lib/rss.js';
import type { RequestHandler } from './$types';

export const GET: RequestHandler = ({ url }) => {
  return new Response(blogRssXml(listPosts(), url.origin), {
    headers: {
      'content-type': 'application/rss+xml; charset=utf-8',
      'cache-control': 'public, max-age=3600',
    },
  });
};
