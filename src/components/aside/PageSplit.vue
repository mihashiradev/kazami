<template>
  <!-- Charts and details side by side; on a narrow screen the details move down into two columns.
       The width is measured by the page: its root has container-type -->
  <div class="split">
    <div class="split__main"><slot /></div>
    <aside class="split__side"><slot name="side" /></aside>
  </div>
</template>

<style scoped>
.split {
  display: grid;
  grid-template-columns: minmax(0, 1fr) clamp(320px, 22cqi, 400px);
  gap: 12px;
  align-items: start;
}

.split__main,
.split__side {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
}

@container (max-width: 1080px) {
  .split {
    grid-template-columns: minmax(0, 1fr);
  }
}

@container (min-width: 700px) and (max-width: 1080px) {
  .split__side {
    display: block;
    columns: 2;
    column-gap: 12px;
  }
}
</style>
