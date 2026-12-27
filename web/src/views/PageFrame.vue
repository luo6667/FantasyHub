<script setup lang="ts">
defineProps<{ title: string; description: string }>()
</script>

<template>
  <section class="page-heading" aria-labelledby="page-title">
    <h1 id="page-title" class="font-serif">{{ title }}</h1>
    <p class="mt-3 text-secondary">{{ description }}</p>
  </section>
</template>

<style scoped>
.page-heading {
  padding: clamp(1.5rem, 3vw, 3rem) 0 1.5rem;
  border-bottom: 1px solid var(--color-line);
}

h1 {
  font-size: clamp(2rem, 3.5vw, 3.75rem);
  font-weight: 700;
  line-height: 1.15;
}
</style>
