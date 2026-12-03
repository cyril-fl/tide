import type { Directive } from 'vue';
import type { MenuFactory } from '~/composables/useContextMenu';

declare module 'vue' {
  interface GlobalDirectives {
    vContextMenu: Directive<HTMLElement, MenuFactory>;
  }
}

// v-context-menu, read by the app's one menu (AppContextMenu).
export default defineNuxtPlugin((nuxtApp) => {
  nuxtApp.vueApp.directive('context-menu', contextMenuDirective);
});
