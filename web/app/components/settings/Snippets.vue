<script setup lang="ts">
import type { DropdownMenuItem } from '@nuxt/ui';
import type { Skill, Snippet } from '~/types/items';

// The account's snippets, or its agent skills (plan ultra): the same list, a skill with a description and no files.
const props = withDefaults(defineProps<{ kind?: 'snippets' | 'skills' }>(), { kind: 'snippets' });
const skills = computed(() => props.kind === 'skills');
type Entry = Snippet & { description?: string };

const { icons } = useIcons();
const { t, locale } = useI18n();
const { has } = usePlan();
const { data: me } = useMe();
const dialogs = useDialogs();
const { confirm } = dialogs;
const editSnippet = (p: { title: string; value?: Entry }) =>
  skills.value ? dialogs.skill(p as { title: string; value?: Skill }) : dialogs.snippet(p);
const toast = useToast();
const list = computed<Entry[]>(() => me.value?.[props.kind] ?? []);

// The order is for looking through them here only: the ;; menu keeps the list's, and nothing is saved. As the
// folders' sort, keys the first deciding first, "-" to reverse; "" leaves the list's order (the order they came in).
const sort = ref('');
// A snippet saved before the dates existed has none: 0, first.
const time = (date?: string) => (date ? Date.parse(date) : 0);
const compare = {
  title: (a: Entry, b: Entry) => a.name.localeCompare(b.name, locale.value),
  created: (a: Entry, b: Entry) => time(a.created_at) - time(b.created_at),
  updated: (a: Entry, b: Entry) => time(a.updated_at) - time(b.updated_at),
};
const keys = computed(() => (has('snippetSort') && sort.value ? sort.value.split(',') : []));
const shown = computed(() => {
  const snippets = list.value;
  if (!keys.value.length) return snippets;
  return snippets.toSorted((a, b) => {
    for (const key of keys.value) {
      const order = compare[key.replace(/^-/, '') as keyof typeof compare](a, b);
      if (order) return key.startsWith('-') ? -order : order;
    }
    return 0;
  });
});
// The date the list is sorted by first, when it is one.
const dateKey = computed(() => {
  const key = keys.value[0]?.replace(/^-/, '');
  return key === 'created' || key === 'updated' ? key : undefined;
});

// The snippet whose text shows under its row, one at a time.
const open = ref<string>();

// The API takes the whole list: an edit sends it back with the one changed. change makes it from the account's, and
// runs again on the fresh one after a 409; a snippet is found there by its name, as it has no id.
const editMe = useEditMe();
function saveSnippets(change: (snippets: Entry[]) => Entry[]) {
  return editMe((account) =>
    skills.value
      ? { skills: change([...(account.skills ?? [])]) as Skill[] }
      : { snippets: change([...(account.snippets ?? [])]) },
  );
}

async function addSnippet() {
  const added = await editSnippet({ title: t(skills.value ? 'settings.addSkill' : 'settings.addSnippet') });
  if (added) await saveSnippets((snippets) => [...snippets, added]);
}

async function changeSnippet(old: Entry) {
  const changed = await editSnippet({ title: t('settings.editSnippet'), value: old });
  if (!changed) return;
  await saveSnippets((snippets) => {
    const at = snippets.findIndex((s) => s.name === old.name);
    // Its created_at goes along, so a rename keeps the date the server gave it.
    snippets.splice(at < 0 ? snippets.length : at, 1, { ...old, ...changed });
    return snippets;
  });
}

async function removeSnippet(old: Entry) {
  const confirmed = await confirm({
    title: t('settings.deleteSnippet', { name: old.name }),
    action: t('common.delete'),
  });
  if (!confirmed) return;
  await saveSnippets((snippets) => {
    const at = snippets.findIndex((s) => s.name === old.name);
    if (at >= 0) snippets.splice(at, 1);
    return snippets;
  });
}

