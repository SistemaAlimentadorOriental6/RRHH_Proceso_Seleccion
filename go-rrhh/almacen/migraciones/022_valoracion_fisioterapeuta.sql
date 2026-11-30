-- 022_valoracion_fisioterapeuta.sql
-- Dictamen del fisioterapeuta sobre cada persona citada, con una observación libre.
--
--   valoraciones_fisioterapeuta   un registro por postulación. Sin registro = 'pendiente'.
--                                 dictamen: 'pendiente', 'apto' (Candidato Apto) o 'no_apto'.
--
-- Es SEGURA DE REPETIR (sintaxis de MariaDB 10.2 o superior, que aplica los CHECK).

CREATE TABLE IF NOT EXISTS valoraciones_fisioterapeuta (
  postulacion_id  BINARY(16)    NOT NULL,
  dictamen        VARCHAR(12)   NOT NULL DEFAULT 'pendiente',
  observacion     VARCHAR(1000) NOT NULL DEFAULT '',
  actualizada_por BINARY(16)    NULL,          -- usuario de RRHH que lo guardó
  actualizada_en  DATETIME(3)   NOT NULL,
  PRIMARY KEY (postulacion_id),
  CONSTRAINT ck_fisioterapeuta_dictamen CHECK (dictamen IN ('pendiente', 'apto', 'no_apto')),
  CONSTRAINT fk_fisioterapeuta_postulacion FOREIGN KEY (postulacion_id) REFERENCES postulaciones (id) ON DELETE CASCADE,
  CONSTRAINT fk_fisioterapeuta_usuario     FOREIGN KEY (actualizada_por) REFERENCES usuarios (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (22, '022_valoracion_fisioterapeuta', UTC_TIMESTAMP(3));
