import { redirect } from '@sveltejs/kit';

// The dictionary was called glossary, and may be bookmarked.
export function load() {
	throw redirect(308, '/dictionary');
}
