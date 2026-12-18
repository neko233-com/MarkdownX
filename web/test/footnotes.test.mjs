import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

import { normalizeBook, headingSlug } from '../js/mdxb.js';
import { parseMarkdown } from '../js/markdown.js';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..');

test('packed footnotes keep assets literals and navigation targets', (t) => {
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'markdownx-web-footnotes-'));
  t.after(() => fs.rmSync(root, { recursive: true, force: true }));
  const source = path.join(root, 'source');
  fs.mkdirSync(source);
  fs.writeFileSync(path.join(source, 'image.svg'), '<svg xmlns="http://www.w3.org/2000/svg"/>');
  fs.writeFileSync(path.join(source, 'paper.md'),
    '# Paper\n\nFirst[^a], again[^a], missing[^none].\n\n'
    + '> quote[^a]\n\n| A | B |\n|---|---|\n| x | [^b] |\n\n'
    + '[^a]: parent[^b] with **bold**.\n\n    More ![img](./image.svg).\n\n'
    + '[^b]: child.\n\n[^unused]: keep this\n\n'
    + '`[^a]` and \\[^a]\n\n```md\n[^a]\n```\n');
  const book = path.join(root, 'book.mdxb');
  execFileSync('go', ['run', './cmd/mdxb', 'pack', source, '-o', book], { cwd: ROOT, encoding: 'utf-8' });
  const packed = JSON.parse(fs.readFileSync(book, 'utf8'));
  assert.ok(packed.assets && Object.keys(packed.assets).length > 0);
  assert.ok(packed.chapters[0].content.includes('[^a]:'));

  const normalized = normalizeBook(packed);
  const blocks = normalized.chapters[0].blocks;
  const notes = blocks.find((b) => b.type === 'footnotes').notes;
  assert.equal(notes.length, 2);
  assert.equal(notes[0].backlinks.length, 3);
  assert.equal(notes[1].backlinks.length, 2);
  assert.match(blocks.find((b) => b.type === 'table').rows[1][1].html, new RegExp(`href="#${notes[1].id}"`));
  assert.match(notes[0].blocks[0].html, /<strong>bold<\/strong>/);
  assert.match(notes[0].blocks[1].html, /src="data:image\/svg\+xml;base64,/);
  assert.ok(blocks.some((b) => b.html?.includes('[^unused]: keep this')));
  assert.ok(blocks.some((b) => b.html?.includes('[^none]')));
  assert.ok(blocks.some((b) => b.html?.includes('<code>[^a]</code>')));
  assert.ok(blocks.some((b) => b.type === 'code' && b.code === '[^a]'));
  const duplicates = parseMarkdown('Text[^x].\n\n[^x]: one\n\n[^x]: two\n');
  assert.ok(!duplicates.blocks.some((b) => b.type === 'footnotes'));
  assert.ok(duplicates.blocks.some((b) => b.html?.includes('[^x]: one')));
  const ignored = parseMarkdown('`[^x]` and \\[^x]\n\n[^x]: unused\n');
  assert.ok(!ignored.blocks.some((b) => b.type === 'footnotes'));
  const masked = parseMarkdown('Real[^x].\n\n<!-- begin\n\n[^x] hidden\n-->\n\nMath $[^x]$ and <code>[^x]</code>.\n\n[^x]: note\n');
  assert.equal(masked.blocks.at(-1).notes[0].backlinks.length, 1);
  assert.ok(masked.blocks.some((b) => b.html?.includes('hidden')));
  const codeExamples = parseMarkdown('Real[^x].\n\n  ```md\n[^x] inside fence\n  ```\n\n    [^x] inside indented code\n\n[^x]: note\n');
  assert.equal(codeExamples.blocks.at(-1).notes[0].backlinks.length, 1);
  assert.deepEqual(codeExamples.blocks.filter((b) => b.type === 'code').map((b) => b.code), ['[^x] inside fence', '[^x] inside indented code']);
  const hostile = parseMarkdown('Text[^a].\n\n[^a]: <img src=x onerror=alert(1)>\n');
  assert.doesNotMatch(JSON.stringify(hostile.blocks.at(-1).notes[0].blocks), /onerror=/);
  const headings = parseMarkdown('# Paper[^a]\n\n## Section[^a]\n\n## Section[^a]\n\n[^a]: note\n');
  const h = headings.blocks.filter((b) => b.type === 'h');
  assert.deepEqual(h.map((b) => b.anchorHtml), ['Paper[^a]', 'Section[^a]', 'Section[^a]']);
  assert.ok(h.every((b) => b.html.includes('class="footnote-ref"')));
  const media = parseMarkdown(String.raw`## 图解 ![镜头](./shot.svg)

## 公式 $\frac{1}{2}$`, '', () => 'https://example.test/shot.svg').blocks.filter((b) => b.type === 'h');
  assert.equal(media[0].anchorHtml, '图解 镜头');
  assert.equal(media[1].anchorHtml, String.raw`公式 \frac{1}{2}`);
  assert.match(media[0].html, /<img /);
  assert.match(media[1].html, /class="math-inline"/);
  assert.equal(headingSlug('ΟΣ'), 'οσ');
  assert.equal(headingSlug('\u0085 图解 镜头 \u0085'), '图解-镜头');
});