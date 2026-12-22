import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Alert, App, Button, Card, Flex, Modal, Table, Tag, Typography } from 'antd'
import { useState } from 'react'
import { post } from '@/api/client'
import type { Agent, Credential, Group, Member, Project, Role, Scope } from '@/api/types'
import { FormModal, type FormSpec } from '@/components/FormModal'
import { useAccount, useProject, useProjectQuery } from '@/hooks'
import { roles, scopes, when } from '@/labels'

export function SettingsPage() {
  const project = useProject()
  const [form, setForm] = useState<FormSpec | null>(null)
  const canManage = project.scopes.includes('manage')
  return (
    <Flex vertical gap={16}>
      <Agents setForm={setForm} />
      <Members setForm={setForm} canManage={canManage} />
      <Groups setForm={setForm} canManage={canManage} />
      <Rules setForm={setForm} canManage={canManage} />
      {form && <FormModal spec={form} onClose={() => setForm(null)} />}
    </Flex>
  )
}

type SectionProps = { setForm: (spec: FormSpec) => void; canManage?: boolean }

function useRefresh() {
  const client = useQueryClient()
  const project = useProject()
  return () => client.invalidateQueries({ queryKey: ['project', project.id] })
}

function Agents({ setForm }: SectionProps) {
  const project = useProject()
  const refresh = useRefresh()
  const { modal, message } = App.useApp()
  const [credential, setCredential] = useState<Credential | null>(null)
  const agents = useProjectQuery<{ items: Agent[] }>('agents/list')
  const show = async (issued: Credential) => {
    setCredential(issued)
    await refresh()
  }
  const canManage = project.scopes.includes('manage')
  const disable = useMutation({
    mutationFn: (agentId: number) => post('agents/disable', { projectId: project.id, agentId }),
    onSuccess: refresh, onError: (error) => void message.error(error.message),
  })
  const rotate = useMutation({
    mutationFn: (agentId: number) => post<Credential>('agents/rotate', { projectId: project.id, agentId }),
    onSuccess: show, onError: (error) => void message.error(error.message),
  })
  const grantable = (['work', 'review', 'manage'] as Scope[]).filter((scope) => project.scopes.includes(scope))
  const create = () => setForm({
    title: '连接 AI', ok: '生成令牌', initial: { scopes: grantable.filter((scope) => scope !== 'manage') },
    note: '每个 AI 用自己的令牌，代表你在这个 project 里工作。',
    fields: [
      { name: 'name', label: '名称', required: true, hint: '例如 Claude 开发、Claude 验收' },
      { name: 'scopes', label: '权限', type: 'multi', hint: '都可以查看；不能验收自己的交付', options: grantable.map((scope) => ({ value: scope, label: scopes[scope] })) },
    ],
    submit: async (values) => show(await post<Credential>('agents/create', { projectId: project.id, ...values })),
  })
  return (
    <Card title="AI" extra={<Button type="primary" onClick={create}>连接 AI</Button>}>
      {agents.error && <Alert type="error" title={agents.error.message} />}
      <Table<Agent> rowKey="id" size="small" pagination={false} scroll={{ x: 760 }} loading={agents.isPending} dataSource={agents.data?.items.filter((row) => row.isActive)} columns={[
        { title: '名称', dataIndex: 'name' },
        { title: '代表', dataIndex: 'ownerName' },
        { title: '权限', render: (_, row) => row.scopes.map((scope) => <Tag key={scope}>{scopes[scope]}</Tag>) },
        { title: '上次使用', render: (_, row) => when(row.lastSeenAt) || '还没用过' },
        { title: '令牌有效到', render: (_, row) => row.expiresAt && new Date(row.expiresAt).toLocaleDateString('zh-CN') },
        { title: '', width: 180, render: (_, row) => (row.isMine || canManage) && (
          <Flex gap={8}>
            {row.isMine && <Button size="small" onClick={() => modal.confirm({ title: `更换 ${row.name} 的令牌？`, content: '旧令牌立即失效。', onOk: () => rotate.mutateAsync(row.id).catch(() => {}) })}>更换令牌</Button>}
            <Button size="small" danger onClick={() => modal.confirm({ title: `停用 ${row.name}？`, content: '它会立即断开，不能恢复。', okButtonProps: { danger: true }, onOk: () => disable.mutateAsync(row.id).catch(() => {}) })}>停用</Button>
          </Flex>
        ) },
      ]} />
      {credential && <CredentialModal credential={credential} onClose={() => setCredential(null)} />}
    </Card>
  )
}

function CredentialModal({ credential, onClose }: { credential: Credential; onClose: () => void }) {
  const command = `claude mcp add --transport http agentdesk ${window.location.origin}/mcp --header "Authorization: Bearer ${credential.token}"`
  return (
    <Modal open width={680} title="连接 AI" footer={<Button type="primary" onClick={onClose}>我已保存</Button>} closable={false} mask={{ closable: false }} keyboard={false}>
      <Alert type="warning" title="令牌只显示这一次，请不要发给别人。" />
      <p>在要让 Claude Code 工作的文件夹里运行：</p>
      <Typography.Paragraph copyable={{ text: command }}><code className="pre">{command}</code></Typography.Paragraph>
      <p>其他支持 MCP 的 AI：地址填 <code>{window.location.origin}/mcp</code>，请求头填 <code>Authorization: Bearer 令牌</code>。</p>
      <Typography.Paragraph copyable={{ text: credential.token }}>令牌：<code className="pre">{credential.token}</code></Typography.Paragraph>
    </Modal>
  )
}

