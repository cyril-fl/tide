import type { User } from '~/types/items';

// What both forms of the sidebar (SidebarRail, SidebarPanel) show: the account's menu, the settings' nav, the links
// and the light/dark toggle.
export function useSidebarNav() {
  const { icons } = useIcons();
  const { t } = useI18n();
  const route = useRoute();
  const colorMode = useColorMode();
  const { has } = usePlan();
  const { logout } = useSession();
  // The account, loaded by the layout: its avatar opens the account menu, and an admin gets the accounts section.
  const { data: me } = useNuxtData<User>('me');
  const searchOpen = useState('search-open', () => false);

  // Pro: on the settings, the sidebar becomes their nav, like Kaneo's.
  // The account page is reached from the settings: it counts as one of their pages.
  const inSettings = computed(() => route.path.startsWith('/settings') || route.path === '/account');
  const settingsNav = computed(() => has('settingsNav') && inSettings.value);
  const settingsLinks = computed(() => [
    { label: t('sidebar.account'), icon: icons.account, to: '/account' },
    ...settingsSections
      .filter((section) => !('admin' in section) || me.value?.admin)
      .map((section) => ({
        label: t(`settings.sections.${section.id}`),
        icon: icons[section.icon],
        to: `/settings/${section.id}`,
      })),
  ]);

  // In system mode the OS decides: the sidebar shows no toggle that would override it.
  const dark = computed(() => colorMode.value === 'dark');
  const themeToggle = computed(() =>
    colorMode.preference === 'system'
      ? undefined
      : {
          icon: dark.value ? icons.lightMode : icons.darkMode,
          label: dark.value ? t('sidebar.lightTheme') : t('sidebar.darkTheme'),
          toggle: () => (colorMode.preference = dark.value ? 'light' : 'dark'),
        },
  );

  const notesPages = computed(() => [
    { label: t('common.notes'), icon: icons.notes, to: '/' },
    ...(has('graph') ? [{ label: t('common.graph'), icon: icons.graph, to: '/graph' }] : []),
  ]);
  // In the folder shown, like the shortcut.
  const newNote = computed(() => newNotePath(currentFolder(route)));
  const railLinks = computed(() => {
    if (settingsNav.value) return settingsLinks.value;
    return [
      // Notes is lit on the root only, not on every page under it.
      ...notesPages.value.map((link) => ({ ...link, active: link.to === '/' ? route.path === '/' : undefined })),
      ...(has('newNoteButton')
        ? [{ label: t('common.newNote'), icon: icons.noteAdd, to: newNote.value, active: false }]
        : []),
    ];
  });

  const accountMenu = computed(() => [
    [{ label: me.value?.name, type: 'label' as const }],
    // The settings' nav lists the notes' few pages flat, as it hides them; the notes' sidebar shows them already and
    // opens the settings' sections in a submenu. The trash is in both sidebars, not here.
    [
      ...(settingsNav.value ? notesPages.value : []),
      ...(settingsNav.value
        ? []
        : has('settingsNav')
          ? [{ label: t('common.settings'), icon: icons.settings, children: settingsLinks.value }]
          : [{ label: t('common.settings'), icon: icons.settings, to: '/settings' }]),
      { label: t('settings.logout'), icon: icons.logout, onSelect: logout },
    ],
  ]);

  return { has, searchOpen, settingsNav, settingsLinks, railLinks, newNote, themeToggle, accountMenu };
}
