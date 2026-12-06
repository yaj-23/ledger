import {createHash} from 'node:crypto'
import { defineConfig, type Plugin } from 'vite'
import react from '@vitejs/plugin-react'
import {viewerHeaders, viewerMetaCSP} from './deployment/viewer-security.mjs'

// Cache only the built application shell, never imported snapshots or API responses.
function offlineShell():Plugin {
 return {name:'offline-shell',transformIndexHtml(html){
  return html.replace(/<meta http-equiv="Content-Security-Policy"[^>]*>/,`<meta http-equiv="Content-Security-Policy" content="${viewerMetaCSP}" />`)
 },generateBundle(_options,bundle){
  for(const item of Object.values(bundle))if(item.type==='chunk')for(const id of Object.keys(item.modules)){
   if(/(?:\/tests?\/|\.test\.|\/internal\/|\/ios\/|\/web\/src\/main\.tsx|\/react-plaid-link\/)/.test(id))this.error('Non-viewer code detected in the public build.')
  }
  const assets=Object.keys(bundle).map(name=>'/'+name).filter(name=>/\.(js|css|html)$/.test(name))
  const files=JSON.stringify([...new Set(['/', '/index.html', '/manifest.webmanifest', ...assets])])
  const hash=createHash('sha256')
  for(const name of assets.slice().sort()){const asset=bundle[name.slice(1)];hash.update(name);hash.update(asset.type==='chunk'?asset.code:asset.source)}
  const version=hash.digest('hex').slice(0,24)
  // Exact shell URLs only. Never activate a new release over an unlocked tab.
  this.emitFile({type:'asset',fileName:'sw.js',source:`const CACHE='ledger-viewer-${version}';const SHELL=${files};self.addEventListener('install',event=>event.waitUntil(caches.open(CACHE).then(cache=>cache.addAll(SHELL))));self.addEventListener('activate',event=>event.waitUntil(caches.keys().then(keys=>Promise.all(keys.filter(key=>key.startsWith('ledger-viewer-')&&key!==CACHE).map(key=>caches.delete(key))))));self.addEventListener('fetch',event=>{const url=new URL(event.request.url);if(event.request.method!=='GET'||url.origin!==self.location.origin||url.search||!SHELL.includes(url.pathname))return;event.respondWith(caches.open(CACHE).then(cache=>cache.match(event.request)).then(found=>found||fetch(event.request)));});`})
  this.emitFile({type:'asset',fileName:'_headers',source:'/*\n'+Object.entries(viewerHeaders).map(([key,value])=>`  ${key}: ${value}`).join('\n')+'\n'})
 }}
}
export default defineConfig({plugins:[react(),offlineShell()],root:'viewer',preview:{host:'127.0.0.1',port:8788,strictPort:true,headers:viewerHeaders},build:{outDir:'../viewer-dist',emptyOutDir:true,sourcemap:false}})