// A snippet travels as a .md file named after it, without what a file system refuses in a name; a skill as its SKILL.md,
// its fields in the frontmatter, alone under its name or in a folder of it in a zip, as the agents read them.
const fileName = (name: string) => `${name.replace(/[\\/:*?"<>|]/g, '-')}.md`;
const withoutExtension = (path: string) => path.replace(/^.*\//, '').replace(/\.(md|markdown|txt)$/i, '');
const fileText = (entry: Entry) =>
  skills.value ? skillFile(entry.name, entry.content, entry.description) : entry.content;

function download(name: string, data: BlobPart, type: string) {
  const url = URL.createObjectURL(new Blob([data], { type }));
  const link = Object.assign(document.createElement('a'), { href: url, download: name });
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000); // Safari reads the url after click returns
}

function exportSnippet(snippet: Entry) {
  download(fileName(snippet.name), fileText(snippet), 'text/markdown');
}

function exportSnippets() {
  // Two names a file system writes alike get (2), (3)... rather than one file over the other. A skill's name is one
  // already, and unique.
  const taken = new Set<string>();
  const entries = list.value.map((snippet) => {
    let name = skills.value ? `${snippet.name}/SKILL.md` : fileName(snippet.name);
    for (let n = 2; taken.has(name.toLowerCase()); n++) name = fileName(`${snippet.name} (${n})`);
    taken.add(name.toLowerCase());
    return { name, data: new TextEncoder().encode(fileText(snippet)) };
  });
  download(`${props.kind}.zip`, zip(entries), 'application/zip');
}

const transferMenu = computed<DropdownMenuItem[]>(() => [
  { label: t(`settings.importKind.${props.kind}`), icon: icons.import, onSelect: () => picker.open() },
  {
    label: t(`settings.exportKind.${props.kind}`),
    icon: icons.export,
    disabled: !list.value.length,
    onSelect: exportSnippets,
  },
]);

// .md files, one snippet each, or a zip of them (an export, another account's, a folder of templates or of skills).
const picker = useFileDialog({ accept: '.md,.markdown,.txt,.zip', multiple: true, reset: true });
picker.onChange((files) => files && importSnippets([...files]));

// Each file as its path (in its zip) and its text.
async function readFiles(files: File[]) {
  const read: { path: string; text: string }[] = [];
  for (const file of files) {
    if (!/\.zip$/i.test(file.name)) {
      read.push({ path: file.name, text: await file.text() });
      continue;
    }
    for (const entry of await unzip(new Uint8Array(await file.arrayBuffer()))) {
      // macOS adds __MACOSX/ and ._ files to its zips: no snippets.
      if (!/\.(md|markdown|txt)$/i.test(entry.name) || /(^|\/)(__MACOSX\/|\.)/.test(entry.name)) continue;
      read.push({ path: entry.name, text: new TextDecoder().decode(entry.data) });
    }
  }
  return read;
}

// The snippets or skills of the files, and the files that hold no skill the server takes (no description, a name out
// of the format). Two of one name: the last one read wins, as it would over a saved one.
async function readSnippets(files: File[]) {
  const read: Entry[] = [];
  const refused: string[] = [];
  for (const { path, text } of await readFiles(files)) {
    if (!skills.value) read.push({ name: withoutExtension(path).trim(), content: text });
    else {
      const skill = readSkillFile(path, text);
      if (skill) read.push(skill);
      else refused.push(path);
    }
  }
  return { read: [...new Map(read.filter((s) => s.name).map((s) => [s.name, s])).values()], refused };
}

