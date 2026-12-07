import { createHash } from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { defineConfig, type Plugin } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

const pdfjsRoot = path.resolve(import.meta.dirname, 'node_modules/pdfjs-dist');
const pdfjsVersion: string = JSON.parse(fs.readFileSync(path.join(pdfjsRoot, 'package.json'), 'utf8')).version;
const pdfjsAssetPrefix = `/assets/pdfjs-${pdfjsVersion}/`;
const pdfjsAssetDirs = ['wasm', 'cmaps', 'standard_fonts', 'iccs'] as const;

const skipAsset = (name: string) => name.startsWith('LICENSE') || name.startsWith('quickjs-eval');

// Copies pdfjs-dist runtime assets (WASM image/color decoders, CMaps, standard
// fonts, ICC profiles) into dist/assets/pdfjs-<version>/ and serves them in dev.
function pdfjsAssets(): Plugin {
  const mimeByExt: Record<string, string> = {
    '.wasm': 'application/wasm',
    '.js': 'text/javascript; charset=utf-8',
    '.mjs': 'text/javascript; charset=utf-8',
  };
  return {
    name: 'bookman-pdfjs-assets',
    configureServer(server) {
      server.middlewares.use((req, res, next) => {
        const urlPath = req.url?.split('?')[0] ?? '';
        if (!urlPath.startsWith(pdfjsAssetPrefix)) return next();
        const rel = urlPath.slice(pdfjsAssetPrefix.length);
        const top = rel.split('/')[0];
        if (!(pdfjsAssetDirs as readonly string[]).includes(top)) return next();
        const filePath = path.resolve(pdfjsRoot, rel);
        if (!filePath.startsWith(path.join(pdfjsRoot, top) + path.sep)) return next();
        if (!fs.existsSync(filePath) || !fs.statSync(filePath).isFile()) return next();
        res.setHeader('Content-Type', mimeByExt[path.extname(filePath)] ?? 'application/octet-stream');
        fs.createReadStream(filePath).pipe(res);
      });
    },
    writeBundle(options) {
      const outDir = options.dir ?? path.resolve(import.meta.dirname, 'dist');
      const targetBase = path.join(outDir, `assets/pdfjs-${pdfjsVersion}`);
      for (const dir of pdfjsAssetDirs) {
        const srcDir = path.join(pdfjsRoot, dir);
        const dstDir = path.join(targetBase, dir);
        fs.mkdirSync(dstDir, { recursive: true });
        for (const entry of fs.readdirSync(srcDir)) {
          if (skipAsset(entry)) continue;
          const src = path.join(srcDir, entry);
          if (fs.statSync(src).isFile()) fs.copyFileSync(src, path.join(dstDir, entry));
        }
      }
    },
  };
}

// Emits dist/sw.js from sw.js with the list of this build's files to precache,
// and a version that changes with them (so a new deploy replaces the old cache).
function serviceWorker(): Plugin {
  return {
    name: 'bookman-service-worker',
    apply: 'build',
    generateBundle(_, bundle) {
      const src = fs.readFileSync(new URL('./sw.js', import.meta.url), 'utf8');
      const files = Object.keys(bundle).filter((f) => f !== 'index.html' && !f.endsWith('.map')).sort();
      const version = createHash('sha256').update(src).update(files.join('\n')).digest('hex').slice(0, 12);
      this.emitFile({ type: 'asset', fileName: 'sw.js', source: src.replace('self.__BUILD__', JSON.stringify({ version, files })) });
    },
  };
}

// `make dev` runs the Go server on :8080 and this dev server on :5173.
export default defineConfig({
  plugins: [svelte(), pdfjsAssets(), serviceWorker()],
  define: {
    __PDFJS_ASSET_BASE__: JSON.stringify(pdfjsAssetPrefix),
  },
  build: { outDir: 'dist', emptyOutDir: true, chunkSizeWarningLimit: 2000, target: 'es2022' },
  server: {
    proxy: { '/api': { target: process.env.BOOKMAN_API ?? 'http://localhost:8080', changeOrigin: false } },
  },
});
