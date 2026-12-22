import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Alert, Form, Input, InputNumber, Modal, Select } from 'antd'
import { useState, type ReactNode } from 'react'

export interface Field {
  name: string
  label: string
  type?: 'text' | 'long' | 'lines' | 'select' | 'multi' | 'number' | 'date'
  required?: boolean
  hint?: string
  options?: { value: string; label: ReactNode }[]
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any
export type Values = Record<string, any>

export interface FormSpec {
  title: string
  fields: Field[]
  initial?: Values
  ok?: string
  danger?: boolean
  note?: ReactNode
  /** requestId 在同一次打开的窗口内不变，重复点击不会重复执行 */
  submit: (values: Values, requestId: string) => Promise<unknown>
}

/** 所有操作共用的表单窗口。lines 类型每行一项，提交时变成数组。 */
export function FormModal({ spec, onClose }: { spec: FormSpec; onClose: () => void }) {
  const client = useQueryClient()
  const [form] = Form.useForm<Values>()
  const [requestId] = useState(() => crypto.randomUUID())
  const save = useMutation({
    mutationFn: async (values: Values) => {
      const out: Values = { ...values }
      for (const field of spec.fields) {
        if (field.type === 'lines') out[field.name] = toLines(values[field.name])
        else if (typeof values[field.name] === 'string') out[field.name] = values[field.name].trim()
      }
      return spec.submit(out, requestId)
    },
    onSuccess: async () => {
      // 等最新内容到了再关，否则紧接着的下一步会带着旧修订号
      await client.invalidateQueries({ queryKey: ['project'] })
      onClose()
    },
  })
  const initial: Values = { ...spec.initial }
  for (const field of spec.fields) if (field.type === 'lines') initial[field.name] = (initial[field.name] ?? []).join('\n')
  return (
    <Modal open title={spec.title} okText={spec.ok ?? '确定'} okButtonProps={{ danger: spec.danger }} confirmLoading={save.isPending}
      mask={{ closable: false }} onOk={() => form.submit()} onCancel={onClose}>
      {spec.note && <p className="muted">{spec.note}</p>}
      <Form form={form} layout="vertical" initialValues={initial} onFinish={(values) => save.mutate(values)}>
        {spec.fields.map((field, index) => (
          <Form.Item key={field.name} name={field.name} label={field.label} extra={field.hint}
            rules={rules(field)}>
            {control(field, index === 0)}
          </Form.Item>
        ))}
      </Form>
      {save.error && <Alert type="error" title={<span className="pre">{save.error.message}</span>} />}
    </Modal>
  )
}

// whitespace 只能用在文字项上，用在多选和数字上会一直报没填
function rules(field: Field) {
  if (!field.required) return []
  const message = `请填写${field.label}`
  return ['select', 'multi', 'number'].includes(field.type ?? 'text') ? [{ required: true, message }] : [{ required: true, whitespace: true, message }]
}

const toLines = (value?: string) => (value ?? '').split('\n').map((line) => line.trim()).filter(Boolean)

function control(field: Field, first: boolean) {
  switch (field.type) {
    case 'long':
    case 'lines':
      return <Input.TextArea autoSize={{ minRows: 2, maxRows: 10 }} autoFocus={first} />
    case 'select':
      return <Select options={field.options} allowClear={!field.required} showSearch={{ optionFilterProp: 'label' }} />
    case 'multi':
      return <Select mode="multiple" options={field.options} />
    case 'number':
      return <InputNumber min={0} style={{ width: 160 }} />
    case 'date':
      return <Input type="date" style={{ width: 180 }} />
    default:
      return <Input autoFocus={first} />
  }
}
