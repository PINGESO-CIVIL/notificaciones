// Capa HTTP del frontend: único módulo autorizado para invocar fetch contra el backend.
// Contrato de referencia: contracts/openapi.yaml (/api/v1/notificaciones).

const URL_BASE = (import.meta.env.VITE_API_URL || 'http://localhost:5101').replace(/\/+$/, '')
const RUTA_NOTIFICACIONES = '/api/v1/notificaciones'
const MENSAJE_SIN_CONEXION = 'No fue posible conectar con el servicio de notificaciones. Intenta nuevamente más tarde.'

/**
 * Error de dominio que representa una respuesta RFC 9457 (application/problem+json).
 * Solo expone información apta para la interfaz: título, detalle y código HTTP.
 */
export class ErrorProblema extends Error {
  constructor({ titulo, detalle, estado }) {
    super(detalle ? `${titulo}: ${detalle}` : titulo)
    this.name = 'ErrorProblema'
    this.titulo = titulo
    this.detalle = detalle
    this.estado = estado
  }
}

// Genera la clave de idempotencia (UUID v4) para evitar envíos duplicados ante reintentos.
function generarClaveIdempotencia() {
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

// Construye un ErrorProblema a partir de una respuesta no exitosa, sin exponer trazas técnicas.
async function construirError(respuesta) {
  const tipoContenido = respuesta.headers.get('Content-Type') || ''
  let titulo = 'Error en la solicitud'
  let detalle = `El servidor respondió con el código ${respuesta.status}.`

  if (tipoContenido.includes('json')) {
    try {
      const problema = await respuesta.json()
      if (problema?.title) titulo = problema.title
      if (problema?.detail) detalle = problema.detail
    } catch {
      // Cuerpo JSON inválido: se mantiene el mensaje genérico.
    }
  }

  return new ErrorProblema({ titulo, detalle, estado: respuesta.status })
}

// Ejecuta la petición HTTP y traduce fallas de red y errores RFC 9457.
async function solicitar(ruta, opciones = {}) {
  let respuesta
  try {
    respuesta = await fetch(`${URL_BASE}${ruta}`, {
      ...opciones,
      headers: { Accept: 'application/json, application/problem+json', ...opciones.headers },
    })
  } catch {
    throw new ErrorProblema({ titulo: 'Sin conexión', detalle: MENSAJE_SIN_CONEXION, estado: 0 })
  }

  if (!respuesta.ok) {
    throw await construirError(respuesta)
  }
  return respuesta.json()
}

/**
 * Obtiene el historial de notificaciones (GET /api/v1/notificaciones).
 * @returns {Promise<Array<{id: string, destinatario: string, asunto: string, cuerpo: string, estado: string, fecha_creacion: string}>>}
 */
export async function listarNotificaciones() {
  const datos = await solicitar(RUTA_NOTIFICACIONES, { method: 'GET' })
  return Array.isArray(datos) ? datos : []
}

/**
 * Envía una notificación por correo (POST /api/v1/notificaciones).
 * @param {{destinatario: string, asunto: string, cuerpo: string}} notificacion
 * @returns {Promise<{id: string, destinatario: string, asunto: string, cuerpo: string, estado: string, fecha_creacion: string}>}
 */
export async function enviarNotificacion({ destinatario, asunto, cuerpo }) {
  return solicitar(RUTA_NOTIFICACIONES, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      'Idempotency-Key': generarClaveIdempotencia(),
    },
    body: JSON.stringify({ destinatario, asunto, cuerpo }),
  })
}
