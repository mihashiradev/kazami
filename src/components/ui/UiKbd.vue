<template>
  <kbd class="ui-kbd"><slot /></kbd>
</template>

<style scoped>
.ui-kbd {
  display: inline-grid;
  place-items: center;
  min-width: 20px;
  height: 20px;
  padding: 0 5px;
  border-radius: 6px;
  border: 1px solid var(--border-hairline);
  background: var(--color-paper-white);
  font-family: inherit;
  font-size: 11px;
  color: var(--color-slate-gray);
}
</style>
