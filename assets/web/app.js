"use strict";
const $ = s => document.querySelector(s);
const TABS = {home: "总览", tasks: "任务", roles: "岗位", time: "耗时与改进", facts: "经验"};
let S, tab = TABS[location.hash.slice(1)] ? location.hash.slice(1) : "home", composing = false;
const filter = {status: "open", dept: "", q: "", page: 1, know: "", fq: "", fpage: 1};
let found = {q: "", nums: []}, factData = null, wait;
const PER_PAGE = 50;

/** 建元素。文字一律走文本节点，任务内容不会被当成网页代码。 */
function el(tag, props, ...kids) {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(props || {})) {
    if (v == null || v === false) continue;
    if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
    else if (k === "value") e.value = v;
    else e.setAttribute(k === "cls" ? "class" : k, v === true ? "" : v);
  }
  e.append(...kids.flat().filter(k => k != null && k !== false));
  return e;
}
const role = id => S.roles.find(r => r.id === id) || {name: id, dept: ""};
const task = n => S.tasks.find(t => t.num === n);
const span = s => s < 90 ? Math.round(s) + " 秒" : s < 600 ? Math.floor(s / 60) + " 分 " + Math.round(s % 60) + " 秒" : s < 5400 ? Math.round(s / 60) + " 分钟" : (s / 3600).toFixed(1) + " 小时";
const day = t => t ? new Date(t * 1000).toLocaleString("zh-CN", {month: "numeric", day: "numeric", hour: "2-digit", minute: "2-digit"}) : "";
const card = (title, ...kids) => el("section", {}, title && el("h2", {}, title), ...kids);
const none = text => el("p", {cls: "soft"}, text);

let timer;
function toast(text) {
  $("#toast").textContent = text; $("#toast").classList.add("on");
  clearTimeout(timer); timer = setTimeout(() => $("#toast").classList.remove("on"), 5000);
}
async function get(url) {
  const r = await fetch(url), data = await r.json();
  if (!r.ok) throw Error(data.error);
  return data;
}
async function act(name, data) {
  try {
    const r = await fetch("/api/do", {method: "POST", headers: {"Content-Type": "application/json", "X-Desk": "1"}, body: JSON.stringify({do: name, ...data})}), back = await r.json();
    if (!r.ok) throw Error(back.error);
    await load(true);
    return true;
  } catch (e) { toast(e.message || "看板没有响应，确认它还开着"); return false; }
}

function state(t) {
  const wait = t.status === "todo" && t.waits.length;
  return el("span", {cls: "tag " + t.status, title: t.held || null}, wait ? "等 " + t.waits.map(n => "T" + n).join("、") : t.status === "todo" && t.locked ? "等放行" : t.held ? "等文件" : S.names[t.status]);
}
const row = t => el("button", {cls: "row", onclick: () => open(t.num)},
  el("span", {cls: "tag"}, "T" + t.num), el("span", {cls: "grow"}, t.title), el("span", {cls: "tag"}, role(t.role).name), state(t));

/** 翻页条。只有一页时不显示。 */
function pager(page, pages, total, go) {
  return pages > 1 && el("div", {cls: "acts pager"},
    el("button", {disabled: page <= 1, onclick: () => go(page - 1)}, "上一页"),
    el("span", {cls: "soft"}, `第 ${page} / ${pages} 页，共 ${total} 条`),
    el("button", {disabled: page >= pages, onclick: () => go(page + 1)}, "下一页"));
}

