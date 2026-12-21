// @ts-check
import { api } from '../client'

// One-time links from emails: invitation and new password
export const getInvite = (token) => api('get', '/invites/{token}', { params: { token } })
export const acceptInvite = (token, { name = '', password = '' } = {}) => api('post', '/invites/{token}', { params: { token }, body: { name, password } })
export const getReset = (token) => api('get', '/auth/password/reset/{token}', { params: { token } })
export const resetPassword = (token, password) => api('post', '/auth/password/reset', { body: { token, password } })
