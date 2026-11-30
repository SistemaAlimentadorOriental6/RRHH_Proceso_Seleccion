-- 035_archivos_clave_almacen.sql
-- Dónde quedó cada archivo del candidato (hoja de vida, perfil, foto, capturas) en el bucket de S3.
--
--   clave_almacen   clave en el bucket, por ejemplo 1035126774/capturas/adres.jpg.
--                   NULL si el archivo solo está en disco (descargas/).
--
-- Es SEGURA DE REPETIR (sintaxis de MariaDB 10.0.2 o superior).

ALTER TABLE archivos ADD COLUMN IF NOT EXISTS clave_almacen VARCHAR(400) NULL;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (35, '035_archivos_clave_almacen', UTC_TIMESTAMP(3));
