const $ = id => document.getElementById(id)
const LANES = [
  ['可领取', ['ready']], ['进行中', ['doing']], ['待验收', ['review']],
  ['暂时不能做', ['blocked', 'waiting', 'paused']], ['最近结束', ['done', 'closed']],
]
const LABEL = { ready: '可领取', doing: '进行中', review: '待验收', blocked: '卡住', waiting: '等前置', paused: '已暂停', done: '已完成', closed: '已关闭' }
const KIND = { note: '进展', finish: '交付', handoff: '交接', blocked: '卡住', accept: '验收通过', return: '退回', close: '关闭', release: '收回', reopen: '重新打开', answer: '用户答复' }
const PRIORITY = ['P0 最急', 'P1', 'P2 一般', 'P3 不急']

let state = null, openTask = null, offline = false

// 所有内容都经过 textContent，任务文字不会被当成网页代码。
function h(tag, props = {}, ...kids) {
  const el = document.createElement(tag)
  for (const [k, v] of Object.entries(props)) {
    if (v == null || v === false) continue
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v)
    else if (k in el && k !== 'form') el[k] = v
    else el.setAttribute(k, v === true ? '' : v)
  }
  el.append(...kids.flat().filter(x => x != null && x !== false && x !== ''))
  return el
}

async function get(path) {
  const r = await fetch(path)
  if (!r.ok) throw new Error((await r.text()).trim())
  return r.json()
}

async function send(body) {
  let r
  try {
    r = await fetch('/do', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) })
  } catch { throw new Error('连不上 AgentDesk，请确认它还在运行') }
  const text = (await r.text()).trim()
  if (!r.ok) throw new Error(text)
  await refresh()
  return text
}

let toastTimer
function toast(text) {
  const el = $('toast')
  el.textContent = text
  el.hidden = false
  clearTimeout(toastTimer)
  toastTimer = setTimeout(() => { el.hidden = true }, 3500)
}

