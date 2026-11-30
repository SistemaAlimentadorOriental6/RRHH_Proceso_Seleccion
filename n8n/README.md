# Flujo n8n (ya no se usa)

Las citaciones por WhatsApp ahora las maneja directamente `go-rrhh`: envía la invitación y recibe las respuestas
desde Meta. `flujos/citacion_whatsapp.json` queda solo como referencia y puede borrarse.

## Configuración en `go-rrhh/.env`

```
WHATSAPP_API_URL=https://graph.facebook.com/v23.0/<phone-number-id>/messages
ACCESS_TOKEN_WHATSAPP=<token>
WHATSAPP_VERIFY_TOKEN=<texto que tú eliges>
WHATSAPP_APP_SECRET=<secreto de la app de Meta>
RRHH_CITACION_DESTINO_PRUEBA=573002473899
RRHH_CITACION_SALARIO=$2.100.000
RRHH_CITACION_AUTOMATICA=false
```

- `RRHH_CITACION_DESTINO_PRUEBA`: si está, **todos** los mensajes van a ese número. Déjalo vacío para escribirle a la persona real.
- `RRHH_CITACION_AUTOMATICA`: con `true` se cita sola a quien queda reclutado_p1 con la calificación de la IA.

## Webhook de Meta

En la app de Meta, configura el webhook de WhatsApp:

- **URL de devolución de llamada:** `https://<URL-PUBLICA>/api/whatsapp/webhook`
- **Token de verificación:** el mismo `WHATSAPP_VERIFY_TOKEN`.
- Suscríbete al campo **`messages`**.

Meta solo puede llamar a una URL pública con HTTPS. Si Go corre en tu PC, necesitas un túnel (ngrok, cloudflared) o
desplegarlo en el servidor. Sin eso la invitación sale, pero la respuesta no vuelve.

## Plantillas en Meta

- `plantilla_personal_preseleccion` (es): fecha, hora, salario, y 3 botones de respuesta rápida.
- `plantilla_personal_preseleccionado_asistencia_si` (es): fecha, hora.
- `plantilla_personal_preseleccionado_asistencia_no` (**en**).
- `plantilla_personal_preseleccionado_asistencia_reagendamiento` (es): fechas_disponibles_1 y _2.

## Qué pasa con cada respuesta

| La persona… | Se envía |
|---|---|
| pulsa **Sí, asistiré** | confirmación con fecha y hora |
| pulsa **No asistiré** | despedida |
| pulsa **Reagendar cita** | las dos próximas fechas habilitadas |
| responde `1` o `2` | confirmación con la fecha elegida |
| responde otra cosa esperando fecha | pide responder 1 o 2 |

Solo cuenta la primera respuesta: un segundo clic no cambia la citación.
