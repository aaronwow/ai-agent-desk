import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Alert, Button, Flex, Typography } from 'antd'
import { post } from '@/api/client'
import type { Account } from '@/api/types'

export function LoginPage() {
  const client = useQueryClient()
  const accounts = useQuery({ queryKey: ['dev-accounts'], queryFn: () => post<{ items: Account[] }>('auth/dev-accounts') })
  const login = useMutation({
    mutationFn: (userId: number) => post('auth/dev-login', { userId }),
    onSuccess: () => client.resetQueries({ queryKey: ['session'] }),
  })
  const error = accounts.error ?? login.error
  return (
    <div className="login">
      <Typography.Title level={3}>AgentDesk</Typography.Title>
      <Flex vertical gap={12}>
        <span className="muted">选择本机测试账号</span>
        {error && <Alert type="error" title={error.message} />}
        {accounts.data?.items.map((account) => (
          <Button key={account.id} size="large" block disabled={login.isPending} onClick={() => login.mutate(account.id)}>{account.name}</Button>
        ))}
        {accounts.data?.items.length === 0 && <Alert type="info" title="没有可用的登录方式" />}
      </Flex>
    </div>
  )
}
