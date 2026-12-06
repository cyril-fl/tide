/** The lists of the sidebar, in their default order. Repeated by domain.SidebarSectionIDs of core/domain. */
export const sidebarSectionIds = ['open', 'favorites', 'pinned', 'recent', 'folders', 'savedSearches', 'tags'] as const;
export type SidebarSectionId = (typeof sidebarSectionIds)[number];
export type SidebarSection = { id: SidebarSectionId; shown: boolean };

/** The saved sections in their order, the missing ones (a new list) shown at their default place, the unknown ones left out. */
export function mergeSidebar(saved: { id: string; shown: boolean }[]): SidebarSection[] {
  const merged = saved.filter((s): s is SidebarSection => sidebarSectionIds.includes(s.id as SidebarSectionId));
  sidebarSectionIds.forEach((id, index) => {
    if (!merged.some((s) => s.id === id)) merged.splice(index, 0, { id, shown: true });
  });
  return merged;
}

/** Moves the dragged section right before the target one. */
export function moveSection(sections: SidebarSection[], draggedId: string, targetId: string) {
  const next = [...sections];
  const from = next.findIndex((s) => s.id === draggedId);
  const to = next.findIndex((s) => s.id === targetId);
  if (from < 0 || to < 0 || from === to) return next;
  const [moved] = next.splice(from, 1);
  next.splice(to, 0, moved!);
  return next;
}

export type PanelPlace = 'left' | 'middle' | 'right' | 'top' | 'bottom';
/** Where a panel of the editor sits, to name it in the sidebar: none past three side by side, two middles would be alike. */
export function panelPlace(index: number, count: number, stacked: boolean): PanelPlace | undefined {
  if (count < 2 || count > 3) return undefined;
  if (stacked) return index ? 'bottom' : 'top';
  return index === 0 ? 'left' : index === count - 1 ? 'right' : 'middle';
}
