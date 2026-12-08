<script setup lang="ts">
import type { DropdownMenuItem, EditorToolbarItem } from '@nuxt/ui';
import type { Editor } from '@tiptap/vue-3';
import type { EditorBubble } from '~/utils/editorModule';

// The editor itself, its modules, toolbar and menus: the note page and the snippet dialog write in the same one.
// modelValue: the markdown it starts from, read again only when it changes. noteId: the note written, left out of the [[ menu.
// compact: without the margins of a full page. label: names the text for a screen reader, the note page has its title.
// toolbarTo: where the toolbar goes, a bar shared by several writers (the snippet dialog's), shown by the active one only.
const props = defineProps<{
  modelValue: string;
  noteId?: string;
  readonly?: boolean;
  placeholder?: string;
  autofocus?: boolean;
  compact?: boolean;
  label?: string;
  toolbarTo?: string;
  hideToolbar?: boolean;
}>();
// touch: a change no focus announced, the note page counts it as typing.
const emit = defineEmits<{ 'update:modelValue': [markdown: string]; touch: [] }>();

const { icons } = useIcons();
const { has, ready } = usePlan();
const { t } = useI18n();
const { confirm } = useDialogs();
const baseURL = useRuntimeConfig().public.apiBase;

const editorRef = useTemplateRef<{ editor?: Editor }>('editor');
defineExpose({ editor: computed(() => editorRef.value?.editor) });

// The note scrolls in its own box, which the menus over the text do not watch (only the window): they follow it here.
function placeBubbles() {
  const editor = editorRef.value?.editor;
  const shown = editor ? bubbles.value.filter((bubble) => bubble.shouldShow({ editor })) : [];
  if (!editor || !shown.length) return;
  const { tr } = editor.state;
  for (const bubble of shown) tr.setMeta(bubble.pluginKey, 'updatePosition');
  editor.view.dispatch(tr);
}

// false: no update event, unlocking must not save the note again.
watch([() => editorRef.value?.editor, () => props.readonly], ([editor, locked]) => editor?.setEditable(!locked, false));

const upload = useNoteUpload();
// A dropped image takes no focus: the upload is an interaction, its image an edit.
function touchAndUpload(file: File) {
  emit('touch');
  return upload(file);
}

const { open: searchOpen, module: searchModule } = useNoteSearch();
const { slashAt, slashMenu, openSlash, slashOpen } = useSlashMenu(
  () => editorRef.value?.editor,
  () => parts.value,
);
// Merged once the account is known: UEditor reads its extensions when created, so it waits for ready.
const modules = [
  useNoteFormatting(),
  useNoteLinks(toRef(() => props.noteId)),
  useNoteSuggestions(),
  useNoteSlash(),
  ...useNoteTables(),
  useNoteCode(),
  useNoteMath(),
  // For everyone, or editing a note without them would drop the comments written in the source.
  { extensions: [InlineComment, BlockComment] },
  { extensions: [Hashtag] },
  ...useNoteCallouts(),
  useNoteImages(baseURL, touchAndUpload),
  searchModule,
  { extensions: [slashTrigger(openSlash)] },
];
const parts = computed(() => mergeModules(modules, has));

