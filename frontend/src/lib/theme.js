import { writable } from 'svelte/store';
import { browser } from '$app/environment';

export const THEMES = ['system', 'light', 'dark'];

const prefersDark = browser ? window.matchMedia('(prefers-color-scheme: dark)') : null;

function getInitial() {
	if (!browser) return 'system';
	try {
		const stored = localStorage.getItem('theme');
		if (THEMES.includes(stored)) return stored;
	} catch (e) {
		/* not allowed to read anything */
	}
	return 'system';
}

// app.html does the same before the first paint.
function apply(value) {
	const dark = value === 'dark' || (value === 'system' && prefersDark.matches);
	document.documentElement.classList.toggle('dark', dark);
}

export const theme = writable(getInitial());

if (browser) {
	let current;
	theme.subscribe((value) => {
		current = value;
		apply(value);
		try {
			localStorage.setItem('theme', value);
		} catch (e) {
			/* not allowed to store anything */
		}
	});
	prefersDark.addEventListener('change', () => apply(current));
}
