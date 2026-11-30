-- 039_psicosensometrica_pdf.sql
-- La prueba psicosensométrica también se puede completar cargando el PDF del resultado, sin pasar por SIMA.
--
--   clave_almacen   clave del PDF en el bucket de S3, por ejemplo 1035126774/psicosensometrica/informe.pdf.
--                   NULL = la prueba se registró (o se intentó registrar) en SIMA.
--
-- Es SEGURA DE REPETIR (sintaxis de MariaDB 10.0.2 o superior).

ALTER TABLE pruebas_psicosensometricas ADD COLUMN IF NOT EXISTS clave_almacen VARCHAR(400) NULL;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (39, '039_psicosensometrica_pdf', UTC_TIMESTAMP(3));
