-- 012_citaciones.sql
-- Citación a entrevista que se envía por WhatsApp (a través de n8n) a quien quedó reclutado_p1 y ya tiene
-- la calificación de la IA. Una citación por postulación: así reanalizar a la persona no la invita dos veces.
--
--   fecha_cita / hora_cita  el día y la hora de la agenda (011) que se le propuso o que eligió al reagendar
--   estado                  pendiente_envio  creada, falta que n8n envíe la invitación
--                           invitada         la invitación salió; falta que responda
--                           confirmada       respondió Sí, o eligió una fecha nueva al reagendar
--                           rechazada        respondió No
--                           esperando_opcion pidió reagendar; se le ofrecieron las fechas de "opciones"
--                           sin_disponibilidad pidió reagendar pero la agenda no tiene 2 fechas libres
--                           error_envio      se agotaron los intentos de envío
--   destino_hmac            pseudónimo del número al que se escribe (el real o el de prueba): el teléfono
--                           nunca se guarda aquí, solo sirve para ubicar la respuesta "1" o "2"
--   opciones                JSON con las fechas ofrecidas al reagendar: [{"fecha":"2026-11-12","hora":"08:00"}, ...]
--
-- La línea de tiempo de cada paso queda en postulacion_historial (tipos citacion.*).
-- Es OPCIONAL para arrancar el programa: sin ella las citaciones responden que falta aplicar esta migración.
-- Es SEGURA DE REPETIR (sintaxis de MariaDB 10.2 o superior, que aplica los CHECK).

CREATE TABLE IF NOT EXISTS citaciones (
  id             BINARY(16)       NOT NULL,
  postulacion_id BINARY(16)       NOT NULL,
  fecha_cita     DATE             NOT NULL,
  hora_cita      TIME             NOT NULL,
  estado         VARCHAR(20)      NOT NULL DEFAULT 'pendiente_envio',
  destino_hmac   CHAR(64)         NULL,
  intentos_envio TINYINT UNSIGNED NOT NULL DEFAULT 0,
  opciones       JSON             NULL,
  ultimo_error   VARCHAR(255)     NULL,
  invitada_en    DATETIME(3)      NULL,
  respondida_en  DATETIME(3)      NULL,
  creado_en      DATETIME(3)      NOT NULL,
  actualizado_en DATETIME(3)      NOT NULL,
  PRIMARY KEY (id),
  UNIQUE KEY uq_citacion_postulacion (postulacion_id),
  KEY ix_citacion_estado (estado, actualizado_en),
  KEY ix_citacion_destino (destino_hmac, estado),
  CONSTRAINT ck_citacion_estado CHECK (estado IN ('pendiente_envio','invitada','confirmada','rechazada',
    'esperando_opcion','sin_disponibilidad','error_envio')),
  CONSTRAINT fk_citacion_postulacion FOREIGN KEY (postulacion_id) REFERENCES postulaciones (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (12, '012_citaciones', UTC_TIMESTAMP(3));
