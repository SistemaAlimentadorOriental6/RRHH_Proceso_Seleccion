-- 024_valoraciones_prueba.sql
-- Dictamen y observación de RRHH sobre la prueba de conocimiento y la prueba técnica de cada persona.
--
--   valoraciones_prueba   un registro por postulación y prueba ('conocimiento' o 'tecnica').
--                         dictamen: 'apto' o 'no_apto' (el que mostraba la pantalla al guardar, según el resultado de la prueba).
--                         observacion: texto libre que escribe el usuario.
--
-- Es SEGURA DE REPETIR (sintaxis de MariaDB 10.2 o superior, que aplica los CHECK).

CREATE TABLE IF NOT EXISTS valoraciones_prueba (
  postulacion_id  BINARY(16)    NOT NULL,
  prueba          VARCHAR(12)   NOT NULL,
  dictamen        VARCHAR(12)   NOT NULL,
  observacion     VARCHAR(1000) NOT NULL DEFAULT '',
  actualizada_por BINARY(16)    NULL,          -- usuario de RRHH que lo guardó
  actualizada_en  DATETIME(3)   NOT NULL,
  PRIMARY KEY (postulacion_id, prueba),
  CONSTRAINT ck_valoracion_prueba_prueba  CHECK (prueba IN ('conocimiento', 'tecnica')),
  CONSTRAINT ck_valoracion_prueba_dictamen CHECK (dictamen IN ('apto', 'no_apto')),
  CONSTRAINT fk_valoracion_prueba_postulacion FOREIGN KEY (postulacion_id) REFERENCES postulaciones (id) ON DELETE CASCADE,
  CONSTRAINT fk_valoracion_prueba_usuario     FOREIGN KEY (actualizada_por) REFERENCES usuarios (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (24, '024_valoraciones_prueba', UTC_TIMESTAMP(3));
