import { useQuery } from '@tanstack/react-query'
import { Alert, Button, Card, Empty, Flex, Spin, Tag, Typography } from 'antd'
import { useState } from 'react'
import { useNavigate } from 'react-router'
import { post } from '@/api/client'
import type { Project } from '@/api/types'
import { FormModal } from '@/components/FormModal'
import { roles } from '@/labels'

const summary = [
  { key: 'open', name: '待处理', color: 'blue' },
  { key: 'active', name: '进行中', color: 'gold' },
  { key: 'review', name: '待验收', color: 'purple' },
  { key: 'done', name: '完成', color: 'green' },
] as const

export function ProjectsPage() {
  const navigate = useNavigate()
  const [creating, setCreating] = useState(false)
  const projects = useQuery({ queryKey: ['projects'], queryFn: () => post<{ items: Project[] }>('projects/list') })
  return (
    <div className="page">
      <div className="toolbar">
        <Typography.Title level={4} style={{ margin: 0 }}>Project</Typography.Title>
        <span className="space" />
        <Button type="primary" onClick={() => setCreating(true)}>新建 project</Button>
      </div>
      {projects.isPending && <Spin />}
      {projects.error && <Alert type="error" title={projects.error.message} />}
      {projects.data?.items.length === 0 && <Empty description="还没有 project" />}
      <div className="projects">
        {projects.data?.items.map((project) => (
          <Card key={project.id} hoverable tabIndex={0} onClick={() => navigate(`/p/${project.id}`)}
            onKeyDown={(event) => event.key === 'Enter' && navigate(`/p/${project.id}`)}
            title={project.name} extra={<>{project.isArchived && <Tag>已归档</Tag>}<Tag>{roles[project.role]}</Tag></>}>
            <Flex wrap gap={6}>
              {summary.filter((lane) => project.lanes?.[lane.key]).map((lane) => (
                <Tag key={lane.key} color={lane.color}>{lane.name} {project.lanes?.[lane.key]}</Tag>
              ))}
              {!summary.some((lane) => project.lanes?.[lane.key]) && <span className="muted">还没有任务</span>}
            </Flex>
          </Card>
        ))}
      </div>
      {creating && (
        <FormModal onClose={() => setCreating(false)} spec={{
          title: '新建 project', ok: '新建',
          fields: [
            { name: 'name', label: '名称', required: true },
            { name: 'key', label: '编号', required: true, hint: '大写英文和数字，任务编号以它开头，例如 SHOP' },
            { name: 'brief', label: '规则和重点', type: 'long', hint: 'AI 接入后会先读这里' },
          ],
          submit: async (values) => {
            const { id } = await post<{ id: number }>('projects/create', { ...values, key: values.key.toUpperCase() })
            await navigate(`/p/${id}`)
          },
        }} />
      )}
    </div>
  )
}
