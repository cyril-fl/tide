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
