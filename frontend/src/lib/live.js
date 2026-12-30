// What every page needs to know about the server: the recordings, kept up to date, and
// which services can be used.
import { get, writable } from 'svelte/store';
import { env } from '$env/dynamic/public';
import { toListItem, STATUS } from './recordings';
import { currentTranscription, loadingTranscriptions, transcriptions } from './stores';
import { CLIENT_API_HOST, CLIENT_WS_HOST } from './utils';

const CHECK_INTERVAL = 30000;
const RECONNECT_DELAY = 1000;

export const serviceAvailable = writable(true); // the transcription service
export const languages = writable([]); // of the translation service, empty without one

export async function loadTranscriptions() {
	try {
		const res = await fetch(`${CLIENT_API_HOST}/api/list-transcriptions`);
		if (!res.ok) throw new Error(`Error: ${res.status}`);
		transcriptions.set((await res.json()) ?? []);
	} catch (err) {
		console.warn('Could not load the recordings:', err);
	} finally {
		loadingTranscriptions.set(false);
	}
}

export async function checkService() {
	try {
		const res = await fetch(`${CLIENT_API_HOST}/api/status`);
		serviceAvailable.set(res.ok && (await res.json()).status === 'ok');
	} catch (err) {
		serviceAvailable.set(false);
	}
}

async function loadLanguages() {
	try {
		const found = await (await fetch(`${env.PUBLIC_TRANSLATION_API_HOST ?? ''}/languages`)).json();
		languages.set(Array.isArray(found) ? found : []);
	} catch (err) {
		languages.set([]);
	}
}

function receive(update) {
	transcriptions.update((list) => {
		const index = list.findIndex((tr) => tr.id === update.id);
		if (index < 0) return [...list, toListItem(update)];
		return list.map((tr, i) => (i === index ? toListItem(update, tr) : tr));
	});
	// The page of a recording only follows when it was transcribed or translated: anything
	// else was changed on that page itself.
	const open = get(currentTranscription);
	if (open?.id !== update.id || open.status === update.status) return;
	if (open.status >= STATUS.done) {
		// What is being edited stays; only a finished translation is added.
		const known = new Set(open.translations.map((t) => t.targetLanguage));
		const added = (update.translations ?? []).filter((t) => !known.has(t.targetLanguage));
		currentTranscription.set({
			...open,
			status: update.status,
			translations: [...open.translations, ...added]
		});
		return;
	}
	currentTranscription.set(update);
}

// Starts following the server. Returns a function that stops it.
export function follow() {
	let socket;
	let reconnect;
	let stopped = false;

	function connect() {
		const scheme = window.location.protocol === 'https:' ? 'wss:' : 'ws:';
		socket = new WebSocket(`${scheme}//${CLIENT_WS_HOST || window.location.host}/ws/transcriptions`);
		socket.onmessage = (event) => receive(JSON.parse(event.data));
		socket.onclose = () => {
			if (stopped) return;
			// Something may have changed in the meantime.
			reconnect = setTimeout(() => {
				connect();
				loadTranscriptions();
			}, RECONNECT_DELAY);
		};
	}

	connect();
	loadTranscriptions();
	loadLanguages();
	checkService();
	const timer = setInterval(checkService, CHECK_INTERVAL);
	return () => {
		stopped = true;
		clearInterval(timer);
		clearTimeout(reconnect);
		socket.close(1000);
	};
}
