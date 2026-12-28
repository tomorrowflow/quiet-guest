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
