import { Alert, App, Button, Descriptions, Drawer, Dropdown, Flex, Spin, Tag } from 'antd'
import { useState } from 'react'
import { Link, useParams } from 'react-router'
import { post } from '@/api/client'
import type { Agent, Group, Member, TaskDetail } from '@/api/types'
import { EventFeed } from '@/components/EventFeed'
import { FormModal, type Field, type FormSpec, type Values } from '@/components/FormModal'
import { useAccount, useProject, useProjectQuery } from '@/hooks'
import { levels, tierColor, when } from '@/labels'
import { toFeed } from '@/pages/ActivityPage'
import { LaneTag } from '@/pages/TasksPage'

const resourceHint = '每行一个，例如 file:src/a.go 或 theme:staging；占整个目录写 !目录'

export function TaskDrawer({ taskKey, onClose }: { taskKey: string; onClose: () => void }) {
  const detail = useProjectQuery<TaskDetail>('tasks/get', { key: taskKey })
  const task = detail.data
  return (
    <Drawer open size={720} onClose={onClose} title={task ? task.title : taskKey} destroyOnHidden>
      {detail.isPending && <Spin />}
      {detail.error && <Alert type="error" title={detail.error.message} />}
      {task && <><Actions task={task} /><Body task={task} /></>}
    </Drawer>
  )
}

const linkName = (kind: string, inward: boolean) =>
  kind === 'related' ? '关联' : kind === 'requires' ? (inward ? '等它完成' : '前置') : inward ? '子任务' : '上级'

