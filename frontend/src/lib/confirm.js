import { writable } from 'svelte/store';

// The question that is being asked, see ConfirmDialog.
export const question = writable(null);

// Asks the user something. Resolves to 'yes', 'no' if there is such a button, or null
// when they close the dialog. {title, text, yes, no, danger}
export const ask = (options) =>
	new Promise((resolve) => question.set({ ...options, answer: resolve }));
