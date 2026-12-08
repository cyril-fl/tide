/** The Agent Skills limits of a skill's name and description, as the server checks them (cli/cmd-mcp/skills). */
export const maxSkillName = 64;
export const maxSkillDescription = 1024;

/** Whether name is an Agent Skills name: lowercase letters, digits and single hyphens. */
export const validSkillName = (name: string) => name.length <= maxSkillName && /^[a-z0-9]+(-[a-z0-9]+)*$/.test(name);

/** The SKILL.md the source mode shows whole: the frontmatter of the fields, then the content. A snippet has no description. */
export function skillFile(name: string, content: string, description?: string) {
  const head = description === undefined ? `name: ${name}` : `name: ${name}\ndescription: ${description}`;
  return `---\n${head}\n---\n\n${content}`;
}

/** Reads skillFile back: without a frontmatter the whole text is the content, the fields stay as they were. */
export function parseSkillFile(text: string): { name?: string; description?: string; content: string } {
  const match = /^---\n([\s\S]*?)\n---\n*/.exec(text);
  if (!match) return { content: text };
  const head = match[1] ?? '';
  // skillFile writes the description last: it takes the rest of the frontmatter, its paragraphs with it.
  return {
    name: /^name:[ \t]*(.*)$/m.exec(head)?.[1]?.trim(),
    description: /^description:[ \t]*([\s\S]*)/m.exec(head)?.[1]?.trim(),
    content: text.slice(match[0].length),
  };
}

// The other keys of the Agent Skills frontmatter: a SKILL.md made elsewhere may put them after the description.
const otherKeys = /\n(?:license|compatibility|metadata|allowed-tools|version|model):[\s\S]*$/;

/** A YAML scalar as a SKILL.md made elsewhere writes it: quoted, or a block (> or |) indented under its key. */
function yamlText(value: string) {
  const block = /^([>|])[-+]?\n([\s\S]*)$/.exec(value);
  if (block) {
    const text = (block[2] ?? '').replace(/^[ \t]+/gm, '').trim();
    // A folded block (>) joins its lines, a blank line still parts paragraphs.
    return block[1] === '>' ? text.replace(/([^\n])\n(?!\n)/g, '$1 ') : text;
  }
  const quoted = /^(["'])([\s\S]*)\1$/.exec(value);
  return (quoted ? quoted[2]! : value).trim();
}

/**
 * A skill from a file of an import, at path in its zip or alone: the fields of its frontmatter, else the name of the
 * folder of a SKILL.md or of the file. Undefined when it is not a skill the server takes.
 */
export function readSkillFile(path: string, text: string) {
  const read = parseSkillFile(text.replace(/\r\n/g, '\n'));
  const parts = path.split('/');
  const file = parts.at(-1) ?? '';
  const fallback = /^skill\.md$/i.test(file) ? parts.at(-2) : file.replace(/\.(md|markdown|txt)$/i, '');
  const name = yamlText(read.name ?? fallback ?? '');
  const description = yamlText((read.description ?? '').replace(otherKeys, ''));
  if (!validSkillName(name) || !description || description.length > maxSkillDescription) return undefined;
  return { name, description, content: read.content };
}

/**
 * A snippet from a file of an import: the name of its frontmatter, else of the file. Only the name line leaves the
 * text: the rest of the frontmatter (tags, properties) is the template's, kept; a frontmatter of the name alone goes.
 */
export function readSnippetFile(path: string, text: string) {
  const fallback = (path.split('/').at(-1) ?? '').replace(/\.(md|markdown|txt)$/i, '').trim();
  const match = /^---\r?\n([\s\S]*?)\r?\n---(?:\r?\n|$)/.exec(text);
  const line = match && /^name:[ \t]*(.*)\r?(?:\n|$)/m.exec(match[1] ?? '');
  const name = line ? yamlText(line[1] ?? '') : '';
  if (!match || !line || !name) return { name: fallback, content: text };
  const head = (match[1] ?? '').replace(line[0], '').replace(/\n$/, '');
  const rest = text.slice(match[0].length);
  return { name, content: head.trim() ? `---\n${head}\n---\n${rest}` : rest.replace(/^(\r?\n)+/, '') };
}
