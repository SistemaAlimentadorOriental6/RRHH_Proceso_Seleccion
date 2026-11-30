-- 036_envios_sies24.sql
-- Registro de a quién ya se le pidió la validación a SIES24 en el correo diario (lote), para no repetirla nunca.
--
--   envios_sies24   una fila por postulación (PRIMARY KEY): una persona se envía UNA sola vez.
--     estado        'enviando' = reclamada por un envío en curso (se borra si el SMTP falla);
--                   'enviado'  = el correo salió.
--     enviado_en    UTC; en 'enviando' es la hora del reclamo.
--     origen        'automatico' (17:00 de Colombia, lunes a viernes) o 'manual' (botón de RRHH).
--
-- OPCIONAL: sin esta tabla el envío diario no corre (nunca envía sin poder registrar). Es SEGURA DE REPETIR.

CREATE TABLE IF NOT EXISTS envios_sies24 (
  postulacion_id BINARY(16)  NOT NULL,
  estado         VARCHAR(10) NOT NULL DEFAULT 'enviando',
  enviado_en     DATETIME(3) NOT NULL,
  origen         VARCHAR(10) NOT NULL,
  PRIMARY KEY (postulacion_id),
  KEY ix_envios_sies24_enviado (estado, enviado_en),
  CONSTRAINT ck_envios_sies24_estado CHECK (estado IN ('enviando', 'enviado')),
  CONSTRAINT ck_envios_sies24_origen CHECK (origen IN ('automatico', 'manual')),
  CONSTRAINT fk_envios_sies24_postulacion FOREIGN KEY (postulacion_id) REFERENCES postulaciones (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (36, '036_envios_sies24', UTC_TIMESTAMP(3));
