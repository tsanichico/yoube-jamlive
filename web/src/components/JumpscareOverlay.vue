<script setup lang="ts">
// Full-screen image the host throws at this device (its sound, if any, is played
// by the composable). No animation, no close button: it goes away by itself.
import { scare } from '../composables/jumpscare'
</script>

<template>
  <div v-if="scare" class="fixed inset-0 z-[100] bg-black" role="alert">
    <img :src="scare" alt="Jumpscare from the host" class="h-full w-full object-cover" />
  </div>
</template>
