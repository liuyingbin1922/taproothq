import { STATIC_PATHS, collectionPaths, urlsetXml, xmlResponse } from '#lib/sitemap.js';
import type { PathEntry } from '#lib/sitemap.js';
import type { RequestHandler } from './$types';

// Sub-sitemap for the site's static pages and the curated collection landing pages,
// referenced by the sitemap index. No lastmod: static pages change with a deploy and
// collections with the catalogue behind it — neither has a date we can state honestly.
export const GET: RequestHandler = ({ url }) => {
  const entries: PathEntry[] = [...STATIC_PATHS, ...collectionPaths()].map((path) => ({ path, lastmod: undefined }));
  return xmlResponse(urlsetXml(entries.map(({ path, lastmod }) => ({ loc: `${url.origin}${path}`, lastmod }))));
};
