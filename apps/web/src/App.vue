<script setup>
import { ref } from 'vue'
import FormularioNotificacion from './components/FormularioNotificacion.vue'
import HistorialNotificaciones from './components/HistorialNotificaciones.vue'

const historial = ref(null)

// Refresca el historial tras un envío exitoso.
function alEnviarNotificacion() {
  historial.value?.recargar()
}
</script>

<template>
  <header class="cabecera">
    <h1>MS Notificaciones</h1>
    <p>Gateway de correos y alertas — Grupo 10</p>
  </header>

  <main class="contenido">
    <FormularioNotificacion @enviada="alEnviarNotificacion" />
    <HistorialNotificaciones ref="historial" />
  </main>
</template>
