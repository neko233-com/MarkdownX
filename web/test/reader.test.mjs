import test from 'node:test';
import assert from 'node:assert/strict';

import { normalizeBook, assetURL, headingSlug } from '../js/mdxb.js';
import { parseMarkdown } from '../js/markdown.js';

test('reader resolves embedded images inside tables and text', () => {
  const assets = {'assets/图 1.svg': {mime:'image/svg+xml', data:'PHN2Zy8+'}};
  const book = normalizeBook({format:'markdownx.book', version:1, assets,
    chapters:[{id:'one', format:'markdown', content:'Text ![pic](./assets/%E5%9B%BE%201.svg)\n\nShot | Image\n--- | ---\n01 | ![pic](assets/%E5%9B%BE%201.svg)\n'}]});
  const blocks = book.chapters[0].blocks;
  assert.match(blocks[0].html, /src="data:image\/svg\+xml;base64,PHN2Zy8\+"/);
  assert.equal(blocks[1].type, 'table');
  assert.match(blocks[1].rows[1][1].html, /src="data:image\/svg\+xml;base64,PHN2Zy8\+"/);
  assert.equal(assetURL(book, './assets/%E5%9B%BE%201.svg'), 'data:image/svg+xml;base64,PHN2Zy8+');
  assert.equal(assetURL(book, '../assets/%E5%9B%BE%201.svg'), '');
  assert.equal(assetURL(book, 'javascript:alert(1)'), '');
  const parsed = parseMarkdown('| A | B |\n| --- | --- |\n| a\\|b | `![x](bad)` |');
  assert.equal(parsed.blocks[0].rows[1][0].html, 'a|b');
  assert.match(parsed.blocks[0].rows[1][1].html, /^<code>/);
  assert.doesNotMatch(parsed.blocks[0].rows[1][1].html, /<img/);
  const parensAssets = {'assets/shot(1).svg': {mime:'image/svg+xml', data:'PHN2Zy8+'}};
  const parensBook = normalizeBook({format:'markdownx.book', version:1, assets:parensAssets,
    chapters:[{id:'one',format:'markdown',content:'![frame [one]](./assets/shot(1).svg "caption")\n\n| A | B |\n|---|---|\n| 1 | before ![pic](assets/shot\\(1\\).svg) after |'}]});
  assert.equal(parensBook.chapters[0].blocks[0].src, './assets/shot(1).svg');
  assert.equal(parensBook.chapters[0].blocks[0].caption, 'frame [one]');
  assert.match(parensBook.chapters[0].blocks[1].rows[1][1].html, /src="data:image\/svg\+xml;base64,PHN2Zy8\+"/);
  const literals = parseMarkdown('\\![no](assets/shot(1).svg) <!-- ![no](assets/shot(1).svg) --> <a title="![no](assets/shot(1).svg)">x</a>', '', (s) => assetURL(parensBook, s));
  assert.doesNotMatch(literals.blocks[0].html, /<img/);
  const refs = normalizeBook({format:'markdownx.book', version:1, assets:parensAssets,
    chapters:[{id:'one', format:'markdown', content:'![cover][ SHOT ]\n\n| A | B |\n|---|---|\n| 1 | before ![detail][] after |\n\n[shot]: ./assets/shot(1).svg\n[detail]: assets/shot(1).svg "left|right"\n\n`![code][shot]`\n\ntext <!--\n[fake]: missing.png\n![fake][shot]\n-->'}]});
  assert.equal(refs.chapters[0].blocks[0].type, 'image');
  assert.equal(refs.chapters[0].blocks[0].src, './assets/shot(1).svg');
  assert.match(refs.chapters[0].blocks[1].rows[1][1].html, /src="data:image\/svg\+xml;base64,PHN2Zy8\+"/);
  assert.doesNotMatch(refs.chapters[0].blocks[2].html, /<img/);
  assert.doesNotMatch(refs.chapters[0].blocks[3].html, /<img/);
  const links = parseMarkdown('Source [paper][REF] and [site][].\n\n[ref]: https://example.test/paper(1) "Paper"\n[site]: https://example.test/\n\n[local file][file]\n\n[file]: ./paper.pdf\n\n`[example][ref]`');
  assert.match(links.blocks[0].html, /href="https:\/\/example\.test\/paper%281%29"/);
  assert.match(links.blocks[0].html, /href="https:\/\/example\.test\/"/);
  assert.ok(links.blocks.some(b => b.html?.includes('[file]: ./paper.pdf')));
  assert.ok(links.blocks.some(b => b.html?.includes('[local file][file]')));
  assert.ok(links.blocks.some(b => b.html?.includes('<code>[example][ref]</code>')));
  const imageAndLocalLink = parseMarkdown('![frame][same]\n\n[download][same]\n\n[same]: ./assets/shot(1).svg');
  assert.equal(imageAndLocalLink.blocks[0].type, 'image');
  assert.ok(imageAndLocalLink.blocks.some(b => b.html?.includes('[same]: ./assets/shot(1).svg')));
  const linkedBook = normalizeBook({format:'markdownx.book',version:2,assets:{},chapters:[
    {id:'first',source_path:'part/first.md',source_en_path:'en/first.md',format:'markdown',content:'[Next](./第二%20章.md) and [ref][next] and [Heading](./第二%20章.md#目标-标题) and [Here](#目标)\n\n[next]: 第二%20章.md',content_en:'[Next](../part/第二%20章.md)'},
    {id:'second',source_path:'part/第二 章.md',format:'markdown',content:'[Back](first.md)'}]});
  assert.equal((linkedBook.chapters[0].blocks[0].html.match(/href="#mdxb-chapter\/second"/g) || []).length, 2);
  assert.match(linkedBook.chapters[0].blocks[0].html, /href="#mdxb-chapter\/second\?anchor=%E7%9B%AE%E6%A0%87-%E6%A0%87%E9%A2%98"/);
  assert.match(linkedBook.chapters[0].blocks[0].html, /href="#mdxb-chapter\/first\?anchor=%E7%9B%AE%E6%A0%87"/);
  assert.match(linkedBook.chapters[0].blocksEn[0].html, /href="#mdxb-chapter\/second"/);
  assert.match(linkedBook.chapters[1].blocks[0].html, /href="#mdxb-chapter\/first"/);
  const invalidLinks = normalizeBook({format:'markdownx.book',version:1,assets:{},chapters:[
    {id:'one',source_path:'folder/one.md',format:'markdown',content:'[outside](../../outside.md)'},
    {id:'two',source_path:'outside.md',format:'markdown',content:'Nope'}]});
  assert.doesNotMatch(invalidLinks.chapters[0].blocks[0].html, /mdxb-chapter/);
});