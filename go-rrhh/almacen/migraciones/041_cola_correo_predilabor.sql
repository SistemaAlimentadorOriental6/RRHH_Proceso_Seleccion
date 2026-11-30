-- 041_cola_correo_predilabor.sql
-- Cola persistente del correo a Predilabor (con el PDF psicosensométrico adjunto) que sale cuando el estudio de
-- seguridad SIES24 de una persona queda con admisible = 'si'.
--
--   cola_correo_predilabor   una fila por postulación.
--     estado             'pendiente', 'enviando' (reclamada por el proceso), 'enviado', 'fallido'.
--     intentos           envíos fallidos (máximo 5). Esperar el PDF no gasta intentos.
--     proximo_intento_en UTC; no se toma antes de esta hora.
--     ultimo_error       categoría fija (esperando_pdf, sin_pdf, pdf_grande, no_configurado, correo, red, interno).
--     creado_en          UTC; desde aquí se cuentan los 7 días de espera del PDF (un reintento manual lo reinicia).
--
-- El barrido solo encola estudios guardados DESPUÉS de la fecha en que se aplicó esta migración (schema_migraciones),
-- para no reenviar correos de casos antiguos. Aplicarla justo antes de arrancar la versión que usa la cola.
-- REQUIERE la 027. Es SEGURA DE REPETIR (repetirla no cambia la fecha de activación).

CREATE TABLE IF NOT EXISTS cola_correo_predilabor (
  postulacion_id     BINARY(16)   NOT NULL,
  estado             VARCHAR(10)  NOT NULL DEFAULT 'pendiente',
  intentos           TINYINT UNSIGNED NOT NULL DEFAULT 0,
  proximo_intento_en DATETIME(3)  NOT NULL,
  ultimo_error       VARCHAR(200) NOT NULL DEFAULT '',
  reclamo            VARCHAR(36)  NOT NULL DEFAULT '',
  creado_en          DATETIME(3)  NOT NULL,
  actualizado_en     DATETIME(3)  NOT NULL,
  enviado_en         DATETIME(3)  NULL,
  PRIMARY KEY (postulacion_id),
  KEY ix_cola_correo_predilabor_turno (estado, proximo_intento_en),
  CONSTRAINT ck_cola_correo_predilabor_estado CHECK (estado IN ('pendiente', 'enviando', 'enviado', 'fallido')),
  CONSTRAINT fk_cola_correo_predilabor_postulacion FOREIGN KEY (postulacion_id) REFERENCES postulaciones (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (41, '041_cola_correo_predilabor', UTC_TIMESTAMP(3));
