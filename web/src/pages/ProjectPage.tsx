import { useQuery } from '@tanstack/react-query'
import { Badge, Button, Popover, Result, Spin, Tabs, Tag, Typography } from 'antd'
import { useNavigate, useParams } from 'react-router'
import { post } from '@/api/client'
import type { InboxItem, Project } from '@/api/types'
import { EventFeed } from '@/components/EventFeed'
import { ProjectContext, useLive, useProject, useProjectQuery } from '@/hooks'
import { when } from '@/labels'
import { ActivityPage } from '@/pages/ActivityPage'
import { HoldingsPage } from '@/pages/HoldingsPage'
import { SettingsPage } from '@/pages/SettingsPage'
import { TaskDrawer } from '@/pages/TaskDrawer'
import { TasksPage } from '@/pages/TasksPage'

const views = [
  { key: 'tasks', label: '任务', children: <TasksPage /> },
  { key: 'now', label: '谁在做', children: <HoldingsPage /> },
  { key: 'activity', label: '活动', children: <ActivityPage /> },
  { key: 'settings', label: '设置', children: <SettingsPage /> },
]

export function ProjectPage() {
  const { projectId } = useParams()
  const id = Number(projectId)
  const project = useQuery({ queryKey: ['project', id, 'detail'], queryFn: () => post<Project>('projects/get', { projectId: id }) })
  if (project.isPending) return <Spin fullscreen />
  if (project.error) return <Result status="warning" title={project.error.message} />
  return <ProjectContext value={project.data}><ProjectBody key={id} /></ProjectContext>
}

function ProjectBody() {
  const { projectId, view = 'tasks', taskKey } = useParams()
  const navigate = useNavigate()
  const project = useProject()
  const connected = useLive(project.id, project.eventSeq)
  return (
    <div className="page">
      <div className="toolbar" style={{ marginBottom: 0 }}>
        <Typography.Title level={4} style={{ margin: 0 }}>{project.name}</Typography.Title>
        {project.isArchived && <Tag>已归档</Tag>}
        {!connected && <Tag color="red">连接中断，正在重连</Tag>}
        <span className="space" />
        <Inbox />
      </div>
      <Tabs activeKey={view} items={views} destroyOnHidden onChange={(key) => navigate(`/p/${projectId}/${key}`)} />
      {taskKey && <TaskDrawer key={taskKey} taskKey={taskKey} onClose={() => navigate(`/p/${projectId}/${view}`)} />}
    </div>
  )
}

function Inbox() {
  const project = useProject()
  const inbox = useProjectQuery<{ items: InboxItem[] }>('inbox/list')
  const items = inbox.data?.items ?? []
  const content = (
    <div style={{ width: 380, maxHeight: 420, overflow: 'auto' }}>
      {items.length === 0 && <span className="muted">没有未读通知</span>}
      <EventFeed plain items={items.map((item) => ({ key: item.seq, time: when(item.createdAt), taskKey: item.taskKey, text: `${item.actorName} ${item.message}`, detail: item.detail }))} />
      {items.length > 0 && (
        <Button size="small" onClick={async () => {
          await post('inbox/ack', { projectId: project.id, seq: Math.max(...items.map((item) => item.seq)), upTo: true })
          await inbox.refetch()
        }}>全部已读</Button>
      )}
    </div>
  )
  return <Popover trigger="click" placement="bottomRight" content={content}><Badge count={items.length}><Button>通知</Button></Badge></Popover>
}
