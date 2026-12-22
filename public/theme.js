// Sets the theme before the first paint so that a dark page does not flash white. The rest is in src/lib/theme.js.
// A separate file, because the hub's security policy forbids inline scripts in the page.
try {
  var choice = localStorage.getItem('kazami:theme')
  if (choice === 'dark' || (choice === 'system' && matchMedia('(prefers-color-scheme: dark)').matches)) document.documentElement.dataset.theme = 'dark'
} catch (e) {
  // storage is closed — the theme is light
}
