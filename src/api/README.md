# Where the interface gets its data

Pages take data from `@backend/*`. It is an alias that the build points to one of two folders
(see `vite.config.js`); the files and their exports are the same in both, except pages that are only
in the build for the hub while a section is not fully connected (for example, `useHosts` for a plain list of hosts):

- `hub/` is a real hub: `npm run build`, `npm run dev:hub`;
- `mock/` is the demo on data in the browser: `npm run dev`, `npm run build:demo`.

Pages that are not in `hub/pages.js` show a placeholder in the build for the hub.

`types.d.ts` is built from `api/openapi.json` by `npm run api:types`, and `npm run types:check`
checks the files `hub/*.js` and `client.js` against it.
