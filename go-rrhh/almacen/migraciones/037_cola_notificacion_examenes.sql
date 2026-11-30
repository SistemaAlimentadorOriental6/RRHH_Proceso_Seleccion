-- 037_cola_notificacion_examenes.sql
-- Cola persistente de la notificación de WhatsApp de exámenes médicos que se envía sola cuando el estudio de
-- seguridad SIES24 de una persona queda con admisible = 'si'.
--
--   cola_notificacion_examenes   una fila por postulación (PRIMARY KEY): una persona recibe UNA notificación automática.
--     estado             'pendiente' (esperando turno), 'enviando' (reclamada por un worker), 'enviado', 'fallido'.
--     intentos           envíos fallidos hasta ahora (máximo 5, luego 'fallido').
--     proximo_intento_en UTC; no se toma antes de esta hora (espera exponencial 1, 5, 15, 60 min).
--     ultimo_error       categoría fija (telefono_invalido, meta_4xx, meta_5xx, red, sin_celular, cancelado, interno); nunca texto libre.
--     fecha_examenes     texto de la fecha enviada en el mensaje.
--     modo_prueba        1 = salió al número de pruebas y no al celular de la persona.
--     reclamo            marca del worker que reclamó la fila (reclamo atómico).
--     actualizado_en     UTC; un 'enviando' de más de 30 min es de un proceso que murió y vuelve a 'pendiente'.
--     origen             'automatico' (cola); 'manual' queda reservado (el botón manual no se anota aquí).
--
-- OPCIONAL: sin esta tabla no se encola ni se envía solo; el botón manual y el guardado del estudio siguen igual.
-- Es SEGURA DE REPETIR.

CREATE TABLE IF NOT EXISTS cola_notificacion_examenes (
  postulacion_id     BINARY(16)   NOT NULL,
  estado             VARCHAR(10)  NOT NULL DEFAULT 'pendiente',
  intentos           TINYINT UNSIGNED NOT NULL DEFAULT 0,
  proximo_intento_en DATETIME(3)  NOT NULL,
  ultimo_error       VARCHAR(200) NOT NULL DEFAULT '',
  fecha_examenes     VARCHAR(80)  NOT NULL DEFAULT '',
  modo_prueba        TINYINT(1)   NOT NULL DEFAULT 0,
  reclamo            VARCHAR(36)  NOT NULL DEFAULT '',
  origen             VARCHAR(10)  NOT NULL DEFAULT 'automatico',
  creado_en          DATETIME(3)  NOT NULL,
  actualizado_en     DATETIME(3)  NOT NULL,
  enviado_en         DATETIME(3)  NULL,
  PRIMARY KEY (postulacion_id),
  KEY ix_cola_examenes_turno (estado, proximo_intento_en),
  CONSTRAINT ck_cola_examenes_estado CHECK (estado IN ('pendiente', 'enviando', 'enviado', 'fallido')),
  CONSTRAINT ck_cola_examenes_origen CHECK (origen IN ('automatico', 'manual')),
  CONSTRAINT fk_cola_examenes_postulacion FOREIGN KEY (postulacion_id) REFERENCES postulaciones (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Índice del barrido (estudios admisibles recientes). Requiere la tabla de la migración 027.
CREATE INDEX IF NOT EXISTS ix_estudios_seguridad_admisible ON estudios_seguridad (admisible, actualizado_en);

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (37, '037_cola_notificacion_examenes', UTC_TIMESTAMP(3));
