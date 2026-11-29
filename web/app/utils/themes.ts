// The themes an account picks from: the Nuxt UI colors they set, palettes of Tailwind or of main.css.
// Their ids are repeated in domain.Themes (checked by its users_test.go), the API refuses the others.
const own = (id: string) => ({
  id,
  primary: id,
  neutral: `${id}-gray`,
  success: `${id}-success`,
  info: `${id}-info`,
  warning: `${id}-warning`,
  error: `${id}-error`,
});

export const themes = [
  own('notes'),
  own('dracula'),
  own('catppuccin'),
  own('nord'),
  own('gruvbox'),
  own('everforest'),
  own('tokyo'),
  own('vue'),
];

export type Theme = (typeof themes)[number];

// The Nuxt UI colors of a theme, the first one for an unknown id.
export function themeColors(id?: string) {
  const { id: _, ...colors } = themes.find((theme) => theme.id === id) ?? themes[0]!;
  return colors;
}
