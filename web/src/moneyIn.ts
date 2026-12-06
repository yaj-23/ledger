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

export function isVisibleIncomingETransfer(t:{name:string,merchant:string,amount:number,pending:boolean},sender:string):boolean{
 return t.amount<0&&t.amount!==-1200&&t.amount!==-3000&&!t.pending&&possibleETransfer(t.name,t.merchant)&&!isOwnETransfer(t.name,t.merchant,sender)
}

export function periodBounds(period:string,now=new Date()):{start:string,end:string}{
 const localDate=(d:Date)=>`${d.getFullYear()}-${String(d.getMonth()+1).padStart(2,'0')}-${String(d.getDate()).padStart(2,'0')}`
 const start=period==='month'?localDate(new Date(now.getFullYear(),now.getMonth(),1)):period==='year'?localDate(new Date(now.getFullYear(),0,1)):period==='30d'?localDate(new Date(now.getFullYear(),now.getMonth(),now.getDate()-29)):''
 return {start,end:localDate(now)}
}

export function incomingForScope<T extends {name:string,merchant:string,amount:number,pending:boolean,date:string,bank:string,currency:string}>(transactions:T[],options:{sender:string,bank:string,currency:string,period:string,now?:Date}):T[]{
 const {start,end}=periodBounds(options.period,options.now)
 return transactions.filter(t=>isVisibleIncomingETransfer(t,options.sender)&&(!options.bank||t.bank===options.bank)&&t.currency===options.currency&&t.date>=start&&t.date<=end)
}
