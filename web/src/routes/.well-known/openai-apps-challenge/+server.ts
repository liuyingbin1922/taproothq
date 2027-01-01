import { openAIChallengeResponse } from '#lib/server/openaiChallenge.js';
import type { RequestHandler } from './$types';

export const GET: RequestHandler = () => openAIChallengeResponse();
