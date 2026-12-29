import { CLIENT_API_HOST } from './utils';

const URL_GLOSSARY = `${CLIENT_API_HOST}/api/glossary`;

export const GLOSSARY_EXPORT_URL = `${URL_GLOSSARY}/export`;

// Sends a request. When the glossary is refused, the error carries the backend's
// `problem`: {code, value, term}.
async function request(path = '', options = {}) {
	const res = await fetch(URL_GLOSSARY + path, options);
	if (!res.ok) {
		const text = await res.text();
		const error = new Error(`Error: ${res.status} ${text}`);
		try {
			error.problem = JSON.parse(text);
		} catch {
			// not a refusal, but a plain error
		}
		throw error;
	}
	return res.status === 204 ? null : res.json();
}

export const getGlossary = () => request();

// Adds a term, or replaces it when it has an id. Returns the saved term.
export const saveTerm = ({ id, term, soundsLike, context }) =>
	request(id ? `/${id}` : '', {
		method: id ? 'PUT' : 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify({ term, soundsLike, context })
	});

export const deleteTerm = (id) => request(`/${id}`, { method: 'DELETE' });

// Adds the terms of a CSV file. Returns {imported, terms}.
export const importGlossary = (file) =>
	request('/import', { method: 'POST', headers: { 'Content-Type': 'text/csv' }, body: file });

// Adds a misspelling to a term, and the term itself if it is new. Returns the term.
export const learnTerm = (heard, term) => post('/learn', { heard, term });

// Stops a word from being suggested in any transcription, or undoes that.
export const ignoreWord = (word) => post('/ignore', { word });
export const unignoreWord = (word) => post('/unignore', { word });

const post = (path, body) =>
	request(path, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(body)
	});

// The unusual words of a transcription: {enabled, supported, running, error, suggestions}.
export async function getTermSuggestions(id) {
	const res = await fetch(`${CLIENT_API_HOST}/api/transcriptions/${id}/terms`);
	if (!res.ok) throw new Error(`Error: ${res.status} ${await res.text()}`);
	return res.json();
}

// Has the language model look at them, in the background.
export async function checkTermSuggestions(id) {
	const res = await fetch(`${CLIENT_API_HOST}/api/transcriptions/${id}/terms/check`, { method: 'POST' });
	if (!res.ok) throw new Error(`Error: ${res.status} ${await res.text()}`);
}

// Whether a text consists of ordinary words only.
export async function isCommon(id, text) {
	const res = await fetch(
		`${CLIENT_API_HOST}/api/transcriptions/${id}/terms/common?text=${encodeURIComponent(text)}`
	);
	if (!res.ok) throw new Error(`Error: ${res.status} ${await res.text()}`);
	return (await res.json()).common;
}

// Changes the text of single segments, see buildChanges. Returns the transcription. The
// error has the status 409 if the text is no longer the one the changes are based on.
export async function saveSegmentTexts(id, changes) {
	const res = await fetch(`${CLIENT_API_HOST}/api/transcriptions/${id}/segment-texts`, {
		method: 'PUT',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(changes)
	});
	if (!res.ok) {
		throw Object.assign(new Error(`Error: ${res.status} ${await res.text()}`), { status: res.status });
	}
	return res.json();
}
