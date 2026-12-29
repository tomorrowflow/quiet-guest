import { env } from '$env/dynamic/public';
import { DEFAULT_MODEL } from './models';
import { CLIENT_API_HOST } from './utils';

export const DEFAULT_BOT_NAME = 'Quiet Guest (recording)';

export const DEVICE = env.PUBLIC_WHISHPER_PROFILE == 'gpu' ? 'cuda' : 'cpu';

export async function calendarRequest(path = '', options = {}) {
	const res = await fetch(`${CLIENT_API_HOST}/api/calendar${path}`, options);
	if (!res.ok) throw new Error(await res.text());
	return res;
}

// What is chosen in the settings for new recordings.
export const withDefaults = (settings) => ({
	category: settings?.category ?? '',
	paused: settings?.paused ?? false,
	botName: settings?.botName || DEFAULT_BOT_NAME,
	language: settings?.language || 'auto',
	modelSize: settings?.modelSize || DEFAULT_MODEL
});

export async function loadDefaults() {
	try {
		return withDefaults((await (await calendarRequest()).json()).settings);
	} catch (err) {
		console.warn('Could not load the settings:', err);
		return withDefaults(null);
	}
}
