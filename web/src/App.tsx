import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button, Result, Spin } from 'antd'
import { Link, Navigate, Route, Routes } from 'react-router'
import { ApiError, post } from '@/api/client'
import type { Account } from '@/api/types'
import { AccountContext } from '@/hooks'
import { LoginPage } from '@/pages/LoginPage'
import { ProjectPage } from '@/pages/ProjectPage'
import { ProjectsPage } from '@/pages/ProjectsPage'

export function App() {
  const session = useQuery({ queryKey: ['session'], queryFn: () => post<{ user: Account }>('auth/session'), staleTime: Infinity })
  if (session.isPending) return <Spin fullscreen />
  if (session.error) {
    if (session.error instanceof ApiError && session.error.status === 401) return <LoginPage />
    return <Result status="error" title={session.error.message} extra={<Button onClick={() => session.refetch()}>重试</Button>} />
  }
  return (
    <AccountContext value={session.data.user}>
      <Routes>
        <Route path="/" element={<><TopBar /><ProjectsPage /></>} />
        <Route path="/p/:projectId/:view?/:taskKey?" element={<><TopBar /><ProjectPage /></>} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </AccountContext>
  )
}

function TopBar() {
  const client = useQueryClient()
  const session = client.getQueryData<{ user: Account }>(['session'])
  const logout = useMutation({
    mutationFn: () => post('auth/logout'),
    onSettled: () => {
      client.clear()
      window.location.assign('/')
    },
  })
  return (
    <div className="top">
      <Link to="/" className="brand">AgentDesk</Link>
      <span className="space" />
      <span>{session?.user.name}</span>
      <Button size="small" onClick={() => logout.mutate()}>退出</Button>
    </div>
  )
}