/** 任务号（T12 或 12）直接找到那一项，不受状态和部门筛选限制。 */
function taskList() {
  const open = ["proposed", "todo", "running", "review", "blocked", "paused"];
  const q = filter.q.trim(), m = q.match(/^[tT]?\s*(\d+)$/), exact = m && task(Number(m[1]));
  const words = new Set(found.q === q ? found.nums : []);
  const rows = S.tasks.filter(t => t !== exact && (filter.status === "open" ? open.includes(t.status) : !filter.status || t.status === filter.status) && (!filter.dept || role(t.role).dept === filter.dept || t.role === filter.dept) && (!q || words.has(t.num)));
  if (exact) rows.unshift(exact);
  const pages = Math.max(Math.ceil(rows.length / PER_PAGE), 1);
  filter.page = Math.min(filter.page, pages);
  const go = p => { filter.page = p; $("#list").replaceChildren(...taskList()); scrollTo(0, 0); };
  return [...rows.slice((filter.page - 1) * PER_PAGE, filter.page * PER_PAGE).map(row),
    rows.length ? null : none(q && found.q !== q ? "正在找…" : "没有符合的任务"),
    pager(filter.page, pages, rows.length, go)].filter(Boolean);
}
async function search() {
  const q = filter.q.trim();
  if (q) {
    try { found = {q, nums: (await get("/api/find?q=" + encodeURIComponent(q))).nums}; } catch (e) { return toast(e.message); }
  }
  if (tab === "tasks" && q === filter.q.trim()) $("#list")?.replaceChildren(...taskList());
}

function factList() {
  if (!factData) return [none("正在读…")];
  const go = async p => { filter.fpage = p; await loadFacts(); scrollTo(0, 0); };
  return [...factData.list.map(f => el("div", {cls: "row"}, el("div", {cls: "grow"}, el("b", {}, f.title),
    f.level === "lead" && el("span", {cls: "tag review"}, " 待核"), f.pending > 0 && el("span", {cls: "tag review"}, " T" + f.pending + " 还没验收"), f.stale > 0 && el("span", {cls: "tag blocked"}, " 可能过时，T" + f.stale + " 改过相关文件"),
    el("pre", {}, f.body), el("div", {cls: "soft small"}, ["K" + f.num, "写给：" + (f.roles.length ? f.roles.map(whom).join("、") : "所有人"), f.bounds && "适用：" + f.bounds, f.evidence && "依据：" + f.evidence, day(f.at)].filter(Boolean).join("　"))))),
    factData.list.length ? null : none(filter.fq || filter.know ? "没有符合的经验" : "还没有记录"),
    pager(factData.page, factData.pages, factData.total, go)].filter(Boolean);
}
let factAsk = 0;
async function loadFacts() {
  const mine = ++factAsk;
  let data;
  try { data = await get("/api/facts?" + new URLSearchParams({role: filter.know, q: filter.fq.trim(), page: filter.fpage})); } catch (e) { return toast(e.message); }
  if (mine !== factAsk) return;
  factData = data; filter.fpage = data.page;
  if (tab === "facts") $("#list")?.replaceChildren(...factList());
}

/** 弹出表单，提交成功才关闭。 */
function form(title, fields, button, send) {
  const box = $("#box"), inputs = {};
  const body = fields.map(f => {
    let e;
    if (f.choose) e = el("select", {}, f.choose.map(([v, n]) => el("option", {value: v}, n)));
    else e = el(f.long ? "textarea" : "input", {type: f.long ? null : f.type || "text", min: f.min, max: f.max, required: f.must});
    if (f.value != null) e.value = f.value;
    inputs[f.id] = e;
    return el("label", {}, f.name, e);
  });
  const go = async ev => {
    ev.preventDefault();
    if (await send(Object.fromEntries(Object.entries(inputs).map(([k, e]) => [k, e.type === "number" ? Number(e.value) : e.value.trim()])))) box.close();
  };
  box.replaceChildren(el("form", {onsubmit: go}, el("h2", {}, title), body,
    el("div", {cls: "acts"}, el("button", {cls: "main"}, button), el("button", {type: "button", onclick: () => box.close()}, "取消"))));
  if (!box.open) box.showModal();
}
const why = (title, label, button, send) => form(title, [{id: "why", name: label, long: true, must: true}], button, v => send(v.why));

