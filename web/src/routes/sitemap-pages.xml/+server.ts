import { listPosts } from '#lib/blogPosts.js';
import { STATIC_PATHS, blogPaths, collectionPaths, urlsetXml, xmlResponse } from '#lib/sitemap.js';
import type { PathEntry } from '#lib/sitemap.js';
import type { RequestHandler } from './$types';

// Static pages and collections carry no lastmod (no honest date to state); blog
// index and posts carry their real publish date via blogPaths.
export const GET: RequestHandler = ({ url }) => {
  const undated: PathEntry[] = [...STATIC_PATHS, ...collectionPaths()].map((path) => ({ path, lastmod: undefined }));
  const entries = [...undated, ...blogPaths(listPosts())].map(({ path, lastmod }) => ({
    loc: `${url.origin}${path}`,
    lastmod,
  }));
  return xmlResponse(urlsetXml(entries));
};
