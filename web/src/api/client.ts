export class ApiError extends Error {
  constructor(message: string, readonly status: number) {
    super(message)
  }
}

/** 所有接口都是 POST，返回 {code,message,data}。requestId 用于重试时不重复执行。 */
export async function post<T>(path: string, body: object = {}, requestId?: string): Promise<T> {
  let response: Response
  try {
    response = await fetch(`/api/v1/${path}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', ...(requestId && { 'Idempotency-Key': requestId }) },
      body: JSON.stringify(body),
    })
  } catch {
    throw new ApiError('连不上服务，请确认 AgentDesk 正在运行', 0)
  }
  const payload = await response.json().catch(() => null)
  if (!response.ok || !payload) throw new ApiError(payload?.message ?? '服务出错，请稍后重试', response.status)
  return payload.data as T
}
