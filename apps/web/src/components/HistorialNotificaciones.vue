<script setup>
import { onMounted, ref } from 'vue'
import { listarNotificaciones, TIPOS_ERROR } from '../services/notificacionesApi.js'
import { formatearFecha, presentarEstado } from '../utils/presentacion.js'
import AlertaError from './AlertaError.vue'

const notificaciones = ref([])
const cargando = ref(false)
const error = ref(null)

// Ordena por fecha descendente; registros sin fecha válida quedan al final.
function marcaTiempo(valor) {
  const t = valor ? new Date(valor).getTime() : Number.NaN
  return Number.isNaN(t) ? -Infinity : t
}

async function recargar() {
  cargando.value = true
  error.value = null
  try {
    const lista = await listarNotificaciones()
    notificaciones.value = [...lista].sort(
      (a, b) => marcaTiempo(b.fecha_creacion) - marcaTiempo(a.fecha_creacion),
    )
  } catch (e) {
    // Ante 401/403 no se muestran datos previos que el usuario ya no puede ver.
    if (e.tipo === TIPOS_ERROR.SIN_SESION || e.tipo === TIPOS_ERROR.SIN_PERMISOS) {
      notificaciones.value = []
    }
    error.value = e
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

    <AlertaError v-if="error" :error="error" class="separado" />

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
            <th scope="col" class="col-estado">Estado</th>
            <th scope="col">Fecha de creación</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="notificacion in notificaciones" :key="notificacion.id">
            <td class="celda-id" :title="notificacion.id">{{ String(notificacion.id || '').slice(0, 8) }}…</td>
            <td class="celda-texto" :title="notificacion.destinatario">{{ notificacion.destinatario }}</td>
            <td class="celda-texto" :title="notificacion.asunto">{{ notificacion.asunto }}</td>
            <td class="col-estado">
              <span class="insignia" :class="presentarEstado(notificacion.estado).clase">
                {{ presentarEstado(notificacion.estado).etiqueta }}
              </span>
            </td>
            <td class="celda-fecha">
              <time :datetime="notificacion.fecha_creacion || undefined">
                {{ formatearFecha(notificacion.fecha_creacion) }}
              </time>
            </td>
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

.separado {
  margin-bottom: 16px;
}

.estado-info {
  color: var(--texto);
  padding: 24px 0;
  text-align: center;
}

/* Desplazamiento horizontal interno: la tabla nunca desborda la tarjeta */
.contenedor-tabla {
  overflow-x: auto;
  max-width: 100%;
  margin: 0 -8px;
  padding: 0 8px 4px;
  -webkit-overflow-scrolling: touch;
}

table {
  width: 100%;
  min-width: 640px;
  border-collapse: collapse;
  font-size: 0.9rem;
}

th,
td {
  text-align: left;
  padding: 10px 12px;
  border-bottom: 1px solid var(--borde);
  vertical-align: middle;
}

th {
  color: var(--texto-fuerte);
  font-weight: 600;
  white-space: nowrap;
}

td {
  color: var(--texto-fuerte);
}

.celda-id {
  font-family: var(--mono);
  color: var(--texto);
  white-space: nowrap;
}

/* Textos largos se truncan con elipsis en vez de empujar la columna Estado */
.celda-texto {
  max-width: 220px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.col-estado,
.celda-fecha {
  white-space: nowrap;
}

.col-estado {
  padding-right: 16px;
}

.insignia {
  display: inline-block;
  padding: 2px 10px;
  border-radius: 999px;
  font-size: 0.8rem;
  font-weight: 600;
  white-space: nowrap;
}

.insignia-enviado {
  background: var(--exito-fondo);
  color: var(--exito);
}

.insignia-fallido {
  background: var(--error-fondo);
  color: var(--error);
}

.insignia-pendiente {
  background: var(--aviso-fondo);
  color: var(--aviso);
}

.insignia-neutra {
  background: var(--fondo-suave);
  color: var(--texto);
}
</style>
