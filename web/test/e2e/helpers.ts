import { execFileSync } from 'node:child_process';
import { expect, request, type APIRequestContext, type Locator } from '@playwright/test';
import type { Editor } from '@tiptap/core';
import { API, APP, SESSION } from '../../playwright.config';

/** A folder of notes made through the API for one test, deleted for good afterwards: titles are unique per run. */
export async function sandbox() {
  const api: APIRequestContext = await request.newContext({
    baseURL: API,
    extraHTTPHeaders: { Origin: APP },
    storageState: SESSION,
  });
  const prefix = `e2e-${Date.now()}`;
  const folder = await (await api.post('/api/folders', { data: { title: prefix } })).json();

  return {
    api,
    prefix,
    folder,
    async note(content: string) {
      const response = await api.post('/api/notes', { data: { content, parent_id: folder.id } });
      return (await response.json()) as { id: string; title: string };
    },
    /** Many notes, 25 requests at a time: a folder bigger than a page of the web app. */
    async notes(contents: string[]) {
      for (let start = 0; start < contents.length; start += 25)
        await Promise.all(
          contents
            .slice(start, start + 25)
            .map((content) => api.post('/api/notes', { data: { content, parent_id: folder.id } })),
        );
    },
    async content(id: string) {
      return ((await (await api.get(`/api/notes/${id}`)).json()) as { content: string }).content;
    },
    /** Leaves nothing behind, not even in the trash. */
    async dispose() {
      await api.delete(`/api/folders/${folder.id}`);
      await api.delete(`/api/trash/${folder.id}`);
      await api.dispose();
    },
  };
}

/**
 * An account of its own, for what would break the run's account: a real purge, a password change, another account's
 * data; login.ts makes the run's account with it too. Made by the CLI in the API's container, deleted for good with its
 * data afterwards. The pid in the name keeps two runs started in the same millisecond apart.
 * TODO: needs the containers of `make up` (note-api, note-postgres), give the API an admin route if E2E_API ever points elsewhere.
 */
export async function throwaway() {
  const name = `e2e-${process.pid}-${Date.now()}`;
  const password = 'throwaway-password';
  // TODO: every tide-server command runs createschema, whose DDL can deadlock with the queries of a concurrent run;
  // retried here until the server takes a lock around it.
  for (let attempt = 1; ; attempt++) {
    try {
      execFileSync('docker', ['exec', '-i', 'note-api', '/tide-server', 'user', 'add', name, '--password-stdin'], {
        input: `${password}\n`,
        stdio: 'pipe',
      });
      break;
    } catch (error) {
      if (attempt === 5 || !String((error as { stderr?: Buffer }).stderr).includes('deadlock detected')) throw error;
    }
  }

  const api = await request.newContext({ baseURL: API, extraHTTPHeaders: { Origin: APP } });
  const login = await api.post('/api/login', { data: { name, password } });
  if (!login.ok()) throw new Error(`throwaway login: ${login.status()} ${await login.text()}`);

  return {
    name,
    password,
    api,
    storageState: await api.storageState(),
    async dispose() {
      await api.dispose();
      // The users FKs cascade to the items, tags, files and sessions of the account.
      execFileSync(
        'docker',
        [
          'exec',
          '-i',
          'note-postgres',
          'sh',
          '-c',
          `psql -q -v ON_ERROR_STOP=1 -v name=${name} -U "$POSTGRES_USER" "$POSTGRES_DB"`,
        ],
        {
          input: "DELETE FROM users WHERE name = :'name'",
        },
      );
    },
  };
}

/** Deletes the throwaway accounts a killed run left, older than any run: a run's own goes in its teardown. */
export function dropStrayAccounts() {
  execFileSync(
    'docker',
    ['exec', '-i', 'note-postgres', 'sh', '-c', 'psql -q -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" "$POSTGRES_DB"'],
    {
      input: "DELETE FROM users WHERE name ~ '^e2e-[0-9]+-[0-9]+$' AND created_at < now() - interval '1 hour'",
    },
  );
}

/**
 * Puts the cursor at the end of the note, or of the first block holding `text`, through the editor itself: Cmd+End
 * does nothing on macOS, and a key sent right after a click lands where ProseMirror's old selection was.
 */
export async function cursorAtEnd(editor: Locator, text?: string) {
  await editor.evaluate((element, text) => {
    const tiptap = (element as { editor?: Editor } & HTMLElement).editor!;
    let end: number | 'end' = 'end';
    let found = !text;
    tiptap.state.doc.descendants((node, pos) => {
      if (found || !node.isTextblock || !node.textContent.includes(text!)) return !found;
      end = pos + node.nodeSize - 1;
      found = true;
      return false;
    });
    if (!found) throw new Error(`cursorAtEnd: no block holds ${text}`);
    tiptap.commands.focus(end);
  }, text);
  // The focus command gives the focus on the next frame.
  await expect(editor).toBeFocused();
}

/**
 * The text of the source mode: CodeMirror draws one div per line, so it has no value to read like a textarea.
 * TODO: only the lines on screen are in the DOM, enough for the short notes of the tests; read the state if a long note is checked.
 */
export async function sourceText(source: Locator) {
  const lines = await source.locator('.cm-line').allInnerTexts();
  return lines.map((line) => line.replace(/\n$/, '')).join('\n');
}
