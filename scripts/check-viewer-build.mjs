import {readdir,readFile,lstat} from 'node:fs/promises'
import {resolve,relative} from 'node:path'
import {fileURLToPath} from 'node:url'
import {viewerHeaders,viewerMetaCSP} from '../deployment/viewer-security.mjs'

export async function checkViewerBuild(directory=resolve('viewer-dist')) {
 const root=resolve(directory),files=[]
 async function walk(path){
  for(const entry of await readdir(path,{withFileTypes:true})){
   const full=resolve(path,entry.name),name=relative(root,full).replaceAll('\\','/')
   if((await lstat(full)).isSymbolicLink())throw new Error('Symlinks are not permitted in the viewer release.')
   if(entry.isDirectory()){
    if(name!=='assets')throw new Error('Unexpected directory in viewer release.')
    await walk(full)
   }else{
    if(!['index.html','manifest.webmanifest','sw.js','_headers'].includes(name)&&!/^assets\/[\w.-]+-[\w-]+\.(js|css)$/.test(name))throw new Error('Unexpected file in viewer release; publishing stopped.')
    files.push(name)
   }
  }
 }
 await walk(root)
 for(const name of ['index.html','manifest.webmanifest','sw.js','_headers'])if(!files.includes(name))throw new Error('Incomplete viewer release.')
 if(!files.some(name=>name.endsWith('.js')&&name.startsWith('assets/')))throw new Error('Viewer JavaScript is missing.')
 let bytes=0
 for(const name of files){
  const data=await readFile(resolve(root,name));bytes+=data.length
  if(/(?:access|public)-(?:production|sandbox)-[a-zA-Z0-9-]{12,}|\/api\/plaid|https:\/\/(?:sandbox|production)\.plaid\.com/.test(data.toString()))throw new Error('Bank integration material detected in viewer release.')
 }
 if(bytes>5_000_000)throw new Error('Unexpectedly large viewer release; review the added files.')
 const html=await readFile(resolve(root,'index.html'),'utf8')
 if(!html.includes(`content="${viewerMetaCSP}"`))throw new Error('Viewer HTML policy is missing or inconsistent.')
 if(/<script\b[^>]*\bsrc=["']https?:|sourceMappingURL=/.test(html))throw new Error('Unexpected remote script or source map.')
 const netlify=await readFile(resolve(root,'_headers'),'utf8')
 const vercel=JSON.parse(await readFile(new URL('../vercel.json',import.meta.url),'utf8'))
 const configured=Object.fromEntries(vercel.headers.find(h=>h.source==='/(.*)').headers.map(h=>[h.key,h.value]))
 for(const [key,value] of Object.entries(viewerHeaders))if(!netlify.includes(`  ${key}: ${value}\n`)||configured[key]!==value)throw new Error('Hosting security policies are inconsistent.')
 if(vercel.outputDirectory!=='viewer-dist')throw new Error('Incorrect public output directory.')
 return {files:files.length,bytes}
}

if(process.argv[1]&&resolve(process.argv[1])===fileURLToPath(import.meta.url)){
 try{const result=await checkViewerBuild();console.log(`Viewer release checked: ${result.files} static files, ${result.bytes} bytes.`)}
 catch{console.error('Viewer release check failed. Review output files and hosting policies before publishing.');process.exitCode=1}
}