function Body({ task }: { task: TaskDetail }) {
  const { projectId, view } = useParams()
  return (
    <>
      <Descriptions size="small" column={{ xs: 1, sm: 2 }} style={{ marginTop: 16 }} items={[
        { key: 'lane', label: '状态', children: <LaneTag lane={task.lane} /> },
        { key: 'key', label: '编号', children: task.key },
        ...(task.holderName ? [{ key: 'holder', label: '执行者', children: <>{task.holderName} {task.isOverdue && <Tag color="red">占用已到期</Tag>}</> }] : []),
        ...(task.leaseUntil ? [{ key: 'lease', label: '占用到', children: when(task.leaseUntil) }] : []),
        ...(task.tier ? [{ key: 'tier', label: '优先级', children: <><Tag color={tierColor[task.tier]}>{task.tier}</Tag>{task.groupTitle}</> }] : []),
        ...(task.level ? [{ key: 'level', label: '难度', children: levels[task.level] }] : []),
        ...(task.dueOn ? [{ key: 'due', label: '截止', children: task.dueOn }] : []),
        ...Object.entries(task.fields ?? {}).map(([key, value]) => ({ key: `f-${key}`, label: key, children: value })),
      ]} />
      {task.goal && <><div className="section">背景和要求</div><div className="pre">{task.goal}</div></>}
      <div className="section">验收条件</div>
      {task.acceptance?.length ? <ol style={{ margin: 0, paddingLeft: 20 }}>{task.acceptance.map((item) => <li key={item}>{item}</li>)}</ol>
        : <span className="muted">还没有写</span>}
      {task.nextStep && <><div className="section">下一步</div><div className="pre">{task.nextStep}</div></>}
      {!!task.resources?.length && <><div className="section">占用</div>{task.resources.map((item) => <div key={item} className="resource">{item}</div>)}</>}
      {!!task.links?.length && (
        <>
          <div className="section">相关任务</div>
          {task.links.map((link) => (
            <div key={`${link.kind}${link.inward}${link.key}`}>
              <Tag>{linkName(link.kind, link.inward)}</Tag>
              <Link to={`/p/${projectId}/${view}/${link.key}`}>{link.title}</Link> {link.status === 'done' && <Tag color="green">完成</Tag>}
            </div>
          ))}
        </>
      )}
      {!!task.notes?.length && (
        <>
          <div className="section">交接和证据</div>
          {task.notes.map((note) => (
            <div key={note.createdAt + note.done} className="note">
              <div className="muted">{note.authorName} · {when(note.createdAt)}{note.version && ` · ${note.version}`}</div>
              <div className="pre">{note.done}</div>
              {note.blocked && <div className="pre">卡点：{note.blocked}</div>}
              {note.next && <div className="pre">下一步：{note.next}</div>}
              {note.why && <div className="pre">原因：{note.why}</div>}
              {note.evidence?.map((item) => (
                <div key={item.ref}>
                  {/^https?:\/\//.test(item.ref) ? <a href={item.ref} target="_blank" rel="noreferrer">{item.ref}</a> : <span className="resource">{item.ref}</span>}
                  {item.purpose && <span className="muted"> {item.purpose}</span>}
                </div>
              ))}
            </div>
          ))}
        </>
      )}
      <div className="section">记录</div>
      <EventFeed plain items={(task.events ?? []).map((event) => ({ ...toFeed(event), taskKey: undefined }))} />
    </>
  )
}

type Action = { key: string; label: string; primary?: boolean; danger?: boolean; spec: FormSpec }

function Actions({ task }: { task: TaskDetail }) {
  const [active, setActive] = useState<FormSpec | null>(null)
  const { message } = App.useApp()
  const { main, more, note } = useActions(task, (text) => void message.success(text))
  return (
    <Flex wrap gap={8} align="center">
      {note && <span className="muted">{note}</span>}
      {main.map((action) => (
        <Button key={action.key} type={action.primary ? 'primary' : 'default'} danger={action.danger} onClick={() => setActive(action.spec)}>{action.label}</Button>
      ))}
      {more.length > 0 && (
        <Dropdown trigger={['click']} menu={{
          items: more.map((action) => ({ key: action.key, label: action.label, danger: action.danger })),
          onClick: ({ key }) => setActive(more.find((action) => action.key === key)!.spec),
        }}><Button>更多</Button></Dropdown>
      )}
      {active && <FormModal spec={active} onClose={() => setActive(null)} />}
    </Flex>
  )
}

/** 按任务状态和本人权限决定能做什么。这里只管显示，规则由服务端判断。 */
function useActions(task: TaskDetail, done: (text: string) => void) {
  const project = useProject()
  const account = useAccount()
  const can = (scope: 'work' | 'review' | 'manage') => project.scopes.includes(scope) && !project.isArchived
  const groups = useProjectQuery<{ items: Group[] }>('groups/list')
  const members = useProjectQuery<{ items: Member[] }>('members/list')
  const agents = useProjectQuery<{ items: Agent[] }>('agents/list')
  const main: Action[] = []
  const more: Action[] = []
  let note = ''
  const send = (path: string, text: string, extra: (values: Values) => object = (values) => values) =>
    async (values: Values, requestId: string) => {
      await post(`tasks/${path}`, { projectId: project.id, key: task.key, revision: task.revision, ...extra(values) }, requestId)
      done(text)
    }
  const reason = (label = '原因'): Field => ({ name: 'reason', label, type: 'long', required: true })
  const withClaim = (values: Values) => ({
    ...values, claimId: task.claimId,
    evidence: (values.evidence as string[] | undefined)?.map((ref) => ({ kind: /^https?:\/\//.test(ref) ? 'link' : 'other', ref })),
  })

  const open = ['idle', 'stopped', 'blocked'].includes(task.stage) && task.status !== 'done'
  const offeredToMe = task.stage === 'offered' && task.holder === `user:${account.id}`
  if (can('work')) {
    if (offeredToMe) main.push({ key: 'claim', label: '领取', primary: true, spec: { title: '领取任务', ok: '领取', fields: [], note: '对方已经替你占好了资源。', submit: send('claim', '已领取') } })
    else if (open && task.lane !== 'paused') {
      main.push({ key: 'claim', label: '领取', primary: true, spec: { title: '领取任务', ok: '领取', fields: [{ name: 'resources', label: '要占用的文件或环境', type: 'lines', hint: `${resourceHint}。没有可不填` }], submit: send('claim', '已领取') } })
      main.push({ key: 'offer', label: '分配', spec: { title: '分配任务', ok: '分配', fields: [
        { name: 'to', label: '给谁', type: 'select', required: true, options: [
          ...(members.data?.items ?? []).filter((m) => m.role !== 'viewer').map((m) => ({ value: `user:${m.userId}`, label: m.name })),
          ...(agents.data?.items ?? []).filter((a) => a.isActive).map((a) => ({ value: a.ref, label: `${a.name}（AI，${a.ownerName}）` })),
        ] },
        { name: 'resources', label: '替对方占用', type: 'lines', hint: `${resourceHint}。分配给 AI 时必填` },
      ], submit: send('offer', '已分配') } })
    }
    if (task.isMine && task.stage === 'running') {
      main.push(
        { key: 'finish', label: '交付', primary: true, spec: { title: '交付任务', ok: '交付', note: '交付后释放占用，由其他人验收。', fields: [
          { name: 'done', label: '完成了什么', type: 'long', required: true },
          { name: 'evidence', label: '证据', type: 'lines', required: true, hint: '每行一条：链接、文件路径、提交号或检查结果' },
          { name: 'version', label: '版本' },
        ], submit: send('finish', '已交付', withClaim) } },
        { key: 'checkpoint', label: '记录进展', spec: { title: '记录进展', fields: [
          { name: 'done', label: '已完成', type: 'long', required: true }, { name: 'next', label: '下一步', type: 'long' }, { name: 'evidence', label: '证据', type: 'lines', hint: '每行一条' },
        ], submit: send('checkpoint', '已记录', withClaim) } },
        { key: 'handoff', label: '交接', spec: { title: '停手交接', ok: '交接', note: '释放占用，其他人可以接着做。', fields: [
          { name: 'done', label: '已完成', type: 'long', required: true }, { name: 'next', label: '下一步', type: 'long', required: true }, { name: 'why', label: '需要说明的原因', type: 'long' },
        ], submit: send('handoff', '已交接', withClaim) } },
      )
      more.push(
        { key: 'block', label: '遇到卡点', spec: { title: '遇到卡点', fields: [
          { name: 'blocked', label: '卡在哪里', type: 'long', required: true }, { name: 'done', label: '已完成', type: 'long' }, { name: 'next', label: '解决后先做什么', type: 'long' },
        ], submit: send('block', '已记录卡点', withClaim) } },
        { key: 'locks', label: '调整占用', spec: { title: '调整占用', fields: [
          { name: 'add', label: '增加', type: 'lines', hint: resourceHint },
          { name: 'drop', label: '释放', type: 'multi', options: (task.resources ?? []).map((value) => ({ value, label: value })) },
        ], submit: send('adjust-locks', '已调整', (values) => ({ ...values, claimId: task.claimId })) } },
      )
    }
    if (task.stage === 'offered') more.push({ key: 'cancel', label: '撤回分配', spec: { title: '撤回分配', fields: [reason()], submit: send('cancel-offer', '已撤回') } })
  }
  if (can('review') && task.stage === 'review' && task.holder !== `user:${account.id}`) {
    main.push(
      { key: 'accept', label: '验收通过', primary: true, spec: { title: '验收通过', ok: '通过', note: '不能验收自己的交付。', fields: [reason('核对依据')], submit: send('accept', '已通过') } },
      { key: 'return', label: '退回', spec: { title: '退回修改', ok: '退回', fields: [reason('要改什么')], submit: send('return', '已退回') } },
    )
  }
  if (can('work') && !['merged', 'retired', 'accepted'].includes(task.stage)) {
    more.push(
      { key: 'edit', label: '编辑', spec: { title: '编辑任务', ok: '保存', initial: { title: task.title, goal: task.goal, acceptance: task.acceptance, dueOn: task.dueOn, next: task.nextStep }, fields: [
        { name: 'title', label: '要做什么', required: true }, { name: 'goal', label: '背景和要求', type: 'long' },
        { name: 'acceptance', label: '验收条件', type: 'lines', hint: '每行一条' }, { name: 'next', label: '下一步', type: 'long' }, { name: 'dueOn', label: '截止日期', type: 'date' },
      ], submit: send('edit', '已保存', (values) => onlyChanged(task, values)) } },
      { key: 'link', label: '关联任务', spec: { title: '关联任务', initial: { kind: 'requires' }, fields: [
        { name: 'other', label: '另一个任务的编号', required: true },
        { name: 'kind', label: '关系', type: 'select', required: true, options: [{ value: 'requires', label: '它是前置，完成后才能做本任务' }, { value: 'related', label: '只是相关' }] },
        reason(),
      ], submit: send('link', '已关联') } },
    )
  }
  if (can('manage')) {
    if (!['merged', 'retired', 'accepted'].includes(task.stage)) {
      more.push({ key: 'plan', label: '优先级和难度', spec: { title: '优先级和难度', initial: { tier: task.tier || undefined, group: task.groupKey || undefined, reason: task.reason, level: task.level || undefined }, fields: [
        { name: 'tier', label: '优先级', type: 'select', options: ['P0', 'P1', 'P2', 'P3'].map((value) => ({ value, label: value })) },
        { name: 'group', label: '分组', type: 'select', options: groups.data?.items.map((group) => ({ value: group.key, label: group.title })), hint: '新分组在设置里建立' },
        { name: 'reason', label: '排序依据', type: 'long' },
        { name: 'level', label: '难度', type: 'select', options: Object.entries(levels).map(([value, label]) => ({ value, label })) },
      ], submit: async (values, requestId) => {
        const tier = values.tier ?? (task.tier ? 'none' : '')
        await post('tasks/plan', { projectId: project.id, tasks: [{ key: task.key, ...values, tier }] }, requestId)
        done('已保存')
      } } })
      const paused = task.status === 'paused'
      more.push({ key: 'shift', label: paused ? '恢复' : '暂停', spec: { title: paused ? '恢复任务' : '暂停任务', fields: [reason()], submit: async (values, requestId) => {
        await post('tasks/shift', { projectId: project.id, paused: !paused, tasks: [{ key: task.key, reason: values.reason }] }, requestId)
        done(paused ? '已恢复' : '已暂停')
      } } })
    }
    if (task.stage === 'running' && !task.isMine) more.push({ key: 'release', label: '收回占用', danger: true, spec: { title: '收回占用', danger: true, note: `${task.holderName} 将不能继续写入这个任务。`, fields: [reason()], submit: send('force-release', '已收回') } })
    if (task.stage === 'accepted') more.push({ key: 'reopen', label: '重新打开', spec: { title: '重新打开', fields: [reason()], submit: send('reopen', '已重新打开') } })
    if (open) more.push({ key: 'retire', label: '废止', danger: true, spec: { title: '废止任务', danger: true, note: '任务不再显示，记录会保留，可以撤销。', fields: [reason()], submit: send('retire', '已废止') } })
  }
  if (task.stage === 'review' && main.length === 0) note = '等其他人或另一个 AI 验收'
  return { main, more, note }
}

/** 只提交真正改过的项，避免覆盖别人刚改的其他内容。 */
function onlyChanged(task: TaskDetail, values: Values) {
  const before: Values = { title: task.title, goal: task.goal, acceptance: task.acceptance ?? [], dueOn: task.dueOn, next: task.nextStep }
  return Object.fromEntries(Object.entries(values).filter(([key, value]) => JSON.stringify(value ?? '') !== JSON.stringify(before[key])))
}