function Members({ setForm, canManage }: SectionProps) {
  const project = useProject()
  const account = useAccount()
  const members = useProjectQuery<{ items: Member[] }>('members/list')
  const roleOptions = (Object.keys(roles) as Role[]).map((value) => ({ value, label: roles[value] }))
  const save = async (values: object) => {
    await post('members/set', { projectId: project.id, ...values })
  }
  return (
    <Card title="成员" extra={canManage && <Button onClick={() => setForm({
      title: '添加成员', ok: '添加', initial: { role: 'member' }, note: '对方需要先登录过一次。',
      fields: [{ name: 'email', label: '邮箱', required: true }, { name: 'role', label: '角色', type: 'select', required: true, options: roleOptions }], submit: save,
    })}>添加成员</Button>}>
      {members.error && <Alert type="error" title={members.error.message} />}
      <Table<Member> rowKey="userId" size="small" pagination={false} scroll={{ x: 560 }} loading={members.isPending} dataSource={members.data?.items} columns={[
        { title: '姓名', dataIndex: 'name' },
        { title: '邮箱', dataIndex: 'email' },
        { title: '角色', render: (_, row) => roles[row.role] },
        { title: '', width: 180, render: (_, row) => canManage && row.userId !== account.id && (
          <Flex gap={8}>
            <Button size="small" onClick={() => setForm({ title: `${row.name} 的角色`, initial: { role: row.role }, fields: [{ name: 'role', label: '角色', type: 'select', required: true, options: roleOptions }], submit: (values) => save({ email: row.email, ...values }) })}>改角色</Button>
            <Button size="small" danger onClick={() => setForm({ title: `移出 ${row.name}`, ok: '移出', danger: true, note: '对方和对方的 AI 会立即失去访问权限。', fields: [], submit: () => save({ email: row.email, role: '' }) })}>移出</Button>
          </Flex>
        ) },
      ]} />
    </Card>
  )
}

function Groups({ setForm, canManage }: SectionProps) {
  const project = useProject()
  const groups = useProjectQuery<{ items: Group[] }>('groups/list')
  const edit = (group?: Group) => setForm({
    title: group ? '修改分组' : '新建分组', ok: '保存', initial: group ?? { rank: (groups.data?.items.length ?? 0) + 1 },
    fields: [
      ...(group ? [] : [{ name: 'key', label: '编号', required: true, hint: '小写英文、数字和短横线' }]),
      { name: 'title', label: '名称', required: true }, { name: 'goal', label: '目标', type: 'long' as const, required: true }, { name: 'rank', label: '次序，小的先做', type: 'number' as const, required: true },
    ],
    submit: async (values, requestId) => {
      await post('tasks/plan', { projectId: project.id, groups: [{ key: group?.key, ...values }] }, requestId)
    },
  })
  return (
    <Card title="分组" extra={canManage && <Button onClick={() => edit()}>新建分组</Button>}>
      <Table<Group> rowKey="key" size="small" pagination={false} loading={groups.isPending} dataSource={groups.data?.items} columns={[
        { title: '次序', width: 70, dataIndex: 'rank' }, { title: '名称', dataIndex: 'title' }, { title: '目标', dataIndex: 'goal' },
        { title: '完成', width: 90, render: (_, row) => `${row.done}/${row.total}` },
        { title: '', width: 90, render: (_, row) => canManage && <Button size="small" onClick={() => edit(row)}>修改</Button> },
      ]} />
    </Card>
  )
}

function Rules({ setForm, canManage }: SectionProps) {
  const project = useProject()
  const edit = () => setForm({
    title: '规则和占用', ok: '保存',
    initial: { name: project.name, brief: project.brief, leaseMinutes: project.leaseMinutes, releaseAfterMinutes: project.releaseAfterMinutes, shared: project.settings.shared_paths ?? [], wide: project.settings.wide_paths ?? [] },
    fields: [
      { name: 'name', label: '名称', required: true },
      { name: 'brief', label: '规则和重点', type: 'long', hint: 'AI 接入后会先读这里' },
      { name: 'leaseMinutes', label: '占用时长（分钟）', type: 'number', required: true, hint: '有进展会自动延长，到期会提醒' },
      { name: 'releaseAfterMinutes', label: '到期后多少分钟自动收回', type: 'number', hint: '0 表示不自动收回，由负责人处理' },
      { name: 'shared', label: '可以多人同时改的文件', type: 'lines', hint: '每行一个，例如 docs/**' },
      { name: 'wide', label: '允许占用整个目录的范围', type: 'lines', hint: '每行一个' },
    ],
    submit: async ({ shared, wide, ...values }) => {
      await post<Project>('projects/update', { projectId: project.id, revision: project.revision, ...values, settings: { shared_paths: shared, wide_paths: wide } })
    },
  })
  return (
    <Card title="规则和占用" extra={canManage && (
      <Flex gap={8}>
        <Button onClick={edit}>修改</Button>
        <Button onClick={() => setForm({
          title: project.isArchived ? '恢复 project' : '归档 project', fields: [],
          note: project.isArchived ? '恢复后可以继续新建和领取任务。' : '归档后只能查看，可以随时恢复。',
          submit: () => post('projects/update', { projectId: project.id, revision: project.revision, isArchived: !project.isArchived }),
        })}>{project.isArchived ? '恢复' : '归档'}</Button>
      </Flex>
    )}>
      <div className="pre">{project.brief || <span className="muted">还没有写规则</span>}</div>
      <p className="muted">占用 {project.leaseMinutes} 分钟，{project.releaseAfterMinutes ? `到期 ${project.releaseAfterMinutes} 分钟后自动收回` : '到期后由负责人处理'}</p>
    </Card>
  )
}
