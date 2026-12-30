<template>
  <div class="console-brand">
    <svg width="34" height="34" viewBox="0 0 36 36" aria-hidden="true">
      <path fill="var(--brand-mark,#57e2c1)" d="M2 5h32l-4 7H6zm6 11h8v15l-8-5z"/>
      <path fill="var(--brand-light,#fafdfd)" d="M20 16h8v10l-8 5z"/>
    </svg>
    <span>Trojan <b>Web</b></span>
  </div>
</template>
<style scoped>
.console-brand { display:flex; align-items:center; gap:10px; color:var(--brand-text,white); font:650 19px/1 system-ui; letter-spacing:-.5px; white-space:nowrap }
b { font-weight:450; color:var(--brand-sub,#add2d5) }
</style>
