// Renders docs/social.svg, the share image, to docs/social.png (1280 by 640, the
// size GitHub asks for). Run it after changing the drawing: npm run social
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import sharp from 'sharp';

const repo = resolve(dirname(fileURLToPath(import.meta.url)), '..', '..');
const info = await sharp(join(repo, 'docs', 'social.svg'), { density: 72 })
  .resize(1280, 640)
  .png({ compressionLevel: 9 })
  .toFile(join(repo, 'docs', 'social.png'));
console.log(`social.png: ${info.width} by ${info.height}, ${Math.round(info.size / 1024)} KiB`);
