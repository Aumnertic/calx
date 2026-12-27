import { chromium } from 'playwright-core'
import { createServer } from 'vite'
import assert from 'node:assert/strict'
import { ymd } from '../src/model.ts'

const server = await createServer({
  server: { host: '127.0.0.1', port: 5196, strictPort: false },
  logLevel: 'error',
})
await server.listen()
const url = server.resolvedUrls.local[0]
let browser
try {
  browser = await chromium.launch(
    process.env.CHROME_BIN ? { executablePath: process.env.CHROME_BIN } : { channel: 'chrome' },
  )
  const p = await browser.newPage({
    viewport: { width: 1366, height: 900 },
    locale: 'zh-CN',
    reducedMotion: 'reduce',
  })
  // Saturday guarantees a non-empty set of both recent and previous-day examples.
  await p.clock.setFixedTime(new Date(2026, 11, 26, 16))
  p.setDefaultTimeout(3500)
  const errors = []
  p.on('pageerror', (e) => errors.push(e.message))
  p.on('console', (e) => {
    if (e.type() === 'error') errors.push(e.text())
  })
  const button = (name, scope = p) => scope.getByRole('button', { name, exact: true })
  const click = (name, scope = p) => button(name, scope).click()
  const d = p.getByRole('dialog')
  const exit = () => p.keyboard.press('Escape')
  const storage = () =>
    p.evaluate(() =>
      JSON.parse(localStorage.getItem('aumn.board.v1.' + (localStorage.getItem('aumn.space') || 'demo'))),
    )
  const nav = async (name) => {
    if (p.viewportSize().width <= 930) await click('菜单')
    await click(name, p.locator('.sidebar:visible nav').first().locator('..'))
  }
  await p.goto(url)
  await p.getByRole('heading', { name: '本周概览' }).waitFor()
  await click('下一周')
  assert.equal(await p.locator('.week-id').innerText(), 'W53')
  await click('本周')
  await click('月')
  await p.getByRole('heading', { name: '本月概览' }).waitFor()
  await click('年')
  await click('周')
  await click('写周报')
  await d.locator('textarea').fill('从实验里学到了什么')
  await d.locator('summary').click()
  await d.locator('details .list-row').first().click()
  await click('保存', d)
  assert.match((await storage()).periods['week/2026-12-21'].reflection, /从实验里学到了什么\n- /)
  await click('本周展望')
  await d.locator('textarea').fill('只保留一个方向')
  await click('保存', d)
  await p.reload()
  await p.getByText('只保留一个方向').waitFor()
  await p.locator('.attention .list-row').filter({ hasText: 'OS101' }).click()
  await click('下周一', d)
  await exit()
  await p.waitForFunction(() => document.querySelector('.attention .number').textContent === '2')
  await click('记下想法')
  await d.getByLabel('标题').fill('交错顺序测试')
  await click('Mini-KV', d)
  await click('Rust', d)
  await click('保存', d)
  await click('交错顺序测试')
  assert.equal(await d.locator('.connection').count(), 2)
  await click('添加关联', d)
  await d.getByRole('searchbox').fill('文档共写营')
  await d.locator('.results button').first().click()
  await d.getByLabel('关系').selectOption('inspired')
  await click('建立关联', d)
  assert.equal(await d.locator('.connection').count(), 3)
  await click('在图谱中查看', d)
  await click('Mini-KV', p.locator('.graph'))
  assert.equal(await p.getByLabel('图谱中心').inputValue(), 'mini')
  await click('返回')
  await p.getByLabel('图谱中心').selectOption('sensitivity')
  await p.locator('.graph-info button').filter({ hasText: '待确认' }).click()
  await click('确认关联', d)
  await exit()
  assert.equal((await storage()).links.filter((l) => l.proposed).length, 0)
  await p.keyboard.press('Meta+k')
  await d.getByRole('searchbox').fill('交错顺序测试')
  await p.keyboard.press('Enter')
  await click('编辑', d)
  await d.getByLabel('标题').fill('独立测试')
  await click('保存', d)
  await click('删除', d)
  await click('确认删除', d)
  assert.ok(!(await storage()).entries.some((e) => e.title === '独立测试'))
  await nav('待办')
  await button('标记完成').first().click()
  assert.ok((await storage()).entries.some((e) => e.kind === 'todo' && e.status === 'done'))
  await nav('日历')
  await click('添加日程')
  await d.getByLabel('标题').fill('日历验证')
  await click('保存', d)
  assert.equal(await p.locator('.calendar-line').filter({ hasText: '日历验证' }).count(), 1)
  await p.locator('.profile').click()
  await d.locator('.list-row').filter({ hasText: '个人空间' }).click()
  await p.getByRole('heading', { name: '本周概览' }).waitFor()
  assert.equal((await storage()).entries.length, 0)
  await p.keyboard.press('n')
  await d.getByLabel('标题').fill('个人空间测试')
  await click('保存', d)
  await p.reload()
  await click('个人空间测试', p.locator('.timeline'))
  await exit()
  await p.locator('.profile').click()
  await d
    .locator('input[type=file]')
    .setInputFiles({ name: 'invalid.json', mimeType: 'application/json', buffer: Buffer.from('{}') })
  await d.locator('.warning').waitFor()
  await d
    .locator('input[type=file]')
    .setInputFiles({
      name: 'snapshot.json',
      mimeType: 'application/json',
      buffer: Buffer.from(
        JSON.stringify({
          events: [],
          goals: [],
          todos: [],
          tracked_items: [{ title: '快照导入', id: 'test', created_at_ms: Date.now() }],
          tracked_updates: [],
        }),
      ),
    })
  await click('确认替换', d)
  assert.equal((await storage()).entries[0].title, '快照导入')
  await p.locator('.profile').click()
  await d.locator('.list-row').filter({ hasText: '示例空间' }).click()
  await p.getByText('只保留一个方向').waitFor()
  console.log(
    'Journal, review scheduling, links, search, editing, calendar, todos, import and space isolation OK',
  )
  for (const width of [320, 390, 768, 940, 1024, 1440]) {
    await p.setViewportSize({ width, height: 820 })
    for (const view of ['主线', '日历', '目标', '时间线', '想法', '回顾与展望', '关系图谱', '概览']) {
      await nav(view)
      const overflow = await p.evaluate(() => document.documentElement.scrollWidth - innerWidth)
      assert.equal(overflow, 0, view + ' overflows at ' + width)
    }
    await click('记下想法')
    const form = await d.evaluate((el) => el.scrollWidth - el.clientWidth)
    assert.equal(form, 0, 'Form overflows at ' + width)
    await exit()
  }
  await p.setViewportSize({ width: 390, height: 844 })
  await click('记下想法')
  await d.getByLabel('标题').fill('手机上的记录')
  await click('保存', d)
  await click('手机上的记录', p.locator('.timeline'))
  await click('明天', d)
  assert.equal((await storage()).entries[0].review, ymd(new Date(2026, 11, 27)))
  assert.deepEqual(errors, [])
  console.log('8 views across 6 viewport sizes and mobile editing OK')
} finally {
  await browser?.close()
  await server.close()
}
