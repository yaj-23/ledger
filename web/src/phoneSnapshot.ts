// A phone snapshot is intentionally an explicit allowlist. It must not contain
// Plaid Item identifiers, tokens, credentials, cursors, raw API data or category rules.
import {transferAccountKey,validateTransferRules,type TransferRule} from './moneyIn.ts'
export type PhoneTransaction={date:string,name:string,merchant:string,amount:number,category:string,pending:boolean,excluded:boolean,matched:boolean,isSpending:boolean,currency:string,bank:string,account:string,accountKey:string}
export type SnapshotSourceTransaction=Omit<PhoneTransaction,'accountKey'>&{accountId?:string,accountMask?:string}
export type PhoneSnapshot={version:3,createdAt:string,transactions:PhoneTransaction[],eTransferExclusions:TransferRule[]}
export type SnapshotEnvelope={format:'ledger-phone-snapshot',version:1,kdf:'PBKDF2-SHA256',iterations:310000,cipher:'AES-256-GCM',salt:string,nonce:string,ciphertext:string}

function base64(data:Uint8Array):string { let s='';for(let i=0;i<data.length;i+=0x8000)s+=String.fromCharCode(...data.subarray(i,i+0x8000));return btoa(s) }
export function makePhoneSnapshot(transactions:SnapshotSourceTransaction[],exclusions:TransferRule[]=[]):PhoneSnapshot{
 // Keys are random aliases scoped to this export, never bank/Plaid identifiers
 // or hashes of account numbers. Preserve distinct accounts with identical labels.
 const accounts=new Map<string,string>()
 const rows=transactions.map(t=>{
  const source=transferAccountKey(t)
  let accountKey=accounts.get(source)
  if(!accountKey){accountKey=crypto.randomUUID();accounts.set(source,accountKey)}
  return {date:t.date,name:t.name,merchant:t.merchant,amount:t.amount,category:t.category,pending:t.pending,excluded:t.excluded,matched:t.matched,isSpending:t.isSpending,currency:t.currency,bank:t.bank,account:t.account,accountKey}
 })
 const eTransferExclusions=validateTransferRules(exclusions).filter(r=>accounts.has(r.accountKey)).map(r=>({...r,accountKey:accounts.get(r.accountKey)!}))
 return {version:3,createdAt:new Date().toISOString(),transactions:rows,eTransferExclusions}
}
export async function encryptPhoneSnapshot(snapshot:PhoneSnapshot,passphrase:string):Promise<SnapshotEnvelope>{
 if(passphrase.length<12)throw new Error('Use a passphrase of at least 12 characters.')
 const salt=crypto.getRandomValues(new Uint8Array(16));const nonce=crypto.getRandomValues(new Uint8Array(12));const enc=new TextEncoder()
 const material=await crypto.subtle.importKey('raw',enc.encode(passphrase),'PBKDF2',false,['deriveKey'])
 const key=await crypto.subtle.deriveKey({name:'PBKDF2',hash:'SHA-256',salt,iterations:310000},material,{name:'AES-GCM',length:256},false,['encrypt'])
 const ciphertext=new Uint8Array(await crypto.subtle.encrypt({name:'AES-GCM',iv:nonce},key,enc.encode(JSON.stringify(snapshot))))
 return {format:'ledger-phone-snapshot',version:1,kdf:'PBKDF2-SHA256',iterations:310000,cipher:'AES-256-GCM',salt:base64(salt),nonce:base64(nonce),ciphertext:base64(ciphertext)}
}
