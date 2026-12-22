import { useInfiniteQuery } from '@tanstack/react-query'
import { Alert, Button, Empty, Spin } from 'antd'
import { post } from '@/api/client'
import type { ActivityEvent } from '@/api/types'
import { EventFeed } from '@/components/EventFeed'
import { useProject } from '@/hooks'
import { actionName, when } from '@/labels'

const size = 50

export function ActivityPage() {
  const project = useProject()
  const events = useInfiniteQuery({
    queryKey: ['project', project.id, 'events'],
    initialPageParam: 0,
    queryFn: ({ pageParam }) => post<{ items: ActivityEvent[] }>('events/list', { projectId: project.id, before: pageParam, limit: size }),
    getNextPageParam: (page) => (page.items.length === size ? page.items[size - 1].seq : undefined),
  })
  const items = events.data?.pages.flatMap((page) => page.items) ?? []
  if (events.isPending) return <Spin />
  return (
    <>
      {events.error && <Alert type="error" title={events.error.message} />}
      {items.length === 0 && <Empty description="还没有活动" />}
      <EventFeed items={items.map(toFeed)} />
      {events.hasNextPage && <Button style={{ marginTop: 12 }} loading={events.isFetchingNextPage} onClick={() => events.fetchNextPage()}>更早的记录</Button>}
    </>
  )
}

export const toFeed = (event: ActivityEvent) => ({
  key: event.seq, time: when(event.createdAt), taskKey: event.taskKey, taskTitle: event.taskTitle, detail: event.detail,
  text: `${event.actorName}${event.onBehalfOf ? `（代表 ${event.onBehalfOf}）` : ''} ${actionName(event.action)}`,
})
