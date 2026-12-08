import { copyFile, mkdir, readFile, writeFile } from 'node:fs/promises';
import { join } from 'node:path';
import { expect, test, type Locator, type Page } from '@playwright/test';
import { API, APP } from '../../playwright.config';
import { cursorAtEnd, sandbox, sourceText } from './helpers';

let box: Awaited<ReturnType<typeof sandbox>>;
test.beforeEach(async () => (box = await sandbox()));
test.afterEach(async () => box.dispose());

// The import is a modal: a destination, then the files dropped or picked.
async function importFiles(page: Page, files: Parameters<Locator['setInputFiles']>[0], into?: string) {
  await page.getByRole('button', { name: 'Importer', exact: true }).click();
  const dialog = page.getByRole('dialog');
  if (into) {
    await dialog.getByRole('button', { name: 'Importer dans' }).click();
    await page.getByRole('option', { name: into }).click();
  }
  await dialog.locator('input[type=file]:not([webkitdirectory])').setInputFiles(files);
  await dialog.getByRole('button', { name: 'Importer', exact: true }).click();
}

// The export goes back in as an import: its folders are all taken, so the import is refused and creates nothing.
test('the settings export the notes and import a zip', async ({ page }) => {
  await box.note(`# Exportée ${box.prefix}`);
  await page.goto('/settings');

  const download = page.waitForEvent('download');
  await page.getByRole('link', { name: 'Exporter' }).click();
  // Saved under its .zip name: the dialog sends a lone zip as it is, anything else as loose files.
  const zip = test.info().outputPath('notes.zip');
  await (await download).saveAs(zip);

  await importFiles(page, zip);
  await expect(page.getByText('Un dossier du zip existe déjà').first()).toBeVisible();
});

test('a zip is imported into the chosen folder', async ({ page }) => {
  await page.goto('/settings');
  await importFiles(page, 'test/e2e/fixtures/notes.zip', box.prefix);
  await expect(page.getByText('1 note(s) et 1 dossier(s) importés').first()).toBeVisible();
  await expect(page.getByRole('dialog')).toBeHidden();

  await page.goto(`/folders/${box.folder.id}`);
  await expect(page.getByRole('main').getByText('Importé')).toBeVisible();
});

// Loose files go as a form; the paths of a picked folder are the API's test (Playwright sets no webkitRelativePath).
test('loose .md files are imported into the chosen folder', async ({ page }) => {
  await page.goto('/settings');
  const md = (name: string) => ({ name, mimeType: 'text/markdown', buffer: Buffer.from(`# ${name}`) });
  await importFiles(page, [md('Une.md'), md('Deux.md')], box.prefix);
  await expect(page.getByText('2 note(s) et 0 dossier(s) importés').first()).toBeVisible();

  await page.goto(`/folders/${box.folder.id}`);
  await expect(page.getByRole('main').getByText('Une.md')).toBeVisible();
  await expect(page.getByRole('main').getByText('Deux.md')).toBeVisible();
});

