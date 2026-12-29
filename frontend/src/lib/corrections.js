// Correcting words in the text of a transcription. Positions are UTF-16 offsets into
// `segment.text`, as JavaScript counts them.

const LETTER = '[\\p{L}\\p{N}\\p{M}]';

// Finds where each recorded correction is in the segment's text. Edits move them, so the
// nearest place with the corrected term is taken: [{start, end, from, to}].
export function findCorrections(segment) {
	const text = segment.text ?? '';
	const found = [];
	let from = 0;
	for (const correction of segment.corrections ?? []) {
		let best = -1;
		for (
			let at = text.indexOf(correction.to, from);
			at !== -1;
			at = text.indexOf(correction.to, at + 1)
		) {
			if (best === -1 || Math.abs(at - correction.start) < Math.abs(best - correction.start))
				best = at;
		}
		if (best === -1) continue;
		from = best + correction.to.length;
		found.push({ start: best, end: from, from: correction.from, to: correction.to });
	}
	return found;
}

// Finds a word or phrase wherever it stands on its own, in upper or lower case:
// [{index, start, end}], with the index of the segment.
export function findPlaces(segments, phrase) {
	const words = phrase.trim().split(/\s+/).filter(Boolean);
	if (!words.length) return [];
	const pattern = words.map((word) => word.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')).join('\\s+');
	const regex = new RegExp(`(?<!${LETTER})${pattern}(?!${LETTER})`, 'giu');
	return segments.flatMap((segment, index) =>
		[...(segment.text ?? '').matchAll(regex)].map((match) => ({
			index,
			start: match.index,
			end: match.index + match[0].length
		}))
	);
}

// Replaces places in one segment: [{start, end, to}], not overlapping. Returns the new
// text and its corrections, which remember what the speech recognition wrote.
export function replaceInSegment(segment, places) {
	const old = segment.text ?? '';
	const before = findCorrections(segment);
	const corrections = [];
	let text = '';
	let done = 0;
	// Keeps the corrections of the part that is copied unchanged.
	const copy = (end) => {
		for (const c of before) {
			if (c.start >= done && c.end <= end) {
				corrections.push({ from: c.from, to: c.to, start: c.start - done + text.length });
			}
		}
		text += old.slice(done, end);
	};
	for (const place of [...places].sort((a, b) => a.start - b.start)) {
		copy(place.start);
		const earlier = before.find((c) => c.start === place.start && c.end === place.end);
		const from = earlier?.from ?? old.slice(place.start, place.end);
		if (place.to && from !== place.to) corrections.push({ from, to: place.to, start: text.length });
		text += place.to;
		done = place.end;
		// Removed words leave only one of the spaces around them.
		if (!place.to && old[done] === ' ' && /(^| )$/.test(text)) done++;
	}
	copy(old.length);
	return { text, corrections };
}

// The changes to send to the backend for replacing places: [{index, start, end, to}].
export function buildChanges(segments, places) {
	return [...new Set(places.map((place) => place.index))]
		.map((index) => {
			const segment = segments[index];
			const { text, corrections } = replaceInSegment(
				segment,
				places.filter((place) => place.index === index)
			);
			return { index, start: segment.start, was: segment.text, text, corrections };
		})
		.filter((change) => change.text !== change.was);
}

// The changes that take others back, given the segments from before them.
export const revertChanges = (segments, changes) =>
	changes.map(({ index, start, was, text }) => ({
		index,
		start,
		was: text,
		text: was,
		corrections: segments[index].corrections ?? []
	}));

// Where in the turns a place is: {turn, start, end}, or null if no turn shows it.
export function placeInTurns(turns, place) {
	for (let turn = 0; turn < turns.length; turn++) {
		const part = turns[turn].parts.find((p) => p.index === place.index);
		if (part) return { turn, start: place.start + part.shift, end: place.end + part.shift };
	}
	return null;
}

// The reverse: the places in the segments that a range of a turn's text covers.
export function placesInSegments(turn, start, end) {
	return turn.parts
		.map((part) => ({
			index: part.index,
			start: Math.max(start, part.start) - part.shift,
			end: Math.min(end, part.end) - part.shift
		}))
		.filter((place) => place.start < place.end);
}

// Widens a selection to whole words, without spaces and punctuation around it. Returns
// null if there is no word in it.
export function wholeWords(text, start, end) {
	const letter = new RegExp(LETTER, 'u');
	while (start < end && !letter.test(text[start])) start++;
	while (end > start && !letter.test(text[end - 1])) end--;
	if (start === end) return null;
	while (start > 0 && letter.test(text[start - 1])) start--;
	while (end < text.length && letter.test(text[end])) end++;
	return { start, end };
}

// The stretch of the recording to play for hearing a place: {from, to} in seconds.
export function passageOfPlace(segment, place) {
	const bare = (word) => word.toLowerCase().replace(/[^\p{L}\p{N}]/gu, '');
	const words = segment.words ?? [];
	const tokens = [...segment.text.matchAll(/\S+/g)];
	const at = tokens.findIndex((t) => t.index + t[0].length > place.start);
	const last = tokens.filter((t) => t.index < place.end).length - 1;
	let first = null;
	let end = null;
	if (words.length === tokens.length && at >= 0) {
		// Corrected words are spelled differently, but still are the same number.
		first = words[at];
		end = words[last];
	} else if (at >= 0) {
		const same = (list, text) => list.filter((w) => bare(text(w)) === bare(tokens[at][0]));
		const heard = same(words, (w) => w.word);
		const nth = same(tokens.slice(0, at), (t) => t[0]).length;
		if (heard.length === same(tokens, (t) => t[0]).length) first = end = heard[nth];
	}
	if (first && end)
		return { from: Math.max(0, first.start - 1.2), to: Math.max(first.end, end.end) + 0.8 };
	// Unknown: estimated from where the place is in the text, with more around it
	const share = place.start / Math.max(1, segment.text.length);
	const guess = segment.start + (segment.end - segment.start) * share;
	return { from: Math.max(0, segment.start - 0.5, guess - 3), to: guess + 4 };
}