const who = name => name === 'me' ? '你' : name.replace(/^(.{14}).{8,}$/, '$1…')
const when = at => new Date(at).toLocaleString('zh-CN', { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit' })
const lines = text => text.split('\n').map(s => s.trim()).filter(Boolean)
const current = () => state?.projects.find(p => '#' + p.code === location.hash && !p.archived)

// ---------- 表单 ----------

function field(f) {
  const props = { name: f.name, value: f.value ?? '', required: f.required, placeholder: f.placeholder }
  let input
  if (f.options) input = h('select', { name: f.name }, f.options.map(([v, text]) => h('option', { value: v, selected: String(v) === String(f.value) }, text)))
  else input = f.long ? h('textarea', props) : h('input', { ...props, autocomplete: 'off', pattern: f.pattern, title: f.hint })
  return h('label', {}, f.label, input, f.hint && h('small', {}, f.hint))
}

function ask(title, fields, action, submit, intro) {
  const box = $('form'), error = h('p', { className: 'error', role: 'alert' })
  const button = h('button', { className: 'main' }, action)
  const form = h('form', {
    onsubmit: async e => {
      e.preventDefault()
      button.disabled = true
      error.textContent = ''
      try {
        const after = await submit(Object.fromEntries(new FormData(form)))
        box.close()
        if (typeof after === 'function') after()
        else if (after) toast(after)
      } catch (err) { error.textContent = err.message }
      button.disabled = false
    },
  }, fields.map(field), error, h('div', { className: 'row' }, button, h('button', { type: 'button', onclick: () => box.close() }, '取消')))
  box.replaceChildren(h('h1', {}, title), intro ? h('p', { className: 'dim' }, intro) : '', form)
  box.showModal()
}

const reason = (title, label, action, body) => ask(title, [{ name: 'text', label, long: true, required: true }], action, v => send({ ...body, ...v }))

const projectFields = (p = {}) => [
  { name: 'name', label: '名称', value: p.name, required: true, placeholder: '例如 Shopify 主题' },
  { name: 'root', label: '项目文件夹', value: p.root, hint: '可以不填，AI 接入时会登记' },
  { name: 'rules', label: '规则', value: p.rules, long: true, hint: '每个 AI 开始前都会看到，例如用什么语言、哪些不能改。以后随时能改' },
  { name: 'shared', label: '可以同时改的文件', value: (p.shared || []).join('\n'), long: true, hint: '每行一个，可用通配符，例如 *.md' },
]

function projectBody(v) {
  return { name: v.name, root: v.root, rules: v.rules, shared: lines(v.shared) }
}

function newProject() {
  const [name, ...rest] = projectFields()
  ask('新建 Project', [name, { name: 'project', label: '编号', required: true, pattern: '[A-Za-z][A-Za-z0-9]{1,11}', placeholder: '例如 SHOP', hint: '2 至 12 位英文字母或数字，任务编号会用到，例如 SHOP-1' }, ...rest],
    '新建', async v => {
      const code = v.project.toUpperCase()
      const body = projectBody(v)
      if (!body.root) delete body.root
      await send({ do: 'new-project', project: code, ...body })
      location.hash = code
      return () => showPrompt(state.projects.find(p => p.code === code))
    })
}

function showPrompt(p) {
  const box = $('form')
  const text = h('div', { className: 'prompt pre' }, p.prompt)
  box.replaceChildren(h('h1', {}, `让 AI 接入 ${p.name}`),
    h('p', { className: 'dim' }, '在这个项目的文件夹里打开任意能运行命令的 AI，新建对话，把下面的提示词发给它。每个项目只需要做一次。'),
    text,
    h('div', { className: 'actions' },
      h('button', {
        className: 'main', onclick: async () => {
          try { await navigator.clipboard.writeText(p.prompt); toast('已复制') } catch {
            getSelection().selectAllChildren(text)
            toast('没能自动复制，已选中文字，请手动复制')
          }
        },
      }, '复制提示词'), h('button', { onclick: () => box.close() }, '关闭')))
  box.showModal()
}

function editProject(p) {
  ask(`${p.code} 设置`, projectFields(p), '保存', v => send({ do: 'project', project: p.code, ...projectBody(v) }))
}

const taskFields = (t = {}) => [
  { name: 'title', label: '标题', value: t.title, required: true },
  { name: 'body', label: '说明', value: t.body, long: true },
  { name: 'accept', label: '验收条件', value: t.acceptance, long: true, hint: '做到什么程度算完成。留空的话由 AI 补上' },
  { name: 'priority', label: '优先级', value: t.priority ?? 2, options: PRIORITY.map((x, i) => [i, x]) },
  { name: 'need', label: '要先完成的任务', value: (t.needs || []).map(n => n.id).join(' '), hint: '写任务编号，多个用空格分开' },
]
const ids = text => text.toUpperCase().split(/[\s,，、]+/).filter(Boolean)

function newTask(p) {
  ask('新建任务', taskFields(), '新建', v => send({ ...v, do: 'add', project: p.code, priority: Number(v.priority), need: ids(v.need) }))
}

function editTask(t) {
  const fixed = t.status === 'review'
  const free = ['todo', 'blocked'].includes(t.status)
  ask(`修改 ${t.id}`, taskFields(t).filter(f => f.name === 'priority' || (f.name === 'need' ? free : !fixed)), '保存', v => {
    const body = { do: 'edit', id: t.id, rev: t.revision, priority: Number(v.priority) }
    if (!fixed) Object.assign(body, { title: v.title, body: v.body, accept: v.accept })
    if (free) {
      const had = t.needs.map(n => n.id), want = ids(v.need)
      body.need = want.filter(x => !had.includes(x))
      body.unneed = had.filter(x => !want.includes(x))
    }
    return send(body)
  }, fixed && '正在等验收，只能改优先级。')
}

// ---------- 页面 ----------

function card(t) {
  const tags = []
  if (['blocked', 'waiting', 'paused', 'closed'].includes(t.lane)) tags.push(LABEL[t.lane])
  if (t.stale) tags.push('超过 12 小时没动静')
  return h('button', { className: `card p${t.priority}`, onclick: () => showTask(t.id) },
    h('small', {}, `${t.id} · P${t.priority}`), h('span', { className: 'title' }, t.title),
    t.holder && h('small', {}, who(t.holder)), tags.length > 0 && h('small', { className: 'tag' }, tags.join('，')))
}

function asksBox(asks) {
  if (!asks.length) return ''
  return h('section', { className: 'asks' }, h('h2', {}, `等你处理 ${asks.length}`), asks.map(a => h('div', { className: 'ask' },
    h('div', { className: 'pre' }, h('strong', {}, a.title), h('div', { className: 'dim' }, `${a.task || a.project} · ${a.why}`)),
    h('div', { className: 'row' }, a.task && h('button', { onclick: () => showTask(a.task) }, '看任务'),
      h('button', {
        className: 'main',
        onclick: () => ask(a.title, [{ name: 'text', label: '你的答复', long: true, required: true }], '答复', v => send({ do: 'answer', number: a.id, ...v }), a.why),
      }, '答复')))))
}

function overview() {
  const live = state.projects.filter(p => !p.archived), old = state.projects.filter(p => p.archived)
  const restore = old.length > 0 && h('div', {}, h('h3', {}, '已归档'), old.map(p => h('div', { className: 'row' }, `${p.code} ${p.name}`,
    h('button', { onclick: () => send({ do: 'restore-project', project: p.code }).then(toast, e => toast(e.message)) }, '恢复'))))
  if (!live.length) {
    return [h('div', { className: 'start' }, h('h1', {}, '先新建一个 Project'),
      h('p', {}, '填好名称后会得到一段提示词。把它发给项目文件夹里的 AI，AI 就会来这里领取和交付任务。'),
      h('button', { className: 'main', onclick: newProject }, '新建 Project'), restore)]
  }
  return [h('div', { className: 'head' }, h('h1', {}, '全部 Project')), asksBox(state.asks),
    h('div', { className: 'projects' }, live.map(p => {
      const own = state.tasks.filter(t => t.project === p.code)
      const counts = LANES.slice(0, 4).map(([label, lanes]) => [label, own.filter(t => lanes.includes(t.lane)).length]).filter(x => x[1])
      return h('button', { onclick: () => { location.hash = p.code } }, h('strong', {}, `${p.code} ${p.name}`),
        h('span', { className: 'dim' }, counts.map(([l, n]) => `${l} ${n}`).join('，') || '没有未完成的任务'))
    })), restore]
}

function projectPage(p) {
  const own = state.tasks.filter(t => t.project === p.code)
  return [
    h('div', { className: 'head' },
      h('div', {}, h('h1', {}, p.name), h('p', { className: 'dim' }, `${p.code} · ${p.root || '还没有 AI 接入，点“接入 AI”复制提示词'}`)),
      h('div', { className: 'row' }, h('button', { className: 'main', onclick: () => newTask(p) }, '新建任务'),
        h('button', { onclick: () => showPrompt(p) }, '接入 AI'), h('button', { onclick: () => editProject(p) }, '设置'),
        h('button', {
          onclick: () => ask(`归档 ${p.name}`, [], '归档', () => send({ do: 'archive-project', project: p.code }).then(x => { location.hash = ''; return x }), '归档后不能再领取和修改任务，内容会保留，随时可以恢复。'),
        }, '归档'))),
    asksBox(state.asks.filter(a => a.project === p.code)),
    h('div', { className: 'board' }, LANES.map(([label, lanes]) => {
      const tasks = own.filter(t => lanes.includes(t.lane))
      return h('section', { className: 'lane' }, h('h2', {}, label, h('span', {}, String(tasks.length))),
        tasks.length ? tasks.map(card) : h('p', { className: 'empty' }, '无'))
    })),
  ]
}

function render() {
  const p = current()
  const item = (label, count, hash, on) => h('button', { className: 'item', 'aria-current': on ? 'page' : null, onclick: () => { location.hash = hash } }, label, count > 0 && h('span', {}, String(count)))
  $('side').replaceChildren(h('div', { className: 'brand' }, 'AgentDesk'),
    item('全部', state.asks.length, '', !p),
    ...state.projects.filter(x => !x.archived).map(x => item(x.name, state.tasks.filter(t => t.project === x.code && !['done', 'closed'].includes(t.status)).length, x.code, x === p)),
    h('button', { className: 'main', onclick: newProject }, '新建 Project'))
  $('main').replaceChildren(offline ? h('p', { className: 'offline' }, '连不上 AgentDesk，请确认它还在运行。恢复后会自动更新。') : '', ...(p ? projectPage(p) : overview()).filter(Boolean))
  document.title = (state.asks.length ? `(${state.asks.length}) ` : '') + (p ? p.name + ' · ' : '') + 'AgentDesk'
}

async function showTask(id) {
  let t
  try { t = await get('/api/task/' + encodeURIComponent(id)) } catch (e) { return toast(e.message) }
  openTask = t.id
  const box = $('task')
  const button = (text, onclick, main) => h('button', { onclick, className: main ? 'main' : '' }, text)
  const act = body => send(body).then(toast, e => toast(e.message))
  const at = { id: t.id, rev: t.revision }
  const can = []
  if (t.status === 'review') {
    can.push(button('验收通过', () => reason(`验收 ${t.id}`, '核对了什么', '通过', { do: 'accept', ...at }), true),
      button('退回', () => reason(`退回 ${t.id}`, '要改什么', '退回', { do: 'return', ...at })))
  }
  if (!['done', 'closed'].includes(t.status)) can.push(button('修改', () => editTask(t)))
  if (t.status === 'doing') can.push(button('收回', () => reason(`收回 ${t.id}`, '收回的原因', '收回', { do: 'release', id: t.id })))
  if (['todo', 'blocked'].includes(t.status)) {
    can.push(t.paused ? button('恢复', () => act({ do: 'resume', id: t.id })) : button('暂停', () => reason(`暂停 ${t.id}`, '暂停的原因', '暂停', { do: 'pause', id: t.id })),
      button('关闭任务', () => ask(`关闭 ${t.id}`, [{ name: 'text', label: '原因', long: true, required: true }, { name: 'into', label: '并入', hint: '可以不填。内容并到别的任务时写它的编号' }], '关闭任务', v => send({ do: 'close', ...at, ...v }))))
  }
  if (['done', 'closed'].includes(t.status)) can.push(button('重新打开', () => reason(`重新打开 ${t.id}`, '原因', '重新打开', { do: 'reopen', ...at })))
  const link = x => h('button', { className: 'link', onclick: () => showTask(x.id || x) }, x.id ? `${x.id} ${x.title}（${LABEL[x.lane]}）` : x)
  const part = (title, ...body) => [h('h3', {}, title), ...body]
  const top = box.scrollTop
  box.replaceChildren(
    h('div', { className: 'head' }, h('div', {}, h('p', { className: 'dim' }, `${t.id} · ${LABEL[t.lane]} · ${PRIORITY[t.priority]}${t.holder ? ' · ' + who(t.holder) : ''}`), h('h1', {}, t.title)),
      button('关闭窗口', () => box.close())),
    h('div', { className: 'row' }, can),
    ...(t.stale ? [h('p', { className: 'tag' }, '超过 12 小时没动静。如果那个对话已经不用了，可以收回。')] : []),
    ...(t.paused ? part('暂停原因', h('p', { className: 'pre' }, t.paused)) : []),
    ...(t.mergedInto ? part('已并入', link(t.mergedInto)) : []),
    ...(t.body ? part('说明', h('p', { className: 'pre' }, t.body)) : []),
    ...part('验收条件', h('p', { className: 'pre' }, t.acceptance || '还没写')),
    ...(t.needs.length ? part('要先完成的任务', ...t.needs.map(n => h('div', {}, link(n)))) : []),
    ...(t.followers.length ? part('在等它的任务', ...t.followers.map(n => h('div', {}, link(n)))) : []),
    ...(t.files.length ? part('正在占用的文件', ...t.files.map(f => h('div', { className: 'pre' }, f))) : []),
    ...(t.notes.length ? part('记录', ...t.notes.toReversed().map(n => h('div', { className: 'note' },
      h('div', { className: 'dim' }, `${KIND[n.kind]} · ${who(n.actor)} · ${when(n.at)}`), h('div', { className: 'pre' }, n.done),
      n.next && h('div', { className: 'pre' }, '下一步：' + n.next), n.evidence.map(e => h('div', { className: 'pre dim' }, '证据：' + e))))) : []))
  if (!box.open) box.showModal()
  box.scrollTop = top
}

async function refresh() {
  state = await get('/api/state')
  offline = false
  render()
  if (openTask) await showTask(openTask)
}

async function poll() {
  if (!document.hidden) {
    try {
      const version = await get('/api/version')
      if (offline || version !== state?.version) await refresh()
    } catch {
      if (state && !offline) { offline = true; render() }
    }
  }
  setTimeout(poll, 2000)
}

$('task').addEventListener('close', () => { openTask = null })
$('task').addEventListener('click', e => { if (e.target === $('task')) $('task').close() })
addEventListener('hashchange', () => state && render())
await refresh().catch(e => { $('main').textContent = e.message })
poll()
