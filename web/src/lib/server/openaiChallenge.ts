import { OPENAI_APPS_CHALLENGE } from '$app/env/private';

// OpenAI's domain-verification challenge: the portal requires the exact token as the
// whole plain-text body at /.well-known/openai-apps-challenge on the MCP host. With no
// token configured the route answers 404, so an unset host never claims a domain.
export function openAIChallengeResponse(): Response {
  const token = OPENAI_APPS_CHALLENGE?.trim();
  if (!token) {
    return new Response('not found', {
      status: 404,
      headers: { 'content-type': 'text/plain; charset=utf-8', 'cache-control': 'no-store' },
    });
  }
  return new Response(token, {
    status: 200,
    headers: {
      'content-type': 'text/plain; charset=utf-8',
      'cache-control': 'no-store',
      'access-control-allow-origin': '*',
    },
  });
}
