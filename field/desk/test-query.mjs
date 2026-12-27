// Runs a private static origin for this build. Never opens the user's saved workspace.
import { chromium } from "../../board/node_modules/playwright-core/index.mjs"
import { createServer } from "node:http"
import { once } from "node:events"
import assert from "node:assert/strict"
import { readFile } from "node:fs/promises"
import { join } from "node:path"

const root = process.env.CAL_QUERY_BUILD || "dist/web"
const shots = process.env.CAL_QUERY_SHOTS
const files = { html:"text/html", js:"text/javascript", wasm:"application/wasm", png:"image/png", svg:"image/svg+xml" }
const server = createServer(async (req,res) => {
  const path = req.url === "/" ? "index.html" : req.url.slice(1)
  const type = files[path.split(".").at(-1)]
  if (!/^[\w.-]+$/.test(path) || !type) {res.writeHead(404).end();return}
  try {
    const file = await readFile(join(root,path))
    res.writeHead(200,{"content-type":type}).end(file)
  } catch {
    res.writeHead(404).end()
  }
})
server.listen(0,"127.0.0.1")
await once(server,"listening")
let browser
try {
  browser = await chromium.launch({channel:"chrome",args:["--enable-unsafe-swiftshader"]})
  const page = await browser.newPage({viewport:{width:1350,height:860},timezoneId:"Asia/Shanghai"})
  const pause = (ms=350)=>page.waitForTimeout(ms)
  const key = async k=>{await page.keyboard.press(k);await pause(125)}
  const input = async text=>{await page.keyboard.insertText(text);await pause(320)}
  const data = ()=>page.evaluate(()=>JSON.parse(localStorage.getItem("aumn.cal.desk.v1")))
  const snap = async name=>{
    await page.mouse.move(0,0)
    await pause()
    if(shots)await page.screenshot({path:join(shots,"query-web-"+name+".png")})
  }
  const errors=[]
  page.on("pageerror",e=>errors.push(String(e)))
  page.on("console",m=>{if(m.type()==="error")errors.push(m.text().slice(0,200))})
  try {
    await page.goto("http://127.0.0.1:"+server.address().port+"/")
    await page.waitForSelector("canvas")
    await pause(1300)
    await snap("idle")
    await page.keyboard.type("Mini-KV",{delay:45})
    await snap("typed")
    await key("Enter")
    await pause()
    await key("t")
    await snap("open")
    const start = await data()
    assert.equal(start?.Board.entries.find(e=>e.id===start.Tray?.[0])?.title,"Mini-KV",
                 "typing directly in the field must open Mini-KV")
    await key("Control+z")
    await key("Control+0")
    await key("Control+k")
    await input("$type:")
    await snap("types")
    await key("Enter")
    await input("$in:")
    await input("学习")
    await key("Enter")
    await snap("rules")
    await key("Control+Shift+Enter")
    await input("从查询保存的学习集合")
    await snap("save")
    await key("Enter")
    const saved=(await data())?.Collections.at(-1)
    assert.equal(saved?.Title,"从查询保存的学习集合")
    const learn = start.Collections.find(c=>c.Title==="学习主线")
    assert.ok(learn)
    assert.equal(saved.Query.Expression,"$type:track $in:@"+learn.ID.toLowerCase())
    await key("Control+0")
    await input(">捕捉")
    await snap("commands")
    await key("Enter")
    await input("原野命令面板测试 #存储")
    await key("Enter")
    const item=(await data())?.Board.entries.at(-1)
    assert.equal(item?.kind,"idea")
    assert.equal(item?.title,"原野命令面板测试 #存储")
    await key("Control+0")
    await key("/")
    await input("#存储")
    await key("Enter")
    await key("Enter")
    await pause()
    await key("t")
    assert.deepEqual((await data())?.Tray,[item.id])
    await key("Control+0")
    await page.setViewportSize({width:380,height:785})
    await pause()
    await key("Control+k")
    await input("$")
    await snap("narrow")
    assert.deepEqual(errors,[])
    console.log("WASM search passed: typeahead, opening, filter completion, dynamic collection, commands, tags and narrow layout")
  } catch (error) {
    await snap("failure")
    console.error(errors)
    throw error
  }
} finally {
  if(browser)await browser.close()
  server.close()
}
