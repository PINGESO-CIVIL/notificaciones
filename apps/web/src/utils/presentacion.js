// Utilidades de presentación compartidas por los componentes de notificaciones.

// Estados reales del despacho de correo definidos en el contrato.
export const ESTADOS_NOTIFICACION = Object.freeze({
  enviado: { etiqueta: 'Enviado', clase: 'insignia-enviado' },
  fallido: { etiqueta: 'Fallido', clase: 'insignia-fallido' },
  pendiente: { etiqueta: 'Pendiente', clase: 'insignia-pendiente' },
})

/**
 * Devuelve etiqueta y clase CSS para un estado. Estados desconocidos se muestran
 * con estilo neutro y su valor original, sin romper la interfaz.
 */
export function presentarEstado(estado) {
  return ESTADOS_NOTIFICACION[estado] || { etiqueta: estado || 'Desconocido', clase: 'insignia-neutra' }
}

const formateadorFecha = new Intl.DateTimeFormat('es-CL', {
  dateStyle: 'medium',
  timeStyle: 'short',
  timeZone: 'America/Santiago',
})

/**
 * Formatea un timestamptz ISO 8601 en fecha y hora legible (es-CL, America/Santiago).
 * Retorna '—' si el valor es nulo, vacío o inválido.
 */
export function formatearFecha(valor) {
  if (!valor) return '—'
  const fecha = new Date(valor)
  return Number.isNaN(fecha.getTime()) ? '—' : formateadorFecha.format(fecha)
}
