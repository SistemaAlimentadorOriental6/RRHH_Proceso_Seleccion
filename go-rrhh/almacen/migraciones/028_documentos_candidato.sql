-- 028_documentos_candidato.sql
-- Documentos en PDF que cada persona carga desde la página pública /usuario/carga-documentos.
--
--   documentos_candidato   un registro por archivo. El PDF vive en disco (descargas/documentos/<postulación>/<id>.pdf),
--                          aquí quedan el tipo de documento, el nombre original y el tamaño.
--
-- OPCIONAL: el resto del sistema no la necesita; solo la carga de documentos. Es SEGURA DE REPETIR.

CREATE TABLE IF NOT EXISTS documentos_candidato (
  id              BINARY(16)    NOT NULL,
  postulacion_id  BINARY(16)    NOT NULL,
  tipo            VARCHAR(30)   NOT NULL,
  nombre_original VARCHAR(255)  NOT NULL,
  bytes           BIGINT        NOT NULL,
  subido_en       DATETIME(3)   NOT NULL,
  PRIMARY KEY (id),
  KEY ix_documentos_candidato_postulacion (postulacion_id, tipo),
  CONSTRAINT fk_documentos_candidato_postulacion FOREIGN KEY (postulacion_id) REFERENCES postulaciones (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (28, '028_documentos_candidato', UTC_TIMESTAMP(3));
