import { error } from '@sveltejs/kit';
import { getPost, listPosts } from '#lib/blogPosts.js';
import type { PageLoad } from './$types';

export const load: PageLoad = ({ params }) => {
  const post = getPost(params.slug);
  if (!post) error(404, 'Post not found');
  const related = listPosts()
    .filter((p) => p.slug !== post.meta.slug)
    .slice(0, 3);
  return { meta: post.meta, component: post.component, related };
};
