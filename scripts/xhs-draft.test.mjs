import assert from 'node:assert/strict';
import { mkdtempSync, readFileSync, rmSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';

import { fetchJobs, parseArgs, renderDraft, run } from './xhs-draft.mjs';

const jobs = [
  {
    public_slug: 'senior-go-engineer-acme-1a2b',
    title: 'Senior Go Engineer',
    company: 'Acme',
    location: 'Remote — EU',
    source: 'greenhouse',
    url: 'https://boards.greenhouse.io/acme/jobs/123',
    work_mode: 'remote',
    enrichment: {
      seniority: 'senior',
      salary_min: 90000,
      salary_max: 130000,
      salary_currency: 'EUR',
      salary_period: 'year',
    },
  },
  {
    public_slug: 'frontend-developer-globex-9f8e',
    title: 'Frontend Developer',
    company: 'Globex',
    location: 'Berlin, Germany',
    source: 'lever',
    work_mode: 'hybrid',
    enrichment: null,
  },
];

test('parseArgs applies defaults, environment and clamps the limit', () => {
  assert.deepEqual(parseArgs([], {}), {
    api: 'http://localhost:8080',
    web: '',
    limit: 5,
    topic: '海外远程技术岗',
    out: 'data/xhs-draft.md',
  });

  const fromEnv = parseArgs([], {
    FREEHIRE_API_URL: 'https://api.example.test/',
    FREEHIRE_WEB_URL: 'https://jobs.example.test/',
  });
  assert.equal(fromEnv.api, 'https://api.example.test');
  assert.equal(fromEnv.web, 'https://jobs.example.test');

  assert.equal(parseArgs(['--limit=99'], {}).limit, 10);
  assert.equal(parseArgs(['--limit=0'], {}).limit, 1);
  assert.equal(parseArgs(['--limit=abc'], {}).limit, 5);
  assert.equal(parseArgs(['--topic=Go 工程师', '--out=/tmp/x.md'], {}).topic, 'Go 工程师');
  assert.equal(parseArgs(['--out=/tmp/x.md'], {}).out, '/tmp/x.md');
});

test('renderDraft credits every source and links the public job page', () => {
  const draft = renderDraft(jobs, {
    topic: '海外远程技术岗',
    apiBase: 'http://localhost:8080',
    webBase: 'https://jobs.example.test',
  });

  assert.equal(draft.title, '本周海外远程技术岗精选：2 个新岗位');

  for (const job of jobs) {
    assert.match(draft.body, new RegExp(job.title));
    assert.match(draft.body, new RegExp(job.company));
    assert.match(draft.body, new RegExp(`来源：${job.source}`));
    assert.ok(draft.body.includes(`https://jobs.example.test/jobs/${job.public_slug}`));
  }

  assert.match(draft.body, /远程/);
  assert.match(draft.body, /EUR 90k–130k\/年/);
  assert.match(draft.body, /高级/);
  assert.match(draft.body, /混合办公/);
  assert.match(draft.body, /岗位可能随时关闭/);
  assert.match(draft.body, /#海外求职/);

  assert.match(draft.coverText, /· Acme — Senior Go Engineer/);
  assert.match(draft.markdown, /^# 本周海外远程技术岗精选：2 个新岗位/);
});

test('renderDraft degrades gracefully when fields are missing', () => {
  const draft = renderDraft([{ public_slug: 'bare-job', title: 'Bare Job' }], {
    apiBase: 'http://localhost:8080',
    webBase: 'http://localhost:8080',
  });

  assert.match(draft.body, /Bare Job/);
  assert.match(draft.body, /http:\/\/localhost:8080\/jobs\/bare-job/);
  assert.doesNotMatch(draft.body, /undefined|null|NaN/);
});

test('renderDraft handles an empty page without inventing numbers', () => {
  const draft = renderDraft([], { topic: 'Go 工程师', apiBase: 'http://localhost:8080' });

  assert.equal(draft.title, '本周Go 工程师精选：0 个新岗位');
  assert.match(draft.body, /没有取到新岗位/);
  assert.doesNotMatch(draft.body, /达标|值得投/);
});

test('fetchJobs reads the public list envelope and sends the limit', async () => {
  let requested;
  const fetchImpl = async (url) => {
    requested = String(url);
    return new Response(JSON.stringify({ data: jobs, meta: { total: 42, limit: 2, offset: 0 } }), {
      status: 200,
      headers: { 'content-type': 'application/json' },
    });
  };

  const result = await fetchJobs('https://api.example.test/', 2, { fetchImpl });

  assert.equal(requested, 'https://api.example.test/api/v1/jobs?limit=2');
  assert.equal(result.jobs.length, 2);
  assert.equal(result.meta.total, 42);
});

test('fetchJobs reports HTTP and network failures readably', async () => {
  await assert.rejects(
    fetchJobs('https://api.example.test', 5, {
      fetchImpl: async () => new Response('boom', { status: 503 }),
    }),
    /FreeHire API responded 503: boom/,
  );

  const timeout = Object.assign(new Error('The operation was aborted due to timeout'), {
    name: 'TimeoutError',
  });
  await assert.rejects(
    fetchJobs('https://api.example.test', 5, {
      fetchImpl: async () => {
        throw timeout;
      },
    }),
    /FreeHire API request failed .*aborted due to timeout/,
  );

  await assert.rejects(
    fetchJobs('ftp://api.example.test', 5, { fetchImpl: async () => new Response('{}') }),
    /--api must be an absolute http\(s\) URL/,
  );

  await assert.rejects(
    fetchJobs('https://api.example.test', 5, {
      fetchImpl: async () => new Response(JSON.stringify({ data: 'nope' }), { status: 200 }),
    }),
    /unexpected body/,
  );
});

test('run writes the markdown draft to the requested path', async () => {
  const dir = mkdtempSync(join(tmpdir(), 'xhs-draft-'));
  const out = join(dir, 'nested', 'draft.md');
  const fetchImpl = async () =>
    new Response(JSON.stringify({ data: jobs, meta: { total: 2, limit: 2, offset: 0 } }), {
      status: 200,
    });

  try {
    const result = await run({
      argv: ['--api=https://api.example.test', '--web=https://jobs.example.test', '--limit=2', `--out=${out}`],
      fetchImpl,
    });

    assert.equal(result.path, out);
    assert.equal(result.count, 2);
    assert.equal(readFileSync(out, 'utf8'), result.markdown);
    assert.match(result.markdown, /来源：greenhouse/);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});
