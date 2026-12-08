<script setup lang="ts">
import type { ContextMenuItem, TreeItem } from '@nuxt/ui';
import type { Branch } from '~/types/items';

// The family of a note as a tree: its root original, the forks under the note each was made from, by number, the
// note open selected. A row: its icon, its name, its state's dot (BranchDot), its date.
// The row's context menu: a fork of it, the rebase of the note open, its merge into its parent, the undo of the last merge into the note open.
// merged: the fork whose last merge into the note open can be undone.
const props = defineProps<{ noteId: string; family: Branch[]; merged?: string }>();

const { icons } = useIcons();
const { locale, t } = useI18n();
const actions = inject(branchActions, undefined);
const fork = useForkNote();
const date = (at: string) => new Date(at).toLocaleDateString(locale.value, { day: 'numeric', month: 'short' });

type Node = TreeItem & { branch: Branch; children?: Node[] };

// Each fork under its parent; one whose parent is gone (trashed) hangs under the root. All open.
const items = computed<Node[]>(() => {
  const ids = new Set(props.family.map((branch) => branch.id));
  const root = props.family.find((branch) => !branch.fork_of || !ids.has(branch.fork_of));
  if (!root) return [];
  const node = (branch: Branch): Node => {
    const children = props.family
      .filter(
        (child) => child !== root && (child.fork_of === branch.id || (branch === root && !ids.has(child.fork_of!))),
      )
      .sort((a, b) => (a.fork ?? 0) - (b.fork ?? 0))
      .map(node);
    // A fork with its original's title is named by its number; renamed, by its title.
    const renamed = branch !== root && branch.title !== root.title;
    return {
      label:
        branch === root || renamed ? displayTitle(branch.title, t('untitled')) : t('note.fork', { n: branch.fork }),
      icon: branch.fork ? icons.forkNote : icons.note,
      branch,
      defaultExpanded: true,
      ...(children.length ? { children } : {}),
    };
  };
  return [node(root)];
});

const flat = (nodes: Node[]): Node[] => nodes.flatMap((item) => [item, ...flat(item.children ?? [])]);
const current = computed(() => flat(items.value).find((item) => item.branch.id === props.noteId));

// The row right-clicked, found by the id its label carries.
const target = ref<Branch>();
function aim(event: MouseEvent) {
  const id = (event.target as Element).closest('[data-slot="link"]')?.querySelector<HTMLElement>('[data-branch]')
    ?.dataset.branch;
  target.value = props.family.find((branch) => branch.id === id);
}
const menu = computed<ContextMenuItem[]>(() => {
  const branch = target.value;
  if (!branch) return [];
  return [
    { label: t('fork.create'), icon: icons.fork, onSelect: () => fork(branch.id) },
    ...(branch.fork && branch.id === props.noteId && actions
      ? [{ label: t('fork.rebaseShort'), icon: icons.rebase, onSelect: () => actions.rebase() }]
      : []),
    ...(branch.fork && actions
      ? [{ label: t('fork.mergeShort'), icon: icons.merge, onSelect: () => actions.mergeIn(branch.id) }]
      : []),
    ...(branch.id === props.noteId && props.merged && actions
      ? [{ label: t('fork.unmerge'), icon: icons.undo, onSelect: () => actions.unmerge(props.merged!) }]
      : []),
  ];
});
</script>

<template>
  <UContextMenu :items="menu" :disabled="!menu.length">
    <UTree
      :items="items"
      :model-value="current"
      :get-key="(item) => item.branch.id"
      size="sm"
      :ui="{ linkLabel: 'min-w-0', linkTrailing: 'shrink-0' }"
      @contextmenu.capture="aim"
      @select="(_, item) => item.branch.id !== noteId && navigateTo(`/notes/${item.branch.id}`)"
    >
      <template #item-label="{ item }">
        <span :data-branch="item.branch.id">{{ item.label }}</span>
      </template>
      <template #item-trailing="{ item }">
        <BranchDot :branch="item.branch" />
        <span class="shrink-0 text-xs text-muted">{{ date(item.branch.created_at) }}</span>
      </template>
    </UTree>
  </UContextMenu>
</template>
