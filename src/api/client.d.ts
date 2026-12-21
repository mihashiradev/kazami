// Request types: path, method, body and response are checked against OpenAPI
import type { paths } from './types'

type Method = 'get' | 'put' | 'post' | 'patch' | 'delete'
type PathOf<M extends Method> = { [P in keyof paths]: paths[P] extends Record<M, { responses: unknown }> ? P : never }[keyof paths]
type Json<T> = T extends { content: { 'application/json': infer B } } ? B : never
type BodyOf<O> = O extends { requestBody?: infer R } ? Json<NonNullable<R>> : never
type AnswerOf<O> = O extends { responses: { 200: infer R } } ? Json<R> : null
type EventOf<O> = O extends { responses: { 200: { content: { 'text/event-stream': infer B } } } } ? B : never

interface Options<O> {
  params?: O extends { parameters: { path: infer P } } ? P : never
  query?: O extends { parameters: { query?: infer Q } } ? Q : never
  body?: BodyOf<O>
  version?: number
  signal?: AbortSignal
}

export class ApiError extends Error {
  constructor(status: number, info: { code: string; message: string; fields?: Record<string, string>; position?: number | null })
  status: number
  code: string
  fields: Record<string, string>
  position?: number | null
  get text(): string
}
export function setCsrf(token: string): void
export function onAccessChange(on: { unauthorized: () => void; mfaRequired: () => void }): void
export function api<M extends Method, P extends PathOf<M>>(method: M, path: P, options?: Options<paths[P][M]>): Promise<AnswerOf<paths[P][M]>>
export function apiStream<M extends Method, P extends PathOf<M>>(
  method: M,
  path: P,
  options: Options<paths[P][M]>,
  onEvent: (event: EventOf<paths[P][M]>) => void,
): Promise<void>
