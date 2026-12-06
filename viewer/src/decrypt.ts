import type { PhoneSnapshot, PhoneTransaction } from '../../web/src/phoneSnapshot'
import {rulesForLegacySender,validateTransferRules} from '../../web/src/moneyIn'

export const MAX_SNAPSHOT_BYTES=20_000_000
export const MAX_TRANSACTIONS=50_000
export function validateEnvelope(text:string):{salt:Uint8Array<ArrayBuffer>,nonce:Uint8Array<ArrayBuffer>,ciphertext:Uint8Array<ArrayBuffer>}{
 if(new TextEncoder().encode(text).byteLength>MAX_SNAPSHOT_BYTES)throw new Error('Snapshot is too large.')
 let e:Record<string,unknown>
 try{e=JSON.parse(text)}catch{throw new Error('This is not a valid snapshot file.')}
 if(!e||e.format!=='ledger-phone-snapshot'||e.version!==1||e.kdf!=='PBKDF2-SHA256'||e.iterations!==310000||e.cipher!=='AES-256-GCM')throw new Error('This snapshot format is not supported.')
 const fields=['format','version','kdf','iterations','cipher','salt','nonce','ciphertext']
 if(Object.keys(e).length!==fields.length||Object.keys(e).some(key=>!fields.includes(key)))throw new Error('Unexpected snapshot metadata.')
 const decode=(v:unknown):Uint8Array<ArrayBuffer>=>{if(typeof v!=='string'||!v.length||v.length%4!==0||!/^[A-Za-z0-9+/]*={0,2}$/.test(v))throw new Error('Invalid snapshot.');try{const raw=atob(v);if(btoa(raw)!==v)throw new Error('Invalid base64.');return new Uint8Array(Uint8Array.from(raw,c=>c.charCodeAt(0)))}catch{throw new Error('Invalid snapshot.')}}
 const salt=decode(e.salt),nonce=decode(e.nonce),ciphertext=decode(e.ciphertext)
 if(salt.length!==16||nonce.length!==12||ciphertext.length<16)throw new Error('Invalid snapshot.')
 return {salt,nonce,ciphertext}
}
function readSnapshot(v:unknown):PhoneSnapshot{
 if(!v||typeof v!=='object')throw new Error('Invalid snapshot.')
 const s=v as Record<string,unknown>
 if((s.version!==1&&s.version!==2&&s.version!==3)||typeof s.createdAt!=='string'||s.createdAt.length>40||!Number.isFinite(Date.parse(s.createdAt))||!Array.isArray(s.transactions)||s.transactions.length>MAX_TRANSACTIONS)throw new Error('Invalid snapshot.')
 if(s.ownTransferSender!==undefined&&(typeof s.ownTransferSender!=='string'||s.ownTransferSender.length>300))throw new Error('Invalid snapshot.')
 const legacyAccounts=new Map<string,string>()
 const accounts=new Map<string,string>(),categories=new Set<string>(),banks=new Set<string>()
 const transactions:PhoneTransaction[]=s.transactions.map((t:unknown)=>{
  if(!t||typeof t!=='object')throw new Error('Invalid transaction.')
  const x=t as Record<string,unknown>
  if(!['date','name','merchant','category','currency','bank','account'].every(k=>typeof x[k]==='string'&&(x[k] as string).length<=2048)||!['pending','excluded','matched','isSpending'].every(k=>typeof x[k]==='boolean')||typeof x.amount!=='number'||!Number.isFinite(x.amount)||Math.abs(x.amount)>1e12)throw new Error('Invalid transaction.')
  if(!/^\d{4}-\d{2}-\d{2}$/.test(x.date as string)||!Number.isFinite(Date.parse(x.date as string))||new Date(x.date as string).toISOString().slice(0,10)!==x.date||!(/^[A-Z]{3}$/.test(x.currency as string)||x.currency===''))throw new Error('Invalid transaction date or currency.')
  let accountKey:string
  if(s.version===2||s.version===3){
   if(typeof x.accountKey!=='string'||!x.accountKey||x.accountKey.length>128)throw new Error('Invalid account alias.')
   accountKey=x.accountKey
  }else{
   if(typeof x.accountMask!=='string'||x.accountMask.length>64)throw new Error('Invalid legacy account.')
   const source=JSON.stringify([x.bank,x.account,x.accountMask])
   accountKey=legacyAccounts.get(source)||crypto.randomUUID();legacyAccounts.set(source,accountKey)
  }
  // Reconstruct an allowlisted record, including when opening older snapshots.
  // Legacy balances, budgets, account digits and unknown fields are discarded.
  const transaction=x as unknown as PhoneTransaction
  const label=JSON.stringify([transaction.bank,transaction.account])
  if(accounts.has(accountKey)&&accounts.get(accountKey)!==label)throw new Error('Inconsistent account alias.')
  accounts.set(accountKey,label);categories.add(transaction.category);banks.add(transaction.bank)
  if(accounts.size>1000||categories.size>256||banks.size>200)throw new Error('Snapshot contains too many groups.')
  return {date:transaction.date,name:transaction.name,merchant:transaction.merchant,amount:transaction.amount,category:transaction.category,pending:transaction.pending,excluded:transaction.excluded,matched:transaction.matched,isSpending:transaction.isSpending,currency:transaction.currency,bank:transaction.bank,account:transaction.account,accountKey}
 })
 const eTransferExclusions=s.version===3?validateTransferRules(s.eTransferExclusions,new Set(accounts.keys())):rulesForLegacySender(transactions,s.ownTransferSender as string||'')
 return {version:3,createdAt:s.createdAt,transactions,eTransferExclusions}
}
export async function decryptSnapshot(text:string,passphrase:string):Promise<PhoneSnapshot>{
 if(passphrase.length>1024)throw new Error('Passphrase is too long.')
 const {salt,nonce,ciphertext}=validateEnvelope(text)
 try{
  const material=await crypto.subtle.importKey('raw',new TextEncoder().encode(passphrase),'PBKDF2',false,['deriveKey'])
  const key=await crypto.subtle.deriveKey({name:'PBKDF2',hash:'SHA-256',salt,iterations:310000},material,{name:'AES-GCM',length:256},false,['decrypt'])
  const decoded:unknown=JSON.parse(new TextDecoder('utf-8',{fatal:true}).decode(await crypto.subtle.decrypt({name:'AES-GCM',iv:nonce},key,ciphertext)))
  return readSnapshot(decoded)
 }catch{throw new Error('The passphrase is incorrect, or the snapshot is damaged or unsupported.')}
}
