-- 029_documentos_candidato_clave.sql
-- Dónde quedó guardado cada documento de la migración 028.
--
--   clave_almacen   clave del archivo en el bucket de S3, por ejemplo 1035126774/documentos-personales/cedula.pdf.
--                   NULL si se guardó en disco, en descargas/documentos.
--
-- Es SEGURA DE REPETIR (sintaxis de MariaDB 10.0.2 o superior).

ALTER TABLE documentos_candidato ADD COLUMN IF NOT EXISTS clave_almacen VARCHAR(400) NULL;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (29, '029_documentos_candidato_clave', UTC_TIMESTAMP(3));
