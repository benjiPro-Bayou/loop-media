const SIDE = 512;

/**
 * The middle square of a picture as a small JPEG, the right way up. Phone
 * photos keep their rotation in metadata, which the server drops, and can
 * be larger than it accepts.
 */
export async function squarePhoto(file: File): Promise<Blob> {
  const img = await createImageBitmap(file, { imageOrientation: "from-image" }).catch(() => {
    throw new Error("This file could not be read as a photo. Use a JPEG, PNG or WebP picture.");
  });
  const n = Math.min(img.width, img.height);
  const canvas = document.createElement("canvas");
  canvas.width = canvas.height = Math.min(n, SIDE);
  const ctx = canvas.getContext("2d")!;
  ctx.fillStyle = "#fff"; // behind transparent pictures
  ctx.fillRect(0, 0, canvas.width, canvas.height);
  ctx.imageSmoothingQuality = "high";
  ctx.drawImage(img, (img.width - n) / 2, (img.height - n) / 2, n, n, 0, 0, canvas.width, canvas.height);
  img.close();
  return new Promise((resolve, reject) => canvas.toBlob((b) => (b ? resolve(b) : reject(new Error("The photo could not be prepared."))), "image/jpeg", 0.9));
}
