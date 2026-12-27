import { addDays, monday, period } from './model.ts'
import type { Board, Entry, Link } from './model.ts'

// Fictional local examples, dated relative to the first visit. These are never sent to calx.
export function sample(today: string): Board {
  const day = (n: number) => addDays(today, n)
  const at = (n: number, time = '10:00') => day(n) + 'T' + time
  const entries: Entry[] = [
    {
      id: 'mini',
      kind: 'track',
      title: 'Mini-KV',
      tone: 'iris',
      icon: 'layers',
      note: 'W1D6 · 写入路径。完成 MemTable 的冻结，接下来是 Flush。',
      next: '从 MemTable::flush 继续，验证写入顺序。',
      at: at(-18),
    },
    {
      id: 'os',
      kind: 'track',
      title: 'OS101',
      tone: 'mint',
      icon: 'book',
      note: '上次读到第 15 章，地址转换。',
      next: '从第 16 章「分段」继续',
      at: at(-26),
      reviewEvery: 7,
    },
    {
      id: 'course',
      kind: 'track',
      title: 'LAB 12-345',
      tone: 'sky',
      icon: 'db',
      note: 'L3 · 存储 I，Slotted Page 和 Tuple 布局。',
      next: '推演槽位删除和跨页扩容。',
      at: at(-24),
    },
    {
      id: 'rust',
      kind: 'track',
      title: 'Rust',
      tone: 'orange',
      icon: 'code',
      note: '通过并发与系统实现理解 Rust。',
      next: '想一想锁守卫和 Arc 的生命周期。',
      at: at(-32),
    },
    {
      id: 'catalog',
      kind: 'track',
      title: '开放书目',
      tone: 'blue',
      icon: 'git',
      note: '维护一份可检索的社区书目。',
      at: at(-28),
    },
    {
      id: 'indexer',
      kind: 'track',
      title: '开源索引库',
      tone: 'mint',
      icon: 'db',
      note: '社区协作、PR 和代码审阅。',
      at: at(-60),
    },
    {
      id: 'guide',
      kind: 'track',
      title: '文档共写营',
      tone: 'purple',
      icon: 'orbit',
      note: '为开放书目补一份贡献指南。',
      next: '检查指南里的安装步骤',
      at: at(-20),
      review: day(-2),
    },
    {
      id: 'blog',
      kind: 'track',
      title: 'Blog',
      tone: 'rose',
      icon: 'pen',
      note: '积累有实际例子的技术文章和随笔。',
      next: '梳理最近的选题。',
      at: at(-40),
    },
    {
      id: 'eng',
      kind: 'track',
      title: '英语',
      tone: 'purple',
      icon: 'language',
      note: '听力与口语，先从简短的工作交流开始。',
      at: at(-5),
    },
    {
      id: 'commons',
      kind: 'track',
      title: '开源导览',
      tone: 'blue',
      icon: 'compass',
      note: '随手记录感兴趣的项目和社区。',
      at: at(-7),
    },
    {
      id: 'cal',
      kind: 'track',
      title: 'calx',
      tone: 'iris',
      icon: 'calendar',
      note: '让每条主线都有可追溯的来路。',
      at: at(-20),
    },
    { id: 'sketch', kind: 'track', title: '水彩练习', status: 'paused', note: '等新颜料到货后再试一张色卡。', at: at(-12) },
    {
      id: 'exchange',
      kind: 'track',
      title: '社区换书市集',
      tone: 'orange',
      icon: 'trophy',
      note: '按类别整理捐赠的图书，给摊位准备分类牌。',
      next: '向图书馆确认桌椅数量',
      at: at(-18),
      review: today,
    },
    {
      id: 'storage',
      kind: 'goal',
      title: '独立实现一个 LSM 存储引擎',
      note: '从可运行的例子解释读写路径、恢复和压缩。',
      at: at(-28),
    },
    {
      id: 'join',
      kind: 'goal',
      title: '参与一次完整的上游协作',
      note: '从复现、讨论到验证反馈。',
      at: at(-19),
    },
    {
      id: 'guard',
      kind: 'activity',
      title: '梳理 Freeze 与 Flush 的锁生命周期',
      note: '克隆 Arc 能延长对象的生命，锁守卫在什么时候释放还要单独看。接下来用一个具体的交错顺序检查读写。',
      at: at(0, '14:32'),
      icon: 'layers',
      tone: 'iris',
      source: 'Agent',
    },
    {
      id: 'concept',
      kind: 'idea',
      title: '让想法和经历在 calx 里产生联系',
      note: '从一个想法出发，看看有哪些真实经历启发了它。关系也应该能被回溯。',
      at: at(0, '11:18'),
      icon: 'light',
      tone: 'orange',
    },
    {
      id: 'pr',
      kind: 'activity',
      title: '跟进开放书目的分类讨论',
      note: '挑出跨类别的十本书，比较单标签和多标签的检索结果。',
      at: at(0, '09:46'),
      icon: 'git',
      tone: 'blue',
      source: 'Agent',
    },
    {
      id: 'post',
      kind: 'activity',
      title: '整理存储引擎的写作素材',
      note: '把最近遇到的写入可见性问题放到文章提纲里。',
      at: at(-1, '20:15'),
      icon: 'pen',
      tone: 'rose',
    },
    {
      id: 'voice',
      kind: 'activity',
      title: '英语听力练习 · 图书馆导览',
      note: '听一段导览，试着复述借阅规则。',
      at: at(-1, '15:30'),
      icon: 'language',
      tone: 'purple',
    },
    {
      id: 'region',
      kind: 'activity',
      title: '检查书目索引的搜索结果',
      note: '核对书名包含空格和标点时的结果。',
      at: at(-1, '10:24'),
      icon: 'git',
      tone: 'mint',
      source: 'Agent',
    },
    {
      id: 'sensitivity',
      kind: 'idea',
      title: '调试线索',
      note: '把第一次注意到异常时的输入和输出放在一起，方便回头复现。',
      at: at(-2, '21:35'),
    },
    {
      id: 'review',
      kind: 'activity',
      title: '代码审阅',
      note: '检查边界值和错误处理是否有测试覆盖。',
      at: at(-2, '16:40'),
      tone: 'iris',
      icon: 'git',
    },
    {
      id: 'break',
      kind: 'idea',
      title: '用转发指针解决跨页更新',
      note: '记录移动后，指向原先槽位的引用如何找到它？',
      at: at(-3, '18:20'),
    },
    {
      id: 'note',
      kind: 'activity',
      title: '推演 Slotted Page 的删除和空间回收',
      note: '保留槽位，延后整理，比较写放大。',
      at: at(-3, '14:10'),
      icon: 'db',
      tone: 'sky',
    },
    {
      id: 'origin',
      kind: 'idea',
      title: '想法的来路',
      note: '记录一个问题发生时的语境，或许比只留下结论更有用。',
      at: at(-2, '22:20'),
      tone: 'blue',
    },
    {
      id: 'error',
      kind: 'idea',
      title: '错误归因',
      note: '一道错题背后，是什么让我在那一步选择了错误的路径？',
      at: at(-5, '11:10'),
      tone: 'purple',
    },
    {
      id: 'read',
      kind: 'activity',
      title: '阅读开源项目的贡献指南',
      note: '比较了两份新手指引，整理出缺少的步骤。',
      at: at(-5, '10:10'),
      icon: 'compass',
    },
    {
      id: 'resume',
      kind: 'activity',
      title: '读完地址转换的基本机制',
      note: 'OS101 第 15 章。',
      at: at(-9, '15:05'),
      icon: 'book',
      tone: 'mint',
    },
    {
      id: 'weekend',
      kind: 'event',
      title: '写周报和下周展望',
      note: '回头看看最近写下的想法。',
      at: at(1, '19:30'),
    },
    { id: 'meet', kind: 'event', title: '存储引擎读书会', note: '分享这周的实验。', at: at(0, '20:00') },
    {
      id: 'flush',
      kind: 'todo',
      title: '实现 MemTable::flush',
      note: '用顺序写入测试覆盖空值和 tombstone。',
      at: at(-1),
    },
    { id: 'a', kind: 'todo', title: '整理换书清单', note: '汇总登记表里的书名和作者。', at: at(-2) },
    {
      id: 'b',
      kind: 'todo',
      title: '核对场地预约',
      note: '确认活动室入口和可用桌椅。',
      at: at(-2),
    },
  ]
  const links: Link[] = []
  function link(from: string, rel: Link['rel'], ...ids: string[]) {
    for (const to of ids) links.push({ from, to, rel })
  }
  link('guard', 'progress', 'mini', 'rust')
  link('concept', 'related', 'cal')
  link('concept', 'inspired', 'origin')
  link('origin', 'inspired', 'sensitivity')
  link('pr', 'progress', 'catalog', 'guide')
  link('post', 'progress', 'blog', 'mini')
  link('region', 'progress', 'indexer')
  link('voice', 'progress', 'eng')
  link('sensitivity', 'inspired', 'review', 'mini', 'error')
  link('sensitivity', 'related', 'blog')
  link('review', 'progress', 'mini', 'rust')
  link('read', 'progress', 'commons')
  link('break', 'inspired', 'note')
  link('note', 'progress', 'course')
  link('resume', 'progress', 'os')
  link('a', 'part', 'exchange')
  link('b', 'part', 'exchange')
  link('flush', 'part', 'mini')
  link('meet', 'related', 'storage')
  link('mini', 'progress', 'storage')
  link('course', 'supports', 'storage')
  link('rust', 'supports', 'storage')
  link('catalog', 'progress', 'join')
  link('join', 'progress', 'guide')
  link('catalog', 'related', 'commons')
  links.push({ from: 'sensitivity', to: 'rust', rel: 'related', by: 'Agent', proposed: true })
  const periods = {
    [period(today, 'week').key]: {
      outlook:
        '给 Mini-KV 写一个读取示例，整理开放书目的分类意见。\n留点时间，把最近关于「调试线索」的想法写下来。',
      reflection: '',
    },
    [period(day(-7), 'week').key]: {
      outlook: '把存储和操作系统里相互关联的知识串起来。',
      reflection: '从地址转换一路追到分配器，留下了几个值得继续追的问题。',
    },
    [period(addDays(monday(today), 7), 'week').key]: {
      outlook: '准备社区换书市集的书目标签。\n试着写完 Flush 的第一个测试。',
      reflection: '',
    },
    [period(today, 'month').key]: {
      outlook: '理解存储引擎里的数据是怎么写下去的。\n尝试参与一次上游协作，记下值得展开的想法。',
      reflection: '',
    },
  }
  return { entries, links, periods, pins: ['mini', 'catalog', 'guide', 'blog'] }
}
