import { Alert, Empty, Table, Tag } from 'antd'
import { useNavigate, useParams } from 'react-router'
import type { Holding } from '@/api/types'
import { useProjectQuery } from '@/hooks'
import { when } from '@/labels'

export function HoldingsPage() {
  const { projectId } = useParams()
  const navigate = useNavigate()
  const holdings = useProjectQuery<{ items: Holding[] }>('locks/list')
  return (
    <>
      {holdings.error && <Alert type="error" title={holdings.error.message} />}
      <Table<Holding> rowKey="key" pagination={false} loading={holdings.isPending} dataSource={holdings.data?.items} scroll={{ x: 800 }}
        locale={{ emptyText: <Empty description="现在没有人在做" /> }} rowClassName="task-row"
        onRow={(row) => ({ onClick: () => navigate(`/p/${projectId}/now/${row.key}`) })}
        columns={[
          { title: '执行者', width: 180, render: (_, row) => <>{row.holderName} {row.stage === 'offered' && <Tag>待领取</Tag>}</> },
          { title: '任务', render: (_, row) => <><div>{row.title}</div><span className="muted">{row.key}</span></> },
          { title: '占用', render: (_, row) => row.resources?.map((resource) => <div key={resource} className="resource">{resource}</div>) },
          { title: '开始', width: 120, render: (_, row) => when(row.startedAt) },
          { title: '占用到', width: 150, render: (_, row) => <>{when(row.leaseUntil)} {row.isOverdue && <Tag color="red">已到期</Tag>}</> },
        ]} />
    </>
  )
}
