-- 027_estudios_seguridad.sql
-- SIES24 - Estudio de Seguridad: resultado que RRHH registra por persona.
--
--   estudios_seguridad   un registro por postulación.
--                        admisible: 'si' o 'no' (el evento está clasificado como admisible por el cliente).
--                        conclusiones: texto libre con las conclusiones del estudio.
--
-- OPCIONAL: el resto del sistema no la necesita; solo la pantalla SIES24. Es SEGURA DE REPETIR.

CREATE TABLE IF NOT EXISTS estudios_seguridad (
  postulacion_id  BINARY(16)     NOT NULL,
  admisible       VARCHAR(2)     NOT NULL,
  conclusiones    VARCHAR(4000)  NOT NULL DEFAULT '',
  actualizado_por BINARY(16)     NULL,          -- usuario de RRHH que lo guardó
  actualizado_en  DATETIME(3)    NOT NULL,
  PRIMARY KEY (postulacion_id),
  CONSTRAINT ck_estudio_seguridad_admisible CHECK (admisible IN ('si', 'no')),
  CONSTRAINT fk_estudio_seguridad_postulacion FOREIGN KEY (postulacion_id) REFERENCES postulaciones (id) ON DELETE CASCADE,
  CONSTRAINT fk_estudio_seguridad_usuario     FOREIGN KEY (actualizado_por) REFERENCES usuarios (id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (27, '027_estudios_seguridad', UTC_TIMESTAMP(3));
