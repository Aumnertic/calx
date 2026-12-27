// Run with a new profile so the app, the dragged files and all localStorage
// state are isolated from an already open development window.
import {chromium} from "../../board/node_modules/playwright-core/index.mjs"
import {join} from "node:path"
import assert from "node:assert/strict"
const browser=await chromium.launch({channel:"chrome",args:["--enable-unsafe-swiftshader"]})
const {execFileSync}=await import("node:child_process")
const p=await browser.newPage({viewport:{width:1270,height:814},timezoneId:"Asia/Shanghai",acceptDownloads:true})
const pause=(n=350)=>p.waitForTimeout(n)
const key=async k=>{await p.keyboard.press(k);await pause(260)}
const text=async s=>{await p.keyboard.insertText(s);await pause()}
const click=async(x,y)=>{await p.mouse.click(x,y);await pause()}
const data=()=>p.evaluate(()=>JSON.parse(localStorage.getItem("aumn.cal.desk.v1")))
const item=async id=>(await data()).Board.entries.find(e=>e.id===id)
const issues=[]
p.on("pageerror",e=>issues.push(String(e)))
p.on("console",m=>{if(m.type()==="error"||m.text().includes("panic:"))issues.push(m.text().slice(0,480))})
const shot=async name=>{
 await p.mouse.move(5,5)
 await pause(245)
 if(process.env.DESK_SHOTS)await p.screenshot({path:join(process.env.DESK_SHOTS,"files-web-"+name+".png")})
}
const open=async()=>{
 await key("Control+k")
 await text(">工作区文件")
 await key("Enter")
 await pause()
}
const drop=async(name,base64)=>{
 const transfer=await p.evaluateHandle(({name,base64})=>{
  const data=new DataTransfer()
  const bytes=Uint8Array.from(atob(base64),c=>c.charCodeAt(0))
  data.items.add(new File([bytes],name))
  return data
 },{name,base64})
 for(const type of ["dragenter","dragover","drop"]){
  await p.dispatchEvent("canvas",type,{dataTransfer:transfer,clientX:640,clientY:420,bubbles:true})
 }
 await transfer.dispose()
 await pause(660)
}
try{
 await p.goto(process.env.DESK_URL||"http://127.0.0.1:5206/")
 await p.waitForSelector("canvas")
 await pause(1400)
 await key("ArrowDown");await key("Enter");await pause()
 await key("ArrowDown");await key("Enter");await pause()
 await key("e");await shot("edit")
 const src="---\nkind: track\nid: mini\ntitle: Mini-KV\nat: 2026-12-26\ngroup: study\nprogress: W2D3  # 文件编辑\nreviewEvery: 7\n---\n## 存储学习\n\n从预写日志开始。"
 await key(process.platform==="darwin"?"Meta+a":"Control+a")
 await text(src.replace("reviewEvery: 7","reviewEvery: -1"))
 await key("Control+s");await shot("invalid")
 assert.notEqual((await data())?.Board?.entries?.find(e=>e.id==="mini")?.progress,"W2D3")
 await key(process.platform==="darwin"?"Meta+a":"Control+a");await text(src)
 await key("Control+Enter")
 await shot("preview")
 await key("Control+s");await pause()
 assert.equal((await item("mini")).reviewEvery,7)
 assert.equal((await item("mini")).note,"## 存储学习\n\n从预写日志开始。")
 assert.equal((await item("mini")).progress,"W2D3")
 await key("Control+0")
 await open()
 await shot("index")
 await text("Mini-KV")
 await key("Enter")
 await shot("reopen")
 await key("Escape");await pause()
 await shot("back")
 const getting=p.waitForEvent("download",{timeout:4200})
 await click(1126,29)
 const zip=await (await getting).path()
 const modified=execFileSync("python3",["-c",`
import io,sys,zipfile,json,base64
src=zipfile.ZipFile(sys.argv[1])
manifest=json.loads(src.read("cal-workspace.json"))
assert manifest["format"]=="aumn.workspace-files.v1"
assert {"track","goal","todo","activity","collection","journal","theme","template","settings","view"}.issubset({i["kind"] for i in manifest["documents"]})
name=next(i["file"] for i in manifest["documents"] if i["kind"]=="track" and i["id"]=="mini")
content=src.read(name).decode()
assert "# 文件编辑" in content
out=io.BytesIO()
with zipfile.ZipFile(out,"w",compression=zipfile.ZIP_DEFLATED) as z:
 for path in src.namelist():
  z.writestr(path,src.read(path) if path!=name else content.replace("W2D3","W2D4"))
print(base64.b64encode(out.getvalue()).decode())
`,zip],{encoding:"utf8"}).trim()
 await drop("workspace.zip",modified)
 await shot("diff")
 assert.equal((await item("mini")).progress,"W2D3")
 await key("Control+Enter");await pause()
 assert.equal((await item("mini")).progress,"W2D4")
 await key("Control+z");await pause()
 assert.equal((await item("mini")).progress,"W2D3")
 await drop("track.md",Buffer.from(src.replace("W2D3","W3D1")).toString("base64"))
 await shot("drop")
 assert.equal((await item("mini")).progress,"W2D3")
 await key("Control+s");await pause()
 await p.reload()
 await pause(1550)
 assert.equal((await item("mini")).progress,"W3D1")
 assert.deepEqual(issues,[])
 console.log("Chrome passed · E, invalid YAML, source, preview, file catalog, ZIP edit/import, undo, single file drop, reload")
}finally{
 if(issues.length)console.error(issues)
 await browser.close()
}
