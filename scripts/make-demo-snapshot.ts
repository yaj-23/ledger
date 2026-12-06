// Fictional documentation fixture only. Never reads a database, Keychain or API.
// Node 22.14+: node --experimental-strip-types scripts/make-demo-snapshot.ts
import {writeFile} from 'node:fs/promises'
import {makePhoneSnapshot,encryptPhoneSnapshot} from '../web/src/phoneSnapshot.ts'

const base={pending:false,excluded:false,matched:false,isSpending:true,currency:'CAD',bank:'Example Bank',account:'Chequing',accountId:'fictional-chequing'}
const purchase=(date:string,name:string,amount:number,category:string)=>({...base,date,name,merchant:name,amount,category})
const transfer=(date:string,name:string,amount:number)=>({...purchase(date,name,amount,'Transfers'),merchant:'',isSpending:false})
const transactions=[
 purchase('2026-12-01','Demo Rentals',900,'Rent'),
 purchase('2026-12-01','Demo Utilities',85,'Utilities'),
 purchase('2026-12-02','Demo Grocer',70,'Groceries'),
 purchase('2026-12-03','Demo Cafe',42.5,'Restaurants'),
 purchase('2026-12-03','Demo Burger',18.2,'Fast food'),
 purchase('2026-12-04','Demo Fuel',60,'Gas'),
 purchase('2026-12-04','Demo Transit',6.6,'Transportation'),
 {...purchase('2026-12-05','Demo Cafe',28,'Restaurants'),bank:'Example Credit Union',account:'Everyday Card',accountId:'fictional-card'},
 transfer('2026-12-03','INTERAC e-Transfer From: Taylor Example',-125),
 {...transfer('2026-12-04','INTERAC e-Transfer From: Jordan Example',-60),bank:'Example Credit Union',account:'Savings',accountId:'fictional-savings'},
 transfer('2026-12-05','INTERAC e-Transfer From: Alex Example',-500),
 transfer('2026-12-02','INTERAC e-Transfer From: Casey Example',-1200),
 transfer('2026-12-01','INTERAC e-Transfer From: Casey Example',-3000),
 {...purchase('2026-12-01','Demo Payroll',-2800,'Income'),isSpending:false},
 {...purchase('2026-12-05','Demo Grocer',23,'Groceries'),pending:true,isSpending:false},
 {...purchase('2026-12-05','Demo card repayment',200,'Transfers'),isSpending:false},
]
const snapshot=makePhoneSnapshot(transactions,[
 {accountKey:'fictional-chequing',currency:'CAD',amounts:[1200,3000],senders:['Alex Example']},
])
snapshot.createdAt='2026-12-06T00:00:00.000Z'
const passphrase='ledger demo only - not a real secret'
const encrypted=await encryptPhoneSnapshot(snapshot,passphrase)
await writeFile(new URL('../viewer/tests/demo-encrypted.json',import.meta.url),JSON.stringify(encrypted)+'\n')
console.log('Generated fictional demo: 16 transactions, CAD 1,210.30 spending, CAD 185 visible incoming e-transfers.')
