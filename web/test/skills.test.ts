import assert from 'node:assert/strict';
import { test } from 'node:test';
import {
  parseSkillFile,
  readSkillFile,
  readSnippetFile,
  skillFile,
  validSkillName,
} from '../layers/settings/app/utils/skills.ts';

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

test('an imported SKILL.md gives its name and description, else its folder or file names it', () => {
  const file = skillFile('cuisine', '## Steps\n', 'Index cooking notes');
  const skill = { name: 'cuisine', description: 'Index cooking notes', content: '## Steps\n' };
  assert.deepEqual(readSkillFile('other.md', file), skill);
  assert.deepEqual(
    readSkillFile('cuisine/SKILL.md', '---\ndescription: Index cooking notes\n---\n\n## Steps\n'),
    skill,
  );
  assert.deepEqual(readSkillFile('cuisine.md', '---\ndescription: Index cooking notes\n---\n\n## Steps\n'), skill);
  // Made elsewhere: CRLF, quoted, a folded block, more keys after the description.
  assert.deepEqual(
    readSkillFile(
      'SKILL.md',
      '---\r\nname: "cuisine"\r\ndescription: >-\r\n  Index cooking\r\n  notes\r\nlicense: MIT\r\n---\r\n\r\nx',
    ),
    { name: 'cuisine', description: 'Index cooking notes', content: 'x' },
  );
  // Not a skill the server takes: no description, a name out of the format, a lone SKILL.md without a name.
  assert.equal(readSkillFile('cuisine.md', '## Steps'), undefined);
  assert.equal(readSkillFile('Cuisine.md', '---\ndescription: d\n---\n'), undefined);
  assert.equal(readSkillFile('SKILL.md', '---\ndescription: d\n---\n'), undefined);
});

test('an imported snippet takes the name of its frontmatter, the rest of the frontmatter stays in its text', () => {
  assert.deepEqual(readSnippetFile('a/x.md', '# Jour'), { name: 'x', content: '# Jour' });
  assert.deepEqual(readSnippetFile('x.md', '---\nname: Jour\n---\n\n# Jour'), { name: 'Jour', content: '# Jour' });
  assert.deepEqual(readSnippetFile('x.md', '---\ntags: [a]\nname: "Jour"\nstatus: draft\n---\n# Jour'), {
    name: 'Jour',
    content: '---\ntags: [a]\nstatus: draft\n---\n# Jour',
  });
  // A frontmatter without a name is the template's, whole.
  assert.deepEqual(readSnippetFile('x.md', '---\ntags: [a]\n---\n# Jour'), {
    name: 'x',
    content: '---\ntags: [a]\n---\n# Jour',
  });
});
