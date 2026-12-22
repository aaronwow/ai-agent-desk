import { useQuery, useQueryClient } from '@tanstack/react-query'
import { createContext, useContext, useEffect, useRef, useState } from 'react'
import { post } from '@/api/client'
import type { Account, Project } from '@/api/types'

export const AccountContext = createContext<Account>(null!)
export const useAccount = () => useContext(AccountContext)

export const ProjectContext = createContext<Project>(null!)
export const useProject = () => useContext(ProjectContext)

/** project 内的查询统一以 ['project', id] 开头，收到实时事件时一起刷新。 */
export function useProjectQuery<T>(path: string, body: object = {}, options: { enabled?: boolean } = {}) {
  const project = useProject()
  return useQuery({
    queryKey: ['project', project.id, path, body],
    queryFn: () => post<T>(path, { projectId: project.id, ...body }),
    placeholderData: (previous) => previous,
    ...options,
  })
}

/**
 * 订阅实时事件。断线由浏览器自动重连并补齐漏掉的事件。
 * 只在页面可见时连接：浏览器对同一地址最多开 6 条连接，标签页开多了会占满。
 */
export function useLive(projectId: number, after: number) {
  const client = useQueryClient()
  const [connected, setConnected] = useState(true)
  const last = useRef(after)
  useEffect(() => {
    let source: EventSource | undefined
    let timer: number | undefined
    const refresh = () => {
      // 连续的事件合并成一次刷新
      window.clearTimeout(timer)
      timer = window.setTimeout(() => {
        void client.invalidateQueries({ queryKey: ['project', projectId] })
        void client.invalidateQueries({ queryKey: ['projects'] })
      }, 100)
    }
    const sync = () => {
      if (document.hidden) {
        source?.close()
        source = undefined
        return
      }
      if (source && source.readyState !== EventSource.CLOSED) return
      const current = new EventSource(`/api/v1/projects/${projectId}/stream?after=${last.current}`)
      source = current
      current.onopen = () => setConnected(true)
      current.onerror = () => {
        setConnected(false)
        // 登录过期或被移出时不会再连上，刷新一次让页面给出原因
        if (current.readyState === EventSource.CLOSED) refresh()
      }
      current.onmessage = (event) => {
        last.current = Number(event.lastEventId)
        refresh()
      }
    }
    sync()
    document.addEventListener('visibilitychange', sync)
    return () => {
      window.clearTimeout(timer)
      document.removeEventListener('visibilitychange', sync)
      source?.close()
    }
  }, [client, projectId])
  return connected
}