// The same menu on a right click or a long press.
// Not on a touch screen: a long press sends contextmenu, the menu would take the place of the native copy and paste one.
const touch = useMediaQuery('(pointer: coarse)');
const contextMenu = computed(() => (has('contextMenu') && !props.readonly && !touch.value ? slashMenu.value : []));
// A right click or a long press on a link to a note opens a menu of its own, before the editor's: open it beside.
const { openMenu } = useSplit();
const linkAt = shallowRef<{ items: DropdownMenuItem[][]; left: number; top: number } | null>(null);
// The size menus of images, cards and web links open on a right click or a long press, where it was: a click opens them.
const sizedAt = shallowRef<number | null>(null);
const bubbles = computed(() =>
  parts.value.bubbles.map((bubble) =>
    bubble.contextMenu
      ? {
          ...bubble,
          shouldShow: (shown: Parameters<EditorBubble['shouldShow']>[0]) =>
            editorRef.value?.editor?.state.selection.from === sizedAt.value && bubble.shouldShow(shown),
        }
      : bubble,
  ),
);
function sizeMenu(event: MouseEvent) {
  const editor = editorRef.value?.editor;
  const target = event.target as HTMLElement;
  const at = editor?.view.posAtCoords({ left: event.clientX, top: event.clientY });
  if (!editor || !at || props.readonly || !editor.view.dom.contains(target)) return false;
  const web = target.closest('a[href]:not([data-wikilink])');
  const atom = target.closest('img:not(.link-card-icon), [data-link-card]');
  if (!atom && !(web && isCardLink(web.getAttribute('href')))) return false;
  // An image or a card is selected whole, a web link at the cursor.
  sizedAt.value = atom ? at.inside : at.pos;
  // The menu looks again only when the selection moves: one already there (a card a click selected) moves off first.
  if (editor.state.selection.from === sizedAt.value) editor.commands.setTextSelection(0);
  if (atom) editor.chain().focus().setNodeSelection(at.inside).run();
  else editor.chain().focus().setTextSelection(at.pos).run();
  return true;
}
// A left click in the text closes it, not one on its buttons: they keep it open for another size.
function closeSizeMenu(event: PointerEvent) {
  const editor = editorRef.value?.editor;
  if (event.button !== 0 || sizedAt.value === null || !editor?.view.dom.contains(event.target as Node)) return;
  sizedAt.value = null;
  // The menu looks again only when the selection moves, which Ctrl+click on the image does not outside a Mac.
  const { tr } = editor.state;
  for (const bubble of bubbles.value) if (bubble.contextMenu) tr.setMeta(bubble.pluginKey, 'hide');
  editor.view.dispatch(tr);
}
function linkMenu(event: MouseEvent) {
  if (sizeMenu(event)) {
    event.preventDefault();
    event.stopImmediatePropagation();
    return;
  }
  const link = (event.target as HTMLElement).closest<HTMLElement>('[data-note]');
  const items = link?.dataset.note
    ? openMenu(link.dataset.note, link.closest<HTMLElement>('[data-panel]')?.dataset.panel)
    : [];
  if (!items.length) return;
  event.preventDefault();
  event.stopImmediatePropagation();
  linkAt.value = { items, left: event.clientX, top: event.clientY };
}
// Safari on iOS sends no contextmenu on a long press.
onLongPress(useTemplateRef('writer'), (event) => event.pointerType !== 'mouse' && linkMenu(event));
const linkOpen = computed({ get: () => !!linkAt.value, set: (open) => !open && (linkAt.value = null) });
useMenuDismiss(linkAt);
// The menu keeps the browser from moving the cursor on a right click: it goes where the click was, unless inside the selected text.
function placeCursor(event: MouseEvent) {
  const editor = editorRef.value?.editor;
  const pos = editor?.view.posAtCoords({ left: event.clientX, top: event.clientY })?.pos;
  if (!editor || pos === undefined || !contextMenu.value.length) return;
  const { from, to } = editor.state.selection;
  if (pos < from || pos > to) editor.commands.setTextSelection(pos);
}
// No Ctrl+A nor Ctrl+Z on a touch screen: buttons undo and redo, select the whole note, or empty it like the AC of a calculator.
async function clearNote() {
  if (await confirm({ title: t('note.clear'), description: t('note.clearDescription'), action: t('note.clear') }))
    editorRef.value?.editor?.chain().focus().clearContent(true).run();
}
// On a phone each group of formatting buttons (headings, marks, blocks) folds into one menu, showing the active one's icon.
const phone = usePhone();
const formatting = computed((): EditorToolbarItem[][] =>
  phone.value
    ? parts.value.toolbar.map((group) => {
        // A group of one (the import button) is already a button: a menu holding it alone would need two taps.
        if (group.length < 2) return group;
        const label = group.map((item) => item.tooltip?.text).join(', ');
        return [
          {
            icon: group[0]?.icon,
            tooltip: { text: label },
            items: group.map((item) => ({ ...item, label: item.tooltip?.text })),
          },
        ];
      })
    : parts.value.toolbar,
);
const toolbar = computed(() =>
  touch.value
    ? [
        [
          { kind: 'undo', icon: icons.undo, tooltip: { text: t('note.undo') }, 'aria-label': t('note.undo') },
          { kind: 'redo', icon: icons.redo, tooltip: { text: t('note.redo') }, 'aria-label': t('note.redo') },
        ],
        ...formatting.value,
        [
          {
            icon: icons.selectAll,
            tooltip: { text: t('note.selectAll') },
            'aria-label': t('note.selectAll'),
            onClick: () => editorRef.value?.editor?.chain().focus().selectAll().run(),
          },
          { icon: icons.clear, tooltip: { text: t('note.clear') }, 'aria-label': t('note.clear'), onClick: clearNote },
        ],
      ]
    : formatting.value,
);

// The groups the toolbar's width holds, the others in a ⋯ menu; the table grid opens from it under the toolbar.
const { shownToolbar, fit, tableOpen } = useToolbarOverflow(
  toolbar,
  useTemplateRef('toolbarBox'),
  useTemplateRef('measure'),
);
</script>

