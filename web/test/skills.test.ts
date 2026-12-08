import assert from 'node:assert/strict';
import { test } from 'node:test';
import { validSkillDescription, validSkillName } from '../app/utils/skills.ts';

test('a skill name is lowercase letters, digits and single hyphens, 64 at most', () => {
  for (const name of ['cuisine', 'langue-index', 'a1-b2']) assert.ok(validSkillName(name), name);
  for (const name of ['', 'Cuisine', 'a--b', '-a', 'a-', 'a b', 'café', 'a'.repeat(65)])
    assert.ok(!validSkillName(name), name);
  assert.ok(validSkillName('a'.repeat(64)));
});

test('a skill description is 1 to 1024 characters and not a pasted frontmatter', () => {
  for (const d of ['Index cooking notes by region.', 'A name: then a colon']) assert.ok(validSkillDescription(d), d);
  for (const d of ['', ' ', 'name: cuisine\ndescription: x', '  description: x', '---\nname: x', 'a'.repeat(1025)])
    assert.ok(!validSkillDescription(d), d);
});
