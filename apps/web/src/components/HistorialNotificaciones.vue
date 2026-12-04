<script setup>
import { onMounted, ref } from 'vue'
import { listarNotificaciones } from '../services/notificacionesApi.js'

const notificaciones = ref([])
const cargando = ref(false)
const error = ref(null)

const formateadorFecha = new Intl.DateTimeFormat('es-CL', {
  dateStyle: 'short',
  timeStyle: 'medium',
  timeZone: 'America/Santiago',
})

const ETIQUETAS_ESTADO = {
  pendiente: 'Pendiente',
  enviado_mock: 'Enviado (simulado)',
  enviado: 'Enviado',
  fallido: 'Fallido',
}

function formatearFecha(valor) {
  const fecha = new Date(valor)
  return Number.isNaN(fecha.getTime()) ? '—' : formateadorFecha.format(fecha)
}

async function recargar() {
  cargando.value = true
  error.value = null
  try {
    const lista = await listarNotificaciones()
    // Más recientes primero.
    notificaciones.value = [...lista].sort(
      (a, b) => new Date(b.fecha_creacion) - new Date(a.fecha_creacion),
    )
  } catch (e) {
    error.value = {
      titulo: e.titulo || 'Error inesperado',
      detalle: e.detalle || 'No se pudo obtener el historial.',
    }
  } finally {
    cargando.value = false
  }
}

onMounted(recargar)

defineExpose({ recargar })
</script>

<template>
  <section class="tarjeta" aria-labelledby="titulo-historial">
    <div class="encabezado">
      <h2 id="titulo-historial">Historial de notificaciones</h2>
      <button type="button" class="boton-secundario" :disabled="cargando" @click="recargar">
        {{ cargando ? 'Cargando…' : 'Recargar' }}
      </button>
    </div>

    <div v-if="error" class="alerta alerta-error" role="alert">
      <strong>{{ error.titulo }}</strong>
      <span>{{ error.detalle }}</span>
    </div>

    <p v-if="cargando && notificaciones.length === 0" class="estado-info" role="status">
      Cargando notificaciones…
    </p>
    <p v-else-if="!cargando && !error && notificaciones.length === 0" class="estado-info">
      Aún no hay notificaciones registradas.
    </p>

    <div v-if="notificaciones.length > 0" class="contenedor-tabla">
      <table>
        <thead>
          <tr>
            <th scope="col">ID</th>
            <th scope="col">Destinatario</th>
            <th scope="col">Asunto</th>
            <th scope="col">Estado</th>
            <th scope="col">Fecha de creación</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="notificacion in notificaciones" :key="notificacion.id">
            <td class="celda-id" :title="notificacion.id">{{ notificacion.id.slice(0, 8) }}…</td>
            <td>{{ notificacion.destinatario }}</td>
            <td>{{ notificacion.asunto }}</td>
            <td>
              <span class="insignia" :class="`insignia-${notificacion.estado}`">
                {{ ETIQUETAS_ESTADO[notificacion.estado] || notificacion.estado }}
              </span>
            </td>
            <td>{{ formatearFecha(notificacion.fecha_creacion) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
  </section>
</template>

<style scoped>
.encabezado {
  display: flex;
  justify-content: space-between;
  align-items: center;
  gap: 12px;
  margin-bottom: 16px;
}

.encabezado h2 {
  margin: 0;
}

.estado-info {
  color: var(--texto);
  padding: 24px 0;
  text-align: center;
}

.contenedor-tabla {
  overflow-x: auto;
}

table {
  width: 100%;
  border-collapse: collapse;
  font-size: 0.9rem;
}

th,
td {
  text-align: left;
  padding: 10px 12px;
  border-bottom: 1px solid var(--borde);
  white-space: nowrap;
}

th {
  color: var(--texto-fuerte);
  font-weight: 600;
}

td {
  color: var(--texto-fuerte);
}

.celda-id {
  font-family: var(--mono);
  color: var(--texto);
}

.insignia {
  display: inline-block;
  padding: 2px 10px;
  border-radius: 999px;
  font-size: 0.8rem;
  font-weight: 600;
  background: var(--fondo-suave);
  color: var(--texto-fuerte);
}

.insignia-enviado,
.insignia-enviado_mock {
  background: var(--exito-fondo);
  color: var(--exito);
}

.insignia-pendiente {
  background: var(--aviso-fondo);
  color: var(--aviso);
}

.insignia-fallido {
  background: var(--error-fondo);
  color: var(--error);
}

.alerta {
  margin-bottom: 16px;
}
</style>
