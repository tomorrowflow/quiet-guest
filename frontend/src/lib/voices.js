import { CLIENT_API_HOST } from './utils';

// The people whose voices are recognized: {enabled, voices}. `path` and `options` change
// something first. See backend/api/voices.go.
export async function voiceRequest(path = '', options = {}) {
	const res = await fetch(`${CLIENT_API_HOST}/api/voices${path}`, options);
	if (!res.ok) throw new Error(await res.text());
	return res.json();
}

export const sameName = (a, b) => (a ?? '').trim().toLowerCase() === (b ?? '').trim().toLowerCase();
