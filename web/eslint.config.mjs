// @ts-check
import prettier from 'eslint-config-prettier';
import withNuxt from './.nuxt/eslint.config.mjs';

// KISS as checks, like .golangci.yml for the Go: long functions, tangled functions, big files.
const size = { skipComments: true, skipBlankLines: true };

// TODO: the code past these limits when the checks came in, split file by file in #273; drop each file once fixed.
const grandfathered = {
  'max-lines': [
    'app/components/AppSidebar.vue',
    'app/components/GraphView.vue',
    'app/components/NoteEditor.vue',
    'app/components/NoteWriter.vue',
    'app/composables/useItems.ts',
    'app/composables/useNoteLinks.ts',
  ],
  'max-lines-per-function': [
    'app/components/AppSearch.vue',
    'app/composables/useApi.ts',
    'app/composables/useItems.ts',
    'app/composables/useNoteLinks.ts',
    'app/utils/linkCard.ts',
    'app/utils/noteEmbed.ts',
    'app/utils/noteImage.ts',
  ],
  complexity: ['app/components/GraphView.vue', 'app/components/NoteEditor.vue', 'app/composables/useApi.ts'],
};

// Prettier last: it turns off the rules that only fight over formatting.
export default withNuxt(
  prettier,
  {
    rules: {
      // Vue 3 has no filters: the rule reads the `|` of a TypeScript union in a template (`as string | undefined`) as one.
      'vue/no-deprecated-filter': 'off',
      'max-lines-per-function': ['error', { max: 60, ...size }],
      complexity: ['error', 20],
      // A component's <script setup> is no function: only the file size catches a component that keeps growing.
      'max-lines': ['error', { max: 300, ...size }],
    },
  },
  {
    // A composable holds a whole feature, as a component's script does: its function gets a component's room.
    files: ['app/composables/**'],
    rules: { 'max-lines-per-function': ['error', { max: 150, ...size }] },
  },
  {
    // Generated, and tests long and alike on purpose (as the Go tests).
    files: ['app/types/api.d.ts', 'test/**'],
    rules: { 'max-lines': 'off', 'max-lines-per-function': 'off', complexity: 'off' },
  },
  ...Object.entries(grandfathered).map(([rule, files]) => ({ files, rules: { [rule]: /** @type {const} */ ('off') } })),
);
