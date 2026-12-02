import assert from 'node:assert/strict';
import { test } from 'node:test';
import { validSkillName } from '../app/utils/skills.ts';

test('a skill name is lowercase letters, digits and single hyphens, 64 at most', () => {
  for (const name of ['cuisine', 'langue-index', 'a1-b2']) assert.ok(validSkillName(name), name);
  for (const name of ['', 'Cuisine', 'a--b', '-a', 'a-', 'a b', 'café', 'a'.repeat(65)])
    assert.ok(!validSkillName(name), name);
  assert.ok(validSkillName('a'.repeat(64)));
});
