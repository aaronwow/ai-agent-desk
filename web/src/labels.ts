import type { Lane, Role, Scope } from '@/api/types'

export const lanes: { key: Lane; name: string; color: string }[] = [
  { key: 'ready', name: '可领取', color: 'blue' },
  { key: 'active', name: '进行中', color: 'gold' },
  { key: 'review', name: '待验收', color: 'purple' },
  { key: 'blocked', name: '受阻', color: 'red' },
  { key: 'paused', name: '暂停', color: 'default' },
  { key: 'done', name: '完成', color: 'green' },
]

export const laneOf = (lane: Lane) => lanes.find((l) => l.key === lane) ?? { key: lane, name: '已关闭', color: 'default' }

export const levels: Record<string, string> = { easy: '简单', split: '可拆', hard: '难' }
export const roles: Record<Role, string> = { owner: '负责人', approver: '审批人', member: '成员', viewer: '只看' }
export const scopes: Record<Scope, string> = { read: '查看', work: '做任务', review: '验收', manage: '管理' }

export const tierColor: Record<string, string> = { P0: 'red', P1: 'orange', P2: 'blue', P3: 'default' }

const actions: Record<string, string> = {
  create: '新建', edit: '修改', claim: '领取', offer: '分配', cancel_offer: '撤回分配', checkpoint: '记录进展', handoff: '交接',
  block: '遇到卡点', finish: '交付', accept: '验收通过', return: '退回', reopen: '重新打开', adjust_locks: '调整占用',
  force_release: '收回占用', lease_expired: '占用到期', auto_release: '自动收回占用', link: '关联', unlink: '取消关联', split: '拆分', merge: '合并',
  merge_member: '被合并', retire: '废止', undo: '撤销', cover: '顺带完成', cover_member: '部分已完成', group: '调整分组',
  plan: '调整优先级', priority: '调整优先级', pause: '暂停', resume: '恢复', member: '调整成员', project_create: '新建 project',
  project_update: '修改设置', agent_create: '连接 AI', agent_rotate: '更换令牌', agent_disable: '停用 AI',
}

export const actionName = (action: string) => actions[action] ?? action

export function when(value: string) {
  if (!value) return ''
  const date = new Date(value)
  const today = new Date().toDateString() === date.toDateString()
  return date.toLocaleString('zh-CN', today ? { hour: '2-digit', minute: '2-digit' } : { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit' })
}