// A picked folder keeps its notes and their attachments (#114), but not its zips, which would gray out the button.
test('a picked folder holding a zip imports its notes', async ({ page }) => {
  const vault = test.info().outputPath('Coffre');
  await mkdir(join(vault, 'attachments'), { recursive: true });
  await writeFile(join(vault, 'Une.md'), '# Une\n\n[CV](cv.pdf)');
  await writeFile(join(vault, 'cv.pdf'), '%PDF-1.4\n%%EOF\n');
  await copyFile('test/e2e/fixtures/notes.zip', join(vault, 'attachments', 'backup.zip'));

  await page.goto('/settings');
  await page.getByRole('button', { name: 'Importer', exact: true }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('button', { name: 'Importer dans' }).click();
  await page.getByRole('option', { name: box.prefix }).click();
  await dialog.locator('input[webkitdirectory]').setInputFiles(vault);
  await expect(dialog.getByText('Une.md')).toBeVisible();
  await expect(dialog.getByText('cv.pdf')).toBeVisible();
  await expect(dialog.getByText('backup.zip')).toBeHidden();
  await dialog.getByRole('button', { name: 'Importer', exact: true }).click();
  await expect(page.getByText('1 note(s) et 1 dossier(s) importés').first()).toBeVisible();

  const child = async (id: string) =>
    ((await (await box.api.get(`/api/items?parent=${id}`)).json()) as { id: string }[])[0]!.id;
  expect(await box.content(await child(await child(box.folder.id)))).toContain('[CV](/api/files/');
});

// Playwright drops no folder: the drop is dispatched with fake entries, a folder holding a subfolder (#56).
test('a dropped folder imports its notes with their paths', async ({ page }) => {
  await page.goto('/settings');
  await page.getByRole('button', { name: 'Importer', exact: true }).click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('button', { name: 'Importer dans' }).click();
  await page.getByRole('option', { name: box.prefix }).click();
  await dialog
    .getByText('Déposez un zip')
    .first()
    .evaluate((zone) => {
      const file = (fullPath: string) => ({
        isFile: true,
        isDirectory: false,
        fullPath,
        file: (done: (file: File) => void) =>
          done(new File([`# ${fullPath}`], fullPath.split('/').pop()!, { type: 'text/markdown' })),
      });
      const folder = (fullPath: string, children: object[]) => ({
        isFile: false,
        isDirectory: true,
        fullPath,
        createReader: () => {
          const batches = [children, []];
          return { readEntries: (done: (entries: object[]) => void) => done(batches.shift()!) };
        },
      });
      const root = folder('/Coffre', [file('/Coffre/Une.md'), folder('/Coffre/Sous', [file('/Coffre/Sous/Deux.md')])]);
      const drop = new Event('drop', { bubbles: true, cancelable: true });
      Object.defineProperty(drop, 'dataTransfer', { value: { files: [], items: [{ webkitGetAsEntry: () => root }] } });
      zone.dispatchEvent(drop);
    });
  await expect(dialog.getByText('Deux.md')).toBeVisible();
  await dialog.getByRole('button', { name: 'Importer', exact: true }).click();
  await expect(page.getByText('2 note(s) et 2 dossier(s) importés').first()).toBeVisible();
});

// Past the API's 200 MB, the toast gives the limit in French, not the API's message (#58).
test('an import too large says its limit', async ({ page }) => {
  const zip = test.info().outputPath('gros.zip');
  await writeFile(zip, Buffer.alloc(210 << 20));
  await page.goto('/settings');
  await importFiles(page, zip);
  await expect(page.getByText('Import trop gros : 200 Mo au plus').first()).toBeVisible();
});

// The language is the account's: without the cookie that remembers it, the API gives it back after a reload.
test('the language of the interface is a setting of the account', async ({ page }) => {
  try {
    await page.goto('/settings');
    await page.getByRole('button', { name: 'Langue' }).click();
    await page.getByRole('option', { name: 'English' }).click();
    await expect(page.getByRole('heading', { name: 'Settings' })).toBeVisible();

    await page.context().clearCookies({ name: 'notes-locale' });
    await page.reload();
    await expect(page.getByRole('heading', { name: 'Settings' })).toBeVisible();
  } finally {
    // The other tests read French.
    await box.api.patch('/api/me', { data: { locale: 'fr' } });
  }
});

// A theme, the trash retention, the limit of neighbors and the choice after a merge are saved to the account, then set back as they were.
test('the settings save the theme, the trash retention, the limit of neighbors and the merge choice', async ({
  page,
  request,
}) => {
  const api = { headers: { Origin: APP } };
  const me = async () => (await request.get(`${API}/api/me`, api)).json();
  const before = await me();
  const primary = () =>
    page.evaluate(() => getComputedStyle(document.documentElement).getPropertyValue('--ui-color-primary-500').trim());
  try {
    await page.goto('/settings');
    const notes = await primary();
    await page.getByRole('button', { name: 'Dracula' }).click();
    await expect(page.getByRole('button', { name: 'Dracula' })).toHaveAttribute('aria-pressed', 'true');
    await expect.poll(primary).not.toBe(notes);

    await page.getByRole('button', { name: 'Durée de conservation' }).click();
    await page.getByRole('option', { name: 'Jamais effacés' }).click();

    await page.getByRole('button', { name: 'Notes aux mêmes tags' }).click();
    await page.getByRole('option', { name: 'Toutes' }).click();

    await page.getByRole('button', { name: 'Après une fusion' }).click();
    await page.getByRole('option', { name: 'Garder la branche' }).click();

    await expect
      .poll(me)
      .toMatchObject({ theme: 'dracula', trash_retention_days: 0, neighbors_limit: 0, after_merge: 'keep' });
  } finally {
    await request.patch(`${API}/api/me`, {
      ...api,
      data: {
        theme: before.theme,
        trash_retention_days: before.trash_retention_days,
        neighbors_limit: before.neighbors_limit,
        after_merge: before.after_merge,
      },
    });
  }
});

// A quick note is written in the note's editor over the page: Escape keeps it as a draft of the account, ⌘↵ creates
// it in the folder of the setting without leaving the page; that folder in the trash, the note goes to the root.
test('a quick note is a draft until ⌘↵ creates it in the folder of the settings, or at the root once it is gone', async ({
  page,
}) => {
  type Row = { id: string; title: string };
  const before = await (await box.api.get('/api/me')).json();
  const me = async () => (await box.api.get('/api/me')).json();
  const titles = async (parent?: string) =>
    ((await (await box.api.get('/api/items', { params: parent ? { parent } : {} })).json()) as Row[]).map(
      (item) => item.title,
    );
  const editor = page.getByRole('dialog', { name: 'Note rapide' }).locator('.ProseMirror');
  try {
    await page.goto('/settings');
    await page.getByRole('button', { name: 'Dossier des notes rapides' }).click();
    await page.getByRole('option', { name: box.prefix }).click();
    await expect.poll(async () => (await me()).quick_note_folder).toBe(box.folder.id);

    await page.goto(`/folders/${box.folder.id}`);
    await expect(page.getByRole('heading', { name: box.prefix })).toBeVisible();
    await page.keyboard.press('Alt+r');
    await editor.click();
    await page.keyboard.type(`Rapide ${box.prefix}`);
    await page.keyboard.press('Escape');
    await expect(editor).toBeHidden();
    await expect.poll(async () => (await me()).quick_note_draft).toBe(`Rapide ${box.prefix}`);

    await page.keyboard.press('Alt+r');
    await expect(editor).toHaveText(`Rapide ${box.prefix}`);
    await editor.click();
    await page.keyboard.press('ControlOrMeta+Enter');
    await expect(page.getByText('Note créée', { exact: true })).toBeVisible();
    await expect(page).toHaveURL(`/folders/${box.folder.id}`);
    expect(await titles(box.folder.id)).toContain(`Rapide ${box.prefix}`);
    await expect.poll(async () => (await me()).quick_note_draft).toBeUndefined();

    // From the palette, the folder trashed since it was picked.
    const gone = await (
      await box.api.post('/api/folders', { data: { title: 'gone', parent_id: box.folder.id } })
    ).json();
    await box.api.patch('/api/me', { data: { quick_note_folder: gone.id } });
    await box.api.delete(`/api/folders/${gone.id}`);
    await page.reload();
    await expect(page.getByRole('heading', { name: box.prefix })).toBeVisible();
    await page.keyboard.press('ControlOrMeta+k');
    await page.getByRole('option', { name: 'Note rapide' }).click();
    await editor.click();
    await page.keyboard.type(`Racine ${box.prefix}`);
    await page.getByRole('button', { name: 'Créer' }).click();
    await expect(
      page.getByText('Dossier des notes rapides introuvable : note créée à la racine.', { exact: true }),
    ).toBeVisible();
    expect(await titles()).toContain(`Racine ${box.prefix}`);
    await expect.poll(async () => (await me()).quick_note_folder).toBeUndefined();
  } finally {
    await box.api.patch('/api/me', {
      data: { quick_note_folder: before.quick_note_folder ?? '', quick_note_draft: '' },
    });
    const root = (await (await box.api.get('/api/items')).json()) as Row[];
    for (const note of root.filter((item) => item.title === `Racine ${box.prefix}`)) {
      await box.api.delete(`/api/notes/${note.id}`);
      await box.api.delete(`/api/trash/${note.id}`);
    }
  }
});

// A snippet goes in with ;; and its #tag becomes a tag, then starts a new note from T. Set back to none afterwards.
test('snippets are made in the settings and used in the notes', async ({ page }) => {
  try {
    await page.goto('/settings');
    await page.getByRole('button', { name: 'Ajouter aux snippets' }).click();
    await page.getByRole('textbox', { name: 'Nom' }).fill(`${box.prefix} réunion`);
    await page.getByRole('textbox', { name: 'Contenu' }).click();
    await page.keyboard.type('## Réunion #e2esnippet '); // The space closes the tags menu the # opened.
    await page.getByRole('button', { name: 'Mode source' }).click();
    const sourceBox = page.getByRole('textbox', { name: 'Mode source' });
    // The whole file: a snippet's frontmatter holds its name.
    const head = `---\nname: ${box.prefix} réunion\n---\n\n`;
    await expect.poll(() => sourceText(sourceBox)).toBe(`${head}## Réunion #e2esnippet`);
    await sourceBox.fill(`${head}## Réunion #e2esnippet\n\nOrdre du jour`);
    await page.getByRole('button', { name: 'Mode source' }).click(); // Back to the editor, over that text.
    await expect(page.getByRole('textbox', { name: 'Contenu' })).toContainText('Ordre du jour');
    await page.getByRole('button', { name: 'Enregistrer' }).click();
    await expect(page.getByRole('dialog')).toBeHidden(); // Its name editor holds the same text while it closes.
    await expect(page.getByText(`${box.prefix} réunion`)).toBeVisible();

    const note = await box.note(`# ${box.prefix} snippet\n\nTexte`);
    await page.goto(`/notes/${note.id}`);
    const editor = page.locator('.ProseMirror');
    await cursorAtEnd(editor);
    await page.keyboard.type(' ;;réunion');
    await page.getByRole('option', { name: new RegExp(`${box.prefix} réunion`) }).click();
    await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('Réunion #e2esnippet');
    await expect
      .poll(async () => (await (await box.api.get(`/api/notes/${note.id}`)).json()).tags)
      .toContain('e2esnippet');

    await page.goto(`/folders/${box.folder.id}`);
    await expect(page.getByRole('heading', { name: box.prefix })).toBeVisible();
    await page.keyboard.press('Alt+t');
    await page.getByRole('option', { name: `${box.prefix} réunion` }).click();
    await expect(page).toHaveURL(/\/notes\/new\?/);
    await expect(editor.getByRole('heading', { name: 'Réunion' })).toBeVisible();
  } finally {
    await box.api.patch('/api/me', { data: { snippets: [] } });
  }
});

// A snippet goes out as a .md, the list as a zip; files come back in, a name taken kept beside as (2), a name in the
// frontmatter over the file's, the rest of the frontmatter kept in the text. Set back to none.
test('snippets are exported and imported as .md files', async ({ page }) => {
  try {
    await box.api.patch('/api/me', { data: { snippets: [{ name: `${box.prefix} jour`, content: '# Jour' }] } });
    await page.goto('/settings');
    const one = page.waitForEvent('download');
    await page.getByRole('button', { name: 'Exporter en .md' }).click();
    expect((await one).suggestedFilename()).toBe(`${box.prefix} jour.md`);
    const all = page.waitForEvent('download');
    await page.getByRole('button', { name: 'Importer ou exporter' }).click();
    await page.getByRole('menuitem', { name: 'Exporter tous les snippets' }).click();
    const archive = await all;
    expect(archive.suggestedFilename()).toBe('snippets.zip');

    const chooser = page.waitForEvent('filechooser');
    await page.getByRole('button', { name: 'Importer ou exporter' }).click();
    await page.getByRole('menuitem', { name: 'Importer des snippets' }).click();
    await (
      await chooser
    ).setFiles([
      { name: 'snippets.zip', mimeType: 'application/zip', buffer: await readFile((await archive.path())!) },
      {
        name: 'autre.md',
        mimeType: 'text/markdown',
        buffer: Buffer.from(`---\nname: ${box.prefix} bilan\ntags: [mois]\n---\n## Bilan`),
      },
    ]);
    await page.getByRole('dialog').getByRole('button', { name: 'Garder les deux' }).click();
    await expect(page.getByText('2 snippets importés', { exact: true })).toBeVisible();
    const names = async () =>
      (await (await box.api.get('/api/me')).json()).snippets.map((s: { name: string }) => s.name);
    await expect.poll(names).toEqual([`${box.prefix} jour`, `${box.prefix} jour (2)`, `${box.prefix} bilan`]);
    const bilan = (await (await box.api.get('/api/me')).json()).snippets.at(-1);
    expect(bilan.content).toBe('---\ntags: [mois]\n---\n## Bilan');
  } finally {
    await box.api.patch('/api/me', { data: { snippets: [] } });
  }
});

// An Ultra account makes its agent skills as its snippets, a description more; a name out of the format is refused
// before the server. Set back to none and to base afterwards.
test('skills are made and edited in the settings', async ({ page }) => {
  try {
    await box.api.patch('/api/me', { data: { plan: 'ultra', skills: [] } });
    await page.goto('/settings/content'); // A page per section, the Pro mode's.
    await page.getByRole('button', { name: 'Ajouter aux skills' }).click();
    const dialog = page.getByRole('dialog');
    await dialog.getByRole('textbox', { name: 'Nom' }).fill('Mauvais nom');
    await expect(dialog.getByText('Minuscules, chiffres et tirets', { exact: false })).toBeVisible();
    await dialog.getByRole('textbox', { name: 'Nom' }).fill('e2e-skill');
    await dialog.getByRole('textbox', { name: 'Description' }).fill('Quand un test le demande');
    await dialog.getByRole('textbox', { name: 'Contenu' }).click();
    await page.keyboard.type('Fais le test');
    await dialog.getByRole('button', { name: 'Enregistrer' }).click();
    const row = page.getByRole('listitem').filter({ hasText: 'e2e-skill' });
    await expect(row).toContainText('Quand un test le demande');

    await row.getByRole('button', { name: 'Modifier' }).click();
    await expect(dialog.getByRole('textbox', { name: 'Nom' })).toHaveText('e2e-skill');
    await dialog.getByRole('textbox', { name: 'Description' }).fill('Quand un test le redemande');
    // The source mode shows the three fields as one SKILL.md, and hands them back.
    await dialog.getByRole('button', { name: 'Mode source' }).click();
    await expect(dialog.getByRole('textbox', { name: 'Mode source' })).toContainText(
      'name: e2e-skilldescription: Quand un test le redemande',
    );
    await dialog.getByRole('button', { name: 'Mode source' }).click();
    await expect(dialog.getByRole('textbox', { name: 'Description' })).toHaveText('Quand un test le redemande');
    await dialog.getByRole('button', { name: 'Enregistrer' }).click();
    await expect(row).toContainText('Quand un test le redemande');
    const skills = async () => (await (await box.api.get('/api/me')).json()).skills;
    await expect.poll(skills).toEqual([
      expect.objectContaining({
        name: 'e2e-skill',
        description: 'Quand un test le redemande',
        content: 'Fais le test',
      }),
    ]);
  } finally {
    // Two edits: the skills are refused to the base plan, which would leave the account on ultra.
    await box.api.patch('/api/me', { data: { skills: [] } });
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// A skill goes out as its SKILL.md, the list as a zip of name/SKILL.md; the zip comes back in, a name taken kept beside
// as -2, a SKILL.md made elsewhere with its name and description, a file without a description refused. Set back to
// none and to base afterwards.
test('skills are exported and imported as SKILL.md files', async ({ page }) => {
  try {
    await box.api.patch('/api/me', {
      data: { plan: 'ultra', skills: [{ name: 'e2e-jour', description: 'Le jour', content: '# Jour' }] },
    });
    await page.goto('/settings/content');
    const one = page.waitForEvent('download');
    await page
      .getByRole('listitem')
      .filter({ hasText: 'e2e-jour' })
      .getByRole('button', { name: 'Exporter en .md' })
      .click();
    expect((await one).suggestedFilename()).toBe('e2e-jour.md');
    const all = page.waitForEvent('download');
    await page.getByRole('button', { name: 'Importer ou exporter' }).nth(1).click();
    await page.getByRole('menuitem', { name: 'Exporter tous les skills' }).click();
    const archive = await all;
    expect(archive.suggestedFilename()).toBe('skills.zip');

    const chooser = page.waitForEvent('filechooser');
    await page.getByRole('button', { name: 'Importer ou exporter' }).nth(1).click();
    await page.getByRole('menuitem', { name: 'Importer des skills' }).click();
    const bilan = '---\nname: e2e-bilan\ndescription: >-\n  Le bilan\n  du mois\nlicense: MIT\n---\n\n## Bilan';
    await (
      await chooser
    ).setFiles([
      { name: 'skills.zip', mimeType: 'application/zip', buffer: await readFile((await archive.path())!) },
      { name: 'SKILL.md', mimeType: 'text/markdown', buffer: Buffer.from(bilan) },
      { name: 'sans-description.md', mimeType: 'text/markdown', buffer: Buffer.from('## Rien') },
    ]);
    await expect(page.getByText('1 fichier sans skill valide (nom ou description)', { exact: true })).toBeVisible();
    await page.getByRole('dialog').getByRole('button', { name: 'Garder les deux' }).click();
    await expect(page.getByText('2 skills importés', { exact: true })).toBeVisible();
    const skills = async () => (await (await box.api.get('/api/me')).json()).skills;
    await expect
      .poll(skills)
      .toEqual([
        expect.objectContaining({ name: 'e2e-jour' }),
        expect.objectContaining({ name: 'e2e-jour-2', description: 'Le jour', content: '# Jour' }),
        expect.objectContaining({ name: 'e2e-bilan', description: 'Le bilan du mois', content: '## Bilan' }),
      ]);
  } finally {
    await box.api.patch('/api/me', { data: { skills: [] } });
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// The smart folders' list shows 10 by page and comes back to the last one when its page empties; its one add button
// makes a group through the dialog's switch. Set back to none and to base afterwards.
test('the smart folders are paged and a group is added from the settings', async ({ page }) => {
  try {
    const searches = Array.from({ length: 11 }, (_, i) => ({ id: crypto.randomUUID(), name: `e2e-dossier-${i + 1}` }));
    await box.api.patch('/api/me', { data: { plan: 'ultra', saved_searches: searches } });
    await page.goto('/settings/content');
    const list = page.getByRole('list').filter({ hasText: 'Dossiers intelligents' });
    await expect(list.getByText('e2e-dossier-1', { exact: true })).toBeVisible();
    await expect(list.getByText('e2e-dossier-11', { exact: true })).toHaveCount(0);
    await list.getByRole('button', { name: 'Page 2' }).click();
    const last = list.getByRole('listitem').filter({ hasText: 'e2e-dossier-11' });
    await last.getByRole('button', { name: 'Supprimer' }).click();
    await page.getByRole('dialog').getByRole('button', { name: 'Supprimer' }).click();
    // Its page gone, the list is back on the first one, without pages.
    await expect(list.getByText('e2e-dossier-1', { exact: true })).toBeVisible();
    await expect(list.getByRole('button', { name: 'Page 2' })).toHaveCount(0);

    await page.getByRole('button', { name: 'Ajouter aux dossiers intelligents' }).click();
    const dialog = page.getByRole('dialog');
    await dialog.getByRole('textbox', { name: 'Nom' }).fill('e2e-groupe');
    await dialog.getByRole('switch', { name: 'Groupe' }).click();
    await dialog.getByRole('button', { name: 'Enregistrer' }).click();
    const saved = async () => (await (await box.api.get('/api/me')).json()).saved_searches;
    await expect.poll(saved).toHaveLength(11);
    expect((await saved()).at(-1)).toEqual(expect.objectContaining({ name: 'e2e-groupe', group: true }));
  } finally {
    await box.api.patch('/api/me', { data: { saved_searches: [] } });
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// The focus mode and the context panel are Pro features: hidden until the Pro mode is on; the focus mode then hides the sidebar and the panel.
test('the Pro mode unlocks the focus mode and the context panel', async ({ page }) => {
  const note = await box.note(`# Focus ${box.prefix}`);
  await box.note(`# Neighbor ${box.prefix}`);
  try {
    await page.goto(`/notes/${note.id}`);
    await expect(page.getByRole('textbox')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Mode focus' })).toHaveCount(0);
    await expect(page.getByRole('navigation', { name: 'Plan' })).toHaveCount(0);

    await page.goto('/settings');
    await page.getByRole('tab', { name: 'Normal' }).click();
    await expect.poll(async () => (await (await box.api.get('/api/me')).json()).plan).toBe('pro');
    // The sidebar becomes the settings nav, one page per section.
    await page.goto('/settings');
    await expect(page).toHaveURL(/\/settings\/general$/);
    await page.getByRole('link', { name: 'Apparence' }).click();
    await expect(page).toHaveURL(/\/settings\/appearance$/);
    await expect(page.getByRole('heading', { name: 'Apparence' })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Langue' })).toHaveCount(0);
    await page.getByRole('main').locator('footer').getByRole('link', { name: 'Notes' }).click();
    await expect(page.getByRole('link', { name: 'Graphe', exact: true }).first()).toBeVisible();

    await page.goto(`/notes/${note.id}`);
    const sidebar = page.getByRole('link', { name: 'Graphe', exact: true }).first();
    await expect(sidebar).toBeVisible();
    const outline = page.getByRole('navigation', { name: 'Plan' });
    await expect(outline.getByRole('button', { name: `Focus ${box.prefix}` })).toBeVisible();
    // A [[link]] typed in the note draws its neighbor in the panel, without a reload.
    const panel = page.getByRole('complementary', { name: /panneau de contexte/ });
    await expect(panel.getByRole('heading', { name: 'Graphe' })).toHaveCount(0);
    await cursorAtEnd(page.getByRole('textbox'));
    await page.keyboard.type(` [[Neighbor ${box.prefix}]]`);
    await expect(panel.getByRole('heading', { name: 'Graphe' })).toBeVisible({ timeout: 10_000 });
    // A renamed note shows its new title in the panel's graph, without a reload.
    await page.getByRole('textbox').getByRole('heading').click();
    await page.keyboard.press('Home');
    await page.keyboard.type('Renamed ');
    await expect(panel.getByRole('link', { name: `Renamed Focus ${box.prefix}` })).toBeVisible({ timeout: 10_000 });
    await page.getByRole('button', { name: 'Mode focus' }).click();
    await expect(sidebar).toBeHidden();
    await expect(outline).toBeHidden();
    await page.getByRole('button', { name: 'Quitter le mode focus' }).click();
    await expect(sidebar).toBeVisible();
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// The / menu, open to every plan: the line becomes the block picked in a submenu.
test('the / commands turn a line into a block', async ({ page }) => {
  const note = await box.note(`# Slash ${box.prefix}\n\nTexte /`);
  const editor = page.locator('.ProseMirror');
  await page.goto(`/notes/${note.id}`);
  await cursorAtEnd(editor, 'Texte');
  // Only a / just typed opens the menu, not the cursor put back after one.
  await expect(page.getByRole('menuitem', { name: 'Titres' })).toHaveCount(0);
  await page.keyboard.press('Enter');
  await page.keyboard.type('/');
  // The menu has the focus: a letter is for it, not a shortcut of the page (t opens the snippets).
  await expect(page.getByRole('menuitem', { name: 'Titres' })).toBeVisible();
  await page.keyboard.type('t');
  await expect(page.getByRole('dialog')).toHaveCount(0);
  // A backspace takes back the / and closes the menu.
  await page.keyboard.press('Backspace');
  await expect(page.getByRole('menuitem', { name: 'Titres' })).toHaveCount(0);
  // The note keeps its other /: only the new line is checked.
  await expect(editor.locator('p').last()).toHaveText('');
  // A second / is written, the menu closed.
  await page.keyboard.type('//');
  await expect(page.getByRole('menuitem', { name: 'Titres' })).toHaveCount(0);
  await expect(editor).toContainText('//');
  await page.keyboard.press('Backspace');
  await page.keyboard.press('Backspace');
  await page.keyboard.type('/');
  await page.getByRole('menuitem', { name: 'Titres' }).hover();
  await page.getByRole('menuitem', { name: 'Titre 2' }).click();
  // Tiptap's focus() waits for the next frame: a key typed before goes to the closing menu.
  await expect(editor).toBeFocused();
  await page.keyboard.type('Sous-titre');
  await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('## Sous-titre');
});

// A table comes from the / menu or the toolbar's grid, grows and shrinks from the handles of its columns and rows, and
// is saved as a markdown table.
test('a table from the / menu is saved as a markdown table', async ({ page }) => {
  const note = await box.note(`# Tableau ${box.prefix}\n\nTexte`);
  const editor = page.locator('.ProseMirror');
  await page.goto(`/notes/${note.id}`);
  await cursorAtEnd(editor);
  await page.keyboard.press('Enter');
  await page.keyboard.type('/');
  await page.getByRole('menuitem', { name: 'Tableau' }).click();
  // Tiptap's focus() waits for the next frame: a key typed before goes to the closing menu.
  await expect(editor).toBeFocused();
  await page.keyboard.type('Nom');
  await page.keyboard.press('Tab');
  await page.keyboard.type('Âge');
  await page.getByRole('button', { name: 'Ligne 2' }).click();
  await page.getByRole('menuitem', { name: 'Insérer en dessous' }).click();
  await expect(editor.locator('tr')).toHaveCount(4);
  await expect.poll(() => box.content(note.id), { timeout: 5000 }).toMatch(/\| *Nom *\| *Âge *\|/);

  await page.reload();
  await expect(editor.getByRole('columnheader', { name: 'Âge' })).toBeVisible();
});

// The delete is in the menu of a handle, and removes that column or row only; the header row cannot go.
test('a table is sized from the toolbar grid, a handle removes only its own column or row', async ({ page }) => {
  const note = await box.note(`# Grille ${box.prefix}\n\nTexte`);
  const editor = page.locator('.ProseMirror');
  await page.goto(`/notes/${note.id}`);
  await cursorAtEnd(editor);
  await page.keyboard.press('Enter');
  await page.getByRole('button', { name: 'Tableau' }).click();
  await page.getByRole('button', { name: '3 × 2' }).click();
  await expect(editor.locator('tr')).toHaveCount(2);
  await expect(editor.locator('tr').first().locator('th')).toHaveCount(3);
  await page.keyboard.type('A');
  await page.keyboard.press('Tab');
  await page.keyboard.type('B');
  await page.keyboard.press('Tab');
  await page.keyboard.type('C');

  await page.getByRole('button', { name: 'Colonne 2' }).click();
  await page.getByRole('menuitem', { name: 'Supprimer la colonne' }).click();
  await expect(editor.locator('th')).toHaveText(['A', 'C']);
  await page.getByRole('button', { name: 'Ligne 1' }).click();
  await expect(page.getByRole('menuitem', { name: 'Insérer en dessous' })).toBeVisible();
  await expect(page.getByRole('menuitem', { name: 'Supprimer la ligne' })).toBeHidden();
  await page.keyboard.press('Escape');
  await page.getByRole('button', { name: 'Ligne 2' }).click();
  await page.getByRole('menuitem', { name: 'Supprimer la ligne' }).click();
  await expect(editor.locator('tr')).toHaveCount(1);
  await expect.poll(() => box.content(note.id), { timeout: 5000 }).toMatch(/\| *A *\| *C *\|/);

  await page.getByRole('button', { name: 'Supprimer le tableau' }).click();
  await expect(editor.locator('table')).toHaveCount(0);
  await expect(editor).toContainText('Texte');
});

// A handle pressed and moved drags its column or row to the border nearest the pointer; the row that lands first is
// the header.
test('a column or a row is dragged by its handle', async ({ page }) => {
  const note = await box.note(
    `# Glisser ${box.prefix}\n\n| A | B | C |\n| --- | --- | --- |\n| a1 | b1 | c1 |\n| a2 | b2 | c2 |`,
  );
  const editor = page.locator('.ProseMirror');
  await page.goto(`/notes/${note.id}`);
  await editor.getByText('a1').click();
  const dragTo = async (handle: string, x: number, y: number) => {
    await page.getByRole('button', { name: handle }).hover();
    await page.mouse.down();
    await page.mouse.move(x, y, { steps: 8 });
    await page.mouse.up();
  };

  const right = (await editor.locator('th').nth(2).boundingBox())!;
  await dragTo('Colonne 1', right.x + right.width - 2, right.y - 14);
  await expect(editor.locator('th')).toHaveText(['B', 'C', 'A']);
  await expect(page.getByRole('menu')).toBeHidden();

  // The header dragged to the bottom: the row now first becomes the header, as markdown wants.
  const last = (await editor.locator('tr').last().boundingBox())!;
  await dragTo('Ligne 1', last.x - 16, last.y + last.height - 2);
  await expect(editor.locator('th')).toHaveText(['b1', 'c1', 'a1']);
  await expect(editor.locator('tr').last().locator('td')).toHaveText(['B', 'C', 'A']);
  await expect
    .poll(() => box.content(note.id), { timeout: 5000 })
    .toMatch(/\| *b1 *\| *c1 *\| *a1 *\|\n\| *-+ *\|[^]*b2[^]*\| *B *\| *C *\| *A *\|/);
});

// A code block is colored by its language for everyone, and its markdown stays the same.
test('the code blocks are colored by their language', async ({ page }) => {
  const note = await box.note(`# Code ${box.prefix}\n\n\`\`\`go\nfunc main() {}\n\`\`\``);
  await page.goto(`/notes/${note.id}`);
  await expect(page.locator('.ProseMirror pre .hljs-keyword').first()).toHaveText('func');
  await cursorAtEnd(page.locator('.ProseMirror'), 'func main');
  await page.keyboard.type(' // ok');
  await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('```go\nfunc main() {} // ok\n```');
});

// A formula is a code block like the others: written in it, drawn below it, $$ in the markdown.
test('a code block from the toolbar takes a language, LaTeX drawn as a formula', async ({ page }) => {
  const note = await box.note(`# Code ${box.prefix}`);
  const editor = page.locator('.ProseMirror');
  await page.goto(`/notes/${note.id}`);
  await cursorAtEnd(editor);
  await page.keyboard.press('Enter');
  await page.getByRole('button', { name: 'Bloc de code' }).click();
  await page.getByRole('button', { name: 'Détecté' }).click();
  await page.getByRole('menuitem', { name: 'Python' }).click();
  await expect(editor).toBeFocused();
  await page.keyboard.type('x = 1');
  await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('```python\nx = 1\n```');

  await page.keyboard.press('Enter');
  await page.keyboard.press('Enter');
  await page.keyboard.press('Enter');
  await page.getByRole('button', { name: 'Bloc de code' }).click();
  await page.getByRole('button', { name: 'Détecté' }).click();
  await page.getByRole('menuitem', { name: 'Formule LaTeX' }).click();
  await expect(editor).toBeFocused();
  await page.keyboard.type('x^2');
  await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('$$\nx^2\n$$');
  await expect(editor.locator('.mermaid-diagram .katex-display')).toBeVisible();
});

// A ```mermaid block is drawn, its code shown while the cursor is in it, its markdown the same.
test('a mermaid block is drawn as a diagram (#104)', async ({ page }) => {
  const note = await box.note(`# Diagramme ${box.prefix}\n\n\`\`\`mermaid\ngraph TD\n  A --> B\n\`\`\``);
  await page.goto(`/notes/${note.id}`);
  const editor = page.locator('.ProseMirror');
  await expect(editor.locator('.mermaid-diagram svg')).toBeVisible({ timeout: 15000 });
  await expect(editor.locator('pre')).toBeHidden();

  await editor.locator('.mermaid-diagram').click();
  await expect(editor.locator('pre')).toBeVisible();
  await page.keyboard.type('\n  B --> C');
  await expect(editor.locator('.mermaid-diagram svg')).toContainText('C');
  await expect
    .poll(() => box.content(note.id), { timeout: 5000 })
    .toContain('```mermaid\ngraph TD\n  A --> B\n  B --> C\n```');
});

// $…$ and $$…$$ are drawn by KaTeX, a click edits them, the markdown keeps them as written.
test('LaTeX formulas are drawn and edited by a click (#104)', async ({ page }) => {
  const note = await box.note(`# Formules ${box.prefix}\n\nSoit $a_1 * b$ ici.\n\n$$\nE = mc^2\n$$`);
  await page.goto(`/notes/${note.id}`);
  const editor = page.locator('.ProseMirror');
  await expect(editor.locator('span[data-math] .katex')).toBeVisible();
  await expect(editor.locator('.mermaid-diagram .katex-display')).toBeVisible();

  await editor.locator('span[data-math] .katex-html').click();
  const dialog = page.getByRole('dialog');
  await dialog.getByRole('textbox').fill('a_2 * b');
  await dialog.getByRole('button', { name: 'Valider' }).click();
  await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('Soit $a_2 * b$ ici.\n\n$$\nE = mc^2\n$$');

  await cursorAtEnd(editor, 'ici.');
  await page.keyboard.type(' Et $x^2$');
  await expect(editor.locator('span[data-math]')).toHaveCount(2);
  await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('ici. Et $x^2$');
});

// Inline code ending a line is not carried by Enter: it kept ``` from making a code block.
test('``` after a line ending in inline code makes a colored code block', async ({ page }) => {
  const note = await box.note(`# Code ${box.prefix}\n\ntexte \`go\``);
  try {
    await box.api.patch('/api/me', { data: { plan: 'pro' } });
    await page.goto(`/notes/${note.id}`);
    const editor = page.locator('.ProseMirror');
    await cursorAtEnd(editor, 'go');
    await page.keyboard.press('Enter');
    await page.keyboard.type('```go');
    await page.keyboard.press('Enter');
    await page.keyboard.type('func main() {}');
    await expect(editor.locator('pre .hljs-keyword').first()).toHaveText('func');
    await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('```go\nfunc main() {}\n```');
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// The word count is the Pro mode's, and follows the typing.
test('the Pro mode counts the words of the note', async ({ page }) => {
  const note = await box.note(`# Mots ${box.prefix}\n\nUn deux trois`);
  // Visible only: the footer measures its row from an unseen copy.
  const count = page.getByText(/^\d+ mots$/).filter({ visible: true });
  try {
    await page.goto(`/notes/${note.id}`);
    await expect(page.locator('.ProseMirror')).toContainText('Un deux trois');
    await expect(count).toHaveCount(0);

    await box.api.patch('/api/me', { data: { plan: 'pro' } });
    await page.reload();
    const before = parseInt((await count.textContent()) ?? '');
    await cursorAtEnd(page.locator('.ProseMirror'), 'Un deux trois');
    await page.keyboard.type(' quatre, cinq !');
    await expect(count).toHaveText(`${before + 2} mots`);
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// A callout comes from the / menu and is saved as an Obsidian and GitHub callout; one already in a note keeps its title.
test('a callout from the / menu is saved as an Obsidian callout', async ({ page }) => {
  const note = await box.note(`# Encadré ${box.prefix}\n\n> [!tip] Astuce\n> Lire la suite\n\nTexte`);
  const editor = page.locator('.ProseMirror');
  try {
    await box.api.patch('/api/me', { data: { plan: 'pro' } });
    await page.goto(`/notes/${note.id}`);
    await expect(editor.locator('blockquote[data-callout=tip]')).toContainText('Lire la suite');
    await cursorAtEnd(editor, 'Texte');
    await page.keyboard.press('Enter');
    await page.keyboard.type('/');
    await page.getByRole('menuitem', { name: 'Encadrés' }).hover();
    await page.getByRole('menuitem', { name: 'Attention' }).click();
    // Tiptap's focus() waits for the next frame: a key typed before goes to the closing menu.
    await expect(editor).toBeFocused();
    await page.keyboard.type('Prudence');
    await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('> [!warning]\n> Prudence');
    expect(await box.content(note.id)).toContain('> [!tip] Astuce\n> Lire la suite');
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// A foldable block opens folded to its title, its chevron opens it without touching the note; the / menu inserts one.
test('a foldable block folds to its title, and comes from the / menu', async ({ page }) => {
  const source = '> [!details]-\n> ##### Ingrédients\n>\n> Farine';
  // Without a title, a callout folds to its label alone, its first line too.
  const note = await box.note(`# Repli ${box.prefix}\n\n${source}\n\n> [!warning]-\n> Sucre\n\nTexte`);
  const editor = page.locator('.ProseMirror');
  try {
    await box.api.patch('/api/me', { data: { plan: 'pro' } });
    await page.goto(`/notes/${note.id}`);
    await expect(editor.getByRole('heading', { name: 'Ingrédients' })).toBeVisible();
    await expect(editor.getByText('Farine')).toBeHidden();
    await expect(editor.getByText('Sucre')).toBeHidden();
    await editor.getByRole('button', { name: 'Replier ou déplier' }).first().click();
    await expect(editor.getByText('Farine')).toBeVisible();
    await editor.getByRole('button', { name: 'Replier ou déplier' }).last().click();
    await expect(editor.getByText('Sucre')).toBeVisible();

    await cursorAtEnd(editor, 'Texte');
    await page.keyboard.press('Enter');
    await page.keyboard.type('/');
    await page.getByRole('menuitem', { name: 'Encadrés' }).hover();
    await page.getByRole('menuitem', { name: 'Bloc repliable' }).click();
    await expect(editor).toBeFocused();
    await page.keyboard.type('Titre');
    await page.keyboard.press('Enter');
    await page.keyboard.type('Corps');
    await expect(editor.getByText('Corps')).toBeVisible();
    await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('> [!details]-\n> Titre\n>\n> Corps');
    expect(await box.content(note.id)).toContain(source);
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// As in Obsidian, [! at the start of a line or after its > offers the callouts, by their name or their marker.
test('[! offers the callouts', async ({ page }) => {
  const note = await box.note(`# Marqueur ${box.prefix}\n\nTexte\n\nAutre`);
  const editor = page.locator('.ProseMirror');
  try {
    await box.api.patch('/api/me', { data: { plan: 'pro' } });
    await page.goto(`/notes/${note.id}`);
    await cursorAtEnd(editor, 'Texte');
    await page.keyboard.press('Enter');
    await page.keyboard.type('>[!warn');
    await page.getByRole('option', { name: /Attention/ }).click();
    await expect(editor.locator('blockquote[data-callout=warning]')).toBeVisible();
    await page.keyboard.type('Prudence');
    await cursorAtEnd(editor, 'Autre');
    await page.keyboard.press('Enter');
    // > and a space make a quote first: the pick gives it its type.
    await page.keyboard.type('> [!');
    await page.getByRole('option', { name: /Bloc repliable/ }).click();
    await page.keyboard.type('Titre');
    await expect
      .poll(() => box.content(note.id), { timeout: 5000 })
      .toContain('> [!warning]\n> Prudence\n\nAutre\n\n> [!details]-\n> Titre');
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// A right click opens the / commands, the callouts in a submenu, applied to the line clicked.
test('a right click opens the / commands', async ({ page }) => {
  const note = await box.note(`# Clic droit ${box.prefix}\n\nPrudence`);
  const line = page.locator('.ProseMirror').getByText('Prudence', { exact: true });
  await page.goto(`/notes/${note.id}`);
  await line.click({ button: 'right' });
  await page.getByRole('menuitem', { name: 'Encadrés' }).hover();
  await page.getByRole('menuitem', { name: 'Attention' }).click();
  await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('> [!warning]\n> Prudence');
});

// A page per section is the Pro mode's: without it a section's URL shows the whole page, and the plan's choice moves between both.
test('the settings follow the Pro mode, one page or a page per section', async ({ page }) => {
  try {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
    await page.goto('/settings/general');
    await expect(page).toHaveURL(/\/settings$/);
    await expect(page.getByText('Connecté en tant que')).toBeVisible();

    await page.getByRole('tab', { name: 'Normal' }).click();
    await expect(page).toHaveURL(/\/settings\/general$/);
    // The settings nav links to the account: the general section no longer does.
    await expect(page.getByText('Connecté en tant que')).toHaveCount(0);
    await expect(page.getByRole('link', { name: 'Apparence' })).toBeVisible();
    await page.goto('/settings/nope');
    await expect(page).toHaveURL(/\/settings\/general$/);

    await page.getByRole('tab', { name: 'Léger' }).click();
    await expect(page).toHaveURL(/\/settings$/);
    await expect(page.getByRole('heading', { name: 'Réglages', level: 1 })).toBeVisible();
    await expect(page.getByRole('link', { name: 'Apparence' })).toHaveCount(0);
    // Without the settings nav, the account page links back to the settings.
    await page.getByRole('link', { name: 'Gérer le compte' }).click();
    await page.getByRole('link', { name: 'Réglages' }).click();
    await expect(page).toHaveURL(/\/settings$/);
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// Each section's page reads its data when reached from another one, not only on a reload.
test('the Ultra storage and broken links load when reached from another section', async ({ page }) => {
  try {
    await box.api.patch('/api/me', { data: { plan: 'ultra' } });
    await page.goto('/settings/general');
    const files = page.waitForResponse((response) => response.url().endsWith('/api/files'));
    await page.getByRole('link', { name: 'Données' }).first().click();
    await files;
    await page.goto('/settings/general');
    const links = page.waitForResponse((response) => response.url().endsWith('/api/links/broken'));
    await page.getByRole('link', { name: 'Contenu' }).first().click();
    await links;
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// A $$ block is edited on several lines, and the Pro / menu inserts a formula and a diagram.
test('a block formula keeps its lines; the / menu inserts a formula and a diagram (#107)', async ({ page }) => {
  const note = await box.note(`# Formules ${box.prefix}\n\n$$\na\n$$`);
  const editor = page.locator('.ProseMirror');
  try {
    await page.goto(`/notes/${note.id}`);
    // A click on the formula puts the cursor at the end of its code.
    await editor.locator('.mermaid-diagram .katex-html').click();
    await page.keyboard.type(' \\\\\nb');
    await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('$$\na \\\\\nb\n$$');

    await box.api.patch('/api/me', { data: { plan: 'pro' } });
    await page.reload();
    await cursorAtEnd(editor, `Formules ${box.prefix}`);
    await page.keyboard.press('Enter');
    await page.keyboard.type('/');
    await page.getByRole('menuitem', { name: 'Formule LaTeX' }).click();
    // Tiptap's focus() waits for the next frame: a key typed before goes to the closing menu.
    await expect(editor).toBeFocused();
    await page.keyboard.type('x^2');

    await cursorAtEnd(editor, `Formules ${box.prefix}`);
    await page.keyboard.press('Enter');
    await page.keyboard.type('/');
    await page.getByRole('menuitem', { name: 'Diagramme Mermaid' }).click();
    // Tiptap's focus() waits for the next frame: a key typed before goes to the closing menu.
    await expect(editor).toBeFocused();
    await page.keyboard.type('graph TD\nA --> B');
    await expect.poll(() => box.content(note.id), { timeout: 5000 }).toContain('```mermaid\ngraph TD\nA --> B\n```');
    expect(await box.content(note.id)).toContain('$$\nx^2\n$$');
  } finally {
    await box.api.patch('/api/me', { data: { plan: 'base' } });
  }
});

// On a slow network the import shows what it sent, and Cancel stops the upload itself, leaving nothing behind.
test('a slow import shows its progress and stops on cancel', async ({ page }) => {
  await page.goto('/settings');
  const cdp = await page.context().newCDPSession(page);
  await cdp.send('Network.emulateNetworkConditions', {
    offline: false,
    latency: 50,
    uploadThroughput: 64 * 1024,
    downloadThroughput: -1,
  });
  // 1 MB of a note no zip squeezes: 16 s at that speed.
  const note = test.info().outputPath(`Lente ${box.prefix}.md`);
  await writeFile(note, `# Lente\n\n${Array.from({ length: 1 << 20 }, () => Math.random().toString(36)[2]).join('')}`);
  await importFiles(page, note);

  const dialog = page.getByRole('dialog');
  await expect(dialog.getByRole('status')).toContainText(/Envoi : [\d,]+\s(ko|Mo) sur 1\sMo/);
  await dialog.getByRole('button', { name: 'Annuler' }).click();
  await expect(page.getByText("Import annulé : rien n'a été importé.", { exact: true })).toBeVisible();
  await cdp.send('Network.emulateNetworkConditions', {
    offline: false,
    latency: 0,
    uploadThroughput: -1,
    downloadThroughput: -1,
  });
  const search = await (await box.api.get('/api/search', { params: { q: `Lente ${box.prefix}` } })).json();
  expect(search).toHaveLength(0);
});

// A note's tile shows the start of its text, formatted, with Ultra, its icon without it or once turned off in the appearance.
test('the Pro mode shows the start of the notes in their tiles, turned off in the settings', async ({ page }) => {
  await box.note(`# Aperçu ${box.prefix}\n\nDébut du texte\n\n- **point**`);
  const tile = page.getByRole('main').getByRole('link', { name: new RegExp(`Aperçu ${box.prefix}`) });
  const before = await (await box.api.get('/api/me')).json();
  try {
    await box.api.patch('/api/me', { data: { view: 'grid' } });
    await page.goto(`/folders/${box.folder.id}`);
    await expect(tile).toBeVisible();
    await expect(tile).not.toContainText('Début du texte');

    await box.api.patch('/api/me', { data: { plan: 'pro' } });
    await page.reload();
    await expect(tile).toContainText('Début du texte');
    // Drawn like the note, not its markdown.
    await expect(tile.locator('li strong')).toHaveText('point');

    await page.goto('/settings/appearance');
    await page.getByRole('switch', { name: 'Aperçu des notes' }).click();
    await expect.poll(async () => (await (await box.api.get('/api/me')).json()).note_previews).toBe(false);
    await page.goto(`/folders/${box.folder.id}`);
    await expect(tile).toBeVisible();
    await expect(tile).not.toContainText('Début du texte');
  } finally {
    await box.api.patch('/api/me', { data: { plan: before.plan, view: before.view, note_previews: true } });
  }
});

// The lines of the graph's hovered square, an Ultra setting in Appearance: a main switch, then one per kind, off while
// it is off; hidden for the other plans.
test('the graph lines are chosen in Appearance', async ({ page }) => {
  const before = await (await box.api.get('/api/me')).json();
  const me = async () => (await box.api.get('/api/me')).json();
  try {
    await box.api.patch('/api/me', { data: { plan: 'pro' } });
    await page.goto('/settings/appearance');
    await expect(page.getByText('Clair, sombre, ou celui du système.')).toBeVisible();
    await expect(page.getByRole('switch', { name: 'Montrer les liens au survol' })).toHaveCount(0);
    await box.api.patch('/api/me', {
      data: { plan: 'ultra', graph_links: true, graph_note_links: true, graph_tag_links: true, graph_tags: true },
    });
    await page.goto('/settings/appearance');
    await page.getByRole('switch', { name: 'Afficher tous les tags' }).click();
    await expect.poll(async () => (await me()).graph_tags).toBe(false);
    await page.getByRole('switch', { name: 'Liens vers les tags' }).click();
    await expect.poll(async () => (await me()).graph_tag_links).toBe(false);
    await page.getByRole('switch', { name: 'Montrer les liens au survol' }).click();
    await expect.poll(async () => (await me()).graph_links).toBe(false);
    await expect(page.getByRole('switch', { name: 'Liens entre notes' })).toBeDisabled();
    await expect(page.getByRole('switch', { name: 'Liens entre notes' })).toBeChecked();
  } finally {
    await box.api.patch('/api/me', {
      data: {
        plan: before.plan,
        graph_links: before.graph_links,
        graph_note_links: before.graph_note_links,
        graph_tag_links: before.graph_tag_links,
        graph_tags: before.graph_tags,
      },
    });
  }
});
