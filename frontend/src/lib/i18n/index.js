import { browser } from '$app/environment';
import { init, locale, register } from 'svelte-i18n';

const defaultLocale = 'en';
export const supportedLocales = ['en', 'es', 'it', 'fr', 'pt'];

register('en', () => import('./locales/en.json'));
register('es', () => import('./locales/es.json'));
register('it', () => import('./locales/it.json'));
register('fr', () => import('./locales/fr.json'));
register('pt', () => import('./locales/pt.json'));

// Picks the chosen locale, or else that of the browser, falling back to the default.
function getInitialLocale() {
	if (!browser) return defaultLocale;

	try {
		const chosen = localStorage.getItem('locale');
		if (supportedLocales.includes(chosen)) return chosen;
	} catch (e) {
		/* not allowed to store anything */
	}

	const navLocale = window.navigator.language?.split('-')[0];
	if (navLocale && supportedLocales.includes(navLocale)) return navLocale;

	return defaultLocale;
}

init({
	fallbackLocale: defaultLocale,
	initialLocale: getInitialLocale()
});

export function chooseLocale(value) {
	locale.set(value);
	try {
		localStorage.setItem('locale', value);
	} catch (e) {
		/* not allowed to store anything */
	}
}
