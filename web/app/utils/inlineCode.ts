import { Code } from '@tiptap/extension-code';

// Inline code ends where it ends: kept on, Enter carried it to the next line, where ``` no longer made a code block.
// Set on the base mark because UEditor always adds its own Code.extend(), which inherits it: a second Code would duplicate the 'code' extension.
Code.config.inclusive = false;
