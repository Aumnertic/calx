// Development-only check using the previous board's local Playwright install.
import { chromium } from "../board/node_modules/playwright-core/index.mjs"
import assert from "node:assert/strict"
import { join } from "node:path"
const browser = await chromium.launch({ channel: "chrome", args: ["--enable-unsafe-swiftshader"] })
const p = await browser.newPage({ viewport: { width: 1380, height: 880 } })
const errors = []
const snap = async (name) => {
  if (process.env.FIELD_SHOTS)
    await p.screenshot({ path: join(process.env.FIELD_SHOTS, name + ".png") })
}
const pause = async (ms = 450) => p.waitForTimeout(ms)
const read = () => p.evaluate(() => JSON.parse(localStorage.getItem("aumn.field.v1")))
const data = async () => {
  await pause()
  return await read()
}
p.on("pageerror", (e) => errors.push(e.message))
p.on("console", (msg) => {
  if (msg.type() === "error") errors.push(msg.text().slice(0, 180))
})
const drag = async ([x, y], [u, v]) => {
  await p.mouse.move(x, y)
  await p.mouse.down()
  await p.mouse.move(u, v, { steps: 8 })
  await p.mouse.up()
}
try {
  await p.goto(process.env.FIELD_URL || "http://127.0.0.1:5198/")
  await p.waitForSelector("canvas", { timeout: 9000 })
  await pause(1200)
  await snap("web")
  await p.mouse.dblclick(280, 285)
  await p.mouse.move(0, 0)
  await pause(600)
  await snap("focus")
  await p.keyboard.press("Escape")
  await pause()
  await p.keyboard.press("Escape")
  await pause()
  await drag([280, 285], [685, 420])
  let f = await data()
  assert.deepEqual(f.Tray, ["mini"])
  assert.equal(f.Placed.mini, undefined)
  await p.keyboard.press("Control+z")
  assert.ok(!(await data()).Tray?.length)
  await p.keyboard.press("Control+Shift+z")
  assert.deepEqual((await data()).Tray, ["mini"])
  await p.keyboard.press("/")
  await pause(120)
  await p.keyboard.insertText("调试线索")
  await p.keyboard.press("Enter")
  await pause(600)
  await snap("idea")
  await p.keyboard.press("0")
  await pause()
  await p.keyboard.press("n")
  await pause(120)
  await p.keyboard.insertText("跨端画布输入测试")
  await p.keyboard.press("Enter")
  f = await data()
  assert.equal(f.Board.entries.at(-1).title, "跨端画布输入测试")
  await p.reload()
  await pause(1300)
  assert.equal((await read()).Board.entries.at(-1).title, "跨端画布输入测试")
  await p.mouse.move(720, 410)
  await p.mouse.wheel(0, 120)
  await pause()
  await p.keyboard.press("0")
  await p.mouse.click(110, 810)
  await p.mouse.move(0, 0)
  await pause(600)
  await snap("review")
  assert.deepEqual(errors, [])
  console.log(
    "Chrome WASM smoke passed · drag, undo, redo, input, persistence. Captured focus, idea, review.",
  )
} finally {
  await browser.close()
}
