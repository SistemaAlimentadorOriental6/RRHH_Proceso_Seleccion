-- 040_validacion_sst_pdf.sql
-- La validación SST exige un PDF de soporte (máximo 30 MB), guardado en S3.
--
--   clave_almacen   clave del PDF en el bucket, por ejemplo 1035126774/validacion-sst/validacion-sst-<uuid>.pdf.
--                   NULL = validación registrada antes de exigir el PDF.
--
-- REQUIERE la 030. Es SEGURA DE REPETIR (sintaxis de MariaDB 10.0.2 o superior).

ALTER TABLE validaciones_sst ADD COLUMN IF NOT EXISTS clave_almacen VARCHAR(400) NULL;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (40, '040_validacion_sst_pdf', UTC_TIMESTAMP(3));
