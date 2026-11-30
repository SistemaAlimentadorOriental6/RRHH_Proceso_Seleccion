-- 038_cola_notificaciones.sql
-- Cola persistente de la cadena automática de WhatsApp que arranca cuando la validación SST de una persona queda
-- con aceptado = 'si':  1) 'solicitar_documentos' (enlace de carga de documentos)  y, solo tras enviarse esta con
-- éxito,  2) 'firma_contrato' (citación a firma con el siguiente día habilitado de la agenda de contratos).
--
--   cola_notificaciones   una fila por (postulacion_id, tipo): cada persona recibe UNA notificación automática de cada tipo.
--     estado             'pendiente' (esperando turno), 'enviando' (reclamada por un worker), 'enviado', 'fallido'.
--     intentos           envíos fallidos hasta ahora (máximo 5, luego 'fallido'). Esperar la agenda no gasta intentos.
--     proximo_intento_en UTC; no se toma antes de esta hora (espera 1, 5, 15, 60 min; firma: >= 1 min tras documentos).
--     ultimo_error       categoría fija (telefono_invalido, meta_4xx, meta_5xx, red, sin_celular, sin_dia_agenda, cancelado, interno);
--                        nunca texto libre ni teléfonos.
--     fecha / hora       texto de la cita enviada en la firma de contrato (vacío en documentos).
--     modo_prueba        1 = salió al número de pruebas y no al celular de la persona.
--     reclamo            marca del worker que reclamó la fila (reclamo atómico).
--     actualizado_en     UTC; un 'enviando' de más de 30 min es de un proceso que murió y vuelve a 'pendiente'.
--
-- OPCIONAL: sin esta tabla no se encola ni se envía solo; el guardado SST y los botones manuales siguen igual.
-- Es SEGURA DE REPETIR. La cola de exámenes (037) no se toca.

CREATE TABLE IF NOT EXISTS cola_notificaciones (
  postulacion_id     BINARY(16)   NOT NULL,
  tipo               VARCHAR(24)  NOT NULL,
  estado             VARCHAR(10)  NOT NULL DEFAULT 'pendiente',
  intentos           TINYINT UNSIGNED NOT NULL DEFAULT 0,
  proximo_intento_en DATETIME(3)  NOT NULL,
  ultimo_error       VARCHAR(200) NOT NULL DEFAULT '',
  fecha              VARCHAR(80)  NOT NULL DEFAULT '',
  hora               VARCHAR(20)  NOT NULL DEFAULT '',
  modo_prueba        TINYINT(1)   NOT NULL DEFAULT 0,
  reclamo            VARCHAR(36)  NOT NULL DEFAULT '',
  creado_en          DATETIME(3)  NOT NULL,
  actualizado_en     DATETIME(3)  NOT NULL,
  enviado_en         DATETIME(3)  NULL,
  PRIMARY KEY (postulacion_id, tipo),
  KEY ix_cola_notificaciones_turno (estado, proximo_intento_en),
  CONSTRAINT ck_cola_notificaciones_tipo CHECK (tipo IN ('solicitar_documentos', 'firma_contrato')),
  CONSTRAINT ck_cola_notificaciones_estado CHECK (estado IN ('pendiente', 'enviando', 'enviado', 'fallido')),
  CONSTRAINT fk_cola_notificaciones_postulacion FOREIGN KEY (postulacion_id) REFERENCES postulaciones (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Índice del barrido (validaciones SST 'si' recientes). REQUIERE las migraciones 030 (validaciones_sst) y 034 (citaciones_contrato):
-- aplicarlas antes; sin 030 este CREATE INDEX falla (hay que repetir la 038 tras aplicarla).
CREATE INDEX IF NOT EXISTS ix_validaciones_sst_aceptado ON validaciones_sst (aceptado, actualizado_en);

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (38, '038_cola_notificaciones', UTC_TIMESTAMP(3));
