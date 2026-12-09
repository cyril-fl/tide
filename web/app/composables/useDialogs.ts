import {
  ConfirmDialog,
  ConflictDialog,
  ImportDialog,
  MergeDialog,
  MoveDialog,
  PromptDialog,
  ReplaceDialog,
  SavedSearchDialog,
  SnippetDialog,
  TagsDialog,
} from '#components';
import type { LineChange, SavedSearch, Skill, Snippet } from '~/types/items';
import type { MergePart } from '~/utils/merge';

// Made once for the app (client only): overlay.create adds to a global list never emptied, and every row
// of a folder calls useItems, so a folder of 1,000 notes made 12,000 modals on each visit.
let dialogs: ReturnType<typeof createDialogs> | undefined;

/** Modals that are awaited: a text, a yes, a snippet, a saved search, the import done, the replace panel closed, the text chosen after a conflict, or a merge confirmed, a folder to move to. */
export function useDialogs() {
  return (dialogs ??= createDialogs());
}

function createDialogs() {
  const overlay = useOverlay();
  const promptDialog = overlay.create(PromptDialog);
  const confirmDialog = overlay.create(ConfirmDialog);
  const snippetDialog = overlay.create(SnippetDialog);
  const savedSearchDialog = overlay.create(SavedSearchDialog);
  const importDialog = overlay.create(ImportDialog);
  const conflictDialog = overlay.create(ConflictDialog);
  const mergeDialog = overlay.create(MergeDialog);
  const replaceDialog = overlay.create(ReplaceDialog);
  const moveDialog = overlay.create(MoveDialog);
  const tagsDialog = overlay.create(TagsDialog);

  return {
    prompt: (props: {
      title: string;
      value?: string;
      placeholder?: string;
      action?: string;
      multiline?: boolean;
      raw?: boolean;
    }) => promptDialog.open(props).result as Promise<string | undefined>,
    confirm: (props: {
      title: string;
      description?: string;
      action: string;
      expected?: string;
      alternative?: string;
    }) => confirmDialog.open(props).result as Promise<boolean | 'alternative' | undefined>,
    // The password typed, undefined when cancelled.
    confirmPassword: (props: { title: string; description?: string; action: string }) =>
      confirmDialog.open({ ...props, password: true }).result as Promise<string | undefined>,
    snippet: (props: { title: string; value?: Snippet }) =>
      snippetDialog.open(props).result as Promise<Snippet | undefined>,
    skill: (props: { title: string; value?: Skill }) =>
      snippetDialog.open({ ...props, skill: true }).result as Promise<Skill | undefined>,
    savedSearch: (props: { title: string; value?: SavedSearch }) =>
      savedSearchDialog.open(props).result as Promise<SavedSearch | undefined>,
    importNotes: () => importDialog.open().result as Promise<void>,
    replaceNotes: (find?: string) => replaceDialog.open({ find }).result as Promise<void>,
    // The folder picked (ROOT for the root), undefined when cancelled.
    pickFolder: (exclude: string[] = []) => moveDialog.open({ exclude }).result as Promise<string | undefined>,
    // The common tags of these notes, added to or removed from all of them.
    editTags: (notes: string[]) => tagsDialog.open({ notes }).result as Promise<void>,
    // undefined: the merge of a fork cancelled (the 409 dialog has no cancel).
    resolveConflict: (parts: MergePart[], fork?: boolean) =>
      conflictDialog.open({ parts, fork }).result as Promise<string | undefined>,
    // undefined: the merge cancelled.
    confirmMerge: (props: { fork: string; changes: LineChange[]; trash: boolean }) =>
      mergeDialog.open(props).result as Promise<{ trash: boolean; remember: boolean } | undefined>,
  };
}
