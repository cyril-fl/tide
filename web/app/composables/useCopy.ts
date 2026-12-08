/**
 * Writes the text to the clipboard, over plain HTTP too, and says whether it got there.
 * Not VueUse's useClipboard: its `legacy` fallback says copied even when the browser refused.
 */
export async function copyText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    // No clipboard outside a secure context: the copy command still fires its event, which takes the text.
    let copied = false;
    const fill = (event: ClipboardEvent) => {
      event.clipboardData?.setData('text/plain', text);
      event.preventDefault();
      copied = true;
    };
    document.addEventListener('copy', fill);
    document.execCommand('copy');
    document.removeEventListener('copy', fill);
    return copied;
  }
}

/** Copies and says so. Where the browser refuses, no toast: the value stays readable in its field. */
export function useCopy() {
  const toast = useToast();
  return async (text: string, done: string) => {
    if (await copyText(text)) toast.add({ title: done, color: 'success' });
  };
}
