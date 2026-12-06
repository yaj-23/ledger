// A description-based hint, not authoritative Interac classification.
export function possibleETransfer(name:string,merchant:string):boolean{
 const text=`${name} ${merchant}`.toLowerCase().replace(/[‐‑‒–—−]/g,'-')
 return /\be[\s-]*transfer\b/.test(text)||/\binterac\b.{0,20}\btransfer\b/.test(text)||/\bemail money transfer\b/.test(text)
}

// Only an exact sender following the bank's "From:" label is considered.
export function isOwnETransfer(name:string,merchant:string,sender:string):boolean{
 const expected=sender.trim().replace(/\s+/g,' ').toLocaleLowerCase()
 if(!expected||!possibleETransfer(name,merchant))return false
 const match=name.match(/\bfrom:\s*(.+?)\s*$/i)
 return !!match&&match[1].trim().replace(/\s+/g,' ').toLocaleLowerCase()===expected
}

export type TransferRule={accountKey:string,currency:string,amounts:number[],senders:string[]}
export type TransferAccount={accountId?:string,accountKey?:string,bank?:string,account?:string,accountMask?:string}
export function transferAccountKey(t:TransferAccount):string{
 return t.accountId||t.accountKey||JSON.stringify([t.bank||'',t.account||'',t.accountMask||''])
}
export function validateTransferRules(value:unknown,accounts?:Set<string>):TransferRule[]{
 if(!Array.isArray(value)||value.length>2000)throw new Error('Invalid account exclusions.')
 const keys=new Set<string>()
 return value.map((v:unknown)=>{
  if(!v||typeof v!=='object')throw new Error('Invalid account exclusion.')
  const r=v as TransferRule
  if(typeof r.accountKey!=='string'||!r.accountKey||r.accountKey.length>2048||(accounts&&!accounts.has(r.accountKey))||typeof r.currency!=='string'||!(/^[A-Z]{3}$/.test(r.currency)||r.currency==='')||!Array.isArray(r.amounts)||r.amounts.length>50||!Array.isArray(r.senders)||r.senders.length>20)throw new Error('Invalid account exclusion.')
  if(r.amounts.some(n=>typeof n!=='number'||!Number.isFinite(n)||n<=0||n>1e12||Math.abs(n*100-Math.round(n*100))>0.001)||r.senders.some(s=>typeof s!=='string'||!s.trim()||s.length>300))throw new Error('Invalid account exclusion values.')
  const key=JSON.stringify([r.accountKey,r.currency]);if(keys.has(key))throw new Error('Duplicate account exclusion.');keys.add(key)
  return {accountKey:r.accountKey,currency:r.currency,amounts:[...new Set(r.amounts)],senders:[...new Set(r.senders.map(s=>s.trim()))]}
 })
}
// Convert an explicitly saved old sender into independently editable account rules.
// There are deliberately no default amount or sender exclusions for new users.
export function rulesForLegacySender(transactions:(TransferAccount&{currency:string})[],sender:string):TransferRule[]{
 if(!sender.trim())return []
 const accounts=new Map<string,TransferRule>()
 for(const t of transactions){const accountKey=transferAccountKey(t);accounts.set(JSON.stringify([accountKey,t.currency]),{accountKey,currency:t.currency,amounts:[],senders:[sender.trim()]})}
 return [...accounts.values()]
}
export function isVisibleIncomingETransfer(t:TransferAccount&{name:string,merchant:string,amount:number,pending:boolean,currency:string},rules:TransferRule[]=[]):boolean{
 if(t.amount>=0||t.pending||!possibleETransfer(t.name,t.merchant))return false
 const rule=rules.find(r=>r.accountKey===transferAccountKey(t)&&r.currency===t.currency)
 return !rule||(!rule.amounts.some(n=>Math.round(n*100)===Math.round(-t.amount*100))&&!rule.senders.some(s=>isOwnETransfer(t.name,t.merchant,s)))
}

export function periodBounds(period:string,now=new Date()):{start:string,end:string}{
 const localDate=(d:Date)=>`${d.getFullYear()}-${String(d.getMonth()+1).padStart(2,'0')}-${String(d.getDate()).padStart(2,'0')}`
 const start=period==='month'?localDate(new Date(now.getFullYear(),now.getMonth(),1)):period==='year'?localDate(new Date(now.getFullYear(),0,1)):period==='30d'?localDate(new Date(now.getFullYear(),now.getMonth(),now.getDate()-29)):''
 return {start,end:localDate(now)}
}

export function incomingForScope<T extends TransferAccount&{name:string,merchant:string,amount:number,pending:boolean,date:string,bank:string,currency:string}>(transactions:T[],options:{rules?:TransferRule[],bank:string,currency:string,period:string,now?:Date}):T[]{
 const {start,end}=periodBounds(options.period,options.now)
 return transactions.filter(t=>isVisibleIncomingETransfer(t,options.rules)&&(!options.bank||t.bank===options.bank)&&t.currency===options.currency&&t.date>=start&&t.date<=end)
}
