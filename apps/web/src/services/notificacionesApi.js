// Capa HTTP del frontend: único módulo autorizado para invocar fetch contra el backend.
// Contrato de referencia: contracts/openapi.yaml (/api/v1/notificaciones).
// La sesión viaja en una cookie HttpOnly gestionada por el navegador (credentials: 'include');
// este módulo nunca lee ni almacena tokens.

const URL_BASE = (import.meta.env.VITE_API_URL || 'http://localhost:5101').replace(/\/+$/, '')
const RUTA_NOTIFICACIONES = '/api/v1/notificaciones'

export const PERMISO_LEER = 'notificaciones:leer'
export const PERMISO_OPERAR = 'notificaciones:operar'

/**
 * Categorías de error que la interfaz usa para decidir el tipo de alerta.
 */
export const TIPOS_ERROR = Object.freeze({
  SIN_SESION: 'sin_sesion', // 401
  SIN_PERMISOS: 'sin_permisos', // 403
  NO_DISPONIBLE: 'no_disponible', // 502, 503, 504
  SIN_CONEXION: 'sin_conexion', // falla de red / CORS
  SOLICITUD: 'solicitud', // 400, 422 y otros 4xx
  SERVIDOR: 'servidor', // 500 y otros 5xx
})

/**
 * Error estructurado a partir de una respuesta RFC 9457 (application/problem+json).
 * Expone solo información apta para la interfaz: estado, título, detalle y tipo.
 */
export class ErrorProblema extends Error {
  constructor({ status, title, detail, tipo }) {
    super(detail ? `${title}: ${detail}` : title)
    this.name = 'ErrorProblema'
    this.status = status
    this.title = title
    this.detail = detail
    this.tipo = tipo
  }

  /** Indica si conviene reintentar con la misma Idempotency-Key. */
  get esReintentable() {
    return this.tipo === TIPOS_ERROR.SIN_CONEXION ||
      this.tipo === TIPOS_ERROR.NO_DISPONIBLE ||
      this.tipo === TIPOS_ERROR.SERVIDOR
  }
}

/**
 * Genera una clave de idempotencia (UUID v4).
 * El formulario la conserva entre reintentos de un mismo envío.
 */
export function generarClaveIdempotencia() {
  if (typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID()
  }
  // Respaldo para contextos no seguros (http distinto de localhost) donde randomUUID no existe.
  const b = crypto.getRandomValues(new Uint8Array(16))
  b[6] = (b[6] & 0x0f) | 0x40
  b[8] = (b[8] & 0x3f) | 0x80
  const h = Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('')
  return `${h.slice(0, 8)}-${h.slice(8, 12)}-${h.slice(12, 16)}-${h.slice(16, 20)}-${h.slice(20)}`
}

// Lee el cuerpo RFC 9457 si existe; nunca propaga trazas ni cuerpos no JSON.
async function leerProblema(respuesta) {
  const tipoContenido = respuesta.headers.get('Content-Type') || ''
  if (!tipoContenido.includes('json')) return {}
  try {
    const problema = await respuesta.json()
    return {
      title: typeof problema?.title === 'string' ? problema.title : '',
      detail: typeof problema?.detail === 'string' ? problema.detail : '',
    }
  } catch {
    return {}
  }
}

// Traduce una respuesta no exitosa a un ErrorProblema con mensajes claros por categoría.
async function construirError(respuesta, permiso) {
  const { status } = respuesta
  const problema = await leerProblema(respuesta)

  if (status === 401) {
    return new ErrorProblema({
      status,
      tipo: TIPOS_ERROR.SIN_SESION,
      title: 'Sesión no iniciada o expirada',
      detail: 'Inicia sesión nuevamente para continuar.',
    })
  }

  if (status === 403) {
    return new ErrorProblema({
      status,
      tipo: TIPOS_ERROR.SIN_PERMISOS,
      title: 'Permisos insuficientes',
      detail: `No tienes permisos suficientes (${permiso}) para realizar esta acción.`,
    })
  }

  if (status === 502 || status === 503 || status === 504) {
    return new ErrorProblema({
      status,
      tipo: TIPOS_ERROR.NO_DISPONIBLE,
      title: 'Servicio temporalmente no disponible',
      detail: 'El servidor de correo o el servicio de Usuarios y Roles no responde. Intenta nuevamente en unos minutos.',
    })
  }

  const esServidor = status >= 500
  return new ErrorProblema({
    status,
    tipo: esServidor ? TIPOS_ERROR.SERVIDOR : TIPOS_ERROR.SOLICITUD,
    title: problema.title || (esServidor ? 'Error interno' : 'Solicitud inválida'),
    detail: problema.detail || (esServidor
      ? 'Ocurrió un error inesperado en el servidor.'
      : 'Revisa los datos ingresados e intenta nuevamente.'),
  })
}

// Ejecuta la petición HTTP con la cookie de sesión y traduce fallas de red y errores RFC 9457.
async function solicitar(ruta, { permiso, ...opciones }) {
  let respuesta
  try {
    respuesta = await fetch(`${URL_BASE}${ruta}`, {
      ...opciones,
      credentials: 'include',
      headers: { Accept: 'application/json, application/problem+json', ...opciones.headers },
    })
  } catch {
    throw new ErrorProblema({
      status: 0,
      tipo: TIPOS_ERROR.SIN_CONEXION,
      title: 'Sin conexión',
      detail: 'No fue posible conectar con el servicio de notificaciones. Intenta nuevamente más tarde.',
    })
  }

  if (!respuesta.ok) {
    throw await construirError(respuesta, permiso)
  }

  let datos = null
  try {
    datos = await respuesta.json()
  } catch {
    throw new ErrorProblema({
      status: respuesta.status,
      tipo: TIPOS_ERROR.SERVIDOR,
      title: 'Respuesta inválida',
      detail: 'El servidor devolvió una respuesta que no se pudo interpretar.',
    })
  }
  return { status: respuesta.status, datos }
}

/**
 * Obtiene el historial de notificaciones (GET /api/v1/notificaciones).
 * Requiere el permiso notificaciones:leer.
 * @returns {Promise<Array<{id: string, destinatario: string, asunto: string, cuerpo: string, estado: string, fecha_creacion: string}>>}
 */
export async function listarNotificaciones() {
  const { datos } = await solicitar(RUTA_NOTIFICACIONES, { method: 'GET', permiso: PERMISO_LEER })
  return Array.isArray(datos) ? datos : []
}

/**
 * Envía una notificación por correo (POST /api/v1/notificaciones).
 * Requiere el permiso notificaciones:operar.
 * @param {{destinatario: string, asunto: string, cuerpo: string}} notificacion
 * @param {string} [claveIdempotencia] Clave a reutilizar en reintentos del mismo envío.
 * @returns {Promise<{notificacion: object, esReintento: boolean}>}
 *   esReintento = true cuando el backend respondió 200 (Idempotency-Key ya procesada).
 */
export async function enviarNotificacion({ destinatario, asunto, cuerpo }, claveIdempotencia = generarClaveIdempotencia()) {
  const { status, datos } = await solicitar(RUTA_NOTIFICACIONES, {
    method: 'POST',
    permiso: PERMISO_OPERAR,
    headers: {
      'Content-Type': 'application/json',
      'Idempotency-Key': claveIdempotencia,
    },
    body: JSON.stringify({ destinatario, asunto, cuerpo }),
  })
  return { notificacion: datos, esReintento: status === 200 }
}
