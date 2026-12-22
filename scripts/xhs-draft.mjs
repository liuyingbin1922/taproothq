#!/usr/bin/env node
// Draft a Xiaohongshu (RED) post from FreeHire's public job list.
//
// Secondary tooling, not product: it reads `GET /api/v1/jobs` (no token), renders a
// Chinese-language draft and writes it to a local markdown file. It never publishes
// and never calls an external model. Source attribution and a link to each job's
// public page stay on every item.

import { mkdirSync, writeFileSync } from 'node:fs';
import { dirname, isAbsolute, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const DEFAULT_API = 'http://localhost:8080';
const DEFAULT_TOPIC = '海外远程技术岗';
const DEFAULT_OUT = 'data/xhs-draft.md';
const MAX_LIMIT = 10;
const REQUEST_TIMEOUT_MS = 15_000;

const WORK_MODE_LABELS = {
  remote: '远程',
  hybrid: '混合办公',
  onsite: '坐班',
};

const SENIORITY_LABELS = {
  intern: '实习',
  junior: '初级',
  mid: '中级',
  senior: '高级',
  lead: '负责人',
  principal: '专家',
  staff: 'Staff',
  director: '总监',
  executive: '高管',
};

const PERIOD_LABELS = {
  year: '年',
  yearly: '年',
  annual: '年',
  month: '月',
  monthly: '月',
  day: '天',
  daily: '天',
  week: '周',
  weekly: '周',
  hour: '小时',
  hourly: '小时',
};

const DISCLAIMER = '⚠️ 岗位可能随时关闭，投递前请自行确认；来源已标注，原文链接见岗位页，仅信息分享。';
const HASHTAGS = '#远程工作 #海外求职 #程序员 #数字游民 #出海工作';

function oneLine(value) {
  return typeof value === 'string' ? value.replace(/\s+/g, ' ').trim() : '';
}

export function parseArgs(argv, env = process.env) {
  const args = {
    api: env.FREEHIRE_API_URL || DEFAULT_API,
    web: env.FREEHIRE_WEB_URL || '',
    limit: 5,
    topic: DEFAULT_TOPIC,
    out: DEFAULT_OUT,
  };

  for (const arg of argv) {
    if (!arg.startsWith('--')) continue;
    const separator = arg.indexOf('=');
    if (separator === -1) continue;
    const key = arg.slice(0, separator);
    const value = arg.slice(separator + 1);
    if (!value) continue;
    if (key === '--api') args.api = value;
    else if (key === '--web') args.web = value;
    else if (key === '--limit') args.limit = value;
    else if (key === '--topic') args.topic = value;
    else if (key === '--out') args.out = value;
  }

  args.api = args.api.replace(/\/+$/, '');
  args.web = args.web.replace(/\/+$/, '');

  const limit = Number(args.limit);
  args.limit = Number.isFinite(limit) ? Math.min(MAX_LIMIT, Math.max(1, Math.trunc(limit))) : 5;

  return args;
}

function httpUrl(value, label) {
  let url;
  try {
    url = new URL(value);
  } catch {
    throw new Error(`${label} must be an absolute http(s) URL: ${value}`);
  }
  if (url.protocol !== 'http:' && url.protocol !== 'https:') {
    throw new Error(`${label} must be an absolute http(s) URL: ${value}`);
  }
  return url;
}

export async function fetchJobs(apiBase, limit, { fetchImpl = globalThis.fetch } = {}) {
  const base = httpUrl(apiBase, '--api');
  const url = new URL(`${base.href.replace(/\/+$/, '')}/api/v1/jobs`);
  url.searchParams.set('limit', String(limit));

  let response;
  try {
    response = await fetchImpl(url, {
      headers: { accept: 'application/json' },
      signal: AbortSignal.timeout(REQUEST_TIMEOUT_MS),
    });
  } catch (error) {
    throw new Error(`FreeHire API request failed (${base.origin}): ${error.message}`, { cause: error });
  }

  if (!response.ok) {
    let detail = '';
    try {
      detail = (await response.text()).replace(/\s+/g, ' ').trim().slice(0, 200);
    } catch {
      // The status is the useful part; a body that cannot be read changes nothing.
    }
    throw new Error(`FreeHire API responded ${response.status}${detail ? `: ${detail}` : ''}`);
  }

  let payload;
  try {
    payload = await response.json();
  } catch (error) {
    throw new Error('FreeHire API returned invalid JSON', { cause: error });
  }

  if (!payload || !Array.isArray(payload.data)) {
    throw new Error('FreeHire API returned an unexpected body (expected {data: [...]})');
  }

  return { jobs: payload.data, meta: payload.meta ?? {} };
}

function locationLabel(job) {
  const location = oneLine(job.location);
  if (location) return location;
  if (Array.isArray(job.cities) && job.cities.length) {
    return job.cities.filter(Boolean).slice(0, 2).join(' / ');
  }
  if (Array.isArray(job.countries) && job.countries.length) {
    return job.countries.filter(Boolean).slice(0, 3).join(' / ');
  }
  return '';
}

function workModeLabel(job) {
  const mode = oneLine(job.work_mode);
  if (!mode) return '';
  return WORK_MODE_LABELS[mode] ?? mode;
}

function salaryLabel(enrichment) {
  if (!enrichment || typeof enrichment !== 'object') return '';
  const min = typeof enrichment.salary_min === 'number' ? enrichment.salary_min : null;
  const max = typeof enrichment.salary_max === 'number' ? enrichment.salary_max : null;
  if (min === null && max === null) return '';

  const period = PERIOD_LABELS[oneLine(enrichment.salary_period)] ?? '';
  const amount = (value) => (period === '年' ? `${Math.round(value / 1000)}k` : String(value));
  const range =
    min !== null && max !== null ? `${amount(min)}–${amount(max)}` : `${amount(min ?? max)}${min !== null ? '+' : ''}`;
  const currency = oneLine(enrichment.salary_currency);

  return `${currency ? `${currency} ` : ''}${range}${period ? `/${period}` : ''}`;
}

function seniorityLabel(enrichment) {
  if (!enrichment || typeof enrichment !== 'object') return '';
  const seniority = oneLine(enrichment.seniority);
  if (!seniority) return '';
  return SENIORITY_LABELS[seniority] ?? seniority;
}

function jobLink(job, linkBase) {
  const slug = oneLine(job.public_slug);
  if (slug && linkBase) return `${linkBase}/jobs/${encodeURIComponent(slug)}`;
  return oneLine(job.url);
}

function renderJob(job, index, linkBase) {
  const title = oneLine(job.title) || '未命名岗位';
  const company = oneLine(job.company) || '未标注公司';
  const meta = [locationLabel(job), workModeLabel(job), salaryLabel(job.enrichment), seniorityLabel(job.enrichment)]
    .filter(Boolean)
    .join(' · ');
  const link = jobLink(job, linkBase);
  const source = oneLine(job.source);

  const lines = [`${index + 1}. ${title} — ${company}`];
  if (meta) lines.push(`📍 ${meta}`);
  if (link) lines.push(`🔗 ${link}`);
  if (source) lines.push(`来源：${source}`);
  return lines.join('\n');
}

export function renderDraft(jobs, { topic = DEFAULT_TOPIC, apiBase = '', webBase = '' } = {}) {
  const items = Array.isArray(jobs) ? jobs : [];
  const count = items.length;
  const linkBase = (webBase || apiBase).replace(/\/+$/, '');

  const title = `本周${topic}精选：${count} 个新岗位`;
  const intro =
    count > 0
      ? `这次整理了 ${count} 个来自公司官方招聘页的技术岗位，来源已标注，岗位页可直接跳转原文投递。`
      : '这次没有取到新岗位，换个时间再试。';

  const body = [
    intro,
    '',
    ...items.map((job, index) => renderJob(job, index, linkBase)),
    ...(count > 0 ? [''] : []),
    DISCLAIMER,
    '',
    HASHTAGS,
  ].join('\n');

  const coverText = `${title}\n\n${items
    .map((job) => `· ${oneLine(job.company) || '未标注公司'} — ${oneLine(job.title) || '未命名岗位'}`)
    .join('\n')}`;

  const markdown = `# ${title}\n\n${body}\n\n---\n\n## 首图文案\n\n${coverText}\n`;

  return { title, body, coverText, markdown };
}

export async function run({ argv = process.argv.slice(2), fetchImpl = globalThis.fetch, cwd = process.cwd() } = {}) {
  const args = parseArgs(argv);
  const { jobs } = await fetchJobs(args.api, args.limit, { fetchImpl });
  const draft = renderDraft(jobs, {
    topic: args.topic,
    apiBase: args.api,
    webBase: args.web,
  });

  const outPath = isAbsolute(args.out) ? args.out : resolve(cwd, args.out);
  mkdirSync(dirname(outPath), { recursive: true });
  writeFileSync(outPath, draft.markdown);

  return { ...draft, path: outPath, count: jobs.length };
}

function printDraft(draft, count, path) {
  console.log('');
  console.log('════════ 小红书发帖草稿 ════════');
  console.log('');
  console.log('【标题】');
  console.log(draft.title);
  console.log('');
  console.log('【正文】');
  console.log(draft.body);
  console.log('');
  console.log('【首图文案（截图文字）】');
  console.log(draft.coverText);
  console.log('');
  console.log('══════════════════════════════════');
  console.log(`已整理 ${count} 个岗位，保存到 ${path}`);
  console.log('');
}

const invokedDirectly = process.argv[1] !== undefined && resolve(process.argv[1]) === fileURLToPath(import.meta.url);

if (invokedDirectly) {
  run()
    .then((result) => printDraft(result, result.count, result.path))
    .catch((error) => {
      console.error('xhs draft failed:', error.message);
      process.exit(1);
    });
}
