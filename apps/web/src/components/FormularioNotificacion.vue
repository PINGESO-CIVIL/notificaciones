<script setup>
import { reactive, ref, watch } from 'vue'
import { enviarNotificacion, generarClaveIdempotencia } from '../services/notificacionesApi.js'
import { presentarEstado } from '../utils/presentacion.js'
import AlertaError from './AlertaError.vue'

const emit = defineEmits(['enviada'])

const LARGO_MAXIMO_ASUNTO = 255
const PATRON_CORREO = /^[^\s@]+@[^\s@]+\.[^\s@]+$/

const formulario = reactive({ destinatario: '', asunto: '', cuerpo: '' })
const erroresCampos = reactive({ destinatario: '', asunto: '', cuerpo: '' })
const enviando = ref(false)
const resultado = ref(null)
const errorServidor = ref(null)

// Clave de idempotencia del envío en curso. Se conserva entre reintentos del mismo
// contenido y se renueva tras un envío exitoso o cuando el usuario cambia el formulario.
let claveIdempotencia = generarClaveIdempotencia()
const esReintentoPendiente = ref(false)

watch(
  () => [formulario.destinatario, formulario.asunto, formulario.cuerpo],
  () => {
    if (enviando.value) return
    if (esReintentoPendiente.value) {
      claveIdempotencia = generarClaveIdempotencia()
      esReintentoPendiente.value = false
    }
  },
)

// Validación básica en cliente, alineada con las reglas del contrato OpenAPI.
function validar() {
  erroresCampos.destinatario = ''
  erroresCampos.asunto = ''
  erroresCampos.cuerpo = ''

  const destinatario = formulario.destinatario.trim()
  const asunto = formulario.asunto.trim()
  const cuerpo = formulario.cuerpo.trim()

  if (!destinatario) erroresCampos.destinatario = 'El destinatario es obligatorio.'
  else if (!PATRON_CORREO.test(destinatario)) erroresCampos.destinatario = 'Ingresa un correo electrónico válido.'

  if (!asunto) erroresCampos.asunto = 'El asunto es obligatorio.'
  else if (asunto.length > LARGO_MAXIMO_ASUNTO) erroresCampos.asunto = `El asunto no puede superar ${LARGO_MAXIMO_ASUNTO} caracteres.`

  if (!cuerpo) erroresCampos.cuerpo = 'El cuerpo del mensaje es obligatorio.'

  return !erroresCampos.destinatario && !erroresCampos.asunto && !erroresCampos.cuerpo
}

async function manejarEnvio() {
  resultado.value = null
  errorServidor.value = null
  if (!validar()) return

  enviando.value = true
  try {
    const { notificacion, esReintento } = await enviarNotificacion(
      {
        destinatario: formulario.destinatario.trim(),
        asunto: formulario.asunto.trim(),
        cuerpo: formulario.cuerpo.trim(),
      },
      claveIdempotencia,
    )
    resultado.value = { estado: presentarEstado(notificacion?.estado), esReintento }

    // Envío confirmado: nueva clave para el próximo formulario.
    claveIdempotencia = generarClaveIdempotencia()
    esReintentoPendiente.value = false
    formulario.destinatario = ''
    formulario.asunto = ''
    formulario.cuerpo = ''
    emit('enviada', notificacion)
  } catch (error) {
    errorServidor.value = error
    // Se conserva la clave: reenviar el mismo contenido no duplica el correo.
    esReintentoPendiente.value = true
  } finally {
    enviando.value = false
  }
}
</script>

<template>
  <section class="tarjeta" aria-labelledby="titulo-formulario">
    <h2 id="titulo-formulario">Enviar notificación</h2>

    <form novalidate @submit.prevent="manejarEnvio">
      <div class="campo">
        <label for="destinatario">Destinatario</label>
        <input
          id="destinatario"
          v-model="formulario.destinatario"
          type="email"
          placeholder="usuario@usach.cl"
          autocomplete="email"
          :aria-invalid="Boolean(erroresCampos.destinatario)"
          :disabled="enviando"
        />
        <p v-if="erroresCampos.destinatario" class="error-campo">{{ erroresCampos.destinatario }}</p>
      </div>

      <div class="campo">
        <label for="asunto">Asunto</label>
        <input
          id="asunto"
          v-model="formulario.asunto"
          type="text"
          :maxlength="LARGO_MAXIMO_ASUNTO"
          placeholder="Confirmación de reserva"
          :aria-invalid="Boolean(erroresCampos.asunto)"
          :disabled="enviando"
        />
        <p v-if="erroresCampos.asunto" class="error-campo">{{ erroresCampos.asunto }}</p>
      </div>

      <div class="campo">
        <label for="cuerpo">Cuerpo</label>
        <textarea
          id="cuerpo"
          v-model="formulario.cuerpo"
          rows="5"
          placeholder="Su solicitud ha sido confirmada exitosamente."
          :aria-invalid="Boolean(erroresCampos.cuerpo)"
          :disabled="enviando"
        ></textarea>
        <p v-if="erroresCampos.cuerpo" class="error-campo">{{ erroresCampos.cuerpo }}</p>
      </div>

      <button type="submit" class="boton-primario" :disabled="enviando">
        {{ enviando ? 'Enviando…' : esReintentoPendiente && errorServidor?.esReintentable ? 'Reintentar envío' : 'Enviar notificación' }}
      </button>
    </form>

    <div v-if="resultado" class="alerta alerta-exito separado" role="status">
      <strong>
        {{ resultado.esReintento ? 'Envío ya registrado (reintento idempotente)' : 'Notificación registrada' }}
      </strong>
      <span>
        Estado del correo:
        <span class="insignia-texto">{{ resultado.estado.etiqueta }}</span>
      </span>
      <small v-if="resultado.esReintento">
        El servidor ya había procesado esta solicitud; no se envió un correo duplicado.
      </small>
    </div>

    <AlertaError v-if="errorServidor" :error="errorServidor" class="separado" />
  </section>
</template>

<style scoped>
form {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.campo {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

label {
  font-weight: 600;
  color: var(--texto-fuerte);
  font-size: 0.9rem;
}

input,
textarea {
  font: inherit;
  padding: 10px 12px;
  border: 1px solid var(--borde);
  border-radius: 8px;
  background: var(--fondo);
  color: var(--texto-fuerte);
  resize: vertical;
}

input:focus,
textarea:focus {
  outline: 2px solid var(--acento);
  outline-offset: 1px;
}

input[aria-invalid='true'],
textarea[aria-invalid='true'] {
  border-color: var(--error);
}

.error-campo {
  color: var(--error);
  font-size: 0.85rem;
}

.separado {
  margin-top: 16px;
}

.insignia-texto {
  font-weight: 700;
}
</style>
