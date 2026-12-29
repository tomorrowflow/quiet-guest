// What the pages show of a recording. The server sends the list without texts; changes
// arrive as complete transcriptions, which toListItem brings into the same form.

export const STATUS = { failed: -1, pending: 0, running: 1, done: 2, translating: 3 };

const MEDIA_FILE = /\.(mp3|m4a|wav|aac|ogg|oga|flac|opus|wma|mp4|m4v|mov|mkv|webm|avi)$/i;

export function recordingTitle(tr) {
	const name = tr.fileName?.split('_WHSHPR_')[1] || tr.fileName;
	return name ? name.replace(MEDIA_FILE, '') : tr.sourceUrl || tr.id;
}

// An id starts with the time at which it was made.
export const idDate = (id) => new Date(parseInt(id.slice(0, 8), 16) * 1000);

export const recordingDate = (tr) => (tr.recordedAt ? new Date(tr.recordedAt) : idDate(tr.id));

// `before` is the item that is replaced: some of it is not part of a transcription.
export function toListItem(tr, before = null) {
	if (!tr.result) return tr;
	const { result, summary, translations, ...item } = tr;
	const labels = (result.segments ?? []).map((segment) => segment.speaker).filter(Boolean);
	return {
		...before,
		...item,
		translations: (translations ?? []).map(({ targetLanguage }) => ({ targetLanguage })),
		duration: result.duration || before?.duration || 0,
		meeting: before?.meeting || !!tr.recordedAt || !!tr.suggestedNames,
		needsNames:
			tr.status === STATUS.done &&
			!!tr.diarize &&
			(!labels.length || labels.some((label) => !tr.speakerNames?.[label]?.trim())),
		overview: summary?.overview ?? before?.overview ?? '',
		openTasks: summary
			? summary.actionItems.filter((task) => !task.done).length
			: before?.openTasks ?? 0
	};
}

// The translation key, under `recordings.state`, of what is going on with a recording.
export function recordingState(tr) {
	if (tr.status < 0) return 'failed';
	if (tr.status === STATUS.pending) return 'pending';
	if (tr.status === STATUS.translating) return 'translating';
	if (tr.status === STATUS.running) {
		if (tr.downloadingModel) return 'model';
		if (tr.diarizing) return 'speakers';
		return tr.progress > 0 ? 'running' : 'starting';
	}
	if (tr.overview) return 'summary';
	return tr.needsNames ? 'names' : 'ready';
}
