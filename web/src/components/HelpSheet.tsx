import { useCal } from "../store";
import { closeHelp } from "../actions";
import { Sheet } from "./Sheet";

const SHORTCUTS: readonly [string, string][] = [
  ["N", "新建一件事"],
  ["E", "编辑当前或队列第 1 件事"],
  ["1 – 4", "直接开始对应顺位的任务"],
  ["R", "休息 5 分钟"],
  ["F", "切到自由时间"],
  ["?", "打开或关闭使用说明"],
  ["Esc", "逐层关闭菜单或浮层"],
];

function HelpBody() {
  return (
    <div className="help-body">
      <section className="help-sec">
        <h3>不断流的一天</h3>
        <p className="help-lead">
          时间不会“暂停”，你始终处在三种状态之一，没有红色警告，也没有强制停止按钮。
        </p>
        <ul className="help-list">
          <li>
            <span className="help-dot" data-kind="work" aria-hidden="true" />
            <div>
              <strong>专注</strong>
              <span>正向计时，只记录投入，不设倒计时压迫。轻点大计时器可直接休息 5 分钟。</span>
            </div>
          </li>
          <li>
            <span className="help-dot" data-kind="rest" aria-hidden="true" />
            <div>
              <strong>休息</strong>
              <span>默认 5 分钟柔光倒计时，超时后温和转为 +MM:SS，无闹钟。轻点计时器可回到刚才做的事。</span>
            </div>
          </li>
          <li>
            <span className="help-dot" data-kind="free" aria-hidden="true" />
            <div>
              <strong>自由时间</strong>
              <span>未安排具体任务时的留白状态；点击列表任意一行即可直接切换开始。</span>
            </div>
          </li>
          <li>
            <span className="help-dot" data-kind="wall" aria-hidden="true" />
            <div>
              <strong>固定日程</strong>
              <span>会议、课程等锁死时间的安排会显示在「今天」的日程轨上；开始前只温和提示，不强行打断专注。</span>
            </div>
          </li>
          <li>
            <span className="help-dot" data-kind="sleep" aria-hidden="true" />
            <div>
              <strong>时间轴与睡眠</strong>
              <span>右侧时间轴采用非线性压缩刻度，10 分钟短任务清晰可读、长空档自动折叠；向上滑动或点顶部可回看昨天及更早记录，手机端开启自动睡眠后也会同步显示。</span>
            </div>
          </li>
        </ul>
      </section>

      <section className="help-sec">
        <h3>标签与排序</h3>
        <p className="help-lead">
          系统根据<strong>重要 / 紧急</strong>、<strong>当前时段偏好</strong>（可在「设置 → 时段」微调）以及<strong>距下一日程的空档长度</strong>自动排序。
        </p>
        <dl className="help-defs">
          <div>
            <dt>耗时量级</dt>
            <dd>
              <span className="help-chip">分钟级</span>
              <span className="help-chip">小时级</span>
              <span className="help-chip">天级</span>
              <p>只表示大概要花多少时间（用于匹配空档与时段），与重不重要无关，也不是倒计时。</p>
            </dd>
          </div>
          <div>
            <dt>难度</dt>
            <dd>
              <span className="help-chip">简单</span>
              <span className="help-chip">困难</span>
              <p>表示推进或起手的阻力——不一定指烧脑，也可能是体力麻烦或心理抗拒。</p>
            </dd>
          </div>
          <div>
            <dt>虚线下划线</dt>
            <dd>
              <span className="help-inferred-demo">分钟级</span>
              <p>表示由助手根据任务描述自动推测的属性；点开编辑确认或修改后，虚线会自动消失。</p>
            </dd>
          </div>
        </dl>
      </section>

      <section className="help-sec">
        <h3>推迟、截止与重复习惯</h3>
        <ul className="help-plain">
          <li>
            <strong>推迟（期望处理时间）</strong>：可在新建时或行尾 <code>⋯</code> 选择「推迟」。到点前任务会退隐至列表底部「已推迟」，<strong>绝不修改真实截止日期</strong>；若推迟时间晚于截止日期，界面会温和提示「晚于截止」但不拦截。跨过原定时间仍未做时，队列里会轻声提示「原定某日处理」。
          </li>
          <li>
            <strong>截止日期（DDL）与自动加急</strong>：临近截止或已逾期时，系统会在排序时按量级动态提升紧急权重（默认分钟级 / 小时级提前 24 小时、天级提前 48 小时），不修改任务本身保存的手动紧急标记；可在「设置 → 自动化」中调整时长或关闭。
          </li>
          <li>
            <strong>重复习惯</strong>：支持「今天做过了」（防内疚打卡，打完仍可继续计时）与「今天跳过」。
          </li>
        </ul>
      </section>

      <section className="help-sec">
        <h3>键盘快捷键</h3>
        <div className="help-keys">
          {SHORTCUTS.map(([key, desc]) => (
            <div key={key} className="help-key-row">
              <kbd>{key}</kbd>
              <span>{desc}</span>
            </div>
          ))}
        </div>
      </section>
    </div>
  );
}

export function HelpSheet() {
  const open = useCal((s) => s.helpOpen);
  const readOnly = useCal((s) => s.readOnly);
  if (readOnly) return null;
  return (
    <Sheet open={open} title="使用说明" labelId="help-title" onClose={closeHelp} className="help-sheet">
      <HelpBody />
    </Sheet>
  );
}