async function edit(t) {
  if (t) {
    try { t = {...t, ...await get("/api/task?num=" + t.num)}; } catch (e) { return toast(e.message); }
  }
  const groups = [...S.departments.map(d => [d.id, d.title]), ["", "通用"]], small = !S.departments.length;
  const roles = groups.flatMap(([id, name]) => S.roles.filter(r => r.dept === id && (r.id !== "worker" || small)).map(r => [r.id, name + " / " + r.name]));
  form(t ? "修改 T" + t.num : "新建任务", [
    {id: "title", name: "标题", must: true, value: t?.title}, {id: "role", name: "归哪个岗位", choose: roles, value: t?.role},
    {id: "goal", name: "目标", long: true, value: t?.goal}, {id: "accept", name: "怎么算完成", long: true, value: t?.accept},
    {id: "layer", name: "层次，0 最底层，9 最上层", type: "number", min: 0, max: 9, value: t?.layer ?? 5},
    {id: "prio", name: "优先级，0 最急，3 最后", type: "number", min: 0, max: 3, value: t?.prio ?? 2},
    ...(t ? [] : [{id: "needs", name: "前置任务编号，用空格隔开"}]),
  ], t ? "保存" : "建立", v => {
    const {needs, ...rest} = v;
    return t ? act("edit", {id: "" + t.num, ...rest}) : act("add", {...rest, needs: needs ? needs.split(/[\s,，、]+/) : []});
  });
}

async function open(num) {
  let d;
  try { d = await get("/api/task?num=" + num); } catch (e) { return toast(e.message); }
  const t = task(num), id = "" + num, box = $("#box"), s = t.status, b = (name, call, cls) => el("button", {onclick: call, cls}, name);
  const ask = (name, title, label, fn, more) => b(name, () => why(title, label, name, v => act(fn, {id, text: v, ...more})));
  const acts = [
    s === "proposed" && b("采纳", async () => { if (await act("approve", {id})) open(num); }, "main"),
    s === "review" && ask("验收通过", "验收 T" + num, "核对了什么、怎么核对的", "verdict", {pass: true}),
    s === "review" && ask("退回", "退回 T" + num, "哪条不成立、要改成什么样", "verdict", {pass: false}),
    s === "todo" && !t.waits.length && ask("插队", "先做 T" + num, "先做它的理由", "pick"),
    ["proposed", "todo", "blocked", "paused"].includes(s) && b("修改", () => edit(t)),
    ["proposed", "todo", "blocked", "paused"].includes(s) && b("合并", () => form("并入 T" + num, [{id: "o", name: "要并进来的任务编号，用空格隔开", must: true}, {id: "w", name: "理由", long: true, must: true}], "合并", v => act("merge", {id, others: v.o.split(/[\s,，、]+/), text: v.w}))),
    ["proposed", "todo", "blocked"].includes(s) && ask("暂停", "暂停 T" + num, "原因", "pause"),
    ["paused", "blocked"].includes(s) && ask("恢复", "恢复 T" + num, "可以恢复的理由", "resume"),
    ["proposed", "todo", "blocked", "paused"].includes(s) && ask("关闭", "关闭 T" + num, "不做的原因", "close"),
    ["done", "closed"].includes(s) && ask("重新打开", "重新打开 T" + num, "原因", "reopen"),
    ["todo", "running"].includes(s) && b("复制派工消息", async () => { await navigator.clipboard.writeText(d.message); toast("已复制，发给这个岗位的对话"); }),
    b("关掉", () => box.close()),
  ];
  const x = d.times, spent = [["等人领", x.wait], ["制作", x.work], ["等验收", x.review], ["停着", x.stopped], ["机器操作", x.machine], ["等机器", x.queue]].filter(p => p[1] >= 1).map(p => p[0] + " " + span(p[1])).join("　");
  const link = list => list.map(n => el("button", {onclick: () => open(n)}, "T" + n + " " + task(n).title));
  box.replaceChildren(el("h2", {}, "T" + num + " " + t.title), el("p", {cls: "soft"}, [S.names[s], role(t.role).name, "层次 " + t.layer + (S.layers[t.layer] ? " " + S.layers[t.layer] : ""), "P" + t.prio].join("　")),
    t.reason && el("p", {}, "要注意：" + t.reason), t.gate && el("p", {}, (t.locked ? "等放行：" : "已放行：") + t.gate), t.held && el("p", {}, "等文件：" + t.held),
    el("h3", {}, "目标"), el("pre", {}, t.goal || "没写"), el("h3", {}, "怎么算完成"), el("pre", {}, t.accept || "没写，领取前要补"),
    d.scope.length > 0 && el("h3", {}, "可以改的范围"), d.scope.length > 0 && el("p", {}, d.scope.join("、")),
    ...(d.needs.length ? [el("h3", {}, "前置"), el("div", {cls: "tools"}, link(d.needs))] : []),
    ...(d.unlocks.length ? [el("h3", {}, "等着它的"), el("div", {cls: "tools"}, link(d.unlocks))] : []),
    spent && el("h3", {}, "耗时"), spent && el("p", {}, spent + (x.returned ? "　退回 " + x.returned + " 次" : "")),
    ...(d.notes.length ? [el("h3", {}, "记录"), ...d.notes.slice().reverse().map(n => el("div", {cls: "row"}, el("span", {cls: "tag"}, day(n.at)), el("pre", {cls: "grow"}, n.who + " " + n.kind + "\n" + n.body)))] : []),
    el("div", {cls: "acts"}, acts));
  if (!box.open) box.showModal();
}

