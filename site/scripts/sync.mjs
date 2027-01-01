// Copies the Markdown files named in nav.mjs into src/content/docs in the form
// Starlight reads: the level 1 heading becomes the page's title, links to other
// Markdown files become links to their pages, and links to anything else in the
// repository lead to the file on GitHub. A link to a file that does not exist
// stops the build.
import { existsSync, mkdirSync, readFileSync, rmSync, statSync, writeFileSync, copyFileSync } from 'node:fs';
import { dirname, join, posix, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { pages, repoURL } from '../nav.mjs';

const site = resolve(dirname(fileURLToPath(import.meta.url)), '..');
const repo = resolve(site, '..');
const out = join(site, 'src', 'content', 'docs');

const bySrc = new Map(pages.map((p) => [p.src, p]));
const errors = [];

function rewrite(page, dest) {
  if (dest === '' || dest.startsWith('#') || dest.includes('://') || dest.startsWith('mailto:')) return dest;
  const [file, frag] = dest.split('#');
  const target = posix.normalize(posix.join(posix.dirname(page.src), file)).replace(/\/$/, '');
  const tail = frag ? '#' + frag : '';
  if (target.startsWith('..')) {
    errors.push(`${page.src}: link ${dest} leaves the repository`);
    return dest;
  }
  const to = bySrc.get(target);
  if (to) {
    // Relative, so that the site works under any base path.
    const up = '../'.repeat(page.path.split('/').length);
    return up + to.path + '/' + tail;
  }
  const full = join(repo, target);
  if (!existsSync(full)) {
    errors.push(`${page.src}: link ${dest}: no such file ${target}`);
    return dest;
  }
  return `${repoURL}/${statSync(full).isDirectory() ? 'tree' : 'blob'}/main/${target}${tail}`;
}

rmSync(out, { recursive: true, force: true });
for (const page of pages) {
  const lines = readFileSync(join(repo, page.src), 'utf8').replace(/\r\n/g, '\n').split('\n');
  let title = null;
  let fence = null;
  const body = [];
  for (let line of lines) {
    const mark = line.match(/^\s*(```+|~~~+)/);
    if (mark) {
      if (fence === null) {
        fence = mark[1];
        line = line.replace(/^(\s*```+)assembly\s*$/, '$1asm');
      } else if (line.trim() === fence) {
        fence = null;
      }
    } else if (fence === null) {
      if (title === null && /^# /.test(line)) {
        title = line.slice(2).trim();
        continue;
      }
      line = line.replace(/\]\(([^()\s]*)\)/g, (_, dest) => `](${rewrite(page, dest)})`);
    }
    body.push(line);
  }
  if (title === null) errors.push(`${page.src}: no level 1 heading`);
  const front = [
    '---',
    `title: ${JSON.stringify(title ?? page.label)}`,
    `editUrl: ${JSON.stringify(`${repoURL}/edit/main/${page.src}`)}`,
    '---',
    '',
  ];
  const file = join(out, page.path + '.md');
  mkdirSync(dirname(file), { recursive: true });
  writeFileSync(file, front.join('\n') + body.join('\n').replace(/^\n+/, ''));
}

if (errors.length) {
  console.error(errors.join('\n'));
  process.exit(1);
}

mkdirSync(join(site, 'src', 'assets'), { recursive: true });
mkdirSync(join(site, 'public'), { recursive: true });
copyFileSync(join(repo, 'docs', 'logo.svg'), join(site, 'src', 'assets', 'logo.svg'));
copyFileSync(join(repo, 'docs', 'logo.svg'), join(site, 'public', 'favicon.svg'));
copyFileSync(join(repo, 'docs', 'social.png'), join(site, 'public', 'social.png'));
console.log(`sync: ${pages.length} pages`);
