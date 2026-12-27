// Run against a local build in a fresh, isolated Chrome profile.
// CAL_COUNT=1000 uses synthetic appointments. CAL_RESULT keeps raw timing.
// These are callback durations, not GPU presentation time or measured fps.
import {chromium} from "../../board/node_modules/playwright-core/index.mjs"
import {basename,join} from "node:path"
import {writeFile} from "node:fs/promises"
import assert from "node:assert/strict"

const runs = Number(process.env.CAL_RUNS || 6)
const scale = Number(process.env.CAL_SCALE || 2)
const count = Number(process.env.CAL_COUNT || 0)
const saved = process.env.CAL_WEB_ROOT
const base = process.env.DESK_URL || "http://127.0.0.1:5206/"
const browser = await chromium.launch({channel:"chrome",args:["--enable-unsafe-swiftshader"]})
const p = await browser.newPage({viewport:{width:1280,height:800},deviceScaleFactor:scale,timezoneId:"Asia/Shanghai"})
const issues = []
p.on("pageerror",e=>issues.push(String(e)))
p.on("console",m=>{
  if(m.type()==="error" || /panic:|drawing in memory/.test(m.text()))issues.push(m.text().slice(0,340))
})
// Compare two builds with the same origin and the same browser settings.
if(saved)await p.route(base+"**",route=>{
  const file=basename(new URL(route.request().url()).pathname)||"index.html"
  return route.fulfill({path:join(saved,file),contentType:file.endsWith(".wasm")?"application/wasm":undefined})
})

await p.addInitScript(size=>{
  if(size){
    const Board={entries:[],links:[],periods:{},pins:[]}, schedules={}
    const today=new Date()
    const stamp=d=>d.toISOString().slice(0,16)
    for(let i=0;i<size;i++){
      const at=new Date(Date.UTC(today.getFullYear(),today.getMonth(),today.getDate()+i%120-60,8+Math.floor(i/120)%10))
      const id="event-"+i
      Board.entries.push({id,kind:"event",title:"日历性能测试 "+i,at:stamp(at)})
      schedules[id]={end:stamp(new Date(+at+3600000)),zone:"Asia/Shanghai"}
    }
    localStorage.setItem("aumn.cal.desk.v1",JSON.stringify({Board,schedules,Views:{},Collections:[]}))
  }
  const raf=window.requestAnimationFrame.bind(window)
  const frames=[],events=[],tasks=[]
  window.calTiming={frames,events,tasks}
  for(const name of ["keydown","pointerup"]){
    addEventListener(name,()=>events.push({name,t:performance.now()}),true)
  }
  window.requestAnimationFrame=fn=>raf(stamp=>{
    const t=performance.now()
    try{return fn(stamp)}
    finally{frames.push({t,ms:performance.now()-t})}
  })
  if(PerformanceObserver.supportedEntryTypes.includes("longtask")){
    new PerformanceObserver(list=>{
      for(const entry of list.getEntries())tasks.push({t:entry.startTime,ms:entry.duration})
    }).observe({entryTypes:["longtask"]})
  }
},count)

const steps=[]
const round=n=>Number(n.toFixed(2))
const sample=async(name,action,ms=400)=>{
  await action()
  await p.waitForTimeout(700)
  const data=await p.evaluate(()=>{
    const {events,frames,tasks}=window.calTiming
    const start=events.at(-1)?.t
    const take=rows=>rows.splice(0).filter(r=>r.t>=start).map(r=>({at:r.t-start,ms:r.ms}))
    return {frames:take(frames),tasks:take(tasks)}
  })
  const active=data.frames.filter(f=>f.at<ms)
  assert.ok(active.length,name+" did not produce a frame")
  const times=active.map(f=>f.ms).sort((a,b)=>a-b)
  const summary={name,frames:active.length,first:round(active[0].at+active[0].ms),
    worst:round(times.at(-1)),p95:round(times[Math.ceil(times.length*.95)-1]),
    total:round(times.reduce((s,v)=>s+v,0)),overBudget:times.filter(v=>v>1000/60).length}
  console.log(JSON.stringify(summary))
  steps.push({summary, ...data})
}

try{
  await p.goto(base)
  await p.waitForSelector("canvas")
  await p.waitForTimeout(count?2800:1500)
  const info=await p.evaluate(()=>{
    const canvas=document.querySelector("canvas"),gl=canvas.getContext("webgl2")
    const ext=gl?.getExtension("WEBGL_debug_renderer_info")
    return {renderer:ext?gl.getParameter(ext.UNMASKED_RENDERER_WEBGL):"unknown",width:canvas.width,height:canvas.height}
  })
  console.log(info)
  for(let i=0;i<runs;i++){
    await sample("open",()=>p.mouse.click(215,35))
    if(i===0 && process.env.CAL_SCREEN)await p.screenshot({path:process.env.CAL_SCREEN})
    await sample("close",()=>p.keyboard.press("Escape"))
  }
  if(process.env.CAL_MORE){
    await sample("directions",()=>p.mouse.click(313,271))
    await sample("leave-directions",()=>p.keyboard.press("Escape"))
    await sample("writing",()=>p.mouse.click(197,271))
    await sample("leave-writing",()=>p.keyboard.press("Escape"))
    await sample("calendar",()=>p.mouse.click(215,35))
    for(const key of ["m","y","w","d","w","Escape"])await sample("key-"+key,()=>p.keyboard.press(key),key==="Escape"?400:200)
  }
  assert.deepEqual(issues,[])
  if(process.env.CAL_RESULT)await writeFile(process.env.CAL_RESULT,JSON.stringify({info,count,runs,scale,steps},null,2))
}finally{
  await browser.close()
}
