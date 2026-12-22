import { Alert, Button, Empty, Input, Segmented, Select, Table, Tag } from 'antd'
import { useState } from 'react'
import { useNavigate, useParams, useSearchParams } from 'react-router'
import { post } from '@/api/client'
import type { Group, Lane, TaskList, TaskRow } from '@/api/types'
import { FormModal } from '@/components/FormModal'
import { useProject, useProjectQuery } from '@/hooks'
import { laneOf, lanes, levels, tierColor, when } from '@/labels'

const pageSize = 50

export function TasksPage() {
  const project = useProject()
  const { projectId } = useParams()
  const navigate = useNavigate()
  const [params, setParams] = useSearchParams()
  const [creating, setCreating] = useState(false)
  const groups = useProjectQuery<{ items: Group[] }>('groups/list')
  const board = params.get('mode') === 'board'
  const filter = { search: params.get('search') ?? '', group: params.get('group') ?? '', mine: params.get('mine') === '1' }
  const set = (name: string, value?: string) => setParams((old) => {
    if (value) old.set(name, value)
    else old.delete(name)
    if (name !== 'page') old.delete('page')
    return old
  }, { replace: true })
  const open = (key: string) => navigate({ pathname: `/p/${projectId}/tasks/${key}`, search: params.toString() })
  return (
    <>
      <div className="toolbar">
        <Segmented value={board ? 'board' : 'table'} onChange={(value) => set('mode', value === 'board' ? 'board' : '')}
          options={[{ value: 'table', label: '表格' }, { value: 'board', label: '看板' }]} />
        {!board && (
          <Select style={{ width: 130 }} allowClear placeholder="全部状态" value={params.get('lane') || undefined} onChange={(value) => set('lane', value)}
            options={lanes.map((lane) => ({ value: lane.key, label: lane.name }))} />
        )}
        <Select style={{ width: 190 }} allowClear placeholder="全部分组" value={filter.group || undefined} onChange={(value) => set('group', value)}
          options={groups.data?.items.map((group) => ({ value: group.key, label: `${group.title} ${group.done}/${group.total}` }))} />
        <Select style={{ width: 110 }} value={filter.mine ? '1' : ''} onChange={(value) => set('mine', value)}
          options={[{ value: '', label: '所有人' }, { value: '1', label: '我在做的' }]} />
        <Input.Search style={{ width: 220 }} allowClear placeholder="搜索任务" defaultValue={filter.search} onSearch={(value) => set('search', value.trim())} />
        <span className="space" />
        {project.scopes.includes('work') && <Button type="primary" onClick={() => setCreating(true)}>新建任务</Button>}
      </div>
      {board ? <Board filter={filter} open={open} />
        : <TaskTable filter={{ ...filter, lane: params.get('lane') ?? '' }} page={Number(params.get('page')) || 1} setPage={(page) => set('page', String(page))} open={open} />}
      {creating && (
        <FormModal onClose={() => setCreating(false)} spec={{
          title: '新建任务', ok: '新建',
          fields: [
            { name: 'title', label: '要做什么', required: true },
            { name: 'goal', label: '背景和要求', type: 'long' },
            { name: 'acceptance', label: '验收条件', type: 'lines', hint: '每行一条' },
            { name: 'dueOn', label: '截止日期', type: 'date' },
            { name: 'requires', label: '前置任务编号', type: 'lines', hint: '每行一个，完成前不能领取' },
          ],
          submit: (values, requestId) => post('tasks/create', { projectId: project.id, ...values }, requestId),
        }} />
      )}
    </>
  )
}

interface Filter { search: string; group: string; mine: boolean; lane?: string }

function TaskTable({ filter, page, setPage, open }: { filter: Filter; page: number; setPage: (page: number) => void; open: (key: string) => void }) {
  const tasks = useProjectQuery<TaskList>('tasks/list', { ...filter, page, pageSize })
  return (
    <>
      {tasks.error && <Alert type="error" title={tasks.error.message} />}
      <Table<TaskRow> rowKey="key" size="middle" loading={tasks.isPending} dataSource={tasks.data?.items} scroll={{ x: 900 }} rowClassName="task-row"
        locale={{ emptyText: <Empty description="没有任务" /> }}
        onRow={(row) => ({ onClick: () => open(row.key), onKeyDown: (event) => event.key === 'Enter' && open(row.key), tabIndex: 0 })}
        pagination={{ current: page, pageSize, total: tasks.data?.total, onChange: setPage, hideOnSinglePage: true, showSizeChanger: false }}
        columns={[
          { title: '状态', width: 100, render: (_, row) => <LaneTag lane={row.lane} /> },
          { title: '任务', render: (_, row) => <><div>{row.title}</div><span className="muted">{row.key}</span></> },
          { title: '优先级', width: 80, render: (_, row) => row.tier && <Tag color={tierColor[row.tier]}>{row.tier}</Tag> },
          { title: '分组', width: 120, dataIndex: 'groupTitle' },
          { title: '难度', width: 80, render: (_, row) => levels[row.level] },
          { title: '执行者', width: 140, render: (_, row) => <Holder row={row} /> },
          { title: '截止', width: 110, dataIndex: 'dueOn' },
          { title: '更新', width: 120, render: (_, row) => when(row.updatedAt) },
        ]} />
    </>
  )
}

export function LaneTag({ lane }: { lane: Lane }) {
  const { name, color } = laneOf(lane)
  return <Tag color={color}>{name}</Tag>
}

function Holder({ row }: { row: TaskRow }) {
  if (row.lane !== 'active' && row.lane !== 'review') return null
  return <>{row.holderName} {row.isOverdue && <Tag color="red">已到期</Tag>}</>
}

function Board({ filter, open }: { filter: Filter; open: (key: string) => void }) {
  return <div className="board">{lanes.map((lane) => <Column key={lane.key} lane={lane.key} name={lane.name} filter={filter} open={open} />)}</div>
}

function Column({ lane, name, filter, open }: { lane: Lane; name: string; filter: Filter; open: (key: string) => void }) {
  const tasks = useProjectQuery<TaskList>('tasks/list', { ...filter, lane, pageSize })
  const total = tasks.data?.total ?? 0
  return (
    <section className="column">
      <header><span>{name}</span><span className="muted">{total}</span></header>
      {tasks.error && <Alert type="error" title={tasks.error.message} />}
      {tasks.data?.items.map((row) => (
        <button key={row.key} type="button" className="card" onClick={() => open(row.key)}>
          {row.title}
          <span className="meta">
            {row.tier && <Tag color={tierColor[row.tier]} style={{ margin: 0 }}>{row.tier}</Tag>}
            <span>{row.key}</span>
            <Holder row={row} />
          </span>
        </button>
      ))}
      {total > pageSize && <span className="muted">还有 {total - pageSize} 个，请在表格中查看</span>}
    </section>
  )
}
