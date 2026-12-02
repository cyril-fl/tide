/** The Agent Skills limits of a skill's name and description, as the server checks them (cli/cmd-mcp/skills). */
export const maxSkillName = 64;
export const maxSkillDescription = 1024;

/** Whether name is an Agent Skills name: lowercase letters, digits and single hyphens. */
export const validSkillName = (name: string) => name.length <= maxSkillName && /^[a-z0-9]+(-[a-z0-9]+)*$/.test(name);
