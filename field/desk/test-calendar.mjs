// Exercise the shipping WebAssembly binary. The browser is a new, isolated
// profile. All file transfers and calendar writes stay in that profile.
import {chromium} from "../../board/node_modules/playwright-core/index.mjs"
import assert from "node:assert/strict"
import {execFileSync} from "node:child_process"
import {readFile} from "node:fs/promises"
import {join} from "node:path"

const browser = await chromium.launch({channel:"chrome",args:["--enable-unsafe-swiftshader"]})
const p = await browser.newPage({viewport:{width:1350,height:860},timezoneId:"Asia/Shanghai",acceptDownloads:true})
const issues=[]
p.on("pageerror",e=>issues.push(String(e)))
p.on("console",msg=>{if(msg.type()==="error"||msg.text().includes("panic:"))issues.push(msg.text().slice(0,240))})
const pause=(ms=370)=>p.waitForTimeout(ms)
const click=async(x,y)=>{await p.mouse.click(x,y);await pause()}
const key=async k=>{await p.keyboard.press(k);await pause()}
const text=async value=>{await p.keyboard.insertText(value);await pause()}
const snapshot=async()=>p.evaluate(()=>JSON.parse(localStorage.getItem("aumn.cal.desk.v1")))
const alive=async()=>{
 await p.waitForSelector("canvas")
 await pause(1200)
 assert.deepEqual(issues,[])
}
const shot=async name=>{
 await p.mouse.move(1,1)
 await pause(200)
 if(process.env.DESK_SHOTS)await p.screenshot({path:join(process.env.DESK_SHOTS,"web-cal-"+name+".png")})
}
const dropped=async(name,data,mime)=>{
 const transfer=await p.evaluateHandle(({name,encoded,mime})=>{
  const dt=new DataTransfer()
  dt.items.add(new File([Uint8Array.from(atob(encoded),x=>x.charCodeAt(0))],name,{type:mime}))
  return dt
 },{name,encoded:data.toString("base64"),mime})
 for(const type of ["dragenter","dragover","drop"]){
  await p.dispatchEvent("canvas",type,{dataTransfer:transfer,clientX:500,clientY:340,bubbles:true})
 }
 await transfer.dispose()
 await pause(550)
}
try{
 await p.goto(process.env.DESK_URL||"http://127.0.0.1:5206/")
 await alive()
 await click(215,35)
 await shot("week")
 await key("q")
 await text("2027-01-06 13:30-17:00 市集布展")
 await shot("quick")
 await key("Enter")
 await shot("editor")
 assert.ok(!(await snapshot())?.Board.entries.some(e=>e.title==="市集布展"),"preview wrote data")
 await key("Control+s")
 const f=await snapshot()
 const created=f?.Board.entries.find(e=>e.title==="市集布展")
 assert.ok(created,"Q must not appear in the title")
 assert.equal(created.at,"2027-01-06T13:30")
 assert.equal(f.schedules[created.id].end,"2027-01-06T17:00")
 await shot("saved")
 await key("m")
 await shot("month")
 await key("y")
 await shot("year")
 await key("l")
 await shot("list")
 await key("d")
 await shot("day")
 await key("w")
 await key("b")
 await shot("free")
 await key("Escape")
 await p.setViewportSize({width:390,height:844})
 await pause()
 await shot("phone")
 await p.setViewportSize({width:1350,height:860})
 await p.reload()
 await alive()
 assert.deepEqual(await snapshot(),f)
 await key("Control+k")
 await text(">导出与迁移")
 await key("Enter")
 await shot("export")
 const [download]=await Promise.all([p.waitForEvent("download",{timeout:4800}),click(834,544)])
 assert.match(download.suggestedFilename(),/\.zip$/)
 const archive=await download.path()
 execFileSync("unzip",["-t",archive])
 const contents=JSON.parse(execFileSync("unzip",["-p",archive,"cal-index.json"],{encoding:"utf8"}))
 assert.equal(contents.format,"aumn.markdown.v1")
 assert.ok(contents.documents.some(item=>item.id==="mini"))
 const original=await readFile(archive)
 await key("Escape")
 await dropped("Cal.zip",original,"application/zip")
 await shot("reimport")
 assert.deepEqual(await snapshot(),f)
 await p.reload()
 await alive()
 await dropped("阅读.md",Buffer.from("# 当天摘录\r\n\r\n第二段。"),"text/markdown")
 await shot("markdown")
 assert.deepEqual(await snapshot(),f)
 await p.reload()
 await alive()
 const ics=["BEGIN:VCALENDAR","VERSION:2.0","PRODID:-//Cal//QA//ZH","BEGIN:VEVENT","UID:local-meeting@calendar.test","DTSTAMP:20261226T100000Z","SUMMARY:编辑部例会","DTSTART;TZID=Asia/Shanghai:20270106T153000","DTEND;TZID=Asia/Shanghai:20270106T160000","END:VEVENT","END:VCALENDAR",""].join("\r\n")
 await dropped("日程.ics",Buffer.from(ics),"text/calendar")
 await shot("ics")
 assert.deepEqual(await snapshot(),f)
 assert.deepEqual(issues,[])
 console.log("Calendar Web passed · Q input, schedule, all views, compact mode, persistence, Markdown ZIP round-trip and ICS preview")
}catch(e){
 await shot("failure")
 console.error(issues)
 throw e
}finally{
 await browser.close()
}
