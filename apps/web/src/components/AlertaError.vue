<script setup>
import { computed } from 'vue'
import { TIPOS_ERROR } from '../services/notificacionesApi.js'

// Alerta reutilizable para errores estructurados (ErrorProblema) de la capa HTTP.
const props = defineProps({
  error: { type: Object, required: true },
})

const PRESENTACION = {
  [TIPOS_ERROR.SIN_SESION]: { clase: 'alerta-aviso', icono: '🔒', ayuda: 'Tu sesión no es válida.' },
  [TIPOS_ERROR.SIN_PERMISOS]: { clase: 'alerta-error', icono: '⛔', ayuda: 'Solicita el permiso a un administrador.' },
  [TIPOS_ERROR.NO_DISPONIBLE]: { clase: 'alerta-info', icono: '⏳', ayuda: 'Puedes reintentar sin riesgo de duplicar el envío.' },
  [TIPOS_ERROR.SIN_CONEXION]: { clase: 'alerta-info', icono: '📡', ayuda: 'Puedes reintentar sin riesgo de duplicar el envío.' },
}

const presentacion = computed(
  () => PRESENTACION[props.error.tipo] || { clase: 'alerta-error', icono: '⚠️', ayuda: '' },
)
</script>

<template>
  <div class="alerta" :class="presentacion.clase" role="alert">
    <strong>
      <span aria-hidden="true">{{ presentacion.icono }}</span>
      {{ error.title }}
      <span v-if="error.status" class="codigo">({{ error.status }})</span>
    </strong>
    <span>{{ error.detail }}</span>
    <small v-if="presentacion.ayuda">{{ presentacion.ayuda }}</small>
  </div>
</template>

<style scoped>
.codigo {
  font-weight: 400;
  opacity: 0.8;
}

small {
  opacity: 0.85;
}
</style>
