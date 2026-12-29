<script>
	import Editor from '$lib/components/Editor.svelte';
	import { showRecording } from '$lib/openRecording';
	import { recordingTitle } from '$lib/recordings';
	import { currentTranscription } from '$lib/stores';

	export let data;
	$: showRecording(data.recording);
</script>

<svelte:head><title>{recordingTitle($currentTranscription ?? data.recording)} · Quiet Guest</title></svelte:head>

{#if $currentTranscription?.id === data.recording.id}
	<!-- Anew when the transcription is ready. -->
	{#key `${data.recording.id} ${$currentTranscription.status >= 2}`}<Editor />{/key}
{/if}
