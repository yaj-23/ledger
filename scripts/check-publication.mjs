// Review the Git index, never the live database or Keychain. This is a guardrail,
// not a complete secret scanner; humans must still inspect staged files/history.
import {execFileSync} from 'node:child_process'

const git=(...args)=>execFileSync('git',args,{maxBuffer:10*1024*1024})
const files=git('ls-files','--stage','-z').toString().split('\0').filter(Boolean)
const fixtures=new Set(['viewer/tests/synthetic-encrypted.json','viewer/tests/demo-encrypted.json'])
const pictures=new Set(['viewer-overview.jpg','viewer-category.jpg','viewer-etransfers.jpg','viewer-mobile.jpg'].map(f=>`docs/images/${f}`))
const forbidden=/(^|\/)(?:\.env(?:\..*)?|\.npmrc|\.DS_Store|\.tools|node_modules|viewer-dist|data|xcuserdata|DerivedData|build|\.vercel|\.netlify)(?:\/|$)|\.(?:db(?:-.*)?|sqlite3?|csv|log|p12|p8|pem|key|mobileprovision|xcuserstate|xcarchive|ipa|tsbuildinfo)$|^internal\/app\/dist\/|^ledger(?:$|-)/i
const secrets=[
 /(?:access|public|link)-(?:sandbox|development|production)-[0-9a-f]{8}-[0-9a-f-]{27,}/i,
 /-----BEGIN (?:[A-Z ]+ )?PRIVATE KEY-----/,
 /\b(?:ghp|gho|ghu|ghs|github_pat)_[A-Za-z0-9_]{20,}/,
 /\bAKIA[0-9A-Z]{16}\b/,
 /\/Users\/[A-Za-z0-9._-]+\//,
 /DEVELOPMENT_TEAM[ \t]*=[ \t]*(?:"[^"]+"|[A-Za-z0-9]+)[ \t]*;/,
]
const problems=[]
for(const entry of files){
 const match=entry.match(/^(\d+) ([a-f0-9]+) (\d)\t(.+)$/)
 if(!match){problems.push('Unrecognized index entry');continue}
 const [,mode,sha,stage,path]=match
 if(stage!=='0'||!['100644','100755'].includes(mode)){problems.push(`${path}: unsupported mode/stage`);continue}
 if(forbidden.test(path)||(/snapshot.*\.json$/i.test(path)&&!fixtures.has(path))){problems.push(`${path}: private/generated path`);continue}
 const content=git('cat-file','blob',sha)
 if(pictures.has(path)){
  if(content[0]!==0xff||content[1]!==0xd8||content.length>2_000_000)problems.push(`${path}: invalid/oversized screenshot`)
  continue
 }
 if(content.includes(0)){problems.push(`${path}: unexpected binary`);continue}
 if(secrets.some(pattern=>pattern.test(content.toString())))problems.push(`${path}: credential/personal-path/signing pattern`)
}
const staged=new Set(files.map(line=>line.slice(line.indexOf('\t')+1)))
if(staged.has('README.md')){
 const readme=git('show',':README.md').toString()
 for(const match of readme.matchAll(/!?\[[^\]]*\]\(([^)]+)\)/g)){
  const target=match[1]
  if(!/^(?:https?:|#)/.test(target)&&!staged.has(target.split('#')[0]))problems.push(`README link not staged: ${target}`)
 }
}
if(!files.length)problems.push('No files staged')
if(problems.length){console.error(problems.join('\n'));process.exit(1)}
console.log(`Publication guard passed: ${files.length} staged files. Review diffs and fictional screenshot provenance separately.`)