async function importSnippets(files: File[]) {
  let read: Entry[] = [];
  let refused: string[] = [];
  try {
    ({ read, refused } = await readSnippets(files));
  } catch {
    read = [];
  }
  if (refused.length)
    toast.add({
      title: t('settings.skillsRefused', refused.length),
      description: refused.join(', '),
      color: 'warning',
    });
  if (!read.length) {
    if (!refused.length) toast.add({ title: t('settings.snippetsNoneFound'), color: 'warning' });
    return;
  }
  const taken = read.filter((s) => list.value.some((saved) => saved.name === s.name));
  let choice: boolean | 'alternative' | undefined = true;
  if (taken.length) {
    choice = await confirm({
      title: t('settings.snippetsConflict', taken.length),
      description: taken.map((s) => s.name).join(', '),
      action: t('settings.snippetsReplace'),
      alternative: t('settings.snippetsKeepBoth'),
    });
    if (!choice) return;
  }
  // A skill's name takes no space nor parenthesis: kept beside, it gets -2, -3...
  const beside = (name: string, n: number) => (skills.value ? `${name}-${n}` : `${name} (${n})`);
  const saved = await saveSnippets((snippets) => {
    for (const snippet of read) {
      const at = snippets.findIndex((s) => s.name === snippet.name);
      // Replaced, it keeps its place and the server its created_at; kept beside, it takes the first free (n).
      if (at >= 0 && choice === true) snippets[at] = { ...snippets[at], ...snippet };
      else {
        let name = snippet.name;
        for (let n = 2; snippets.some((s) => s.name === name); n++) name = beside(snippet.name, n);
        snippets.push({ ...snippet, name });
      }
    }
    return snippets;
  });
  if (saved) toast.add({ title: t(`settings.importedKind.${props.kind}`, read.length), color: 'success' });
}
</script>

<template>
  <SettingsList
    :title="$t(`settings.${kind}`)"
    :description="$t(`settings.${kind}Description`)"
    :empty="$t(`settings.${kind}Empty`)"
    :items="shown"
    :key-of="(snippet) => snippet.name"
    :loaded="!!me"
    @add="addSnippet"
  >
    <template #actions>
      <SortMenu
        v-if="has('snippetSort') && list.length > 1"
        v-model="sort"
        :choices="['title', 'created', 'updated']"
        :icon="icons.filter"
      />
      <!-- A skill travels as a SKILL.md with its frontmatter, not as a snippet's .md: no files for them. -->
      <UDropdownMenu :items="transferMenu" :content="{ align: 'end' }">
        <UTooltip :text="$t('settings.snippetsTransfer')">
          <UButton
            :icon="icons.transfer"
            color="neutral"
            variant="ghost"
            :aria-label="$t('settings.snippetsTransfer')"
            :disabled="!me"
          />
        </UTooltip>
      </UDropdownMenu>
    </template>
    <template #item="{ item: snippet }">
      <li>
        <div class="flex items-center gap-3 px-4 py-2 transition-colors hover:bg-elevated/50">
          <button
            type="button"
            class="flex min-w-0 flex-1 items-center gap-3 self-stretch text-start"
            :aria-expanded="open === snippet.name"
            @click="open = open === snippet.name ? undefined : snippet.name"
          >
            <UIcon
              :name="skills ? icons.skill : icons.snippet"
              class="size-4 shrink-0 transition-colors"
              :class="open === snippet.name ? 'text-primary' : 'text-muted'"
            />
            <span class="min-w-0 flex-1 truncate text-sm">
              {{ snippet.name }}
              <span v-if="snippet.description" class="ms-2 text-xs text-muted">{{ snippet.description }}</span>
            </span>
            <span v-if="dateKey && snippet[`${dateKey}_at`]" class="shrink-0 text-xs text-muted max-sm:hidden">
              {{ new Date(snippet[`${dateKey}_at`]!).toLocaleDateString(locale) }}
            </span>
          </button>
          <UTooltip :text="$t('settings.exportSnippet')">
            <UButton
              :icon="icons.export"
              color="neutral"
              variant="ghost"
              :aria-label="$t('settings.exportSnippet')"
              @click="exportSnippet(snippet)"
            />
          </UTooltip>
          <UButton
            :icon="icons.rename"
            color="neutral"
            variant="ghost"
            :aria-label="$t('settings.editSnippet')"
            @click="changeSnippet(snippet)"
          />
          <UButton
            :icon="icons.delete"
            color="neutral"
            variant="ghost"
            :aria-label="$t('common.delete')"
            @click="removeSnippet(snippet)"
          />
        </div>
        <!-- The text as a note shows it, read only; a long one scrolls. -->
        <div v-if="open === snippet.name" class="flex max-h-80 flex-col border-t border-default bg-elevated/25">
          <NoteWriter :model-value="snippet.content" readonly compact :label="snippet.name" />
        </div>
      </li>
    </template>
  </SettingsList>
</template>
