import {test} from 'node:test'
import assert from 'node:assert/strict'
import {mkdtemp,mkdir,writeFile,symlink,rm} from 'node:fs/promises'
import {tmpdir} from 'node:os'
import {join} from 'node:path'
import {checkViewerBuild} from './check-viewer-build.mjs'
import {viewerHeaders,viewerMetaCSP} from '../deployment/viewer-security.mjs'

async function fixture(run){
 const directory=await mkdtemp(join(tmpdir(),'ledger-viewer-release-'))
 try{
  await mkdir(join(directory,'assets'))
  await writeFile(join(directory,'index.html'),`<meta http-equiv="Content-Security-Policy" content="${viewerMetaCSP}">`)
  await writeFile(join(directory,'assets/index-test123.js'),'/* fictional application */')
  await writeFile(join(directory,'manifest.webmanifest'),'{}')
  await writeFile(join(directory,'sw.js'),'/* fictional service worker */')
  await writeFile(join(directory,'_headers'),'/*\n'+Object.entries(viewerHeaders).map(([k,v])=>`  ${k}: ${v}\n`).join(''))
  await run(directory)
 }finally{await rm(directory,{recursive:true,force:true})}
}
test('accepts the static viewer shell',()=>fixture(async directory=>{assert.equal((await checkViewerBuild(directory)).files,5)}))
test('refuses accidental snapshot files',()=>fixture(async directory=>{await writeFile(join(directory,'snapshot.json'),'{}');await assert.rejects(checkViewerBuild(directory),/Unexpected file/)}))
test('refuses source maps',()=>fixture(async directory=>{await writeFile(join(directory,'assets/index-test123.js.map'),'{}');await assert.rejects(checkViewerBuild(directory),/Unexpected file/)}))
test('refuses links to files outside the public build',()=>fixture(async directory=>{await symlink('../private-data',join(directory,'unexpected'));await assert.rejects(checkViewerBuild(directory),/Symlinks/)}))
test('refuses missing security headers',()=>fixture(async directory=>{await writeFile(join(directory,'_headers'),'');await assert.rejects(checkViewerBuild(directory),/policies/)}))
test('refuses accidental bank token literals',()=>fixture(async directory=>{await writeFile(join(directory,'assets/index-test123.js'),'const token="access-sandbox-fictional-test-value"');await assert.rejects(checkViewerBuild(directory),/Bank integration/)}))
