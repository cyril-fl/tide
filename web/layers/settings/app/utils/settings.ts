/** The sections of the settings, in order: one page, or one page each with the Pro mode's settings nav. An admin section shows for an admin account only. */
export const settingsSections = [
  { id: 'general', icon: 'settings' },
  { id: 'appearance', icon: 'appearance' },
  { id: 'content', icon: 'snippet' },
  { id: 'applications', icon: 'apiToken' },
  { id: 'data', icon: 'data' },
  { id: 'accounts', icon: 'accounts', admin: true },
] as const;

export type SettingsSection = (typeof settingsSections)[number]['id'];
