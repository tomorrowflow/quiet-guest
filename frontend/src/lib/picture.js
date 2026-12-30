// What the guest shows in a meeting instead of a camera picture. The size is the one of
// backend/attendee.
const WIDTH = 1280;
const HEIGHT = 640;
const BACKGROUND = '#dde0e5'; // as in the standard picture
const MAX_ENLARGE = 3;

// Turns any picture the browser can open into a JPEG of the right size. Nothing is cut off.
export async function preparePicture(file) {
	const url = URL.createObjectURL(file);
	try {
		const image = new Image();
		image.src = url;
		await image.decode();
		// Some SVG files do not say how large they are.
		const width = image.naturalWidth || HEIGHT;
		const height = image.naturalHeight || HEIGHT;
		const scale = Math.min(WIDTH / width, HEIGHT / height, MAX_ENLARGE);
		const canvas = document.createElement('canvas');
		canvas.width = WIDTH;
		canvas.height = HEIGHT;
		const context = canvas.getContext('2d');
		context.fillStyle = BACKGROUND;
		context.fillRect(0, 0, WIDTH, HEIGHT);
		context.imageSmoothingQuality = 'high';
		context.drawImage(
			image,
			(WIDTH - width * scale) / 2,
			(HEIGHT - height * scale) / 2,
			width * scale,
			height * scale
		);
		return await new Promise((resolve, reject) =>
			canvas.toBlob((blob) => (blob ? resolve(blob) : reject(new Error())), 'image/jpeg', 0.92)
		);
	} finally {
		URL.revokeObjectURL(url);
	}
}
