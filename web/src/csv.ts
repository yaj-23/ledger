export type ExportTransaction={date:string,bank:string,account:string,name:string,merchant:string,category:string,amount:number,currency:string,pending:boolean,matched:boolean,excluded:boolean}

export function transactionCSV(tx:ExportTransaction[]):string{
 const escape=(value:string)=>{const safe=/^[\s\u0000-\u001f]*[=+\-@]/.test(value)?"'"+value:value;return `"${safe.replace(/"/g,'""')}"`}
 const rows=[['Date','Bank','Account','Description','Merchant','Category','Amount (out positive)','Currency','Pending','Matched','Excluded'],...tx.map(t=>[t.date,t.bank,t.account,t.name,t.merchant,t.category,String(t.amount),t.currency,t.pending?'Yes':'No',t.matched?'Yes':'No',t.excluded?'Yes':'No'])]
 return rows.map((row,i)=>row.map((v,j)=>i>0&&j===6?`"${v}"`:escape(v)).join(',')).join('\r\n')
}
