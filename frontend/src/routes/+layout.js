import { waitLocale } from 'svelte-i18n';
import '$lib/i18n';

// The language, the time zone and the settings of the user are only known in the browser.
export const ssr = false;

/** @type {import('./$types').LayoutLoad} */
export async function load() {
	// Ensure the active locale's messages are loaded before the first render.
	await waitLocale();
}