function question(q) {
  const options = JSON.parse(q.options);
  return el("div", {cls: "row"}, el("div", {cls: "grow"}, el("b", {}, q.question), q.why && el("p", {cls: "soft"}, q.why),
    el("div", {cls: "acts"}, options.map(o => el("button", {onclick: () => act("answer", {id: "" + q.num, text: o})}, o)),
      el("button", {onclick: () => why(q.question, "你的答复", "答复", v => act("answer", {id: "" + q.num, text: v}))}, options.length ? "写别的" : "答复"))));
}

const mine = () => S.asks.filter(q => q.target === "user");

const whom = id => id === "all" ? "所有人" : S.departments.find(d => d.id === id)?.title || role(id).name;

const pages = {
  home() {
    if (!S.tasks.length) return [mine().length && card("等你决定", mine().map(question)), card("刚装好，还没有任务",
      el("p", {}, "在这个项目里开一个 AI 对话，说你想做什么，例如“用任务系统管理这个项目，我想做……”。它会跟你聊清楚，再把任务建好，这里就能看到。"),
      S.skills.length ? el("p", {cls: "soft"}, "已装的 skill：" + S.skills.map(k => k.name).join("、")) : el("p", {cls: "soft"}, "有 skill 的话，把整个文件夹放进 .desk/skills 就会生效。"))];
    const by = s => S.tasks.filter(t => t.status === s), st = S.stats, running = by("running"), review = by("review"), ready = S.ready.map(task);
    const rest = by("todo").filter(t => !S.ready.includes(t.num)), counted = S.tasks.filter(t => t.status !== "closed" && t.status !== "proposed");
    const layers = [...new Set(counted.map(x => x.layer))].sort();
    return [
      mine().length && card("等你决定", mine().map(question)),
      el("section", {cls: "now"}, el("h2", {}, running.length ? `正在做 ${running.length} 项` : "现在没有任务在做"), running.map(t => el("button", {cls: "row", onclick: () => open(t.num)},
        el("span", {cls: "tag"}, "T" + t.num), el("span", {cls: "grow big"}, t.title), el("span", {cls: "tag"}, role(t.role).name), el("span", {cls: "tag running"}, "已做 " + span(Date.now() / 1000 - t.started))))),
      review.length && card(`等验收 ${review.length} 项`, review.map(row)),
      S.retro.due && card("该复盘了", el("p", {}, `上次复盘后又完成了 ${S.retro.since} 项，负责人会看时间花在哪、哪里要改。`)),
      el("div", {cls: "two"},
        card("可以开工", ready.length ? ready.slice(0, 8).map(row) : none("没有能马上开工的"), ready.length > 8 && none(`还有 ${ready.length - 8} 项`),
          rest.length && el("p", {cls: "soft small"}, `另有 ${rest.length} 项在等前置、等放行或等文件`)),
        card("进度", layers.length ? layers.map(l => {
          const all = counted.filter(x => x.layer === l), done = all.filter(x => x.status === "done").length, i = el("i");
          i.style.width = done / all.length * 100 + "%";
          return el("div", {cls: "row"}, el("span", {cls: "tag layer"}, l + " " + (S.layers[l] || "层")), el("div", {cls: "bar"}, i), el("span", {cls: "tag"}, done + " / " + all.length));
        }) : none("还没有任务"),
        el("p", {cls: "soft small"}, st.days == null ? "完成 5 项后开始估算剩余时间" : `最近每天完成 ${st.per_day.toFixed(1)} 项，已列出的任务还要约 ${st.days.toFixed(1)} 天`))),
      S.asks.length > mine().length && card("等负责人答复", S.asks.filter(q => q.target === "lead").map(question)),
    ];
  },
  tasks() {
    const change = key => e => { filter[key] = e.target.value; filter.page = 1; $("#list").replaceChildren(...taskList()); };
    const pick = (key, options) => el("select", {"aria-label": key === "status" ? "状态" : "部门", onchange: change(key)}, options.map(([v, n]) => el("option", {value: v, selected: filter[key] === v}, n)));
    return [card("任务", el("div", {cls: "tools"},
      el("input", {id: "q", placeholder: "搜索任务号（T12）或文字", "aria-label": "搜索任务", value: filter.q, oninput: e => { filter.q = e.target.value; filter.page = 1; $("#list").replaceChildren(...taskList()); clearTimeout(wait); wait = setTimeout(search, 200); }}),
      pick("status", [["open", "未完成"], ["", "全部"], ...["running", "review", "todo", "proposed", "blocked", "paused", "done", "closed"].map(s => [s, S.names[s]])]), pick("dept", [["", "全部部门"], ...S.departments.map(d => [d.id, d.title])])),
      el("div", {id: "list"}, taskList()))];
  },
  roles() {
    const know = id => { const n = S.know[id]; return n ? el("button", {cls: "small", onclick: () => { filter.know = id; filter.fq = ""; filter.fpage = 1; show("facts"); }}, "经验 " + n + " 条") : null; };
    return [["", "通用"], ...S.departments.map(d => [d.id, d.title])].map(([id, name]) => {
      const list = S.roles.filter(r => r.dept === id);
      return list.length && card(name, list.map(r => {
        const own = S.tasks.filter(t => t.role === r.id), left = own.filter(t => !["done", "closed"].includes(t.status)).length;
        return el("div", {cls: "row"}, el("span", {cls: "grow"}, r.name + (r.review ? "（可验收）" : "")), el("span", {cls: "tag"}, r.id), know(r.id), el("span", {cls: "tag"}, left ? "还有 " + left + " 项" : own.length ? "都做完了" : "没有任务"));
      }));
    });
  },
  time() {
    const names = {proposed: "待定", trying: "试行中", kept: "已采用", dropped: "未采用"}, r = S.retro;
    return [card("机器操作耗时", S.ops.length ? el("div", {cls: "wrap"}, el("table", {}, el("thead", {}, el("tr", {}, el("th", {}, "操作"), ["次数", "一般用时", "总用时", "失败"].map(h => el("th", {cls: "n"}, h)))),
      el("tbody", {}, S.ops.map(o => el("tr", {}, el("td", {}, o.title, o.slower > 0 && el("div", {cls: "review small"}, "最近一次变慢，用了 " + span(o.slower)), o.limit > 0 && o.median > o.limit && el("div", {cls: "blocked small"}, "超过上限 " + span(o.limit))),
        [o.n, o.median ? span(o.median) : "", span(o.total), o.failed || ""].map(v => el("td", {cls: "n"}, String(v))))))) ) : none("还没有计时。岗位用 run 命令跑慢操作时会自动记录")),
      card("改进", el("div", {cls: "tools"}, el("button", {onclick: () => form("提一条改进", [{id: "title", name: "哪里慢或哪里不对，建议怎么改", long: true, must: true}, {id: "kind", name: "类别", choose: [["flow", "流程"], ["tool", "工具"], ["prompt", "提示词"]]}], "提交", v => act("suggest", {text: v.title, kind: v.kind}))}, "提一条")),
        S.improves.length ? S.improves.map(i => el("div", {cls: "row"}, el("span", {cls: "grow"}, i.title, i.result && el("div", {cls: "soft small"}, i.result)), i.before && i.after ? el("span", {cls: "tag"}, span(i.before) + " 变为 " + span(i.after)) : null, el("span", {cls: "tag " + i.status}, names[i.status]))) : none("还没有"),
        el("p", {cls: "soft small"}, r.every > 0 ? `上次复盘后完成了 ${r.since} 项，每 ${r.every} 项由负责人复盘一次` : "没有开启定期复盘"))];
  },
  facts() {
    const some = S.roles.filter(r => S.know[r.id]);
    return [card("经验", el("p", {cls: "soft small"}, "各岗位在这个项目里学到的。开工和领任务时，系统会给用得上的岗位看"),
      el("div", {cls: "tools"},
        el("input", {id: "fq", placeholder: "搜索经验编号（K12）或文字", "aria-label": "搜索经验", value: filter.fq, oninput: e => { filter.fq = e.target.value; filter.fpage = 1; clearTimeout(wait); wait = setTimeout(loadFacts, 300); }}),
        el("select", {"aria-label": "岗位", onchange: e => { filter.know = e.target.value; filter.fpage = 1; loadFacts(); }}, [["", "全部岗位"], ...some.map(r => [r.id, r.name])].map(([v, n]) => el("option", {value: v, selected: filter.know === v}, n)))),
      el("div", {id: "list"}, factList()))];
  },
};

