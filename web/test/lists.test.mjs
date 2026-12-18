import test from 'node:test';
import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

import { normalizeBook } from '../js/mdxb.js';
import { parseMarkdown } from '../js/markdown.js';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..');

function runPack(source, output) {
  return execFileSync('go', ['run', './cmd/mdxb', 'pack', source, '-o', output], {
    cwd: ROOT, encoding: 'utf-8', stdio: ['ignore', 'pipe', 'pipe'],
  });
}

function fixture(t, name) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), name));
  t.after(() => fs.rmSync(dir, { recursive: true, force: true }));
  return dir;
}

test('list media assets are packaged and remain interactive', (t) => {
  const root = fixture(t, 'markdownx-web-list-media-');
  const source = path.join(root, 'source');
  fs.mkdirSync(source);
  fs.writeFileSync(path.join(source, 'clip.mp4'), 'local video');
  fs.writeFileSync(path.join(source, 'game.js'), "document.body.dataset.ready='yes';");
  const text = '# Story\n\n3。 <video controls>\n   <source src="./clip.mp4">\n   </video>\n\n'
    + '4。 <canvas></canvas>\n   <script src="game.js"></script>\n\n'
    + '       <video src="missing.mp4"></video>\n';
  const chapter = path.join(source, 'story.md');
  fs.writeFileSync(chapter, text);
  const book = path.join(root, 'book.mdxb');
  runPack(source, book);
  const packed = JSON.parse(fs.readFileSync(book, 'utf8'));
  assert.equal(Object.keys(packed.assets).length, 2);
  assert.equal(fs.readFileSync(chapter, 'utf8'), text);

  const book2 = normalizeBook(packed);
  const list = book2.chapters[0].blocks[0];
  assert.equal(list.start, 3);
  assert.equal(list.items.length, 2);
  const video = list.items[0].blocks[0];
  const game = list.items[1].blocks[0];
  assert.equal(video.type, 'interactive');
  assert.match(video.source, /<video/);
  assert.match(video.source, /assets\/[^" ]+\.mp4/);
  assert.equal(game.type, 'interactive');
  assert.match(game.source, /<canvas/);
  assert.match(game.source, /assets\/[^" ]+\.js/);
  assert.equal(list.items[1].blocks[1].type, 'code');
  assert.match(list.items[1].blocks[1].code, /missing\.mp4/);

  fs.unlinkSync(path.join(source, 'clip.mp4'));
  const missing = path.join(root, 'missing.mdxb');
  assert.throws(() => runPack(source, missing));
  assert.equal(fs.existsSync(missing), false);
});

test('nested list resources and notes survive pack and read', (t) => {
  const root = fixture(t, 'markdownx-web-lists-');
  const source = path.join(root, 'source');
  fs.mkdirSync(source);
  fs.writeFileSync(path.join(source, 'shot.svg'), '<svg xmlns="http://www.w3.org/2000/svg"/>');
  const text = '# Paper\n\n3。 Parent[^n]\n   - Child\n\n     ![frame](./shot.svg)\n\n'
    + '         ![literal](missing.png)\n\n4。 Next\n\n[^n]: Note.\n';
  const chapter = path.join(source, 'paper.md');
  fs.writeFileSync(chapter, text);
  const book = path.join(root, 'book.mdxb');
  runPack(source, book);
  assert.equal(fs.readFileSync(chapter, 'utf8'), text);
  const packed = JSON.parse(fs.readFileSync(book, 'utf8'));
  assert.equal(Object.keys(packed.assets).length, 1);

  const normalized = normalizeBook(packed);
  const blocks = normalized.chapters[0].blocks;
  const list = blocks.find((b) => b.type === 'list');
  assert.equal(list.ordered, true);
  assert.equal(list.start, 3);
  assert.equal(list.items.length, 2);
  assert.match(list.items[0].html, /footnote-ref/);
  assert.equal(list.items[1].html, 'Next');
  const child = list.items[0].blocks[0];
  assert.equal(child.type, 'list');
  assert.equal(child.ordered, false);
  assert.equal(child.items[0].html, 'Child');
  const [image, code] = child.items[0].blocks;
  assert.equal(image.type, 'image');
  assert.ok(image.src.startsWith('./assets/'));
  assert.equal(code.type, 'code');
  assert.equal(code.code, '![literal](missing.png)');
  assert.equal(blocks.find((b) => b.type === 'footnotes').notes.length, 1);

  const other = parseMarkdown('- [x] Done\n  2) Nested\n  3) Another\n- [ ] Todo\n\nOutside\n');
  assert.equal(other.blocks[0].items[0].done, true);
  assert.equal(other.blocks[0].items[1].done, false);
  assert.equal(other.blocks[0].items[0].blocks[0].start, 2);
  assert.equal(other.blocks[0].items[0].blocks[0].items.length, 2);
  assert.equal(other.blocks[1].html, 'Outside');
  const markerCode = parseMarkdown('-     ![literal](missing.png)\n      second\n');
  assert.equal(markerCode.blocks[0].items[0].blocks[0].type, 'code');
  assert.equal(markerCode.blocks[0].items[0].blocks[0].code, '![literal](missing.png)\nsecond');
  const separate = parseMarkdown('- Bullet\n1. Ordered\n');
  assert.deepEqual(separate.blocks.map((b) => b.ordered), [false, true]);
});