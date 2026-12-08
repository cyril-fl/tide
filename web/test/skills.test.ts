import assert from 'node:assert/strict';
import { test } from 'node:test';
import { parseSkillFile, skillFile, validSkillName } from '../app/utils/skills.ts';

test('a skill name is lowercase letters, digits and single hyphens, 64 at most', () => {
  for (const name of ['cuisine', 'langue-index', 'a1-b2']) assert.ok(validSkillName(name), name);
  for (const name of ['', 'Cuisine', 'a--b', '-a', 'a-', 'a b', 'café', 'a'.repeat(65)])
    assert.ok(!validSkillName(name), name);
  assert.ok(validSkillName('a'.repeat(64)));
});

test('the source mode shows a skill as its SKILL.md and reads its fields back', () => {
  const file = skillFile('cuisine', '## Steps\n', 'Index cooking notes: by region');
  assert.equal(file, '---\nname: cuisine\ndescription: Index cooking notes: by region\n---\n\n## Steps\n');
  assert.deepEqual(parseSkillFile(file), {
    name: 'cuisine',
    description: 'Index cooking notes: by region',
    content: '## Steps\n',
  });
  assert.deepEqual(parseSkillFile(skillFile('jour', 'x')), { name: 'jour', description: undefined, content: 'x' });
  assert.deepEqual(parseSkillFile('no header'), { content: 'no header' });
  // A description of several paragraphs comes back whole.
  assert.equal(
    parseSkillFile(skillFile('cuisine', 'x', 'Index cooking.\n\nBy region.')).description,
    'Index cooking.\n\nBy region.',
  );
});
