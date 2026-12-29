import { loadRecording } from '$lib/openRecording';

/** @type {import('./$types').PageLoad} */
export const load = ({ params }) => loadRecording(params.id);
