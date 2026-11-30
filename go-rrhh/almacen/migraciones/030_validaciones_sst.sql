-- 030_validaciones_sst.sql
-- Validación SST (seguridad y salud en el trabajo): resultado que RRHH registra por persona, junto a los exámenes médicos.
--
--   validaciones_sst   un registro por postulación.
--                      aceptado: 'si' o 'no'.
--                      observaciones: texto libre.
--
-- OPCIONAL: el resto del sistema no la necesita, solo la pestaña de exámenes médicos. Es SEGURA DE REPETIR.

CREATE TABLE IF NOT EXISTS validaciones_sst (
  postulacion_id  BINARY(16)     NOT NULL,
  aceptado        VARCHAR(2)     NOT NULL,
  observaciones   VARCHAR(4000)  NOT NULL DEFAULT '',
  actualizado_por BINARY(16)     NULL,          -- usuario de RRHH que lo guardó
  actualizado_en  DATETIME(3)    NOT NULL,
  PRIMARY KEY (postulacion_id),
  CONSTRAINT ck_validacion_sst_aceptado CHECK (aceptado IN ('si', 'no')),
  CONSTRAINT fk_validacion_sst_postulacion FOREIGN KEY (postulacion_id) REFERENCES postulaciones (id) ON DELETE CASCADE,
  CONSTRAINT fk_validacion_sst_usuario     FOREIGN KEY (actualizado_por) REFERENCES usuarios (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (30, '030_validaciones_sst', UTC_TIMESTAMP(3));
