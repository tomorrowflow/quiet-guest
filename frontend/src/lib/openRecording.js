import { error } from '@sveltejs/kit';
import { currentTranscription, currentVideoPlayerTime } from './stores';
import { CLIENT_API_HOST } from './utils';

// Loads a recording with its texts, for the pages that read and edit it.
export async function loadRecording(id) {
	const res = await fetch(`${CLIENT_API_HOST}/api/transcriptions/${id}`);
	if (!res.ok) throw error(res.status, await res.text());
	const recording = await res.json();
	if (!recording?.id) throw error(404, 'Not found');
	return { recording };
}

let openId = null;

// The player keeps its position between reading and editing the same recording.
export function showRecording(recording) {
	if (recording.id !== openId) currentVideoPlayerTime.set(0);
	openId = recording.id;
	currentTranscription.set(recording);
}
