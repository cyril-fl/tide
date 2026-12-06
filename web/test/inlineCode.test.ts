import assert from 'node:assert/strict';
import { test } from 'node:test';
import { getSchema } from '@tiptap/core';
import { Code } from '@tiptap/extension-code';
import StarterKit from '@tiptap/starter-kit';
import '../app/utils/inlineCode.ts';

test("UEditor's own inline code mark stops at its end", () => {
  // What UEditor adds: StarterKit without code, then its Code.extend().
  const schema = getSchema([StarterKit.configure({ code: false }), Code.extend({ excludes: 'code' })]);
  assert.equal(schema.marks.code!.spec.inclusive, false);
});
