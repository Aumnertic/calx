// Launch only the e2e build, with a private HOME and MyGo test socket.
// The normal .app never imports plugins/automation.
import {spawn, execFileSync} from "node:child_process"
import {mkdtemp, readFile, readdir, rm, writeFile} from "node:fs/promises"
import {createConnection} from "node:net"
import {once} from "node:events"
import {join} from "node:path"
import {setTimeout as sleep} from "node:timers/promises"
import assert from "node:assert/strict"

assert.equal(process.platform, "darwin", "Run the macOS test on a Mac")
const home = await mkdtemp("/tmp/cal-screen-")
const bin = join(home,"CalQA")
const profile = join(home,"Library/Application Support/Aumn Cal Desk/desk.json")
const shots = process.env.DESK_SHOTS
const data = async () => JSON.parse(await readFile(profile,"utf8"))
const marker = " · 中文输入 🦀"
let seq = 0
async function session(index, test) {
  const socket = join(home,"test" + index + ".sock")
  const child = spawn(bin, [], {
    env:{...process.env, HOME:home, MYGO_AUTOMATION:socket}, stdio:"inherit"
  })
  const exited = once(child,"exit")
  const request = async (method, params={}) => {
    const s = createConnection(socket)
    s.setTimeout(10000, () => s.destroy(new Error("MyGo request timed out")))
    try {
      await once(s, "connect")
      const id = ++seq
      s.write(JSON.stringify({id, method, params})+"\n")
      let buffer = ""
      s.setEncoding("utf8")
      for await (const chunk of s) {
        buffer += chunk
        if (!buffer.endsWith("\n")) continue
        const response = JSON.parse(buffer)
        assert.equal(response.id, id)
        if (response.error) throw new Error(JSON.stringify(response.error))
        return response.result
      }
      throw new Error("MyGo closed the connection")
    } finally { s.destroy() }
  }
  const send = async event => {
    await request("input", {events:[event]})
    await sleep(130)
  }
  const key = key => send({type:"key",key})
  const type = text => send({type:"text",text})
  const shot = async name => {
    await sleep(620)
    if (!shots) return
    const {png, width, height} = await request("capture")
    assert.ok(width > 300 && height > 300)
    await writeFile(join(shots,"mac-"+name+".png"),Buffer.from(png,"base64"))
  }
  const visible = async label => {
    // The first composed frame can arrive after input on a cold launch.
    // Wait for the actual UI node rather than relying on a fixed frame count.
    let tree
    for(let n=0;n<40;n++){
      tree=await request("tree")
      if(JSON.stringify(tree).includes(label))return
      await sleep(80)
    }
    assert.fail("Missing " + label + " on " + tree.nodes.map(x=>x.label).filter(Boolean).slice(0,45).join(" "))
  }
  try {
    for(let i=0; ;i++) {
      assert.equal(child.exitCode,null)
      const info = await request("windows").catch(e=>{
        if (!["ENOENT","ECONNREFUSED"].includes(e.code)) throw e
      })
      if (info?.windows.some(w=>w.title==="calx" && w.kind==="content" && w.visible)) break
      assert.ok(i<100,"No native window")
      await sleep(100)
    }
    await visible("calx 原野")
    await test({key,type,shot,visible})
  } finally {
    if (child.exitCode===null) child.kill("SIGTERM")
    const grace = setTimeout(() => child.kill('SIGKILL'),3000)
    try { await exited } finally { clearTimeout(grace) }
  }
}
try {
  execFileSync("go", ["build","-tags=e2e","-o",bin,"."], {stdio:"inherit"})
  await session(1, async ({key,type,shot,visible})=>{
    await shot("home")
    await key("Down")
    await key("Enter")
    await shot("learning")
    await key("Down")
    await key("Enter")
    await shot("mini")
    await key("Shift+E")
    await visible("保存条目")
    await type(marker)
    await shot("markdown")
    await key("CmdOrCtrl+S")
    assert.ok((await data()).Board.entries.find(e=>e.id==="mini").note.endsWith(marker))
    await key("Escape")
    await key("CmdOrCtrl+K")
    await type(">设置")
    await key("Enter")
    await visible("保存设置")
    await shot("settings")
  })
  await session(2, async ({key,visible,type})=>{
    await key("Down")
    await key("Enter")
    await key("Down")
    await key("Enter")
    await key("Shift+E")
    await visible("保存条目")
    await type("✓")
    await key("CmdOrCtrl+S")
    assert.ok((await data()).Board.entries.find(e=>e.id==="mini").note.endsWith(marker+"✓"))
  })
  await session(3, async ({key,type,shot,visible})=>{
    await key("CmdOrCtrl+1")
    await visible("周视图")
    await shot("calendar")
    await key("M")
    await visible("月历")
    await shot("month")
    await key("Y")
    await visible("年历")
    await key("W")
    await key("Q")
    await visible("快速录入日程")
    await type("2027-01-06 13:30-17:00 市集布展")
    await shot("quick")
    await key("Enter")
    await visible("保存日程")
    await shot("appointment")
    await key("CmdOrCtrl+S")
    await visible("周视图")
    const state = await data()
    const event = state.Board.entries.find(e=>e.title==="市集布展")
    assert.equal(event?.at,"2027-01-06T13:30")
    assert.equal(state.schedules[event.id].end,"2027-01-06T17:00")
    await shot("saved")
  })
  await session(4, async ({key,visible,type,shot})=>{
    await key("CmdOrCtrl+2")
    await visible("月历")
    const state = await data()
    assert.equal(state.Board.entries.filter(x=>x.title==="市集布展").length,1)
    await key("Escape")
    await key("CmdOrCtrl+N")
    await visible("快速新建标题")
    await type("/目标 写好周报")
    await shot("capture")
    await key("Tab")
    await visible("文稿标题")
    await type("先读完上周的活动。")
    await shot("compose")
    await key("CmdOrCtrl+S")
    const goal=(await data()).Board.entries.find(x=>x.title==="写好周报")
    assert.equal(goal?.kind,"goal")
    assert.equal(goal?.note,"先读完上周的活动。")
    await key("CmdOrCtrl+Shift+N")
    await visible("集合名称")
    await type("本周学习")
    await shot("collection")
    await key("CmdOrCtrl+S")
    assert.equal((await data()).Collections.at(-1).Title,"本周学习")
  })
  await session(5, async ({key,visible,type,shot})=>{
    await key("CmdOrCtrl+K")
    await type(">亮色主题")
    await key("Enter")
    await shot("light")
    assert.equal((await data()).settings.theme,"light")
    await key("Down")
    await key("Enter")
    await key("Down")
    await key("Enter")
    await shot("light-trail")
    await key("Shift+E")
    await visible("文稿正文")
    await key("Enter")
    await key("Enter")
    await type("/待")
    await visible("插入待办")
    await shot("slash")
    await key("Enter")
    await type("检查写入顺序")
    await key("CmdOrCtrl+Shift+P")
    await visible("实时预览栏")
    await shot("compare")
    await key("CmdOrCtrl+S")
    assert.ok((await data()).Board.entries.find(e=>e.id==="mini").note.endsWith("- [ ] 检查写入顺序"))
  })
  await session(6, async ({key,visible,type,shot})=>{
    assert.equal((await data()).settings.theme,"light")
    await key("CmdOrCtrl+K")
    await type(">自定义主题")
    await key("Enter")
    await visible("主题 CSS")
    const css=":root { --today: #246846; --accent: #245959; }"
    await type(css)
    await shot("theme")
    await key("CmdOrCtrl+S")
    await shot("theme-applied")
    assert.equal((await data()).settings.lightThemeCSS,css)
    await key("CmdOrCtrl+1")
    await visible("周视图")
    await shot("light-agenda")
  })
  const dir=join(home,"Library/Application Support/Aumn Cal Desk/Entities")
  const names=await readdir(dir)
  const file=join(dir,names.find(name=>name.startsWith("track-mini-")&&name.endsWith(".md")))
  const old=await readFile(file,"utf8")
  assert.match(old,/^---\nkind: track\nid: mini\n/)
  assert.match(old,/检查写入顺序/)
  const edit=old.replace("kind: track","kind: track\nprogress: W5  # 文件往返")
  await session(7,async({key,type,shot,visible})=>{
    await key("CmdOrCtrl+K")
    await type(">工作区文件")
    await key("Enter")
    await visible("搜索工作区文件")
    await type("Mini-KV")
    await shot("files")
    await key("Enter")
    await visible("文件源码")
    await key("CmdOrCtrl+A")
    await type(edit)
    await shot("source")
    await key("CmdOrCtrl+Enter")
    await shot("source-preview")
    await key("CmdOrCtrl+S")
    await visible("搜索工作区文件")
    assert.equal((await data()).Board.entries.find(e=>e.id==="mini").progress,"W5")
    for(let n=0;n<55&&!((await readFile(file,"utf8")).includes("文件往返"));n++)await sleep(85)
    assert.equal(await readFile(file,"utf8"),edit)
  })
  const ext=edit+"\n仅在外部文稿中修改。\n"
  await writeFile(file,ext)
  await session(8,async({key,type,shot,visible})=>{
    await key("CmdOrCtrl+K")
    await type(">工作区文件")
    await key("Enter")
    await visible("搜索工作区文件")
    await type("Mini-KV")
    await key("Enter")
    await visible("对照本机文件")
    await shot("external-guard")
    await key("CmdOrCtrl+S")
    assert.equal(await readFile(file,"utf8"),ext)
    assert.ok(!(await data()).Board.entries.find(e=>e.id==="mini").note.includes("仅在外部"))
  })
  console.log("macOS passed · isolated app, keyboard navigation, Markdown, slash commands, live preview, Chinese text, themes, calendar, relaunch, file round trip and external edit protection")
} finally { await rm(home,{force:true,recursive:true}) }
