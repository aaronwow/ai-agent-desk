export type Scope = 'read' | 'work' | 'review' | 'manage'
export type Role = 'owner' | 'approver' | 'member' | 'viewer'
export type Lane = 'ready' | 'active' | 'review' | 'blocked' | 'paused' | 'done' | 'closed'
export type Stage = 'idle' | 'offered' | 'running' | 'review' | 'accepted' | 'stopped' | 'blocked' | 'merged' | 'retired'

export interface Account { id: number; name: string; email: string }

export interface Project {
  id: number
  key: string
  name: string
  brief: string
  isArchived: boolean
  leaseMinutes: number
  releaseAfterMinutes: number
  settings: { shared_paths: string[] | null; wide_paths: string[] | null }
  revision: number
  eventSeq: number
  role: Role
  scopes: Scope[]
  /** 概况只分四类，open 是还没开始的 */
  lanes: Partial<Record<'open' | 'active' | 'review' | 'done', number>> | null
  updatedAt: string
}

export interface TaskRow {
  key: string
  title: string
  status: string
  stage: Stage
  lane: Lane
  revision: number
  batch: number
  tier: string
  groupKey: string
  groupTitle: string
  position: number
  reason: string
  level: string
  levelNote: string
  nextStep: string
  dueOn: string
  holder: string
  holderName: string
  leaseUntil: string
  isOverdue: boolean
  updatedAt: string
}

export interface TaskList { total: number; items: TaskRow[]; lanes: Partial<Record<Lane, number>> }
export interface Evidence { kind: string; ref: string; purpose?: string }

export interface TaskLink { kind: 'requires' | 'related' | 'parent'; inward: boolean; key: string; title: string; status: string; stage: Stage }

export interface Note {
  author: string
  authorName: string
  done: string
  why: string
  version: string
  blocked: string
  next: string
  evidence: Evidence[] | null
  createdAt: string
}

export interface ActivityEvent {
  seq: number
  taskKey: string
  taskTitle: string
  action: string
  actor: string
  actorName: string
  onBehalfOf: string
  detail: string
  createdAt: string
}

export interface TaskDetail extends TaskRow {
  goal: string
  acceptance: string[] | null
  fields: Record<string, string> | null
  createdBy: string
  createdAt: string
  claimId: string
  resources: string[] | null
  links: TaskLink[] | null
  notes: Note[] | null
  events: ActivityEvent[] | null
  isMine: boolean
}

export interface Holding extends TaskRow { offeredByName: string; startedAt: string; resources: string[] | null }
export interface Group { key: string; title: string; rank: number; goal: string; total: number; done: number; ready: number }
export interface Member { userId: number; name: string; email: string; role: Role }

export interface Agent {
  id: number
  ref: string
  name: string
  ownerName: string
  scopes: Scope[]
  isActive: boolean
  isMine: boolean
  tokenHint: string
  expiresAt: string
  lastSeenAt: string
}

export interface Credential { agentId: number; ref: string; token: string; expiresAt: string }
export interface InboxItem { seq: number; taskKey: string; message: string; detail: string; actorName: string; createdAt: string }
