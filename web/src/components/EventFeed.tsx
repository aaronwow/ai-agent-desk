import { Link, useParams } from 'react-router'

export interface FeedItem { key: number; time: string; taskKey?: string; taskTitle?: string; text: string; detail?: string }

export function EventFeed({ items, plain }: { items: FeedItem[]; plain?: boolean }) {
  const { projectId, view = 'tasks' } = useParams()
  if (items.length === 0) return null
  return (
    <ul className={plain ? 'feed plain' : 'feed'}>
      {items.map((item) => (
        <li key={item.key}>
          <span className="muted">{item.time}</span>
          <div>
            <div>
              {item.text}{' '}
              {item.taskKey && <Link to={`/p/${projectId}/${view}/${item.taskKey}`}>{item.taskTitle || item.taskKey}</Link>}
            </div>
            {item.detail && <div className="muted pre">{item.detail}</div>}
          </div>
        </li>
      ))}
    </ul>
  )
}
