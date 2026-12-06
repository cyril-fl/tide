import assert from 'node:assert/strict';
import { test } from 'node:test';
import { isMarkdownPaste } from '../app/utils/markdownPaste.ts';

const table = '| A | B |\n|---|---|\n| 1 | 2 |';

test('reads lines of plain text as markdown', () => {
  assert.equal(isMarkdownPaste(['text/plain'], table, false), true);
});

test('reads a copy from VS Code as markdown despite its html', () => {
  assert.equal(isMarkdownPaste(['text/plain', 'text/html', 'vscode-editor-data'], table, false), true);
});

test('leaves rich copies, files, single lines and code blocks to the other handlers', () => {
  assert.equal(isMarkdownPaste(['text/plain', 'text/html'], table, false), false);
  assert.equal(isMarkdownPaste(['Files', 'text/plain'], table, false), false);
  assert.equal(isMarkdownPaste(['text/plain'], 'https://nuxt.com', false), false);
  assert.equal(isMarkdownPaste(['text/plain'], table, true), false);
});
