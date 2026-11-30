-- 023_informes_psicosensometricos.sql
-- PDF del informe de la prueba psicosensométrica, tomado de SIMA (versión para impresión de la historia).
--
--   informes_psicosensometricos   un registro por postulación; se reemplaza al volver a traerlo.
--
-- Es SEGURA DE REPETIR (sintaxis de MariaDB 10.2 o superior).

CREATE TABLE IF NOT EXISTS informes_psicosensometricos (
  postulacion_id BINARY(16)  NOT NULL,
  pdf            MEDIUMBLOB  NOT NULL,
  obtenido_en    DATETIME(3) NOT NULL,
  PRIMARY KEY (postulacion_id),
  CONSTRAINT fk_informe_psico_postulacion FOREIGN KEY (postulacion_id) REFERENCES postulaciones (id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

INSERT IGNORE INTO schema_migraciones (version, nombre, aplicada_en)
VALUES (23, '023_informes_psicosensometricos', UTC_TIMESTAMP(3));
