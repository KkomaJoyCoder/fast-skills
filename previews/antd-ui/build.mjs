import { mkdir, writeFile } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const directory = dirname(fileURLToPath(import.meta.url));
const root = resolve(directory, '../..');
const legacyModules = join(root, '.artifacts/legacy-node-retired/node_modules');
let esbuild;
try {
  esbuild = await import('esbuild');
} catch (error) {
  if (error.code !== 'ERR_MODULE_NOT_FOUND') throw error;
  esbuild = await import(pathToFileURL(join(legacyModules, 'esbuild/lib/main.js')));
}
const output = join(directory, 'dist');
await mkdir(output, { recursive: true });
const result = await esbuild.build({
  entryPoints: [join(directory, 'main.tsx')],
  outfile: join(output, 'app.js'),
  bundle: true,
  minify: true,
  write: false,
  format: 'iife',
  jsx: 'automatic',
  target: ['es2022'],
  nodePaths: [legacyModules],
  define: { 'process.env.NODE_ENV': '"production"' },
  legalComments: 'eof',
});
const js = result.outputFiles.find((file) => file.path.endsWith('.js')).text;
const css = result.outputFiles.find((file) => file.path.endsWith('.css')).text;
const html = `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="color-scheme" content="light"><meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data:; font-src data:; connect-src 'none'; base-uri 'none'; form-action 'none'">
<link rel="icon" href="data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 32'%3E%3Crect width='32' height='32' rx='8' fill='%2326735b'/%3E%3Cpath d='M13 20l7-7M12 17l-2 2a4 4 0 005 5l4-4M20 15l2-2a4 4 0 00-5-5l-4 4' stroke='%23f8fbf9' stroke-width='2.5' fill='none' stroke-linecap='round'/%3E%3C/svg%3E">
<title>Fast Skills · UI 预览</title><style>${css.replaceAll('</style', '<\\/style')}</style></head>
<body><div id="root"></div><script>${js.replaceAll('</script', '<\\/script')}</script></body></html>`;
await writeFile(join(output, 'index.html'), html);
console.log(
  `Built offline UI preview: ${join(output, 'index.html')} (${(Buffer.byteLength(html) / 1024).toFixed(0)} KB)`,
);
