import type { Editor } from '@tiptap/vue-3';

/** The headings of a note, for the context panel: a click scrolls the text to one, without moving the cursor. And its word count. */
export function useNoteOutline(
  editorRef: Readonly<ShallowRef<{ editor?: Editor } | null>>,
  id: Ref<string | undefined>,
) {
  const { has } = usePlan();

  const outline = ref<{ level: number; text: string; pos: number }[]>([]);
  function readOutline(editor: Editor) {
    const headings: typeof outline.value = [];
    editor.state.doc.forEach((node, pos) => {
      if (node.type.name === 'heading' && node.textContent)
        headings.push({ level: node.attrs.level, text: node.textContent, pos });
    });
    outline.value = headings;
  }
  const words = ref(0);
  function readText(editor: Editor) {
    readOutline(editor);
    if (has('wordCount')) words.value = countWords(editor.getText());
  }
  watch(
    () => editorRef.value?.editor,
    (editor) => {
      if (!editor) return;
      readText(editor);
      editor.on('update', () => readText(editor));
    },
  );
  function scrollTo(pos: number, behavior: ScrollBehavior = 'smooth') {
    (editorRef.value?.editor?.view.nodeDOM(pos) as HTMLElement | null)?.scrollIntoView({ behavior, block: 'start' });
  }
  // A [[Note#Heading]] link opens /notes/<id>#<heading>: the text scrolls to it once read, a frame later, once in the page.
  // One opened beside reads it from useSplit's headingBeside.
  const route = useRoute();
  const { headingBeside } = useSplit();
  const beside = headingBeside.value?.id === id.value ? headingBeside.value?.heading : '';
  if (beside) headingBeside.value = null;
  const stopHeading = watch(outline, (headings) => {
    // Only the note of the address or the one just opened beside: another panel's note has no heading asked for.
    const target = beside || (route.params.id === id.value ? decodeURIComponent(route.hash.slice(1)) : '');
    const heading = headings.find((other) => sameHeading(other.text, target));
    if (!target || heading) stopHeading();
    if (heading) requestAnimationFrame(() => scrollTo(heading.pos, 'instant'));
  });

  return { outline, words, scrollTo };
}
