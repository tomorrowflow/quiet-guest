// Finding words in transcripts. The search across all of them runs on the server and has
// to follow the same rules, see backend/search/search.go.
import { CLIENT_API_HOST } from './utils';

const MIN_TERM = 2; // characters; at least one term must be this long

// Makes text comparable: lowercase, without accents, ß as ss. at[i] is the position in
// the text that the folded character i comes from.
export function fold(text) {
	let folded = '';
	const at = [];
	let position = 0;
	for (const char of text) {
		let plain = char;
		if (char === 'ß' || char === 'ẞ') plain = 'ss';
		else if (char === '’' || char === '‘') plain = "'";
		else if (char === '\u00a0' || char === '\u202f') plain = ' ';
		else if (char > '\u007f') plain = char.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();
		else plain = char.toLowerCase();
		folded += plain;
		for (let i = 0; i < plain.length; i++) at.push(position);
		position += char.length;
	}
	return { folded, at, length: text.length };
}

// Splits a query into words and "quoted phrases"; empty if it is too short to search for.
export function searchTerms(query) {
	const { folded } = fold(query.replace(/[“”„«»]/g, '"'));
	const terms = folded.split('"').flatMap((part, i) => {
		const words = part.split(/\s+/).filter(Boolean);
		return i % 2 && words.length ? [words.join(' ')] : words;
	});
	return terms.some((term) => [...term].length >= MIN_TERM) ? terms : [];
}

export const containsAll = (foldedText, terms) =>
	terms.length > 0 && terms.every((term) => foldedText.folded.includes(term));

// Every place of any of the terms in a text: [{start, end}]
export function findHits(text, terms) {
	if (!terms.length) return [];
	const { folded, at, length } = fold(text);
	return terms.flatMap((term) => {
		const hits = [];
		for (let i = folded.indexOf(term); i !== -1; i = folded.indexOf(term, i + term.length)) {
			hits.push({ start: at[i], end: at[i + term.length] ?? length });
		}
		return hits;
	});
}

// Cuts a text into pieces for marking the terms: [{text, hit}]
export function markHits(text, terms) {
	const pieces = [];
	let done = 0;
	for (const { start, end } of findHits(text, terms).sort((a, b) => a.start - b.start)) {
		if (end <= done) continue;
		if (start > done) pieces.push({ text: text.slice(done, start), hit: false });
		const marked = text.slice(Math.max(start, done), end);
		if (start <= done && pieces.length) pieces[pieces.length - 1].text += marked;
		else pieces.push({ text: marked, hit: true });
		done = end;
	}
	if (done < text.length) pieces.push({ text: text.slice(done), hit: false });
	return pieces;
}

// Searches all transcripts: [{id, count, passages: [{start, speaker, label, text}]}]
export async function searchTranscripts(query, signal) {
	const res = await fetch(`${CLIENT_API_HOST}/api/search?q=${encodeURIComponent(query)}`, { signal });
	if (!res.ok) throw new Error(`Error: ${res.status} ${await res.text()}`);
	return res.json();
}

// The reading view with the search filled in, at a time if one is given.
export const readerLink = (id, query, start = null) =>
	`/read/${id}?q=${encodeURIComponent(query)}${start === null ? '' : `&t=${start}`}`;