<template>
  <!-- UEditor hands its listeners to TipTap, not to the page: clicks on links are caught here. -->
  <div
    v-if="ready"
    ref="writer"
    class="flex min-h-0 flex-1 flex-col"
    @pointerdown.capture="closeSizeMenu"
    @click="parts.onClick"
    @contextmenu.capture="linkMenu"
  >
    <!-- A div takes the menu's listeners: UEditor hands its own to TipTap. -->
    <UContextMenu :items="contextMenu" :disabled="!contextMenu.length">
      <div class="flex min-h-0 flex-1 flex-col" @contextmenu.capture="placeCursor" @scroll.capture="placeBubbles">
        <UEditor
          ref="editor"
          v-slot="{ editor }"
          v-bind="label ? { 'aria-label': label } : {}"
          :model-value="modelValue"
          content-type="markdown"
          :placeholder="placeholder"
          :autofocus="autofocus"
          :image="false"
          :mention="false"
          :starter-kit="parts.starterKit"
          :extensions="parts.extensions"
          :handlers="parts.handlers"
          class="flex min-h-0 w-full flex-1 flex-col"
          :ui="{
            content: compact ? 'min-h-0 overflow-y-auto' : 'min-h-0 overflow-y-auto px-8 pt-1 pb-8',
            // Compact: the text fills the box, so a click anywhere in it writes.
            base: compact ? 'min-h-full px-2 py-2' : 'sm:px-0 px-0',
          }"
          @update:model-value="emit('update:modelValue', cleanMarkdown($event))"
        >
          <!-- Its commands write even in a read-only editor: hidden while locked. The leading slot (the sidebar's toggle on
               a small screen) stays, in the same row. -->
          <Teleport :to="toolbarTo" :disabled="!toolbarTo" defer>
            <!-- off-grid: mx-7, the buttons' icons line up with the text at px-8. -->
            <div
              v-if="(!readonly || $slots.leading) && !hideToolbar"
              class="flex shrink-0 items-center gap-1 py-1"
              :class="[compact ? '' : 'mx-7', readonly && 'lg:hidden', !toolbarTo && 'border-b border-muted']"
            >
              <slot name="leading" />
              <div v-if="!readonly" ref="toolbarBox" class="relative min-w-0 flex-1 overflow-hidden">
                <UEditorToolbar :editor="editor" :items="shownToolbar">
                  <template #table><NoteTablePicker :editor="editor" /></template>
                </UEditorToolbar>
                <div
                  ref="measure"
                  class="pointer-events-none invisible absolute top-0 left-0 w-max"
                  inert
                  aria-hidden="true"
                >
                  <UEditorToolbar :editor="editor" :items="toolbar">
                    <template #table
                      ><UButton :icon="icons.table" color="neutral" variant="ghost" size="sm"
                    /></template>
                  </UEditorToolbar>
                </div>
                <NoteTablePicker
                  v-if="$refs.toolbarBox && fit < toolbar.length"
                  v-model:open="tableOpen"
                  :editor="editor"
                  :reference="$refs.toolbarBox as HTMLElement"
                />
              </div>
            </div>
          </Teleport>
          <NoteSearch v-model:open="searchOpen" :editor="editor" :readonly="readonly" />
          <NoteTableHandles v-if="!readonly && has('tables')" :editor="editor" />
          <UEditorToolbar
            v-for="bubble in readonly ? [] : bubbles"
            :key="bubble.pluginKey"
            :editor="editor"
            :items="bubble.items"
            layout="bubble"
            :plugin-key="bubble.pluginKey"
            :options="{
              placement: 'top-start',
              // Above, or below when it fits only there; along a tall image, at the top of what shows of it, gone with it.
              flip: { fallbackStrategy: 'initialPlacement' },
              // 16: tiptap moves it by its offset (8) after the shift, which would leave it against the edge.
              shift: { crossAxis: true, padding: 16 },
              // Stuck over the image (pushed down by the shift), it also moves off its left edge.
              offset: ({ y, placement, rects }) => ({
                mainAxis: 8,
                crossAxis: placement.startsWith('top') && y > rects.reference.y - rects.floating.height ? 8 : 0,
              }),
              hide: true,
            }"
            :should-show="bubble.shouldShow"
            class="rounded-md border border-default bg-default p-1 shadow-sm"
          />
          <UEditorSuggestionMenu
            v-for="{ items, ...menu } in parts.menus.filter((menu) => menu.pluginKey !== 'slashMenu')"
            :key="menu.pluginKey"
            :editor="editor"
            v-bind="menu"
            :items="toValue(items)"
          />
        </UEditor>
      </div>
    </UContextMenu>
    <UDropdownMenu
      v-model:open="slashOpen"
      :items="slashMenu"
      :content="{ align: 'start', onCloseAutoFocus: (event: Event) => event.preventDefault() }"
    >
      <span class="fixed size-0" :style="{ left: `${slashAt?.left}px`, top: `${slashAt?.top}px` }" />
    </UDropdownMenu>
    <!-- Not modal, as ItemsMenu's: modal would hide the next right click from the writer behind pointer-events none. -->
    <!-- A menu asked elsewhere closes this one and opens there: moved, it stayed where it was on a touch screen. -->
    <UDropdownMenu
      :key="`${linkAt?.left},${linkAt?.top}`"
      v-model:open="linkOpen"
      :items="linkAt?.items"
      :modal="false"
      :content="{ align: 'start', onFocusOutside: (event: Event) => event.preventDefault() }"
    >
      <span class="fixed size-0" :style="{ left: `${linkAt?.left}px`, top: `${linkAt?.top}px` }" />
    </UDropdownMenu>
  </div>
</template>
