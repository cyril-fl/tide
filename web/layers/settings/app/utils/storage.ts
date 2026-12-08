/** The kinds of files the Storage settings sum up: a zip holds the Office documents, so it is a document. */
export const fileKinds = ['images', 'documents', 'audio', 'video'] as const;
export type FileKind = (typeof fileKinds)[number];

export const fileKind = (contentType: string): FileKind =>
  contentType.startsWith('image/')
    ? 'images'
    : contentType.startsWith('video/')
      ? 'video'
      : contentType.startsWith('audio/') || contentType === 'application/ogg'
        ? 'audio'
        : 'documents';
