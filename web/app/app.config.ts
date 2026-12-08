export default defineAppConfig({
  // The name of the app, in the tab title and on the login page.
  appName: 'Tide',
  ui: {
    // The theme: each key takes a Tailwind palette or one declared in main.css.
    colors: { primary: 'notes', secondary: 'slate', neutral: 'notes-gray' },
    // Empty states sit in the page, not in a bordered box, in the middle of the space left under the page's bar.
    empty: { slots: { root: 'flex-1' }, defaultVariants: { variant: 'naked' } },
    // Every split (list and preview, notes): side by side, a narrow band between two lines; stacked, no line, a gap that
    // shows only under the pointer or while dragged.
    splitter: {
      variants: {
        orientation: {
          horizontal: { handle: 'border-x border-default' },
          vertical: { handle: 'transition-colors hover:bg-accented/50 data-[resize-handle-state=drag]:bg-accented/50' },
        },
      },
    },
    // A touch screen highlights no item under the finger (Reka does on a mouse's move only): the item pressed lights up.
    contextMenu: { slots: { item: 'active:not-data-disabled:before:bg-elevated/50' } },
    dropdownMenu: { slots: { item: 'active:not-data-disabled:before:bg-elevated/50' } },
    // Modals: one block without dividers, the page dimmed and blurred behind.
    modal: {
      slots: {
        overlay: 'backdrop-blur-[2px]',
        content: 'divide-y-0 dark:bg-elevated',
        // On the 8 px grid: one margin all around (16, 24 from sm), 8 under the title, 24 before the actions (the body's 8,
        // room for a field's focus ring, and the footer's 16). Set for sm too: Nuxt UI's sm:p-6 on the body wins over plain ones from sm up.
        header: 'min-h-0 px-4 pt-4 pb-0 sm:px-6 sm:pt-6',
        body: 'px-4 pt-2 pb-2 sm:px-6 sm:pt-2 sm:pb-2',
        footer: 'px-4 pt-4 pb-4 sm:px-6 sm:pb-6',
        title: 'text-base',
      },
      variants: {
        overlay: { true: { overlay: 'bg-black/30 dark:bg-black/50' } },
        // The dialogs' two widths: sm for a question or a field (the default), max-w-2xl for rich content. The palettes:
        // paletteSize.
        fullscreen: { false: { content: 'max-w-sm rounded-xl shadow-2xl' } },
      },
    },
  },
});
