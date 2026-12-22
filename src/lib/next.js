// Where to return after signing in: ?next= is accepted only as a path inside Kazami
export const nextPage = ({ next }) => (typeof next === 'string' && /^\/(?:$|[^/\\\0- ][^\\\0-\x1f]*$)/.test(next) ? next : '')
