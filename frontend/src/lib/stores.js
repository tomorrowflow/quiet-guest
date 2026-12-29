import { writable } from 'svelte/store';

// contains all transcriptions
export const transcriptions = writable([]);

// contains the current editing transcription
export const currentTranscription = writable();

// Upload progress and status
export const uploadProgress = writable(0);

// editor settings
export let editorSettings = writable({
    autosave: false,
    autosaveInterval: 30000,
    seekOnClick: true,
});

// Video player settings
export const currentVideoPlayerTime = writable(0);

export const currentPage = writable(1)

export const loadingTranscriptions = writable(true)
// transcription the user asked to delete, awaiting confirmation (see ModalConfirmDelete)
export const pendingDelete = writable(null)

// Whether the editor has changes that are not saved yet
export const editorDirty = writable(false);

// The dialog that is open on top of any page: {name, tr}, see routes/+layout.svelte
export const dialog = writable(null);
