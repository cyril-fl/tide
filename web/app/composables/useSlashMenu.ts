import type { DropdownMenuItem, EditorSuggestionMenuItem } from '@nuxt/ui';
import { createHandlers } from '@nuxt/ui/runtime/utils/editor.js';
import type { Range } from '@tiptap/core';
import type { Editor } from '@tiptap/vue-3';

type SlashParts = Pick<ReturnType<typeof mergeModules>, 'menus' | 'handlers'>;

/**
 * The / menu, its items of a same group (headings, lists, callouts) in a submenu; opened where the / was typed, the / goes
 * away with the pick. editor and parts are read when the menu is, so the modules can take openSlash before they are merged.
 */
export function useSlashMenu(editor: () => Editor | undefined, parts: () => SlashParts) {
  const slashAt = ref<{ range: Range; left: number; top: number } | null>(null);
  const slashMenu = computed(() => {
    const current = editor();
    const slash = parts().menus.find((menu) => menu.pluginKey === 'slashMenu');
    if (!current || !slash) return [];
    const handlers = { ...createHandlers(), ...parts().handlers };
    const items: DropdownMenuItem[] = [];
    for (const item of toValue(slash.items) as (EditorSuggestionMenuItem & { kind: string; group?: string })[]) {
      const entry = {
        label: item.label,
        icon: item.icon,
        onSelect: () => {
          if (slashAt.value) current.chain().focus().deleteRange(slashAt.value.range).run();
          handlers[item.kind]?.execute(current, item).run();
        },
      };
      if (!item.group) items.push(entry);
      else {
        const group = items.find((other) => other.label === item.group && other.children);
        if (group) (group.children as DropdownMenuItem[]).push(entry);
        else items.push({ label: item.group, icon: item.icon, children: [entry] });
      }
    }
    return items;
  });
  function openSlash(range: Range, rect: DOMRect | null) {
    if (rect && slashMenu.value.length) slashAt.value = { range, left: rect.left, top: rect.bottom };
  }
  const slashOpen = computed({
    get: () => !!slashAt.value,
    set: (open) => {
      if (open) return;
      slashAt.value = null;
      editor()?.commands.focus();
    },
  });
  // The menu has the focus: a backspace there takes back the / and closes it, a second / is written (//), as in the text.
  function slashKey(event: KeyboardEvent) {
    const current = editor();
    if (!current || !slashAt.value || (event.key !== 'Backspace' && event.key !== '/')) return;
    // chain().focus() focuses the editor as soon as it is built, run or not: only for these two keys.
    const chain = current.chain().focus();
    if (event.key === 'Backspace') chain.deleteRange(slashAt.value.range).run();
    else chain.insertContent('/').run();
    event.preventDefault();
    slashAt.value = null;
  }
  useEventListener(window, 'keydown', slashKey);

  return { slashAt, slashMenu, openSlash, slashOpen };
}
