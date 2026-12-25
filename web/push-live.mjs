import { chromium } from "playwright"
import { spawn,execFileSync } from "node:child_process"
import { mkdir, mkdtemp, writeFile } from "node:fs/promises"
import { join, resolve } from "node:path"
import { once } from "node:events"
import assert from "node:assert/strict"
import { createInterface } from "node:readline"

const base=resolve(import.meta.dirname,'..')
const dist=join(base,'dist')
const temp=await mkdtemp(join(dist,'check-'))
const out=join(temp,'out')
await mkdir(out)
const exe=process.env.ASKBOX_E2E_BINARY||join(dist,process.platform==='win32'?'askbox.exe':'askbox')
const config=join(temp,'fixture.yaml')
if(process.env.ASKBOX_LIVE_EDGE!=="1")throw Error("Set ASKBOX_LIVE_EDGE=1 to test real delivery")
const host=process.env.ASKBOX_TEST_PUSH_HOST
assert.match(host||"",/^[a-z0-9-]+\.notify\.windows\.com$/)
const vapid=Object.fromEntries(execFileSync(exe,['-push-keys'],{windowsHide:true}).toString().trim().split(/\r?\n/).map(x=>x.split('=')))
 await writeFile(config,JSON.stringify({channels:{push_hosts:[host],push_contact:'qa@example.invalid'}}))
 const proc=spawn(exe,['-config',config],{cwd:temp,windowsHide:true,env:{...process.env,...vapid,ASKBOX_WEBHOOK:"",ASKBOX_DATA:temp,ASKBOX_NOTIFICATIONS:out,ASKBOX_LISTEN:'127.0.0.1:0',ASKBOX_CERT:'',ASKBOX_KEY:''},stdio:['ignore','pipe','inherit']})
let browser
try{
 const reader=createInterface({input:proc.stdout})
 const [line]=await once(reader,'line',{signal:AbortSignal.timeout(15000)})
 const url=line.split(' ')[1]
 assert.match(url,/^http:\/\/127\.0\.0\.1:\d+$/)
 browser=await chromium.launchPersistentContext(join(temp,'profile'),{channel:'msedge'})
 const errors=[]
 const page=async(width,height)=>{
 const p=await browser.newPage()
 await p.setViewportSize({width,height})
 p.on('pageerror',e=>errors.push(e.message))
 p.setDefaultTimeout(6000)
 await p.goto(url)
 return p
 }
 const user=await page(390,844)
 const button=(p,label)=>p.getByRole('button',{name:label,exact:true}).click()
 const shot=async(p,name)=>{
 await p.screenshot({path:join(temp,name+'.png'),fullPage:true})
 assert.equal(await p.evaluate(()=>document.documentElement.scrollWidth),p.viewportSize().width)
 }

 const ctx=user.context()
 await ctx.grantPermissions(['notifications'],{origin:url})

 const admin=await chromium.launch({channel:'msedge'})
 try{
 const dev=await admin.newPage()
 await dev.goto(url)
 dev.setDefaultTimeout(10000)
  await dev.getByRole('link',{name:'初期設定',exact:true}).click()
 await dev.getByLabel('ユーザー名').fill('tester')
 await dev.getByLabel('パスワード').fill('local-test-only-0001')
 await button(dev,'管理者を登録')
 await dev.getByText('問い合わせ対応',{exact:true}).waitFor()
 await button(user,'＋ 質問する')
 await user.getByLabel('名前').fill('サンプル')
 await user.getByLabel('お困りの内容').fill('請求書の再発行ができません')
 await shot(user,'new')
 await button(user,'質問を投稿')
 await user.getByText('回答待ちです。',{exact:false}).waitFor()
 await dev.locator('a.item').getByText('請求書の再発行ができません',{exact:true}).waitFor()

 const subscription=await user.evaluate(async()=>{
 const reg=await navigator.serviceWorker.register('/sw.js')
 await navigator.serviceWorker.ready
 const key=(await (await fetch('/api/me')).json()).push
 const sub=await reg.pushManager.subscribe({applicationServerKey:key,userVisibleOnly:true})
 const {endpoint,keys}=sub.toJSON()
 return [new URL(endpoint).hostname,(await fetch('/api/push',{method:'POST',headers:{'Content-Type':'application/json'},body:JSON.stringify({endpoint,keys})})).status]
 })
 console.log('subscribed',subscription)
 assert.ok(subscription[1]<300)
 const worker=ctx.serviceWorkers()[0]
 await ctx.newPage()
 await user.close()
 await dev.locator('a.item').first().click()
 await dev.getByLabel('回答内容').fill('テスト用の回答')
 await button(dev,'回答を投稿')
 for(let i=0;i<50;i++){
 await new Promise(r=>setTimeout(r,1000))
 const titles=await worker.evaluate(async()=> (await self.registration.getNotifications()).map(n=>n.title))
 if(titles.includes('Askbox')){console.log('PASS live closed tab notification',i+1);break}
 if(i===49)throw Error('no delivery')
 }
 assert.deepEqual(errors,[])
 }finally{await admin.close()}
}finally{await browser?.close();proc.kill()}
