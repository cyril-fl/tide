import type { NoteFile, User } from '~/types/items';

/** The account's avatar: its address, and the upload or removal that changes it. */
export function useAvatar() {
  const api = useApi();
  const toast = useToast();
  const { t } = useI18n();
  const patchMe = usePatchMe();
  const me = useNuxtData<User>('me').data;
  const baseURL = useRuntimeConfig().public.apiBase;

  const src = computed(() => (me.value?.avatar ? imageSrc(`/api/files/${me.value.avatar}`, baseURL) : undefined));
  const uploading = ref(false);
  // Emptied after each upload, which empties UFileUpload's input: the same file can be picked again.
  const file = ref<File | null>(null);

  async function change(picked: File | null | undefined) {
    if (!picked) return;
    uploading.value = true;
    try {
      // A file the browser cannot decode fails here, silently: the API's own errors are already told by useApi().
      const image = await square(picked, 256).catch(() => null);
      if (!image) {
        toast.add({ title: t('note.imageFailed', { name: picked.name }), color: 'error' });
        return;
      }
      const name = `avatar.${image.type === 'image/webp' ? 'webp' : 'png'}`;
      const saved = await api<NoteFile>('/api/files', { method: 'POST', body: image, query: { name } });
      await patchMe({ avatar: saved.id });
    } finally {
      uploading.value = false;
      file.value = null;
    }
  }

  const remove = () => patchMe({ avatar: '' });

  return { src, uploading, file, change, remove };
}

// square crops the image to its centered square and scales it to size: a phone photo of several MB becomes a few KB.
// An animated GIF keeps its first frame.
async function square(file: File, size: number): Promise<Blob> {
  const bitmap = await createImageBitmap(file);
  const side = Math.min(bitmap.width, bitmap.height);
  const canvas = document.createElement('canvas');
  canvas.width = canvas.height = Math.min(side, size);
  canvas
    .getContext('2d')!
    .drawImage(
      bitmap,
      (bitmap.width - side) / 2,
      (bitmap.height - side) / 2,
      side,
      side,
      0,
      0,
      canvas.width,
      canvas.height,
    );
  bitmap.close();
  // A browser that cannot encode WebP gives a PNG.
  return new Promise((resolve, reject) =>
    canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new Error('canvas.toBlob'))), 'image/webp', 0.9),
  );
}
