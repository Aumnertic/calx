// Run an isolated profile against a built MyGo Web client. Exercise saved
// data through the UI, including a second tab with an older workspace.
import {chromium} from "../../board/node_modules/playwright-core/index.mjs"
import assert from "node:assert/strict"
import {join} from "node:path"

const browser=await chromium.launch({channel:"chrome",args:["--enable-unsafe-swiftshader"]})
const context=await browser.newContext({viewport:{width:1350,height:860},timezoneId:"Asia/Shanghai"})
const errors=[]
const url=process.env.DESK_URL||"http://127.0.0.1:5206/"
const start=async()=>{
 const tab=await context.newPage()
 tab.on("pageerror",e=>errors.push(String(e)))
 tab.on("console",m=>{if(m.type()==="error")errors.push(m.text().slice(0,250))})
 await tab.goto(url)
 await tab.waitForSelector("canvas")
 await tab.waitForTimeout(1100)
 return tab
}
let p
const pause=(n=260)=>p.waitForTimeout(n)
const key=async k=>{await p.keyboard.press(k);await pause()}
const click=async(x,y)=>{await p.mouse.click(x,y);await pause()}
const type=async text=>{await p.keyboard.insertText(text);await pause()}
const lookup=async cmd=>{await key("Control+k");await type(cmd);await key("Enter");await pause(480)}
// Probe the dirty flag at several points. Also exercise the browser's real
// close and refresh prompts while editing, then save the surviving draft.
const wouldWarn=()=>p.evaluate(()=>!window.dispatchEvent(new Event("beforeunload",{cancelable:true})))
const cancelLeaving = async attempt => {
 const page = p
 const dismissed = new Promise((resolve,reject)=>{
  page.once("dialog",async dialog=>{
   try {
    assert.equal(dialog.type(),"beforeunload")
    await dialog.dismiss()
    resolve()
   } catch (error) { reject(error) }
  })
 })
 let timer
 const deadline = new Promise((_,reject)=>{
  timer=setTimeout(()=>reject(new Error("no unload prompt")),5000)
 })
 try { await Promise.race([Promise.all([attempt(),dismissed]),deadline]) }
 finally { clearTimeout(timer) }
 await pause()
 assert.equal(page.isClosed(),false,"cancel must retain the editing tab")
}
const data=()=>p.evaluate(()=>JSON.parse(localStorage.getItem("aumn.cal.desk.v1")))
const shot=async name=>{
 if(process.env.DESK_SHOTS)await p.screenshot({path:join(process.env.DESK_SHOTS,name+".png")})
}
try{
 p=await start()
 assert.equal(await wouldWarn(),false)
 await key("Control+,")
 await shot("settings-web")
 await click(630,278)
 await click(630,410)
 assert.equal(await wouldWarn(),true)
 await key("Control+s")
 const afterSettings=await data()
 assert.equal(afterSettings?.settings?.compact,true,"settings saved")
 assert.equal(afterSettings.settings.hideDate,true)
 await key("Control+0")
 await shot("compact-web")
 await lookup(">模板")
 await click(233,79)
 const source="# {{标题}}\n\n准备：{{下一步}}\n\n{{正文}}\n## 实验\n\n- [ ] 记录结果"
 await key(process.platform==="darwin" ? "Meta+a" : "Control+a")
 await type(source)
 await shot("template-web")
 await click(1112,33)
 assert.equal((await data()).templates.idea,source)
 await type("比较合并策略")
 await key("Tab")
 await type("整理两种读写序列")
 await shot("entity-text-web")
 assert.equal(await wouldWarn(),true)
 await key("Control+s")
 const created=(await data()).Board.entries.at(-1)
 assert.equal(created.title,"比较合并策略")
 assert.equal(created.kind,"idea")
 assert.equal(created.next,"整理两种读写序列")
 assert.equal(created.note,"## 实验\n\n- [ ] 记录结果")
 assert.equal(await wouldWarn(),false)
 await p.reload()
 await pause(1250)
 assert.equal((await data()).templates.idea,source)
 assert.equal((await data()).settings.hideDate,true)
 await lookup("比较合并策略")
 await key("Shift+e")
 await pause(300)
 await shot("single-page")
 await key(process.platform==="darwin" ? "Meta+ArrowDown" : "Control+End")
 await type(" 🦀")
 await cancelLeaving(()=>p.evaluate(()=>location.reload()))
 await cancelLeaving(()=>p.close({runBeforeUnload:true}))
 await key("Control+s")
 assert.equal((await data()).Board.entries.at(-1).note,created.note+" 🦀")
 const stale=p
 await key("Shift+e")
 await key(process.platform==="darwin" ? "Meta+ArrowDown" : "Control+End")
 await type("草稿 A")
 p=await start()
 await lookup("比较合并策略")
 await key("Shift+e")
 await key(process.platform==="darwin" ? "Meta+ArrowDown" : "Control+End")
 await type("草稿 B")
 await key("Control+s")
 const expected=await data()
 assert.ok(expected.Board.entries.at(-1).note.endsWith("草稿 B"))
 p=stale
 await p.bringToFront()
 await key("Control+s")
 await shot("draft-conflict")
 assert.equal(await wouldWarn(),true)
 assert.deepEqual(await data(),expected,"stale tab must not overwrite")
 await key("Control+s")
 assert.deepEqual(await data(),expected,"repeated saves must not overwrite")
 assert.deepEqual(errors,[])
 console.log("Chrome passed · settings, templates, new and edited Markdown, Tab, unload warnings, reload and two-tab conflicts")
} catch(err) {
 if(p)await shot("workspace-failure")
 console.error(errors)
 throw err
} finally {await browser.close()}
