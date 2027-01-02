<script setup>
// CatMark 绘制品牌用的小猫线稿，颜色跟随父级的 currentColor。
</script>

<template>
  <svg class="cat-mark" viewBox="0 0 32 32" aria-hidden="true" focusable="false">
    <path d="M6.5 13.5 5 5l6.5 3.6" />
    <path d="M25.5 13.5 27 5l-6.5 3.6" />
    <path d="M16 26.5c-5.2 0-9.5-4-9.5-9.2 0-5.1 4.3-9.3 9.5-9.3s9.5 4.2 9.5 9.3c0 5.2-4.3 9.2-9.5 9.2Z" />
    <circle cx="12.4" cy="16.8" r="1.3" />
    <circle cx="19.6" cy="16.8" r="1.3" />
    <path d="m14.6 20.6 1.4 1 1.4-1" />
  </svg>
</template>

<style scoped>
.cat-mark {
  display: block;
  fill: none;
  stroke: currentColor;
  stroke-width: 1.8;
  stroke-linecap: round;
  stroke-linejoin: round;
}
.cat-mark circle { fill: currentColor; stroke: none; }
</style>