function show(id) {
  tab = id; location.hash = id; draw();
  if (id === "facts") loadFacts();
}
function draw() {
  $("#project").textContent = S.project; document.title = S.project + " 任务看板";
  $("#tabs").replaceChildren(...Object.entries(TABS).map(([id, name]) => el("button", {"aria-current": id === tab && "page", onclick: () => show(id)}, name)));
  const focus = ["q", "fq"].includes(document.activeElement?.id) && document.activeElement;
  const id = focus && focus.id, at = focus && focus.selectionStart;
  $("#page").replaceChildren(...pages[tab]().flat().filter(Boolean));
  if (id && $("#" + id)) { $("#" + id).focus(); $("#" + id).setSelectionRange(at, at); }
}
async function load(force) {
  try {
    const next = await get("/api/state" + (!force && S ? "?v=" + encodeURIComponent(S.v) : ""));
    if (next.same || composing) return; // 拼音还没打完时重画会打断输入
    S = next; draw();
    if (tab === "facts") loadFacts();
    if (tab === "tasks" && filter.q.trim()) search();
  } catch (e) { if (force) toast("看板没有响应，确认它还开着"); }
}
document.addEventListener("compositionstart", () => { composing = true; });
document.addEventListener("compositionend", () => { composing = false; });
$("#new").addEventListener("click", () => S && edit());
$("#box").addEventListener("click", e => { if (e.target === $("#box") && !$("#box").querySelector("form")) $("#box").close(); });
load(true);
// 上一次读完再排下一次，数据多时请求不会越叠越多
(function poll() { setTimeout(async () => { if (!document.hidden) await load(); poll(); }, 5000); })();
