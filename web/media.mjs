import {chromium} from 'playwright'
import {mkdir,writeFile} from 'node:fs/promises'
import {join} from 'node:path'
import {execFileSync} from 'node:child_process'
const dir=process.env.ASKBOX_MEDIA
const bin=join(dir,"node_modules/@ffmpeg-installer/win32-x64/ffmpeg.exe")
await mkdir(join(dir,"fixtures"),{recursive:true})
const out=join(dir,"fixtures")
const browser=await chromium.launch({channel:"msedge"})
try{
 const page=await browser.newPage({viewport:{width:800,height:300}})
 for(const [i,label] of ["ERROR 12345","ERROR 87654"].entries()){
 await page.setContent('<style>body{display:grid;place-items:center;margin:0;font:76px Arial}</style><div>'+label+'</div>')
 await page.screenshot({path:join(out,i+".png")})
 if(!i){
 await page.screenshot({path:join(out,"0.jpg"),type:"jpeg"})
 await page.pdf({path:join(out,"test.pdf"),width:"800px",height:"300px"})
 await writeFile(join(out,"test.txt"),label)
 }
 }
await page.setContent('<style>body{display:grid;place-items:center;margin:0;font:68px "Meiryo",sans-serif}</style><div>請求書の確認 12345</div>')
 await page.screenshot({path:join(out,"jp.png")})
 }finally{await browser.close()}
for(const ext of ["webm","mov","mp4"])execFileSync(bin,["-loglevel","error","-y","-framerate","1/4","-i",join(out,"%d.png"),"-vf","fps=4","-pix_fmt","yuv420p",join(out,"test."+ext)],{windowsHide:true})
execFileSync(bin,["-loglevel","error","-y","-i",join(out,"0.png"),join(out,"test.webp")],{windowsHide:true})
